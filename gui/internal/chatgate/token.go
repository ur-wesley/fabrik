//go:build !server && !headless

package chatgate

import (
	"context"
	"errors"
	"slices"
	"sync"
	"time"

	"github.com/ur-wesley/fabrik/gui/internal/t3engine"
)

// ChatScopes is the narrow scope set a full T3 chat UI needs. It deliberately
// excludes access:write (mints pairing/guest/peer credentials),
// relay:write, relay:configure (T3 Connect relay control) and
// environment:maintain (server update/process signals).
var ChatScopes = []string{
	"orchestration:read",    // shell/thread subscriptions, snapshots, assets URLs
	"orchestration:operate", // send messages, launch/stop threads, project mutations
	"filesystem:read",       // file tree, previews, workspace-file assets
	"filesystem:write",      // composer file edits
	"settings:write",        // settings changes made from the UI
	"providers:manage",      // provider sign-in/model account management
	"preview:operate",       // preview panel open/resize/close and stream control
	"terminal:read",         // terminal output in the chat view
	"terminal:operate",      // terminal input/resize/close in the chat view
	"source-control:write",  // git actions, commits, PR creation from the UI
	"diagnostics:read",      // usage and resource telemetry screens
	"access:read",           // read-only Connections list (cannot mint credentials)
	"relay:read",            // read-only relay status (cannot configure the relay)
}

const (
	tokenLabel   = "fabrik-chat"
	tokenSubject = "fabrik-host"
	tokenTTLText = "1h"
	tokenTTL     = time.Hour
)

// tokenManager issues, caches and renews the T3 bearer token inside Go.
type tokenManager struct {
	engine      Engine
	ttl         time.Duration
	renewBefore time.Duration
	interval    time.Duration
	now         func() time.Time

	mu      sync.Mutex
	token   string
	renewAt time.Time

	issueMu sync.Mutex
	started bool
	cancel  context.CancelFunc
	wg      sync.WaitGroup
}

func newTokenManager(engine Engine, opts Options) *tokenManager {
	ttl := opts.TokenTTL
	if ttl <= 0 {
		ttl = tokenTTL
	}
	renewBefore := opts.TokenRenewBefore
	if renewBefore <= 0 {
		renewBefore = min(ttl/5, 5*time.Minute)
	}
	if renewBefore >= ttl {
		renewBefore = ttl / 2
	}
	interval := opts.RenewInterval
	if interval <= 0 {
		interval = max(min(ttl/4, 30*time.Second), 10*time.Millisecond)
	}
	now := opts.Now
	if now == nil {
		now = time.Now
	}
	return &tokenManager{
		engine:      engine,
		ttl:         ttl,
		renewBefore: renewBefore,
		interval:    interval,
		now:         now,
	}
}

// get returns a live token, issuing or renewing it when due.
func (m *tokenManager) get(ctx context.Context) (string, error) {
	return m.issue(ctx, "")
}

// refreshAfter401 replaces the token used by a 401'd request, unless another
// caller already refreshed it.
func (m *tokenManager) refreshAfter401(ctx context.Context, used string) (string, error) {
	return m.issue(ctx, used)
}

// liveToken returns the cached token unless it is due for renewal or is the
// rejected one.
func (m *tokenManager) liveToken(rejected string) (string, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.token == "" || m.token == rejected || !m.now().Before(m.renewAt) {
		return "", false
	}
	return m.token, true
}

// issue returns the cached token or fetches a new one. rejected names a token
// that must not be returned again.
func (m *tokenManager) issue(ctx context.Context, rejected string) (string, error) {
	if tok, ok := m.liveToken(rejected); ok {
		return tok, nil
	}
	m.issueMu.Lock()
	defer m.issueMu.Unlock()
	// Another caller may have renewed it while this one waited.
	if tok, ok := m.liveToken(rejected); ok {
		return tok, nil
	}
	now := m.now()
	issued, err := m.engine.IssueSessionToken(ctx, t3engine.SessionIssueOptions{
		Label:   tokenLabel,
		Subject: tokenSubject,
		TTL:     tokenTTLText,
		Scopes:  slices.Clone(ChatScopes),
	})
	if err != nil {
		return "", err
	}
	if issued.Token == "" {
		return "", errors.New("chat gate: t3 session returned an empty token")
	}
	expires := issued.ExpiresAt
	if expires.IsZero() {
		expires = now.Add(m.ttl)
	}
	renewAt := expires.Add(-m.renewBefore)
	if !renewAt.After(now) {
		// TTL shorter than the renewal margin: renew at half the remaining life.
		renewAt = now.Add(expires.Sub(now) / 2)
	}
	m.mu.Lock()
	m.token = issued.Token
	m.renewAt = renewAt
	m.mu.Unlock()
	m.startRenewal()
	return issued.Token, nil
}

func (m *tokenManager) startRenewal() {
	m.mu.Lock()
	if m.started {
		m.mu.Unlock()
		return
	}
	m.started = true
	ctx, cancel := context.WithCancel(context.Background())
	m.cancel = cancel
	m.wg.Add(1)
	m.mu.Unlock()
	go func() {
		defer m.wg.Done()
		ticker := time.NewTicker(m.interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				m.renewIfDue(ctx)
			}
		}
	}()
}

func (m *tokenManager) renewIfDue(ctx context.Context) {
	m.mu.Lock()
	issued := m.token != ""
	m.mu.Unlock()
	if !issued {
		return
	}
	// A failed renewal is retried on the next tick and by the next request.
	_, _ = m.get(ctx)
}

func (m *tokenManager) stop() {
	m.mu.Lock()
	cancel := m.cancel
	m.started = false
	m.cancel = nil
	m.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	m.wg.Wait()
}
