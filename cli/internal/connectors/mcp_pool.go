package connectors

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	iexec "github.com/ur-wesley/fabrik/cli/internal/exec"
)

const (
	defaultCallTimeout   = 45 * time.Second
	defaultProbeTimeout  = 3 * time.Second
	poolIdleTTL          = 2 * time.Minute
	poolReapInterval     = 60 * time.Second
	maxPooledMCPSessions = 8
)

type pooledSession struct {
	session    *mcp.ClientSession
	cancelProc context.CancelFunc
	lastUsed   time.Time
	key        string
}

type sessionPool struct {
	entries   map[string]*pooledSession
	reapTimer *time.Timer
	mu        sync.Mutex
}

//nolint:gochecknoglobals // defaultPool is the process-wide MCP session cache; closed via ClosePooledSessions.
var defaultPool = &sessionPool{
	entries: make(map[string]*pooledSession),
}

// ClosePooledSessions closes all cached MCP sessions (intended for shutdown/tests).
func ClosePooledSessions() {
	defaultPool.closeAll()
}

func closePooledEntry(entry *pooledSession) {
	if entry == nil {
		return
	}
	closeQuiet(entry.session)
	if entry.cancelProc != nil {
		entry.cancelProc()
	}
}

func withSession(ctx context.Context, srv DiscoveredServer, fn func(context.Context, *mcp.ClientSession) error) error {
	callCtx := ctx
	if _, ok := callCtx.Deadline(); !ok {
		var cancel context.CancelFunc
		callCtx, cancel = context.WithTimeout(callCtx, defaultCallTimeout)
		defer cancel()
	}

	key := serverFingerprint(srv)
	cs, err := defaultPool.acquire(callCtx, key, srv)
	if err != nil {
		return err
	}
	err = fn(callCtx, cs)
	if err == nil {
		defaultPool.touch(key, cs)
		return nil
	}
	// If a cached session broke mid-flight (e.g. server exited), evict and retry once.
	if callCtx.Err() == nil && defaultPool.evictIfSame(key, cs) {
		fresh, retryErr := defaultPool.acquire(callCtx, key, srv)
		if retryErr != nil {
			return err
		}
		if retryCallErr := fn(callCtx, fresh); retryCallErr == nil {
			defaultPool.touch(key, fresh)
			return nil
		} else {
			defaultPool.evictIfSame(key, fresh)
			return retryCallErr
		}
	}
	return err
}

func (p *sessionPool) armReaperLocked() {
	if len(p.entries) == 0 {
		if p.reapTimer != nil {
			p.reapTimer.Stop()
			p.reapTimer = nil
		}
		return
	}
	if p.reapTimer == nil {
		p.reapTimer = time.AfterFunc(poolReapInterval, p.runReaper)
	}
}

func (p *sessionPool) runReaper() {
	now := time.Now()
	p.mu.Lock()
	expired := p.reapExpiredLocked(now)
	p.reapTimer = nil
	if len(p.entries) > 0 {
		p.reapTimer = time.AfterFunc(poolReapInterval, p.runReaper)
	}
	p.mu.Unlock()
	for _, entry := range expired {
		closePooledEntry(entry)
	}
}

func (p *sessionPool) acquire(ctx context.Context, key string, srv DiscoveredServer) (*mcp.ClientSession, error) {
	now := time.Now()
	p.mu.Lock()
	expired := p.reapExpiredLocked(now)
	if entry, ok := p.entries[key]; ok {
		entry.lastUsed = now
		cs := entry.session
		p.mu.Unlock()
		for _, old := range expired {
			closePooledEntry(old)
		}
		return cs, nil
	}
	p.mu.Unlock()
	for _, old := range expired {
		closePooledEntry(old)
	}

	cs, cancelProc, err := dialPooled(ctx, srv)
	if err != nil {
		return nil, err
	}

	p.mu.Lock()
	if existing, ok := p.entries[key]; ok {
		existing.lastUsed = time.Now()
		winner := existing.session
		p.mu.Unlock()
		closePooledEntry(&pooledSession{session: cs, cancelProc: cancelProc})
		return winner, nil
	}
	evicted := p.evictLRULocked(maxPooledMCPSessions)
	p.entries[key] = &pooledSession{
		session:    cs,
		cancelProc: cancelProc,
		lastUsed:   time.Now(),
		key:        key,
	}
	p.armReaperLocked()
	p.mu.Unlock()
	for _, old := range evicted {
		closePooledEntry(old)
	}
	return cs, nil
}

func (p *sessionPool) evictLRULocked(limit int) []*pooledSession {
	var evicted []*pooledSession
	for len(p.entries) >= limit {
		var oldestKey string
		var oldest *pooledSession
		for k, entry := range p.entries {
			if oldest == nil || entry.lastUsed.Before(oldest.lastUsed) {
				oldestKey = k
				oldest = entry
			}
		}
		if oldestKey == "" {
			break
		}
		delete(p.entries, oldestKey)
		evicted = append(evicted, oldest)
	}
	return evicted
}

func (p *sessionPool) touch(key string, cs *mcp.ClientSession) {
	p.mu.Lock()
	if entry, ok := p.entries[key]; ok && entry.session == cs {
		entry.lastUsed = time.Now()
	}
	p.mu.Unlock()
}

func (p *sessionPool) evictIfSame(key string, cs *mcp.ClientSession) bool {
	p.mu.Lock()
	entry, ok := p.entries[key]
	if !ok || entry.session != cs {
		p.mu.Unlock()
		return false
	}
	delete(p.entries, key)
	p.armReaperLocked()
	p.mu.Unlock()
	closePooledEntry(entry)
	return true
}

func (p *sessionPool) reapExpiredLocked(now time.Time) []*pooledSession {
	var expired []*pooledSession
	for k, entry := range p.entries {
		if now.Sub(entry.lastUsed) > poolIdleTTL {
			delete(p.entries, k)
			expired = append(expired, entry)
		}
	}
	return expired
}

func (p *sessionPool) closeAll() {
	p.mu.Lock()
	if p.reapTimer != nil {
		p.reapTimer.Stop()
		p.reapTimer = nil
	}
	sessions := make([]*pooledSession, 0, len(p.entries))
	for k, entry := range p.entries {
		sessions = append(sessions, entry)
		delete(p.entries, k)
	}
	p.mu.Unlock()
	for _, entry := range sessions {
		closePooledEntry(entry)
	}
}

func dialPooled(ctx context.Context, srv DiscoveredServer) (*mcp.ClientSession, context.CancelFunc, error) {
	caps := &mcp.ClientCapabilities{}
	caps.AddExtension("io.modelcontextprotocol/ui", map[string]any{
		"mimeTypes": []string{"text/html;profile=mcp-app", "text/html"},
	})
	c := mcp.NewClient(&mcp.Implementation{Name: "fabrik-flow", Version: "1"}, &mcp.ClientOptions{
		Capabilities: caps,
	})
	transport, cancelProc, err := buildPooledTransport(ctx, srv)
	if err != nil {
		return nil, nil, err
	}
	cs, err := c.Connect(ctx, transport, nil)
	if err != nil {
		if cancelProc != nil {
			cancelProc()
		}
		return nil, nil, err
	}
	return cs, cancelProc, nil
}

func dialEphemeral(ctx context.Context, srv DiscoveredServer) (*mcp.ClientSession, error) {
	caps := &mcp.ClientCapabilities{}
	caps.AddExtension("io.modelcontextprotocol/ui", map[string]any{
		"mimeTypes": []string{"text/html;profile=mcp-app", "text/html"},
	})
	c := mcp.NewClient(&mcp.Implementation{Name: "fabrik-flow", Version: "1"}, &mcp.ClientOptions{
		Capabilities: caps,
	})
	transport, _, err := buildTransportWithOptions(ctx, srv, true)
	if err != nil {
		return nil, err
	}
	cs, err := c.Connect(ctx, transport, nil)
	if err != nil {
		return nil, err
	}
	return cs, nil
}

func buildPooledTransport(ctx context.Context, srv DiscoveredServer) (mcp.Transport, context.CancelFunc, error) {
	return buildTransportWithOptions(ctx, srv, false)
}

func buildTransportWithOptions(
	ctx context.Context, srv DiscoveredServer, ephemeral bool,
) (mcp.Transport, context.CancelFunc, error) {
	rawURL := strings.TrimSpace(srv.URL)
	if rawURL != "" {
		httpClient := buildHTTPClient(srv.Headers)
		kind := strings.ToLower(strings.TrimSpace(srv.Transport))
		if kind == "sse" || (kind == "" && inferURLTransport(rawURL) == "sse") {
			return &mcp.SSEClientTransport{
				Endpoint:   rawURL,
				HTTPClient: httpClient,
			}, nil, nil
		}
		return &mcp.StreamableClientTransport{
			Endpoint:             rawURL,
			HTTPClient:           httpClient,
			DisableStandaloneSSE: true,
		}, nil, nil
	}
	if len(srv.Command) == 0 {
		return nil, nil, fmt.Errorf("fabrik: MCP server %q has no command or URL", srv.Name)
	}
	var cmd *exec.Cmd
	var cancelProc context.CancelFunc
	if ephemeral {
		// Ephemeral probes bind lifetime directly to ctx and terminate the full process tree on timeout.
		// #nosec G204 -- srv.Command comes from local MCP config discovery; ValidateServer checks the binary first.
		cmd = exec.CommandContext(ctx, srv.Command[0], srv.Command[1:]...)
		//nolint:contextcheck // process-tree cancel closure runs after ctx cancellation.
		iexec.ConfigureProcessTree(cmd)
	} else {
		// Pooled sessions survive across calls, so bind process lifetime to procCtx and
		// terminate the full process tree when evicted/reaped/closed.
		var procCtx context.Context
		procCtx, cancelProc = context.WithCancel(context.Background())
		// #nosec G204 -- srv.Command comes from local MCP config discovery; ValidateServer checks the binary first.
		cmd = exec.CommandContext(procCtx, srv.Command[0], srv.Command[1:]...) //nolint:contextcheck
		//nolint:contextcheck // process-tree cancel closure runs after ctx cancellation.
		iexec.ConfigureProcessTree(cmd)
	}
	cmd.Env = os.Environ()
	for k, v := range srv.Env {
		cmd.Env = append(cmd.Env, k+"="+v)
	}
	return &mcp.CommandTransport{Command: cmd}, cancelProc, nil
}

type headerRoundTripper struct {
	base    http.RoundTripper
	headers map[string]string
}

func (h headerRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	cloned := req.Clone(req.Context())
	for k, v := range h.headers {
		if strings.TrimSpace(k) != "" && cloned.Header.Get(k) == "" {
			cloned.Header.Set(k, v)
		}
	}
	return h.base.RoundTrip(cloned)
}

func buildHTTPClient(headers map[string]string) *http.Client {
	if len(headers) == 0 {
		return &http.Client{Timeout: defaultCallTimeout}
	}
	copied := make(map[string]string, len(headers))
	for k, v := range headers {
		copied[k] = v
	}
	return &http.Client{
		Timeout: defaultCallTimeout,
		Transport: headerRoundTripper{
			base:    http.DefaultTransport,
			headers: copied,
		},
	}
}

func serverFingerprint(srv DiscoveredServer) string {
	h := sha256.New()
	//nolint:errcheck // hash.Hash writes never fail; fingerprinting is best-effort.
	fmt.Fprintf(h, "%s|%s|%s\n", srv.Name, srv.Transport, srv.URL)
	for _, c := range srv.Command {
		//nolint:errcheck // hash.Hash writes never fail.
		fmt.Fprintf(h, "cmd:%s\n", c)
	}
	writeSortedMap := func(prefix string, m map[string]string) {
		if len(m) == 0 {
			return
		}
		keys := make([]string, 0, len(m))
		for k := range m {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			//nolint:errcheck // hash.Hash writes never fail.
			fmt.Fprintf(h, "%s:%s=%s\n", prefix, k, m[k])
		}
	}
	writeSortedMap("env", srv.Env)
	writeSortedMap("hdr", srv.Headers)
	return hex.EncodeToString(h.Sum(nil))
}
