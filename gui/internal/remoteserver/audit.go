package remoteserver

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const auditFileName = "audit.log"

// sensitiveKeyParts lists substrings that mark an audit field as secret. Any
// field whose key contains one of these, case-insensitively, is dropped.
var sensitiveKeyParts = []string{"token", "code", "secret", "password"}

// Audit appends one JSON object per line to audit.log. It never records
// tokens, pair codes, secrets or passwords. A nil *Audit is a no-op.
type Audit struct {
	mu sync.Mutex
	f  *os.File
}

// OpenAudit opens (creating if needed) dir/audit.log for appending.
func OpenAudit(dir string) (*Audit, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("create audit dir: %w", err)
	}
	f, err := os.OpenFile(filepath.Join(dir, auditFileName), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, fmt.Errorf("open audit log: %w", err)
	}
	return &Audit{f: f}, nil
}

// Log appends one record with the RFC 3339 timestamp "at" and the event name.
// Fields whose key contains a sensitive word are dropped. Reserved keys "at"
// and "event" cannot be overridden by fields. Write errors are ignored because
// auditing must not break the request path.
func (a *Audit) Log(event string, fields map[string]any) {
	if a == nil {
		return
	}
	rec := make(map[string]any, len(fields)+2)
	for k, v := range fields {
		if isSensitiveKey(k) {
			continue
		}
		rec[k] = v
	}
	rec["at"] = time.Now().UTC().Format(time.RFC3339Nano)
	rec["event"] = event

	line, err := json.Marshal(rec)
	if err != nil {
		return
	}
	line = append(line, '\n')

	a.mu.Lock()
	defer a.mu.Unlock()
	if a.f == nil {
		return
	}
	_, _ = a.f.Write(line)
}

// Close closes the underlying file. Later Log calls are no-ops.
func (a *Audit) Close() error {
	if a == nil {
		return nil
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.f == nil {
		return nil
	}
	err := a.f.Close()
	a.f = nil
	return err
}

func isSensitiveKey(key string) bool {
	lower := strings.ToLower(key)
	for _, part := range sensitiveKeyParts {
		if strings.Contains(lower, part) {
			return true
		}
	}
	return false
}
