package gatecore

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"sync"
	"time"
)

// SessionTable is the shared sliding-session map. Mu may be shared with an
// owner that inspects Sessions directly (embedserver tests do).
type SessionTable struct {
	Mu       *sync.Mutex
	Sessions map[string]time.Time
	TTL      time.Duration
}

// NewSessionTable returns an initialized table.
func NewSessionTable(ttl time.Duration) *SessionTable {
	return &SessionTable{
		Mu:       new(sync.Mutex),
		Sessions: make(map[string]time.Time),
		TTL:      ttl,
	}
}

// SessionKey hashes a session cookie value for in-memory storage.
func SessionKey(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

// PruneLocked drops expired sessions; callers hold Mu.
func (t *SessionTable) PruneLocked(now time.Time) {
	for key, exp := range t.Sessions {
		if !now.Before(exp) {
			delete(t.Sessions, key)
		}
	}
}

// ValidKey slides a live session forward and reports whether it was valid.
func (t *SessionTable) ValidKey(key string, now time.Time) bool {
	t.Mu.Lock()
	defer t.Mu.Unlock()
	t.PruneLocked(now)
	exp, ok := t.Sessions[key]
	if !ok {
		return false
	}
	if !now.Before(exp) {
		delete(t.Sessions, key)
		return false
	}
	t.Sessions[key] = now.Add(t.TTL)
	return true
}

// Issue records a new session for the cookie value.
func (t *SessionTable) Issue(value string, now time.Time) {
	t.Mu.Lock()
	defer t.Mu.Unlock()
	t.PruneLocked(now)
	t.Sessions[SessionKey(value)] = now.Add(t.TTL)
}

// TouchKey slides a live session (WebSocket keep-alive).
func (t *SessionTable) TouchKey(key string, now time.Time) {
	if key == "" {
		return
	}
	t.Mu.Lock()
	defer t.Mu.Unlock()
	exp, ok := t.Sessions[key]
	if !ok {
		return
	}
	if !now.Before(exp) {
		delete(t.Sessions, key)
		return
	}
	t.Sessions[key] = now.Add(t.TTL)
}

// NewSessionID returns a random 32-byte URL-safe session id.
func NewSessionID() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}
