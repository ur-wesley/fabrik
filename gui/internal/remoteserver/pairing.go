package remoteserver

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	pendingPairsFileName  = "pending-pairs.json"
	pairCodePrefix        = "fbk-"
	pairCodeTTL           = 10 * time.Minute
	pairFailureWindow     = 10 * time.Minute
	pairIPMaxFailures     = 5
	pairIPBlockDuration   = 15 * time.Minute
	pairGlobalMaxFailures = 20
	pendingLockTimeout    = 2 * time.Second

	// Short PAKE codes live in the same pending file as pair codes. They are
	// bound optionally to a device ID, expire after 10 minutes, and are burned
	// after shortCodeMaxFailures failed PAKE confirmations.
	shortCodeTTL         = 10 * time.Minute
	shortCodeMaxFailures = 3
	pendingKindShort     = "short"
)

// pendingEntry is one unredeemed pair code or short PAKE code. Pair codes store
// only the SHA-256 hex of the full code string (including the fbk- prefix).
// Entries with Kind == "short" hold a PAKE short code; entries with an empty
// Kind are pair codes, including every entry written before short codes existed.
type pendingEntry struct {
	Hash      string    `json:"hash,omitempty"`
	ExpiresAt time.Time `json:"expires_at"`
	// Perms are granted to the device that redeems the code. Nil marks an entry
	// written before permissions existed, which redeems as the work preset.
	Perms *Permissions `json:"permissions,omitempty"`
	// Kind is pendingKindShort for short PAKE code entries, empty for pair codes.
	Kind string `json:"kind,omitempty"`
	// ID identifies a short code entry for single-use PAKE sessions.
	ID string `json:"id,omitempty"`
	// Link links a pair code and a short code issued as one bundle, so redeeming
	// either removes both.
	Link string `json:"link,omitempty"`
	// ShortCode is the normalized 6-digit PAKE code (short entries only).
	ShortCode string `json:"short_code,omitempty"`
	// DeviceID optionally binds a short code to one device.
	DeviceID string `json:"device_id,omitempty"`
	// Failed counts failed PAKE confirmations against this short code.
	Failed int `json:"failed_attempts,omitempty"`
}

// PairBundle is an fbk- pair code and a 6-digit PAKE short code issued together
// and linked so redeeming either removes both.
type PairBundle struct {
	PairCode  string
	ShortCode string
	ExpiresAt time.Time
	link      string
}

// ShortCodeEntry is an active short PAKE code selected for a PAKE start.
type ShortCodeEntry struct {
	ID        string
	Code      string // normalized 6 digits
	Perms     Permissions
	DeviceID  string
	ExpiresAt time.Time
}

type pendingFile struct {
	Pending []pendingEntry `json:"pending"`
}

// PairCodes issues and redeems single-use pair codes. The pending codes live in
// dir/pending-pairs.json so the running server and the `fabrik-server pair`
// CLI process share them. Every load-modify-save runs under an advisory file
// lock (pending-pairs.json.lock) and re-reads the file, so a process with a
// stale view cannot write back a code another process already consumed.
// Failure counters and lockouts are in memory only. PairCodes is safe for
// concurrent use.
type PairCodes struct {
	mu   sync.Mutex
	path string
	pend []pendingEntry

	// Rate-limit state. Never persisted, so a restart clears it.
	ipFailures     map[string][]time.Time
	ipBlockedUntil map[string]time.Time
	globalFailures []time.Time

	audit *Audit
}

// OpenPairCodes returns a PairCodes backed by dir/pending-pairs.json. The file
// is read on first use, so this cannot fail.
func OpenPairCodes(dir string) *PairCodes {
	return &PairCodes{
		path:           filepath.Join(dir, pendingPairsFileName),
		ipFailures:     make(map[string][]time.Time),
		ipBlockedUntil: make(map[string]time.Time),
	}
}

// SetAudit sends pairing events (redeem, failure, lockout, lockdown) to a.
// Without it, no events are recorded.
func (p *PairCodes) SetAudit(a *Audit) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.audit = a
}

// Create issues a new pair code that expires at now+10m. The code is returned
// once, in plaintext. Only its hash is persisted, with perms normalized, and
// Redeem grants those permissions to the device. Invalid perms are refused.
func (p *PairCodes) Create(now time.Time, perms Permissions) (string, time.Time, error) {
	norm, err := perms.Normalize()
	if err != nil {
		return "", time.Time{}, err
	}
	code, err := newPairCode()
	if err != nil {
		return "", time.Time{}, err
	}
	expires := now.Add(pairCodeTTL)

	p.mu.Lock()
	defer p.mu.Unlock()
	release, err := p.lockPending()
	if err != nil {
		return "", time.Time{}, err
	}
	defer release()
	if err := p.loadLocked(now); err != nil {
		return "", time.Time{}, err
	}
	p.pend = append(p.pend, pendingEntry{Hash: sha256Hex(code), ExpiresAt: expires, Perms: &norm})
	if err := p.saveLocked(now); err != nil {
		return "", time.Time{}, err
	}
	return code, expires, nil
}

// CreateShortCode issues a 6-digit PAKE short code formatted "NNN-NNN" that
// expires at now+10m. When deviceID is non-empty, only that device may use the
// code; an empty deviceID makes it a wildcard code. Invalid perms or device IDs
// are refused.
func (p *PairCodes) CreateShortCode(now time.Time, perms Permissions, deviceID string) (string, time.Time, error) {
	norm, err := perms.Normalize()
	if err != nil {
		return "", time.Time{}, err
	}
	if deviceID != "" {
		if err := validateDeviceID(deviceID); err != nil {
			return "", time.Time{}, err
		}
	}
	expires := now.Add(shortCodeTTL)

	p.mu.Lock()
	defer p.mu.Unlock()
	release, err := p.lockPending()
	if err != nil {
		return "", time.Time{}, err
	}
	defer release()
	if err := p.loadLocked(now); err != nil {
		return "", time.Time{}, err
	}
	digits, err := p.newUniqueShortCodeLocked()
	if err != nil {
		return "", time.Time{}, err
	}
	id, err := newPendingID()
	if err != nil {
		return "", time.Time{}, err
	}
	p.pend = append(p.pend, pendingEntry{
		Kind:      pendingKindShort,
		ID:        id,
		ExpiresAt: expires,
		Perms:     &norm,
		ShortCode: digits,
		DeviceID:  deviceID,
	})
	if err := p.saveLocked(now); err != nil {
		return "", time.Time{}, err
	}
	return digits[:3] + "-" + digits[3:], expires, nil
}

// CreatePairBundle issues an fbk- pair code and a 6-digit PAKE short code
// together in one locked write, linked so redeeming either removes both. The
// short code is bound to deviceID when non-empty and wildcard otherwise.
func (p *PairCodes) CreatePairBundle(now time.Time, perms Permissions, deviceID string) (PairBundle, error) {
	norm, err := perms.Normalize()
	if err != nil {
		return PairBundle{}, err
	}
	if deviceID != "" {
		if err := validateDeviceID(deviceID); err != nil {
			return PairBundle{}, err
		}
	}
	pairCode, err := newPairCode()
	if err != nil {
		return PairBundle{}, err
	}
	link, err := newPendingID()
	if err != nil {
		return PairBundle{}, err
	}
	shortID, err := newPendingID()
	if err != nil {
		return PairBundle{}, err
	}
	expires := now.Add(pairCodeTTL)

	p.mu.Lock()
	defer p.mu.Unlock()
	release, err := p.lockPending()
	if err != nil {
		return PairBundle{}, err
	}
	defer release()
	if err := p.loadLocked(now); err != nil {
		return PairBundle{}, err
	}
	digits, err := p.newUniqueShortCodeLocked()
	if err != nil {
		return PairBundle{}, err
	}
	p.pend = append(p.pend,
		pendingEntry{Hash: sha256Hex(pairCode), ExpiresAt: expires, Perms: &norm, Link: link},
		pendingEntry{
			Kind:      pendingKindShort,
			ID:        shortID,
			Link:      link,
			ExpiresAt: expires,
			Perms:     &norm,
			ShortCode: digits,
			DeviceID:  deviceID,
		},
	)
	if err := p.saveLocked(now); err != nil {
		return PairBundle{}, err
	}
	return PairBundle{
		PairCode:  pairCode,
		ShortCode: digits[:3] + "-" + digits[3:],
		ExpiresAt: expires,
		link:      link,
	}, nil
}

// newUniqueShortCodeLocked returns 6 random digits that no active short code
// entry uses. Caller must hold p.mu and the pending file lock.
func (p *PairCodes) newUniqueShortCodeLocked() (string, error) {
	for try := 0; try < 64; try++ {
		formatted, err := GenerateShortCode()
		if err != nil {
			return "", err
		}
		digits, err := NormalizeShortCode(formatted)
		if err != nil {
			return "", err
		}
		clash := false
		for _, e := range p.pend {
			if e.Kind == pendingKindShort && e.ShortCode == digits {
				clash = true
				break
			}
		}
		if !clash {
			return digits, nil
		}
	}
	return "", errors.New("generate short code: too many collisions")
}

func newPendingID() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("generate pending id: %w", err)
	}
	return hex.EncodeToString(buf), nil
}

// Redeem consumes a pair code and creates a device with the given name and ID,
// granted the permissions the code was created with. It returns the new device
// token, which is never stored in plaintext.
//
// Failed redeems count per IP and globally. Five failures from one IP in ten
// minutes block that IP for fifteen minutes, and any further redeems from it
// return ErrPairRateLimited. Twenty failures from any IPs in ten minutes
// invalidate every pending code. A malformed device name or ID with a correct
// code returns ErrPairInvalid and leaves the code unused.
func (p *PairCodes) Redeem(code, deviceName, deviceID, ip string, now time.Time, devices *DeviceStore) (string, Device, error) {
	candidate := sha256Hex(normalizeCode(code))
	return p.redeem(func() int { return p.matchLocked(candidate) }, deviceName, deviceID, ip, now, devices)
}

// RedeemProof is Redeem for a client that sends CodeProof(code, fingerprint) instead of the code. The proof
// matches a pending entry when it is the HMAC of fingerprint keyed by that entry's stored hash. A proof that
// matches nothing is a failed redeem, counted like a wrong code.
func (p *PairCodes) RedeemProof(proof, deviceName, deviceID, ip, fingerprint string, now time.Time, devices *DeviceStore) (string, Device, error) {
	return p.redeem(func() int { return p.matchProofLocked(proof, fingerprint) }, deviceName, deviceID, ip, now, devices)
}

// redeem is the shared redeem path. match returns the index of the pending entry the caller presented, or -1.
// It runs with p.mu and the file lock held.
func (p *PairCodes) redeem(match func() int, deviceName, deviceID, ip string, now time.Time, devices *DeviceStore) (string, Device, error) {
	if devices == nil {
		return "", Device{}, errors.New("redeem: nil device store")
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	if until, ok := p.ipBlockedUntil[ip]; ok {
		if now.Before(until) {
			p.audit.Log("pair_rate_limited", map[string]any{"ip": ip})
			return "", Device{}, ErrPairRateLimited
		}
		delete(p.ipBlockedUntil, ip)
	}

	release, err := p.lockPending()
	if err != nil {
		return "", Device{}, err
	}
	defer release()
	if err := p.loadLocked(now); err != nil {
		return "", Device{}, err
	}
	idx := match()
	if idx < 0 {
		if err := p.recordFailureLocked(ip, now); err != nil {
			return "", Device{}, err
		}
		return "", Device{}, ErrPairInvalid
	}

	// The code is correct. Malformed input is rejected before the code is consumed.
	if _, err := normalizeDeviceName(deviceName); err != nil {
		return "", Device{}, err
	}
	if err := validateDeviceID(deviceID); err != nil {
		return "", Device{}, err
	}

	matched := p.pend[idx]
	granted := defaultPairPermissions()
	if perms := matched.Perms; perms != nil {
		granted = *perms
	}
	link := matched.Link
	out := p.pend[:0]
	for i, e := range p.pend {
		if i == idx {
			continue
		}
		if link != "" && e.Link == link {
			continue
		}
		out = append(out, e)
	}
	p.pend = out
	if err := p.saveLocked(now); err != nil {
		return "", Device{}, err
	}
	token, dev, err := devices.addWith(deviceName, deviceID, granted)
	if err != nil {
		return "", Device{}, err
	}
	p.audit.Log("pair_redeemed", map[string]any{"device_id": dev.ID, "name": dev.Name, "ip": ip})
	return token, dev, nil
}

// FindShortCode returns the active short PAKE code to use for a start from
// deviceID: the latest unexpired code bound to deviceID when deviceID is
// non-empty, otherwise the latest wildcard code (bound to ""). ErrPairInvalid
// means none is active.
func (p *PairCodes) FindShortCode(now time.Time, deviceID string) (ShortCodeEntry, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	release, err := p.lockPending()
	if err != nil {
		return ShortCodeEntry{}, err
	}
	defer release()
	if err := p.loadLocked(now); err != nil {
		return ShortCodeEntry{}, err
	}
	idx := -1
	if deviceID != "" {
		for i := len(p.pend) - 1; i >= 0; i-- {
			e := p.pend[i]
			if e.Kind == pendingKindShort && e.DeviceID == deviceID {
				idx = i
				break
			}
		}
	}
	if idx < 0 {
		for i := len(p.pend) - 1; i >= 0; i-- {
			e := p.pend[i]
			if e.Kind == pendingKindShort && e.DeviceID == "" {
				idx = i
				break
			}
		}
	}
	if idx < 0 {
		return ShortCodeEntry{}, ErrPairInvalid
	}
	e := p.pend[idx]
	perms := defaultPairPermissions()
	if e.Perms != nil {
		perms = *e.Perms
	}
	return ShortCodeEntry{
		ID:        e.ID,
		Code:      e.ShortCode,
		Perms:     perms,
		DeviceID:  e.DeviceID,
		ExpiresAt: e.ExpiresAt,
	}, nil
}

// ConsumeShortCode consumes the short code entry id and any linked pair code,
// then creates the device with the entry's permissions. It returns ErrPairInvalid
// if the entry is gone, expired, burned, or bound to another device.
func (p *PairCodes) ConsumeShortCode(id, deviceName, deviceID, ip string, now time.Time, devices *DeviceStore) (string, Device, error) {
	if devices == nil {
		return "", Device{}, errors.New("consume short code: nil device store")
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	if until, ok := p.ipBlockedUntil[ip]; ok {
		if now.Before(until) {
			p.audit.Log("pair_rate_limited", map[string]any{"ip": ip})
			return "", Device{}, ErrPairRateLimited
		}
		delete(p.ipBlockedUntil, ip)
	}

	release, err := p.lockPending()
	if err != nil {
		return "", Device{}, err
	}
	defer release()
	if err := p.loadLocked(now); err != nil {
		return "", Device{}, err
	}
	idx := -1
	for i, e := range p.pend {
		if e.Kind == pendingKindShort && e.ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return "", Device{}, ErrPairInvalid
	}
	entry := p.pend[idx]
	if entry.DeviceID != "" && entry.DeviceID != deviceID {
		return "", Device{}, ErrPairInvalid
	}
	if _, err := normalizeDeviceName(deviceName); err != nil {
		return "", Device{}, err
	}
	if err := validateDeviceID(deviceID); err != nil {
		return "", Device{}, err
	}
	granted := defaultPairPermissions()
	if entry.Perms != nil {
		granted = *entry.Perms
	}
	link := entry.Link
	out := p.pend[:0]
	for i, e := range p.pend {
		if i == idx {
			continue
		}
		if link != "" && e.Link == link {
			continue
		}
		out = append(out, e)
	}
	p.pend = out
	if err := p.saveLocked(now); err != nil {
		return "", Device{}, err
	}
	token, dev, err := devices.addWith(deviceName, deviceID, granted)
	if err != nil {
		return "", Device{}, err
	}
	p.audit.Log("pair_redeemed", map[string]any{"device_id": dev.ID, "name": dev.Name, "ip": ip})
	return token, dev, nil
}

// FailShortCode counts a failed PAKE confirmation against short code id and ip.
// The short code is burned (removed) after shortCodeMaxFailures failures. The
// attempt also counts toward the per-IP and global pairing failure limits.
func (p *PairCodes) FailShortCode(id, ip string, now time.Time) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	release, err := p.lockPending()
	if err != nil {
		return err
	}
	defer release()
	if err := p.loadLocked(now); err != nil {
		return err
	}
	if err := p.recordFailureLocked(ip, now); err != nil {
		return err
	}
	for i := range p.pend {
		if p.pend[i].Kind == pendingKindShort && p.pend[i].ID == id {
			p.pend[i].Failed++
			if p.pend[i].Failed >= shortCodeMaxFailures {
				p.pend = append(p.pend[:i], p.pend[i+1:]...)
			}
			break
		}
	}
	return p.saveLocked(now)
}

// RemoveLink removes every pending entry linked by a pair bundle (the fbk- pair
// code and its companion short code). An empty link is a no-op.
func (p *PairCodes) RemoveLink(link string, now time.Time) error {
	if link == "" {
		return nil
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	release, err := p.lockPending()
	if err != nil {
		return err
	}
	defer release()
	if err := p.loadLocked(now); err != nil {
		return err
	}
	changed := false
	out := p.pend[:0]
	for _, e := range p.pend {
		if e.Link == link {
			changed = true
			continue
		}
		out = append(out, e)
	}
	p.pend = out
	if !changed {
		return nil
	}
	return p.saveLocked(now)
}

// lockPending takes the cross-process lock that guards pending-pairs.json.
// Callers must hold p.mu and must call the returned release function.
func (p *PairCodes) lockPending() (func(), error) {
	if err := os.MkdirAll(filepath.Dir(p.path), 0o700); err != nil {
		return nil, fmt.Errorf("create server dir: %w", err)
	}
	return acquireFileLock(p.path+".lock", pendingLockTimeout)
}

// loadLocked re-reads pending-pairs.json, ignoring any cached state, then
// purges expired entries. It is only called with the file lock held. On error
// the cached state is cleared, so the next call retries from disk and no save
// overwrites a file that could not be parsed. Caller must hold p.mu and the
// file lock.
func (p *PairCodes) loadLocked(now time.Time) error {
	p.pend = nil
	exists, err := fileExists(p.path)
	if err != nil {
		return err
	}
	if exists {
		raw, err := os.ReadFile(p.path)
		if err != nil {
			return fmt.Errorf("read pending-pairs.json: %w", err)
		}
		var file pendingFile
		if len(raw) > 0 {
			if err := json.Unmarshal(raw, &file); err != nil {
				return fmt.Errorf("parse pending-pairs.json: %w", err)
			}
		}
		p.pend = file.Pending
	}
	p.pend = purgeExpired(p.pend, now)
	return nil
}

// saveLocked purges expired entries and writes the file atomically. Caller must
// hold p.mu.
func (p *PairCodes) saveLocked(now time.Time) error {
	p.pend = purgeExpired(p.pend, now)
	raw, err := json.MarshalIndent(pendingFile{Pending: p.pend}, "", "  ")
	if err != nil {
		return fmt.Errorf("encode pending-pairs.json: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(p.path), 0o700); err != nil {
		return fmt.Errorf("create server dir: %w", err)
	}
	return writeFileAtomic(p.path, raw, 0o600)
}

// matchLocked returns the index of the pending entry whose hash equals
// candidate, or -1. Every entry is compared so timing does not reveal the match
// position. Caller must hold p.mu.
func (p *PairCodes) matchLocked(candidate string) int {
	want := []byte(candidate)
	found := -1
	for i, e := range p.pend {
		if e.Kind == pendingKindShort {
			continue
		}
		if subtle.ConstantTimeCompare([]byte(e.Hash), want) == 1 {
			found = i
		}
	}
	return found
}

// matchProofLocked returns the index of the pending entry that proof answers for fingerprint, or -1. Each
// entry's stored SHA-256 is the HMAC key, so the proof is checked without the plaintext code. Every entry is
// compared, as in matchLocked. Caller must hold p.mu.
func (p *PairCodes) matchProofLocked(proof, fingerprint string) int {
	want := []byte(strings.ToLower(proof))
	found := -1
	for i, e := range p.pend {
		if e.Kind == pendingKindShort {
			continue
		}
		key, err := hex.DecodeString(e.Hash)
		if err != nil {
			continue
		}
		if subtle.ConstantTimeCompare([]byte(hmacHex(key, fingerprint)), want) == 1 {
			found = i
		}
	}
	return found
}

// RecordFailure counts a refused pair request from ip against the per-IP and global limits, exactly as a wrong
// pair code is counted. It takes the same locks as a redeem.
func (p *PairCodes) RecordFailure(ip string, now time.Time) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	release, err := p.lockPending()
	if err != nil {
		return err
	}
	defer release()
	if err := p.loadLocked(now); err != nil {
		return err
	}
	return p.recordFailureLocked(ip, now)
}

// IPBlocked reports whether ip is locked out of pairing at now by the per-IP failure limit.
func (p *PairCodes) IPBlocked(ip string, now time.Time) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	until, ok := p.ipBlockedUntil[ip]
	return ok && now.Before(until)
}

// CodeProof is the proof a client sends in place of a pair code:
// hex(HMAC-SHA256(key = sha256(code) raw bytes, msg = fingerprint)). The code is normalized as Redeem does.
// fingerprint is the server certificate's lowercase hex SHA-256.
func CodeProof(code, fingerprint string) string {
	key := sha256.Sum256([]byte(normalizeCode(code)))
	return hmacHex(key[:], fingerprint)
}

// normalizeCode is the form of a pair code that is hashed: trimmed and lowercase.
func normalizeCode(code string) string {
	return strings.ToLower(strings.TrimSpace(code))
}

func hmacHex(key []byte, msg string) string {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(msg))
	return hex.EncodeToString(mac.Sum(nil))
}

// recordFailureLocked counts a failed redeem against ip and globally. It
// applies the per-IP block and the global lockdown when their thresholds are
// reached. Caller must hold p.mu.
func (p *PairCodes) recordFailureLocked(ip string, now time.Time) error {
	cutoff := now.Add(-pairFailureWindow)

	p.globalFailures = append(pruneAfter(p.globalFailures, cutoff), now)

	fails := append(pruneAfter(p.ipFailures[ip], cutoff), now)
	if len(fails) >= pairIPMaxFailures {
		p.ipBlockedUntil[ip] = now.Add(pairIPBlockDuration)
		fails = nil
		p.audit.Log("pair_ip_blocked", map[string]any{"ip": ip})
	}
	p.ipFailures[ip] = fails
	p.sweepIPStateLocked(cutoff)

	p.audit.Log("pair_failed", map[string]any{"ip": ip})

	if len(p.globalFailures) >= pairGlobalMaxFailures {
		p.globalFailures = nil
		p.pend = nil
		p.audit.Log("pair_lockdown", map[string]any{})
		return p.saveLocked(now)
	}
	return nil
}

// sweepIPStateLocked drops per-IP failure lists that no longer hold anything
// inside the window, and lockouts that have ended, so memory stays bounded.
func (p *PairCodes) sweepIPStateLocked(cutoff time.Time) {
	for ip, fails := range p.ipFailures {
		if pruned := pruneAfter(fails, cutoff); len(pruned) == 0 {
			delete(p.ipFailures, ip)
		} else {
			p.ipFailures[ip] = pruned
		}
	}
}

// pruneAfter returns the entries of ts strictly after cutoff.
func pruneAfter(ts []time.Time, cutoff time.Time) []time.Time {
	out := ts[:0]
	for _, t := range ts {
		if t.After(cutoff) {
			out = append(out, t)
		}
	}
	return out
}

func purgeExpired(entries []pendingEntry, now time.Time) []pendingEntry {
	out := entries[:0]
	for _, e := range entries {
		if now.Before(e.ExpiresAt) {
			out = append(out, e)
		}
	}
	return out
}

// newPairCode returns "fbk-" plus 16 random bytes in lowercase unpadded base32.
func newPairCode() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("generate pair code: %w", err)
	}
	enc := base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(buf)
	return pairCodePrefix + strings.ToLower(enc), nil
}
