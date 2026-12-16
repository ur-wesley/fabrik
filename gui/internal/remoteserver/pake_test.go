package remoteserver

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

type pakeFixtureReply struct {
	RequestID          string `json:"request_id"`
	ServerNonce        string `json:"server_nonce"`
	ShortCodeAvailable bool   `json:"short_code_available"`
	CodeLogged         bool   `json:"code_logged"`
}

type pakeFixture struct {
	ProtocolVersion          int              `json:"protocol_version"`
	ShortCode                string           `json:"short_code"`
	NormalizedCode           string           `json:"normalized_code"`
	Fingerprint              string           `json:"fingerprint"`
	ClientScalarHex          string           `json:"client_scalar_hex"`
	ServerScalarHex          string           `json:"server_scalar_hex"`
	MUncompressed            string           `json:"m_uncompressed"`
	NUncompressed            string           `json:"n_uncompressed"`
	WHex                     string           `json:"w_hex"`
	ClientShare              string           `json:"client_share"`
	ServerShare              string           `json:"server_share"`
	SharedPoint              string           `json:"shared_point"`
	TTHash                   string           `json:"tt_hash"`
	ClientConfirm            string           `json:"client_confirm"`
	ServerConfirm            string           `json:"server_confirm"`
	HeadlessPairRequestReply pakeFixtureReply `json:"headless_pair_request_reply"`
}

func readPakeFixture(t *testing.T) pakeFixture {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	path := filepath.Join(filepath.Dir(file), "..", "..", "..", "test-fixtures", "remote-v1", "pake-v1.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read pake-v1.json: %v", err)
	}
	var fix pakeFixture
	if err := json.Unmarshal(raw, &fix); err != nil {
		t.Fatalf("parse pake-v1.json: %v", err)
	}
	return fix
}

func TestPakeGeneratorsOnP256(t *testing.T) {
	cases := []struct {
		name string
		raw  []byte
		odd  bool
		comp string
	}{
		{"M", Spake2MUncompressed(), false, pakePointCompressedM},
		{"N", Spake2NUncompressed(), true, pakePointCompressedN},
	}
	for _, tc := range cases {
		if len(tc.raw) != 65 || tc.raw[0] != 0x04 {
			t.Fatalf("%s encoding = %x, want 65-byte uncompressed point", tc.name, tc.raw)
		}
		if _, err := parseUncompressedPoint(tc.raw); err != nil {
			t.Fatalf("%s not on P-256: %v", tc.name, err)
		}
		y := new(big.Int).SetBytes(tc.raw[33:])
		if (y.Bit(0) == 1) != tc.odd {
			t.Fatalf("%s y parity mismatch", tc.name)
		}
		comp := make([]byte, 33)
		comp[0] = 0x02
		if tc.odd {
			comp[0] = 0x03
		}
		copy(comp[1:], tc.raw[1:33])
		if hex.EncodeToString(comp) != tc.comp {
			t.Fatalf("%s compressed = %x, want %s", tc.name, comp, tc.comp)
		}
	}
}

func TestShortCodeFormatAndNormalization(t *testing.T) {
	valid := map[string]string{
		"739-418":      "739418",
		"739418":       "739418",
		" 739 418 ":    "739418",
		"739\u00b7418": "739418",
		"\t739\n418\r": "739418",
	}
	for in, want := range valid {
		got, err := NormalizeShortCode(in)
		if err != nil || got != want {
			t.Fatalf("NormalizeShortCode(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	invalid := []string{"", "73941", "7394188", "739-41a", "739,418", "739-418-0", "12345\u0661"}
	for _, in := range invalid {
		if _, err := NormalizeShortCode(in); err == nil {
			t.Fatalf("NormalizeShortCode(%q) succeeded, want error", in)
		}
	}
	if got, err := FormatShortCode("739418"); err != nil || got != "739-418" {
		t.Fatalf("FormatShortCode = %q, %v", got, err)
	}
	for i := 0; i < 32; i++ {
		code, err := GenerateShortCode()
		if err != nil {
			t.Fatal(err)
		}
		if len(code) != 7 || code[3] != '-' {
			t.Fatalf("GenerateShortCode = %q, want NNN-NNN", code)
		}
		if _, err := NormalizeShortCode(code); err != nil {
			t.Fatalf("generated code %q does not normalize: %v", code, err)
		}
	}
	fp := "3FA85F64E5717CE2AD7F7A1C0F2BA54A3E2C7F5D6B4E3A2C1D0F9E8D7C6B5A40"
	if got, err := NormalizeFingerprint("  " + fp + " "); err != nil || got != strings.ToLower(fp) {
		t.Fatalf("NormalizeFingerprint = %q, %v", got, err)
	}
	if _, err := NormalizeFingerprint("abcd"); err == nil {
		t.Fatal("NormalizeFingerprint accepted short input")
	}
	if _, err := NormalizeFingerprint(strings.Repeat("zz", 32)); err == nil {
		t.Fatal("NormalizeFingerprint accepted non-hex input")
	}
}

func TestPakeFixtureVectors(t *testing.T) {
	fix := readPakeFixture(t)
	if fix.ProtocolVersion != ProtocolVersion {
		t.Fatalf("fixture protocol_version = %d, want %d", fix.ProtocolVersion, ProtocolVersion)
	}
	norm, err := NormalizeShortCode(fix.ShortCode)
	if err != nil || norm != fix.NormalizedCode {
		t.Fatalf("normalized code = %q, %v; want %q", norm, err, fix.NormalizedCode)
	}
	w, err := Spake2DeriveW(fix.ShortCode, fix.Fingerprint)
	if err != nil {
		t.Fatal(err)
	}
	if hex.EncodeToString(w) != fix.WHex {
		t.Fatalf("w = %x, want %s", w, fix.WHex)
	}
	if got := hex.EncodeToString(Spake2MUncompressed()); got != fix.MUncompressed {
		t.Fatalf("m_uncompressed drift:\n got %s\nwant %s", got, fix.MUncompressed)
	}
	if got := hex.EncodeToString(Spake2NUncompressed()); got != fix.NUncompressed {
		t.Fatalf("n_uncompressed drift:\n got %s\nwant %s", got, fix.NUncompressed)
	}
	x, ok := new(big.Int).SetString(fix.ClientScalarHex, 16)
	if !ok {
		t.Fatal("bad client scalar in fixture")
	}
	y, ok := new(big.Int).SetString(fix.ServerScalarHex, 16)
	if !ok {
		t.Fatal("bad server scalar in fixture")
	}
	clientState, err := Spake2ClientStart(fix.ShortCode, fix.Fingerprint, x)
	if err != nil {
		t.Fatal(err)
	}
	if got := hex.EncodeToString(clientState.ClientShare); got != fix.ClientShare {
		t.Fatalf("client_share = %s, want %s", got, fix.ClientShare)
	}
	serverState, err := Spake2ServerExchange(fix.ShortCode, fix.Fingerprint, clientState.ClientShare, y)
	if err != nil {
		t.Fatal(err)
	}
	if got := hex.EncodeToString(serverState.ServerShare); got != fix.ServerShare {
		t.Fatalf("server_share = %s, want %s", got, fix.ServerShare)
	}
	if got := hex.EncodeToString(serverState.SharedPoint); got != fix.SharedPoint {
		t.Fatalf("server shared_point = %s, want %s", got, fix.SharedPoint)
	}
	if got := hex.EncodeToString(serverState.TTHash); got != fix.TTHash {
		t.Fatalf("server tt_hash = %s, want %s", got, fix.TTHash)
	}
	if got := hex.EncodeToString(serverState.ClientConfirm); got != fix.ClientConfirm {
		t.Fatalf("server expected client_confirm = %s, want %s", got, fix.ClientConfirm)
	}
	if got := hex.EncodeToString(serverState.ServerConfirm); got != fix.ServerConfirm {
		t.Fatalf("server_confirm = %s, want %s", got, fix.ServerConfirm)
	}
	clientResult, err := Spake2ClientFinish(clientState, serverState.ServerShare)
	if err != nil {
		t.Fatal(err)
	}
	if got := hex.EncodeToString(clientResult.SharedPoint); got != fix.SharedPoint {
		t.Fatalf("client shared_point = %s, want %s", got, fix.SharedPoint)
	}
	if got := hex.EncodeToString(clientResult.TTHash); got != fix.TTHash {
		t.Fatalf("client tt_hash = %s, want %s", got, fix.TTHash)
	}
	if got := hex.EncodeToString(clientResult.ClientConfirm); got != fix.ClientConfirm {
		t.Fatalf("client_confirm = %s, want %s", got, fix.ClientConfirm)
	}
	if got := hex.EncodeToString(clientResult.ServerConfirm); got != fix.ServerConfirm {
		t.Fatalf("client expected server_confirm = %s, want %s", got, fix.ServerConfirm)
	}
	// A different short code yields a different password and different key confirmations.
	other, err := Spake2ClientStart("739-419", fix.Fingerprint, x)
	if err != nil {
		t.Fatal(err)
	}
	otherResult, err := Spake2ClientFinish(other, serverState.ServerShare)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(otherResult.ClientConfirm, serverState.ClientConfirm) {
		t.Fatal("confirmations matched for different short codes")
	}
}

func TestPakeRejectsInvalidShares(t *testing.T) {
	fix := readPakeFixture(t)
	share, err := hex.DecodeString(fix.ClientShare)
	if err != nil {
		t.Fatal(err)
	}
	if err := DecodePakeShare(share); err != nil {
		t.Fatalf("fixture share rejected: %v", err)
	}
	bad := []struct {
		name string
		raw  []byte
	}{
		{"empty", nil},
		{"short", share[:64]},
		{"wrong_prefix", append([]byte{0x02}, share[1:]...)},
		{"off_curve", func() []byte {
			cp := append([]byte(nil), share...)
			cp[64] ^= 1
			return cp
		}()},
		{"coord_out_of_range", func() []byte {
			cp := make([]byte, 65)
			cp[0] = 0x04
			for i := 1; i < 33; i++ {
				cp[i] = 0xff
			}
			cp[64] = 1
			return cp
		}()},
	}
	for _, tc := range bad {
		if err := DecodePakeShare(tc.raw); err == nil {
			t.Fatalf("%s share accepted", tc.name)
		}
		if _, err := Spake2ServerExchange(fix.ShortCode, fix.Fingerprint, tc.raw, nil); err == nil {
			t.Fatalf("server exchange accepted %s share", tc.name)
		}
	}
	state, err := Spake2ClientStart(fix.ShortCode, fix.Fingerprint, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Spake2ClientFinish(state, bad[3].raw); err == nil {
		t.Fatal("client finish accepted off-curve share")
	}
	if _, err := Spake2ClientStart(fix.ShortCode, fix.Fingerprint, big.NewInt(0)); err == nil {
		t.Fatal("client start accepted scalar 0")
	}
	if _, err := Spake2ClientStart(fix.ShortCode, fix.Fingerprint, new(big.Int).Set(p256N)); err == nil {
		t.Fatal("client start accepted scalar n")
	}
}

func TestPakeSessionCapAndExpiry(t *testing.T) {
	s := &Server{}
	now := time.Now()
	for i := 0; i < 20; i++ {
		s.storePakeSession(&pakeSession{
			id:        fmt.Sprintf("s%02d", i),
			expiresAt: now.Add(time.Duration(i+1) * time.Second),
		}, now)
	}
	s.pake.mu.Lock()
	got := len(s.pake.sessions)
	s.pake.mu.Unlock()
	if got != pakeMaxSessions {
		t.Fatalf("session count = %d, want %d", got, pakeMaxSessions)
	}
	later := now.Add(time.Hour)
	s.storePakeSession(&pakeSession{id: "fresh", expiresAt: later.Add(time.Second)}, later)
	s.pake.mu.Lock()
	got = len(s.pake.sessions)
	s.pake.mu.Unlock()
	if got != 1 {
		t.Fatalf("session count after expiry purge = %d, want 1", got)
	}
	if _, ok := s.popPakeSession("fresh"); !ok {
		t.Fatal("popPakeSession missed fresh")
	}
	if _, ok := s.popPakeSession("fresh"); ok {
		t.Fatal("popPakeSession returned a session twice")
	}
}

func TestPakeHTTPFlow(t *testing.T) {
	ts := startTestServer(t, nil)
	short, _, err := ts.srv.pairs.CreateShortCode(time.Now(), testWorkPerms(t), testDeviceID)
	if err != nil {
		t.Fatal(err)
	}
	clientState, err := Spake2ClientStart(short, ts.srv.Fingerprint(), nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, body := ts.postJSON("/v1/pair/pake/start", map[string]string{
		"device_name":  "Pixel 9",
		"device_id":    testDeviceID,
		"client_share": hex.EncodeToString(clientState.ClientShare),
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("start status %d: %s", resp.StatusCode, body)
	}
	if strings.Contains(string(body), "server_confirm") {
		t.Fatalf("start reply leaks server_confirm: %s", body)
	}
	var startReply pakeStartReply
	if err := json.Unmarshal(body, &startReply); err != nil {
		t.Fatal(err)
	}
	if len(startReply.PakeID) != 32 {
		t.Fatalf("pake_id = %q, want 32 hex", startReply.PakeID)
	}
	serverShare, err := hex.DecodeString(startReply.ServerShare)
	if err != nil {
		t.Fatal(err)
	}
	result, err := Spake2ClientFinish(clientState, serverShare)
	if err != nil {
		t.Fatal(err)
	}
	resp, body = ts.postJSON("/v1/pair/pake/finish", map[string]string{
		"pake_id":        startReply.PakeID,
		"client_confirm": hex.EncodeToString(result.ClientConfirm),
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("finish status %d: %s", resp.StatusCode, body)
	}
	var finishReply pakeFinishReply
	if err := json.Unmarshal(body, &finishReply); err != nil {
		t.Fatal(err)
	}
	if finishReply.ServerConfirm != hex.EncodeToString(result.ServerConfirm) {
		t.Fatalf("server_confirm = %s, want %s", finishReply.ServerConfirm, hex.EncodeToString(result.ServerConfirm))
	}
	if !strings.HasPrefix(finishReply.Token, "fbt_") || finishReply.Device.ID != testDeviceID {
		t.Fatalf("finish reply = %+v", finishReply)
	}
	if finishReply.ServerID != ts.srv.serverID {
		t.Fatalf("server_id = %q, want %q", finishReply.ServerID, ts.srv.serverID)
	}
	if _, ok := ts.srv.authenticate("Bearer " + finishReply.Token); !ok {
		t.Fatal("issued token does not authenticate")
	}

	// pake_id is single-use.
	resp, body = ts.postJSON("/v1/pair/pake/finish", map[string]string{
		"pake_id":        startReply.PakeID,
		"client_confirm": hex.EncodeToString(result.ClientConfirm),
	})
	if resp.StatusCode != http.StatusUnauthorized || !strings.Contains(string(body), "invalid_code") {
		t.Fatalf("replayed finish status %d body %s", resp.StatusCode, body)
	}
	// The short code is consumed.
	resp, body = ts.postJSON("/v1/pair/pake/start", map[string]string{
		"device_name":  "Pixel 9",
		"device_id":    testDeviceID,
		"client_share": hex.EncodeToString(clientState.ClientShare),
	})
	if resp.StatusCode != http.StatusUnauthorized || !strings.Contains(string(body), "invalid_code") {
		t.Fatalf("start after consume status %d body %s", resp.StatusCode, body)
	}
}

func TestPakeWrongConfirmBurnsShortCode(t *testing.T) {
	ts := startTestServer(t, nil)
	short, _, err := ts.srv.pairs.CreateShortCode(time.Now(), testWorkPerms(t), testDeviceID)
	if err != nil {
		t.Fatal(err)
	}
	wrong := hex.EncodeToString(make([]byte, 32))
	for i := 0; i < shortCodeMaxFailures; i++ {
		clientState, err := Spake2ClientStart(short, ts.srv.Fingerprint(), nil)
		if err != nil {
			t.Fatal(err)
		}
		resp, body := ts.postJSON("/v1/pair/pake/start", map[string]string{
			"device_name":  "Pixel 9",
			"device_id":    testDeviceID,
			"client_share": hex.EncodeToString(clientState.ClientShare),
		})
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("attempt %d start status %d: %s", i+1, resp.StatusCode, body)
		}
		var startReply pakeStartReply
		if err := json.Unmarshal(body, &startReply); err != nil {
			t.Fatal(err)
		}
		resp, body = ts.postJSON("/v1/pair/pake/finish", map[string]string{
			"pake_id":        startReply.PakeID,
			"client_confirm": wrong,
		})
		if resp.StatusCode != http.StatusUnauthorized || !strings.Contains(string(body), "invalid_code") {
			t.Fatalf("attempt %d finish status %d: %s", i+1, resp.StatusCode, body)
		}
	}
	if _, err := ts.srv.pairs.FindShortCode(time.Now(), testDeviceID); !errors.Is(err, ErrPairInvalid) {
		t.Fatalf("short code still active after %d failures: %v", shortCodeMaxFailures, err)
	}
}

func TestPakeDeviceBindingAndWildcard(t *testing.T) {
	dir := t.TempDir()
	codes := OpenPairCodes(dir)
	now := pairTestNow
	wild, _, err := codes.CreateShortCode(now, testWorkPerms(t), "")
	if err != nil {
		t.Fatal(err)
	}
	bound, _, err := codes.CreateShortCode(now, testWorkPerms(t), "dev-a")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := codes.CreateShortCode(now, testWorkPerms(t), "bad id"); err == nil {
		t.Fatal("CreateShortCode accepted invalid device id")
	}
	entryA, err := codes.FindShortCode(now, "dev-a")
	if err != nil {
		t.Fatal(err)
	}
	entryB, err := codes.FindShortCode(now, "dev-b")
	if err != nil {
		t.Fatal(err)
	}
	wantBound, _ := NormalizeShortCode(bound)
	wantWild, _ := NormalizeShortCode(wild)
	if entryA.Code != wantBound || entryB.Code != wantWild {
		t.Fatalf("binding lookup got %q/%q, want %q/%q", entryA.Code, entryB.Code, wantBound, wantWild)
	}
	if _, err := codes.FindShortCode(now.Add(shortCodeTTL+time.Second), "dev-a"); !errors.Is(err, ErrPairInvalid) {
		t.Fatalf("expired short code err = %v, want ErrPairInvalid", err)
	}

	ts := startTestServer(t, nil)
	boundHTTP, _, err := ts.srv.pairs.CreateShortCode(time.Now(), testWorkPerms(t), "dev-a")
	if err != nil {
		t.Fatal(err)
	}
	clientState, err := Spake2ClientStart(boundHTTP, ts.srv.Fingerprint(), nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, body := ts.postJSON("/v1/pair/pake/start", map[string]string{
		"device_name":  "Pixel 9",
		"device_id":    "dev-b",
		"client_share": hex.EncodeToString(clientState.ClientShare),
	})
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("bound code used by other device: status %d body %s", resp.StatusCode, body)
	}
	resp, body = ts.postJSON("/v1/pair/pake/start", map[string]string{
		"device_name":  "Pixel 9",
		"device_id":    "dev-a",
		"client_share": hex.EncodeToString(clientState.ClientShare),
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("bound code used by owner: status %d body %s", resp.StatusCode, body)
	}
}

func TestPairBundleLinksBothCodes(t *testing.T) {
	t.Run("pake_consumes_pair_code", func(t *testing.T) {
		dir := t.TempDir()
		devices := mustOpenDevices(t, dir)
		codes := OpenPairCodes(dir)
		bundle, err := codes.CreatePairBundle(pairTestNow, testWorkPerms(t), testDeviceID)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(bundle.PairCode, "fbk-") {
			t.Fatalf("PairCode = %q", bundle.PairCode)
		}
		entry, err := codes.FindShortCode(pairTestNow, testDeviceID)
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err := codes.ConsumeShortCode(entry.ID, "Pixel 9", testDeviceID, "10.0.0.5", pairTestNow, devices); err != nil {
			t.Fatalf("ConsumeShortCode: %v", err)
		}
		// The linked pair code is gone.
		if _, _, err := codes.RedeemProof(CodeProof(bundle.PairCode, strings.Repeat("ab", 32)), "Pixel 9", "other-dev", "10.0.0.6", strings.Repeat("ab", 32), pairTestNow, devices); !errors.Is(err, ErrPairInvalid) {
			t.Fatalf("linked pair code redeem err = %v, want ErrPairInvalid", err)
		}
		if _, err := codes.FindShortCode(pairTestNow, testDeviceID); !errors.Is(err, ErrPairInvalid) {
			t.Fatalf("short code still active: %v", err)
		}
	})

	t.Run("pair_code_redeem_removes_short_code", func(t *testing.T) {
		dir := t.TempDir()
		devices := mustOpenDevices(t, dir)
		codes := OpenPairCodes(dir)
		bundle, err := codes.CreatePairBundle(pairTestNow, testWorkPerms(t), testDeviceID)
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err := codes.Redeem(bundle.PairCode, "Pixel 9", testDeviceID, "10.0.0.5", pairTestNow, devices); err != nil {
			t.Fatalf("Redeem bundle pair code: %v", err)
		}
		if _, err := codes.FindShortCode(pairTestNow, testDeviceID); !errors.Is(err, ErrPairInvalid) {
			t.Fatalf("linked short code still active: %v", err)
		}
	})

	t.Run("http_pake_consumes_edge_pair_code", func(t *testing.T) {
		ts := startTestServer(t, nil)
		bundle, err := ts.srv.pairs.CreatePairBundle(time.Now(), testWorkPerms(t), testDeviceID)
		if err != nil {
			t.Fatal(err)
		}
		clientState, err := Spake2ClientStart(bundle.ShortCode, ts.srv.Fingerprint(), nil)
		if err != nil {
			t.Fatal(err)
		}
		resp, body := ts.postJSON("/v1/pair/pake/start", map[string]string{
			"device_name":  "Pixel 9",
			"device_id":    testDeviceID,
			"client_share": hex.EncodeToString(clientState.ClientShare),
		})
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("start status %d: %s", resp.StatusCode, body)
		}
		var startReply pakeStartReply
		if err := json.Unmarshal(body, &startReply); err != nil {
			t.Fatal(err)
		}
		serverShare, _ := hex.DecodeString(startReply.ServerShare)
		result, err := Spake2ClientFinish(clientState, serverShare)
		if err != nil {
			t.Fatal(err)
		}
		resp, body = ts.postJSON("/v1/pair/pake/finish", map[string]string{
			"pake_id":        startReply.PakeID,
			"client_confirm": hex.EncodeToString(result.ClientConfirm),
		})
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("finish status %d: %s", resp.StatusCode, body)
		}
		resp, body = ts.postPair(proofBody(bundle.PairCode, ts.srv.Fingerprint(), "Pixel 9", "other-dev"))
		if resp.StatusCode != http.StatusForbidden {
			t.Fatalf("linked pair code redeem after PAKE: status %d body %s", resp.StatusCode, body)
		}
	})
}

func TestHeadlessPairRequestWithCodeAndPAKE(t *testing.T) {
	approver := newFakeApprover()
	deps := approvalDeps(approver, nil)
	deps.HeadlessPairWithCode = true
	ts := startTestServerWith(t, nil, deps)

	nonce := bytes.Repeat([]byte{0x42}, 32)
	resp, body := ts.postJSON("/v1/pair/request", map[string]string{
		"device_name":  "Pixel 9",
		"device_id":    testDeviceID,
		"client_nonce": hex.EncodeToString(nonce),
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("pair request status %d: %s", resp.StatusCode, body)
	}
	var raw map[string]any
	if err := json.Unmarshal(body, &raw); err != nil {
		t.Fatal(err)
	}
	if raw["short_code_available"] != true || raw["code_logged"] != true {
		t.Fatalf("headless reply missing flags: %s", body)
	}
	req := recvApproval(t, approver)
	if len(req.ShortCode) != 7 || req.ShortCode[3] != '-' {
		t.Fatalf("ShortCode = %q", req.ShortCode)
	}
	if !strings.HasPrefix(req.PairCode, "fbk-") {
		t.Fatalf("PairCode = %q", req.PairCode)
	}
	if !strings.Contains(req.PairLink, "fabrik://pair?") || !strings.Contains(req.PairLink, req.PairCode) {
		t.Fatalf("PairLink = %q", req.PairLink)
	}
	pending := ts.srv.ListPendingApprovals()
	if len(pending) != 1 || pending[0].ID != req.ID {
		t.Fatalf("pending approvals = %+v", pending)
	}

	clientState, err := Spake2ClientStart(req.ShortCode, ts.srv.Fingerprint(), nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, body = ts.postJSON("/v1/pair/pake/start", map[string]string{
		"device_name":  "Pixel 9",
		"device_id":    testDeviceID,
		"client_share": hex.EncodeToString(clientState.ClientShare),
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("pake start status %d: %s", resp.StatusCode, body)
	}
	var startReply pakeStartReply
	if err := json.Unmarshal(body, &startReply); err != nil {
		t.Fatal(err)
	}
	serverShare, _ := hex.DecodeString(startReply.ServerShare)
	result, err := Spake2ClientFinish(clientState, serverShare)
	if err != nil {
		t.Fatal(err)
	}
	resp, body = ts.postJSON("/v1/pair/pake/finish", map[string]string{
		"pake_id":        startReply.PakeID,
		"client_confirm": hex.EncodeToString(result.ClientConfirm),
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("pake finish status %d: %s", resp.StatusCode, body)
	}
	recvClosed(t, approver, req.ID)
	if got := ts.srv.ListPendingApprovals(); len(got) != 0 {
		t.Fatalf("pending approvals after PAKE = %+v", got)
	}
	// The bundle's pair code was consumed with the short code.
	resp, body = ts.postPair(proofBody(req.PairCode, ts.srv.Fingerprint(), "Pixel 9", "other-dev"))
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("companion pair code redeem after PAKE: status %d body %s", resp.StatusCode, body)
	}
}

func TestDecidePairRequestBySASAndBundleCleanup(t *testing.T) {
	approver := newFakeApprover()
	deps := approvalDeps(approver, nil)
	deps.HeadlessPairWithCode = true
	ts := startTestServerWith(t, nil, deps)

	startReq := func(name, deviceID string, nonce byte) PairApprovalRequest {
		resp, body := ts.postJSON("/v1/pair/request", map[string]string{
			"device_name":  name,
			"device_id":    deviceID,
			"client_nonce": hex.EncodeToString(bytes.Repeat([]byte{nonce}, 32)),
		})
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("pair request status %d: %s", resp.StatusCode, body)
		}
		return recvApproval(t, approver)
	}
	req1 := startReq("Pixel 9", "dev-one", 1)
	req2 := startReq("Tablet", "dev-two", 2)
	if got := ts.srv.ListPendingApprovals(); len(got) != 2 {
		t.Fatalf("pending = %d, want 2", len(got))
	}
	if _, err := ts.srv.DecidePairRequestBySAS("", true, testWorkPerms(t)); err == nil {
		t.Fatal("empty SAS with two pending requests should fail")
	}
	if _, err := ts.srv.DecidePairRequestBySAS("000000", true, testWorkPerms(t)); !errors.Is(err, ErrApprovalUnknown) {
		t.Fatalf("wrong SAS err = %v, want ErrApprovalUnknown", err)
	}
	sas := strings.ReplaceAll(req1.Code, " ", "-")
	got, err := ts.srv.DecidePairRequestBySAS(sas, true, testWorkPerms(t))
	if err != nil {
		t.Fatalf("DecidePairRequestBySAS: %v", err)
	}
	if got.ID != req1.ID {
		t.Fatalf("decided %q, want %q", got.ID, req1.ID)
	}
	resp, body := ts.getPoll(req1.ID)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), `"status":"approved"`) {
		t.Fatalf("poll req1 status %d: %s", resp.StatusCode, body)
	}
	// The companion short and pair codes of the approved request are gone.
	if _, err := ts.srv.pairs.FindShortCode(time.Now(), "dev-one"); !errors.Is(err, ErrPairInvalid) {
		t.Fatalf("approved request short code still active: %v", err)
	}
	resp, body = ts.postPair(proofBody(req1.PairCode, ts.srv.Fingerprint(), "Pixel 9", "other-dev"))
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("approved request pair code still redeemable: %d %s", resp.StatusCode, body)
	}
	// The remaining request can be denied by the single-request default.
	if remaining := ts.srv.ListPendingApprovals(); len(remaining) != 1 || remaining[0].ID != req2.ID {
		t.Fatalf("remaining pending = %+v, want %q", remaining, req2.ID)
	}
	if _, err := ts.srv.DecidePairRequestBySAS("", false, testWorkPerms(t)); err != nil {
		t.Fatalf("deny remaining request: %v", err)
	}
	if _, err := ts.srv.pairs.FindShortCode(time.Now(), "dev-two"); !errors.Is(err, ErrPairInvalid) {
		t.Fatalf("denied request short code still active: %v", err)
	}
	if len(ts.srv.Devices()) != 1 {
		t.Fatalf("devices = %+v, want only the approved one", ts.srv.Devices())
	}
}
