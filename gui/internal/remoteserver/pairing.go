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
)

// pendingEntry is one unredeemed pair code. Only the SHA-256 hex of the full
// code string (including the fbk- prefix) is stored.
type pendingEntry struct {
	Hash      string    `json:"hash"`
	ExpiresAt time.Time `json:"expires_at"`
	// Perms are granted to the device that redeems the code. Nil marks an entry
	// written before permissions existed, which redeems as the work preset.
	Perms *Permissions `json:"permissions,omitempty"`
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

	granted := defaultPairPermissions()
	if perms := p.pend[idx].Perms; perms != nil {
		granted = *perms
	}
	p.pend = append(p.pend[:idx], p.pend[idx+1:]...)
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
