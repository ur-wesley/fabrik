package t3engine

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// SessionIssueOptions describes a T3 bearer session to issue through the CLI.
type SessionIssueOptions struct {
	Label   string
	Subject string
	TTL     string
	Scopes  []string
}

// IssuedSessionToken is a freshly issued T3 bearer session.
type IssuedSessionToken struct {
	SessionID string    `json:"sessionId"`
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"-"`
	Scopes    []string  `json:"scopes,omitempty"`
}

// IssueSessionToken runs `t3 auth session issue` with the given label, subject,
// TTL and explicit scopes and returns the bearer token and its expiry. The
// token is a credential: callers must never log it or send it to a browser.
func IssueSessionToken(ctx context.Context, bin, baseDir string, opts SessionIssueOptions) (IssuedSessionToken, error) {
	if strings.TrimSpace(bin) == "" {
		return IssuedSessionToken{}, ErrNotInstalled
	}
	args := []string{
		"auth", "session", "issue",
		"--base-dir", baseDir,
	}
	if strings.TrimSpace(opts.Label) != "" {
		args = append(args, "--label", opts.Label)
	}
	if strings.TrimSpace(opts.Subject) != "" {
		args = append(args, "--subject", opts.Subject)
	}
	if strings.TrimSpace(opts.TTL) != "" {
		args = append(args, "--ttl", opts.TTL)
	}
	for _, scope := range opts.Scopes {
		if s := strings.TrimSpace(scope); s != "" {
			args = append(args, "--scope", s)
		}
	}
	args = append(args, "--json")
	out, err := runCapture(ctx, authCommandTimeout, bin, args...)
	if err != nil {
		return IssuedSessionToken{}, fmt.Errorf("issue t3 auth session: %w%s", err, outputSuffix(out))
	}
	var raw struct {
		SessionID string   `json:"sessionId"`
		Token     string   `json:"token"`
		ExpiresAt string   `json:"expiresAt"`
		Scopes    []string `json:"scopes"`
	}
	if err := json.Unmarshal([]byte(strings.TrimSpace(string(out))), &raw); err != nil {
		return IssuedSessionToken{}, fmt.Errorf("decode t3 auth session: %w", err)
	}
	if strings.TrimSpace(raw.Token) == "" {
		return IssuedSessionToken{}, errors.New("t3 auth session returned empty token")
	}
	expires := parseSessionExpiry(raw.ExpiresAt)
	if expires.IsZero() {
		expires = tokenJWTExpiry(raw.Token)
	}
	return IssuedSessionToken{
		SessionID: raw.SessionID,
		Token:     raw.Token,
		ExpiresAt: expires,
		Scopes:    raw.Scopes,
	}, nil
}

func parseSessionExpiry(raw string) time.Time {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339} {
		if t, err := time.Parse(layout, raw); err == nil {
			return t
		}
	}
	return time.Time{}
}

// tokenJWTExpiry reads the exp claim (unix seconds or milliseconds) from the
// token's payload without verifying it; the server verifies with every call.
func tokenJWTExpiry(token string) time.Time {
	part := tokenPayloadPart(token)
	if part == "" {
		return time.Time{}
	}
	payload, err := base64.RawURLEncoding.DecodeString(part)
	if err != nil {
		return time.Time{}
	}
	var claims struct {
		Exp json.Number `json:"exp"`
	}
	dec := json.NewDecoder(strings.NewReader(string(payload)))
	dec.UseNumber()
	if err := dec.Decode(&claims); err != nil {
		return time.Time{}
	}
	raw, err := claims.Exp.Int64()
	if err != nil || raw <= 0 {
		return time.Time{}
	}
	if raw > 1_000_000_000_000 {
		return time.UnixMilli(raw).UTC()
	}
	return time.Unix(raw, 0).UTC()
}

// tokenPayloadPart returns the base64url payload of a T3 token, which is
// payload.signature (2 parts) rather than a 3-part JWT.
func tokenPayloadPart(token string) string {
	parts := strings.Split(strings.TrimSpace(token), ".")
	switch len(parts) {
	case 2:
		return parts[0]
	case 3:
		return parts[1]
	default:
		return ""
	}
}

// IssueSessionToken issues a session using the supervisor's configured binary
// and base dir. It is safe to call while T3 is stopped.
func (s *Supervisor) IssueSessionToken(ctx context.Context, opts SessionIssueOptions) (IssuedSessionToken, error) {
	if s == nil {
		return IssuedSessionToken{}, errors.New("t3engine: supervisor is not configured")
	}
	st := s.Status()
	bin := strings.TrimSpace(st.BinaryPath)
	if bin == "" || !binaryUsable(bin) {
		bin = discoverBinary(s.configSnapshot().BinaryPath)
	}
	if bin == "" || !binaryUsable(bin) {
		return IssuedSessionToken{}, fmt.Errorf("%w: install t3 or set FABRIK_T3_BIN", ErrNotInstalled)
	}
	baseDir := strings.TrimSpace(st.BaseDir)
	if baseDir == "" {
		resolved, err := resolveBaseDir(s.configSnapshot().BaseDir)
		if err != nil {
			return IssuedSessionToken{}, fmt.Errorf("resolve t3 base dir: %w", err)
		}
		baseDir = resolved
	}
	return IssueSessionToken(ctx, bin, baseDir, opts)
}

// CurrentEndpoint returns the running endpoint without starting T3.
func (s *Supervisor) CurrentEndpoint() (Endpoint, bool) {
	if s == nil {
		return Endpoint{}, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.status.State != StateRunning || s.endpoint.Origin == "" {
		return Endpoint{}, false
	}
	return s.endpoint, true
}
