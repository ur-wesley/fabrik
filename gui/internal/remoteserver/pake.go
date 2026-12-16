package remoteserver

import (
	"bytes"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math/big"
	"net/http"
	"strings"
	"sync"
	"time"
)

// SPAKE2-P256 ("fabrik-pair-pake-v1") implements RFC 9382 over NIST P-256 with the
// password derived from a 6-digit short code and the server certificate fingerprint.
// The transcript and key confirmation follow the exact byte layout shared with the
// Android client (test-fixtures/remote-v1/pake-v1.json).

const (
	pakeWLabel             = "fabrik-spake2-w-v1"
	pakeADLabel            = "fabrik-pair-pake-v1|"
	pakeClientID           = "fabrik-client"
	pakeServerID           = "fabrik-server"
	pakeClientConfirmMsg   = "fabrik-spake2-client-confirm-v1"
	pakeServerConfirmMsg   = "fabrik-spake2-server-confirm-v1"
	pakeScalarBytes        = 32
	pakeShareBytes         = 65
	pakeConfirmBytes       = 32
	pakeShortCodeDigits    = 6
	pakeShortCodeModulus   = 1000000
	pakePointCompressedM   = "02886e2f97ace46e55ba9dd7242579f2993b64e16ef3dcab95afd497333d8fa12f"
	pakePointCompressedN   = "03d8bbd6c639c62937b04d997f38c3770719c629d7014d49a24b4f98baa1292b49"
	pakeShortCodeSeparator = "-"
)

var (
	// P-256 domain parameters.
	p256P  = mustHexBig("ffffffff00000001000000000000000000000000ffffffffffffffffffffffff")
	p256N  = mustHexBig("ffffffff00000000ffffffffffffffffbce6faada7179e84f3b9cac2fc632551")
	p256B  = mustHexBig("5ac635d8aa3a93e7b3ebbd55769886bc651d06b0cc53b0f63bce3c3e27d2604b")
	p256Gx = mustHexBig("6b17d1f2e12c4247f8bce6e563a440f277037d812deb33a0f4a13945d898c296")
	p256Gy = mustHexBig("4fe342e2fe1a7f9b8ee7eb4a7c0f9e162bce33576b315ececbb6406837bf51f5")

	p256Mx = mustHexBig("886e2f97ace46e55ba9dd7242579f2993b64e16ef3dcab95afd497333d8fa12f")
	p256Nx = mustHexBig("d8bbd6c639c62937b04d997f38c3770719c629d7014d49a24b4f98baa1292b49")

	p256One   = big.NewInt(1)
	p256Two   = big.NewInt(2)
	p256Four  = big.NewInt(4)
	p256Eight = big.NewInt(8)
	p256Three = big.NewInt(3)

	pakeG jacPoint
	pakeM jacPoint
	pakeN jacPoint
)

func init() {
	pakeG = jacAffine(p256Gx, p256Gy)
	pakeM = mustGenerator(p256Mx, false, pakePointCompressedM)
	pakeN = mustGenerator(p256Nx, true, pakePointCompressedN)
}

func mustHexBig(s string) *big.Int {
	v, ok := new(big.Int).SetString(s, 16)
	if !ok {
		panic("remoteserver: invalid big integer constant: " + s)
	}
	return v
}

// mustGenerator builds the affine point for x with the requested y parity and
// verifies it against the compressed SEC1 encoding from RFC 9382.
func mustGenerator(x *big.Int, odd bool, compressed string) jacPoint {
	rhs := p256CurveRHS(x)
	y := modPow(rhs, new(big.Int).Rsh(new(big.Int).Add(p256P, p256One), 2))
	if modMul(y, y).Cmp(rhs) != 0 {
		panic("remoteserver: SPAKE2 generator is not on P-256")
	}
	if (y.Bit(0) == 1) != odd {
		y = modNeg(y)
	}
	pt := jacAffine(x, y)
	comp := make([]byte, 33)
	comp[0] = 0x02
	if odd {
		comp[0] = 0x03
	}
	x.FillBytes(comp[1:])
	if got := hex.EncodeToString(comp); got != compressed {
		panic("remoteserver: SPAKE2 generator mismatch: got " + got)
	}
	return pt
}

// Spake2MUncompressed returns the 65-byte SEC1 uncompressed encoding of M.
func Spake2MUncompressed() []byte {
	return encodeUncompressedPoint(pakeM)
}

// Spake2NUncompressed returns the 65-byte SEC1 uncompressed encoding of N.
func Spake2NUncompressed() []byte {
	return encodeUncompressedPoint(pakeN)
}

// --- P-256 arithmetic (Jacobian coordinates, math/big only) ---

// jacPoint is a point in Jacobian coordinates (X/Z^2, Y/Z^3). Z == 0 is infinity.
type jacPoint struct {
	x, y, z *big.Int
}

func jacInfinity() jacPoint {
	return jacPoint{new(big.Int), new(big.Int), new(big.Int)}
}

func jacAffine(x, y *big.Int) jacPoint {
	return jacPoint{new(big.Int).Set(x), new(big.Int).Set(y), big.NewInt(1)}
}

func jacIsInfinity(a jacPoint) bool {
	return a.z == nil || a.z.Sign() == 0
}

func modAdd(a, b *big.Int) *big.Int {
	return new(big.Int).Mod(new(big.Int).Add(a, b), p256P)
}

func modSub(a, b *big.Int) *big.Int {
	return new(big.Int).Mod(new(big.Int).Sub(a, b), p256P)
}

func modMul(a, b *big.Int) *big.Int {
	return new(big.Int).Mod(new(big.Int).Mul(a, b), p256P)
}

func modNeg(a *big.Int) *big.Int {
	m := new(big.Int).Mod(a, p256P)
	if m.Sign() == 0 {
		return m
	}
	return m.Sub(p256P, m)
}

func modPow(base, exp *big.Int) *big.Int {
	return new(big.Int).Exp(new(big.Int).Mod(base, p256P), exp, p256P)
}

func p256CurveRHS(x *big.Int) *big.Int {
	// x^3 - 3x + b
	x2 := modMul(x, x)
	x3 := modMul(x2, x)
	threeX := modMul(p256Three, x)
	return modAdd(modSub(x3, threeX), p256B)
}

// jacDouble returns 2*a with a = -3.
func jacDouble(a jacPoint) jacPoint {
	if jacIsInfinity(a) || a.y.Sign() == 0 {
		return jacInfinity()
	}
	delta := modMul(a.z, a.z)
	gamma := modMul(a.y, a.y)
	beta := modMul(a.x, gamma)
	alpha := modMul(p256Three, modMul(modSub(a.x, delta), modAdd(a.x, delta)))

	x3 := modSub(modMul(alpha, alpha), modMul(p256Eight, beta))
	y3 := modSub(modMul(alpha, modSub(modMul(p256Four, beta), x3)), modMul(p256Eight, modMul(gamma, gamma)))
	z3 := modMul(p256Two, modMul(a.y, a.z))
	return jacPoint{x3, y3, z3}
}

// jacAdd returns a+b.
func jacAdd(a, b jacPoint) jacPoint {
	if jacIsInfinity(a) {
		return b
	}
	if jacIsInfinity(b) {
		return a
	}
	z1z1 := modMul(a.z, a.z)
	z2z2 := modMul(b.z, b.z)
	u1 := modMul(a.x, z2z2)
	u2 := modMul(b.x, z1z1)
	s1 := modMul(a.y, modMul(b.z, z2z2))
	s2 := modMul(b.y, modMul(a.z, z1z1))
	h := modSub(u2, u1)
	r := modSub(s2, s1)
	if h.Sign() == 0 {
		if r.Sign() == 0 {
			return jacDouble(a)
		}
		return jacInfinity()
	}
	h2 := modMul(h, h)
	h3 := modMul(h, h2)
	v := modMul(u1, h2)
	x3 := modSub(modSub(modMul(r, r), h3), modMul(p256Two, v))
	y3 := modSub(modMul(r, modSub(v, x3)), modMul(s1, h3))
	z3 := modMul(h, modMul(a.z, b.z))
	return jacPoint{x3, y3, z3}
}

// jacNeg returns -a.
func jacNeg(a jacPoint) jacPoint {
	if jacIsInfinity(a) {
		return a
	}
	return jacPoint{a.x, modNeg(a.y), a.z}
}

// jacScalarMult returns k*a for 0 <= k < 2^256.
func jacScalarMult(k *big.Int, a jacPoint) jacPoint {
	result := jacInfinity()
	for i := k.BitLen() - 1; i >= 0; i-- {
		result = jacDouble(result)
		if k.Bit(i) == 1 {
			result = jacAdd(result, a)
		}
	}
	return result
}

// jacToAffine converts a non-infinity Jacobian point to affine coordinates.
func jacToAffine(a jacPoint) (x, y *big.Int, ok bool) {
	if jacIsInfinity(a) {
		return nil, nil, false
	}
	zInv := new(big.Int).ModInverse(a.z, p256P)
	if zInv == nil {
		return nil, nil, false
	}
	zInv2 := modMul(zInv, zInv)
	x = modMul(a.x, zInv2)
	y = modMul(a.y, modMul(zInv2, zInv))
	return x, y, true
}

func encodeUncompressedPoint(a jacPoint) []byte {
	x, y, ok := jacToAffine(a)
	if !ok {
		return nil
	}
	out := make([]byte, pakeShareBytes)
	out[0] = 0x04
	x.FillBytes(out[1:33])
	y.FillBytes(out[33:65])
	return out
}

// parseUncompressedPoint validates a 65-byte SEC1 uncompressed P-256 point:
// 0x04 || x(32) || y(32), 0 <= x,y < p and y^2 = x^3 - 3x + b (mod p).
func parseUncompressedPoint(raw []byte) (jacPoint, error) {
	if len(raw) != pakeShareBytes {
		return jacPoint{}, errors.New("pake: point must be 65 bytes")
	}
	if raw[0] != 0x04 {
		return jacPoint{}, errors.New("pake: point must be uncompressed SEC1")
	}
	x := new(big.Int).SetBytes(raw[1:33])
	y := new(big.Int).SetBytes(raw[33:65])
	if x.Cmp(p256P) >= 0 || y.Cmp(p256P) >= 0 {
		return jacPoint{}, errors.New("pake: point coordinate out of range")
	}
	if modMul(y, y).Cmp(p256CurveRHS(x)) != 0 {
		return jacPoint{}, errors.New("pake: point not on P-256")
	}
	return jacAffine(x, y), nil
}

// DecodePakeShare decodes and validates a 65-byte uncompressed SEC1 P-256 point.
// Exported so remoteclient can validate shares before sending.
func DecodePakeShare(raw []byte) error {
	_, err := parseUncompressedPoint(raw)
	return err
}

// --- Short code and fingerprint handling ---

// GenerateShortCode returns six random decimal digits formatted "NNN-NNN".
func GenerateShortCode() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(pakeShortCodeModulus))
	if err != nil {
		return "", fmt.Errorf("generate short code: %w", err)
	}
	digits := fmt.Sprintf("%06d", n.Int64())
	return digits[:3] + pakeShortCodeSeparator + digits[3:], nil
}

// NormalizeShortCode strips ASCII whitespace, '-' and '·' (U+00B7) and requires
// exactly six ASCII digits. It returns the six digits without separators.
func NormalizeShortCode(s string) (string, error) {
	var b strings.Builder
	b.Grow(pakeShortCodeDigits)
	for _, r := range s {
		switch r {
		case ' ', '\t', '\n', '\v', '\f', '\r', '-', '\u00b7':
			continue
		}
		if r < '0' || r > '9' {
			return "", errors.New("pake: short code must be 6 digits")
		}
		if b.Len() >= pakeShortCodeDigits {
			return "", errors.New("pake: short code must be 6 digits")
		}
		b.WriteByte(byte(r))
	}
	if b.Len() != pakeShortCodeDigits {
		return "", errors.New("pake: short code must be 6 digits")
	}
	return b.String(), nil
}

// FormatShortCode normalizes s and returns it as "NNN-NNN".
func FormatShortCode(s string) (string, error) {
	digits, err := NormalizeShortCode(s)
	if err != nil {
		return "", err
	}
	return digits[:3] + pakeShortCodeSeparator + digits[3:], nil
}

// NormalizeFingerprint lowercases and trims a 64-hex certificate fingerprint.
func NormalizeFingerprint(s string) (string, error) {
	fp := strings.ToLower(strings.TrimSpace(s))
	if len(fp) != 64 {
		return "", errors.New("pake: fingerprint must be 64 hex characters")
	}
	if _, err := hex.DecodeString(fp); err != nil {
		return "", errors.New("pake: fingerprint must be 64 hex characters")
	}
	return fp, nil
}

// --- SPAKE2 key derivation, exchange and confirmation ---

func hmacSHA256(key, msg []byte) []byte {
	mac := hmac.New(sha256.New, key)
	mac.Write(msg)
	return mac.Sum(nil)
}

// deriveW derives the SPAKE2 password scalar w and its 32-byte big-endian encoding.
func deriveW(shortCode, fingerprint string) (*big.Int, []byte, string, error) {
	code, err := NormalizeShortCode(shortCode)
	if err != nil {
		return nil, nil, "", err
	}
	fp, err := NormalizeFingerprint(fingerprint)
	if err != nil {
		return nil, nil, "", err
	}
	prk := hmacSHA256([]byte(fp), []byte(code))
	msg1 := append([]byte(pakeWLabel), 0x01)
	okm1 := hmacSHA256(prk, msg1)
	msg2 := make([]byte, 0, len(okm1)+len(pakeWLabel)+1)
	msg2 = append(msg2, okm1...)
	msg2 = append(msg2, []byte(pakeWLabel)...)
	msg2 = append(msg2, 0x02)
	okm2 := hmacSHA256(prk, msg2)

	wRawBytes := make([]byte, 0, len(okm1)+16)
	wRawBytes = append(wRawBytes, okm1...)
	wRawBytes = append(wRawBytes, okm2[:16]...)
	wRaw := new(big.Int).SetBytes(wRawBytes)
	nMinus1 := new(big.Int).Sub(p256N, p256One)
	w := new(big.Int).Mod(wRaw, nMinus1)
	w.Add(w, p256One)

	wBytes := make([]byte, pakeScalarBytes)
	w.FillBytes(wBytes)
	return w, wBytes, fp, nil
}

// Spake2DeriveW returns the 32-byte big-endian SPAKE2 scalar w for the normalized
// short code and fingerprint. Exported for remoteclient parity tests.
func Spake2DeriveW(shortCode, fingerprint string) ([]byte, error) {
	_, wBytes, _, err := deriveW(shortCode, fingerprint)
	if err != nil {
		return nil, err
	}
	return wBytes, nil
}

func randomPakeScalar() (*big.Int, error) {
	max := new(big.Int).Sub(p256N, p256One)
	k, err := rand.Int(rand.Reader, max)
	if err != nil {
		return nil, fmt.Errorf("pake: generate scalar: %w", err)
	}
	k.Add(k, p256One)
	return k, nil
}

func validatePakeScalar(k *big.Int) error {
	if k == nil || k.Sign() <= 0 || k.Cmp(p256N) >= 0 {
		return errors.New("pake: scalar out of range")
	}
	return nil
}

func writeLenPrefixed(buf *bytes.Buffer, b []byte) {
	var lenBuf [8]byte
	binary.LittleEndian.PutUint64(lenBuf[:], uint64(len(b)))
	buf.Write(lenBuf[:])
	buf.Write(b)
}

// spake2Confirm computes ttHash, cA and cB from the transcript.
func spake2Confirm(pA, pB, kBytes, wBytes []byte, normFP string) (ttHash, cA, cB []byte) {
	var tt bytes.Buffer
	writeLenPrefixed(&tt, []byte(pakeClientID))
	writeLenPrefixed(&tt, []byte(pakeServerID))
	writeLenPrefixed(&tt, pA)
	writeLenPrefixed(&tt, pB)
	writeLenPrefixed(&tt, kBytes)
	writeLenPrefixed(&tt, wBytes)
	writeLenPrefixed(&tt, []byte(pakeADLabel+normFP))

	sum := sha256.Sum256(tt.Bytes())
	ttHash = append([]byte(nil), sum[:]...)
	kcA := hmacSHA256(ttHash, []byte(pakeClientConfirmMsg))
	kcB := hmacSHA256(ttHash, []byte(pakeServerConfirmMsg))
	cA = hmacSHA256(kcA, ttHash)
	cB = hmacSHA256(kcB, ttHash)
	return ttHash, cA, cB
}

// Spake2ClientState is the client's ephemeral SPAKE2 state.
type Spake2ClientState struct {
	ClientShare []byte
	X           *big.Int
	W           *big.Int

	fingerprint string
	wBytes      []byte
}

// Spake2ClientResult is the client's view after processing the server share.
type Spake2ClientResult struct {
	ClientShare   []byte
	ServerShare   []byte
	SharedPoint   []byte
	TTHash        []byte
	ClientConfirm []byte
	ServerConfirm []byte
}

// Spake2ClientStart computes the client share pA = x*G + w*M. x nil picks a
// random scalar in [1, n-1].
func Spake2ClientStart(shortCode, fingerprint string, x *big.Int) (*Spake2ClientState, error) {
	w, wBytes, fp, err := deriveW(shortCode, fingerprint)
	if err != nil {
		return nil, err
	}
	if x == nil {
		x, err = randomPakeScalar()
		if err != nil {
			return nil, err
		}
	} else if err := validatePakeScalar(x); err != nil {
		return nil, err
	}
	pAJac := jacAdd(jacScalarMult(x, pakeG), jacScalarMult(w, pakeM))
	pA := encodeUncompressedPoint(pAJac)
	if pA == nil {
		return nil, errors.New("pake: client share is infinity")
	}
	return &Spake2ClientState{
		ClientShare: pA,
		X:           new(big.Int).Set(x),
		W:           w,
		fingerprint: fp,
		wBytes:      wBytes,
	}, nil
}

// Spake2ClientFinish validates the server share, derives K = x*(pB - w*N) and
// returns the transcript hash plus both key confirmations. The caller compares
// ServerConfirm against the server's confirm value.
func Spake2ClientFinish(state *Spake2ClientState, serverShare []byte) (*Spake2ClientResult, error) {
	if state == nil || state.X == nil || state.W == nil || len(state.ClientShare) != pakeShareBytes {
		return nil, errors.New("pake: invalid client state")
	}
	pBJac, err := parseUncompressedPoint(serverShare)
	if err != nil {
		return nil, err
	}
	wN := jacScalarMult(state.W, pakeN)
	diff := jacAdd(pBJac, jacNeg(wN))
	kJac := jacScalarMult(state.X, diff)
	kBytes := encodeUncompressedPoint(kJac)
	if kBytes == nil {
		return nil, errors.New("pake: shared point is infinity")
	}
	pB := encodeUncompressedPoint(pBJac)
	ttHash, cA, cB := spake2Confirm(state.ClientShare, pB, kBytes, state.wBytes, state.fingerprint)
	return &Spake2ClientResult{
		ClientShare:   append([]byte(nil), state.ClientShare...),
		ServerShare:   pB,
		SharedPoint:   kBytes,
		TTHash:        ttHash,
		ClientConfirm: cA,
		ServerConfirm: cB,
	}, nil
}

// Spake2ServerState is the server's view after processing the client share.
type Spake2ServerState struct {
	ServerShare   []byte
	SharedPoint   []byte
	TTHash        []byte
	ClientConfirm []byte // expected cA
	ServerConfirm []byte // cB to send on finish
}

// Spake2ServerExchange validates the client share, computes pB = y*G + w*N and
// derives K = y*(pA - w*M), the transcript hash and both key confirmations.
// y nil picks a random scalar in [1, n-1].
func Spake2ServerExchange(shortCode, fingerprint string, clientShare []byte, y *big.Int) (*Spake2ServerState, error) {
	w, wBytes, fp, err := deriveW(shortCode, fingerprint)
	if err != nil {
		return nil, err
	}
	pAJac, err := parseUncompressedPoint(clientShare)
	if err != nil {
		return nil, err
	}
	if y == nil {
		y, err = randomPakeScalar()
		if err != nil {
			return nil, err
		}
	} else if err := validatePakeScalar(y); err != nil {
		return nil, err
	}
	pBJac := jacAdd(jacScalarMult(y, pakeG), jacScalarMult(w, pakeN))
	pB := encodeUncompressedPoint(pBJac)
	if pB == nil {
		return nil, errors.New("pake: server share is infinity")
	}
	wM := jacScalarMult(w, pakeM)
	diff := jacAdd(pAJac, jacNeg(wM))
	kJac := jacScalarMult(y, diff)
	kBytes := encodeUncompressedPoint(kJac)
	if kBytes == nil {
		return nil, errors.New("pake: shared point is infinity")
	}
	pA := encodeUncompressedPoint(pAJac)
	ttHash, cA, cB := spake2Confirm(pA, pB, kBytes, wBytes, fp)
	return &Spake2ServerState{
		ServerShare:   pB,
		SharedPoint:   kBytes,
		TTHash:        ttHash,
		ClientConfirm: cA,
		ServerConfirm: cB,
	}, nil
}

// --- PAKE pairing HTTP endpoints ---

const (
	pakeSessionTTL  = 30 * time.Second
	pakeMaxSessions = 16
	pakeIDBytes     = 16
)

type pakeSession struct {
	id                    string
	deviceName            string
	deviceID              string
	shortID               string
	expectedClientConfirm []byte
	serverConfirm         []byte
	expiresAt             time.Time
}

type pakeState struct {
	mu       sync.Mutex
	sessions map[string]*pakeSession
}

type pakeStartRequest struct {
	DeviceName  string `json:"device_name"`
	DeviceID    string `json:"device_id"`
	ClientShare string `json:"client_share"`
}

type pakeStartReply struct {
	PakeID      string `json:"pake_id"`
	ServerShare string `json:"server_share"`
}

type pakeFinishRequest struct {
	PakeID        string `json:"pake_id"`
	ClientConfirm string `json:"client_confirm"`
}

type pakeFinishReply struct {
	ServerConfirm string       `json:"server_confirm"`
	Token         string       `json:"token"`
	Device        PublicDevice `json:"device"`
	ServerID      string       `json:"server_id"`
}

// refusePake answers a refused PAKE request with a JSON error and counts the
// attempt against ip exactly like a wrong pair code.
func (s *Server) refusePake(w http.ResponseWriter, ip string, status int, code string) {
	if err := s.pairs.RecordFailure(ip, s.now()); err != nil {
		log.Printf("remoteserver: pake failure: %v", err)
	}
	s.audit.Log("pair_fail", map[string]any{"ip": ip, "status": status})
	writeJSON(w, status, map[string]string{"error": code})
}

func (s *Server) storePakeSession(sess *pakeSession, now time.Time) {
	st := &s.pake
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.sessions == nil {
		st.sessions = make(map[string]*pakeSession)
	}
	for id, old := range st.sessions {
		if !now.Before(old.expiresAt) {
			delete(st.sessions, id)
		}
	}
	if len(st.sessions) >= pakeMaxSessions {
		oldestID := ""
		var oldest time.Time
		for id, old := range st.sessions {
			if oldestID == "" || old.expiresAt.Before(oldest) {
				oldestID, oldest = id, old.expiresAt
			}
		}
		delete(st.sessions, oldestID)
	}
	st.sessions[sess.id] = sess
}

func (s *Server) popPakeSession(id string) (*pakeSession, bool) {
	st := &s.pake
	st.mu.Lock()
	defer st.mu.Unlock()
	sess, ok := st.sessions[id]
	if !ok {
		return nil, false
	}
	delete(st.sessions, id)
	return sess, true
}

// handlePakeStart serves POST /v1/pair/pake/start. It selects the active short
// code for the device request, computes the server share pB and stores a
// single-use 30-second PAKE session. The server confirmation is never sent here.
func (s *Server) handlePakeStart(w http.ResponseWriter, r *http.Request) {
	ip := peerIP(r.RemoteAddr)
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)
		return
	}
	now := s.now()
	if s.pairs.IPBlocked(ip, now) {
		s.audit.Log("pair_fail", map[string]any{"ip": ip, "status": http.StatusTooManyRequests})
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "rate_limited"})
		return
	}
	setPairReadDeadline(w)
	r.Body = http.MaxBytesReader(w, r.Body, maxPairBodyBytes)
	var body pakeStartRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		status := http.StatusBadRequest
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			status = http.StatusRequestEntityTooLarge
		}
		s.refusePake(w, ip, status, "bad_request")
		return
	}
	name, err := normalizeDeviceName(body.DeviceName)
	if err == nil {
		err = validateDeviceID(body.DeviceID)
	}
	if err != nil {
		s.refusePake(w, ip, http.StatusBadRequest, "bad_request")
		return
	}
	clientShare, err := hex.DecodeString(strings.TrimSpace(body.ClientShare))
	if err != nil || len(clientShare) != pakeShareBytes {
		s.refusePake(w, ip, http.StatusBadRequest, "bad_request")
		return
	}
	if _, err := parseUncompressedPoint(clientShare); err != nil {
		s.refusePake(w, ip, http.StatusBadRequest, "bad_request")
		return
	}

	entry, err := s.pairs.FindShortCode(now, body.DeviceID)
	if err != nil {
		if errors.Is(err, ErrPairInvalid) {
			s.refusePake(w, ip, http.StatusUnauthorized, "invalid_code")
			return
		}
		log.Printf("remoteserver: pake start: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal_error"})
		return
	}
	state, err := Spake2ServerExchange(entry.Code, s.fingerprint, clientShare, nil)
	if err != nil {
		s.refusePake(w, ip, http.StatusBadRequest, "bad_request")
		return
	}
	idBytes, err := randomBytes(pakeIDBytes)
	if err != nil {
		log.Printf("remoteserver: pake start: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal_error"})
		return
	}
	pakeID := hex.EncodeToString(idBytes)
	s.storePakeSession(&pakeSession{
		id:                    pakeID,
		deviceName:            name,
		deviceID:              body.DeviceID,
		shortID:               entry.ID,
		expectedClientConfirm: state.ClientConfirm,
		serverConfirm:         state.ServerConfirm,
		expiresAt:             now.Add(pakeSessionTTL),
	}, now)
	writeJSON(w, http.StatusOK, pakeStartReply{
		PakeID:      pakeID,
		ServerShare: hex.EncodeToString(state.ServerShare),
	})
}

// handlePakeFinish serves POST /v1/pair/pake/finish. The PAKE session is popped
// and deleted before the confirmation is checked, so it is single-use. A wrong
// confirmation counts against the IP and the short code, burning the code after
// three failures. A matching confirmation consumes the short code and any linked
// pair code, creates the device and returns the server confirmation and token.
func (s *Server) handlePakeFinish(w http.ResponseWriter, r *http.Request) {
	ip := peerIP(r.RemoteAddr)
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)
		return
	}
	now := s.now()
	if s.pairs.IPBlocked(ip, now) {
		s.audit.Log("pair_fail", map[string]any{"ip": ip, "status": http.StatusTooManyRequests})
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "rate_limited"})
		return
	}
	setPairReadDeadline(w)
	r.Body = http.MaxBytesReader(w, r.Body, maxPairBodyBytes)
	var body pakeFinishRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		status := http.StatusBadRequest
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			status = http.StatusRequestEntityTooLarge
		}
		s.refusePake(w, ip, status, "bad_request")
		return
	}

	pakeID := strings.ToLower(strings.TrimSpace(body.PakeID))
	sess, ok := s.popPakeSession(pakeID)
	if !ok || !now.Before(sess.expiresAt) {
		s.refusePake(w, ip, http.StatusUnauthorized, "invalid_code")
		return
	}

	confirm, err := hex.DecodeString(strings.TrimSpace(body.ClientConfirm))
	if err != nil || len(confirm) != pakeConfirmBytes ||
		subtle.ConstantTimeCompare(confirm, sess.expectedClientConfirm) != 1 {
		if ferr := s.pairs.FailShortCode(sess.shortID, ip, now); ferr != nil {
			log.Printf("remoteserver: pake failure: %v", ferr)
		}
		s.audit.Log("pair_pake_failed", map[string]any{"ip": ip, "device_id": sess.deviceID})
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid_code"})
		return
	}

	token, dev, err := s.pairs.ConsumeShortCode(sess.shortID, sess.deviceName, sess.deviceID, ip, now, s.devices)
	if err != nil {
		switch {
		case errors.Is(err, ErrPairInvalid):
			if ferr := s.pairs.RecordFailure(ip, now); ferr != nil {
				log.Printf("remoteserver: pake failure: %v", ferr)
			}
			s.audit.Log("pair_pake_failed", map[string]any{"ip": ip, "device_id": sess.deviceID})
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid_code"})
		case errors.Is(err, ErrPairRateLimited):
			s.audit.Log("pair_rate_limited", map[string]any{"ip": ip})
			writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "rate_limited"})
		default:
			log.Printf("remoteserver: pake finish: %v", err)
			s.audit.Log("pair_fail", map[string]any{"ip": ip, "status": http.StatusInternalServerError})
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal_error"})
		}
		return
	}

	s.audit.Log("pair_pake_approved", map[string]any{"ip": ip, "device_id": dev.ID, "name": dev.Name})
	s.cancelPendingApprovalForDevice(dev.ID)
	writeJSON(w, http.StatusOK, pakeFinishReply{
		ServerConfirm: hex.EncodeToString(sess.serverConfirm),
		Token:         token,
		Device:        publicDevice(dev),
		ServerID:      s.serverID,
	})
}
