package mcpdaemon

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/mcpsession"
)

const (
	// proxyDrainTimeout bounds how long stdin EOF waits for outstanding JSON-RPC
	// responses, mirroring mcpserver/stdio.go.
	proxyDrainTimeout = 15 * time.Second
	// maxProxyBody caps a single proxied response body.
	maxProxyBody = 8 << 20
)

// ConnectStdioProxy bridges line-delimited JSON-RPC frames on stdin/stdout to
// the daemon's Streamable HTTP /mcp endpoint, so a host configured with
// `fabrik mcp` still speaks stdio while every tool call runs in the shared
// daemon.
//
// Frames are forwarded one at a time in stdin order: the initialize response
// (and the Mcp-Session-Id it carries) is always consumed before the next frame
// is sent, which keeps piped single-shot input (`initialize` + `tools/call` +
// EOF) as deterministic as an interactive session. Servers may answer either
// application/json or text/event-stream; both are unpacked onto stdout. stdin
// EOF propagates only after every outstanding request has been answered, or
// after proxyDrainTimeout.
func ConnectStdioProxy(
	ctx context.Context,
	info DaemonInfo,
	cfg mcpsession.SessionConfig,
	stdin io.Reader,
	stdout io.Writer,
) error {
	if stdin == nil || stdout == nil {
		return errors.New("fabrik mcp: stdin and stdout are required")
	}
	ctx = orContext(ctx)
	endpoint, sessionToken, err := proxyEndpoint(ctx, info, cfg)
	if err != nil {
		return err
	}
	p := &proxy{
		info:         info,
		endpoint:     endpoint,
		sessionToken: sessionToken,
		out:          stdout,
		tracker:      newPendingTracker(),
	}
	if sessionToken != "" {
		// The deferred release runs after ctx is done, so it needs a context that
		// keeps the caller's values but not its cancellation.
		releaseCtx := context.WithoutCancel(ctx)
		defer p.releaseSession(releaseCtx)
	}
	return p.run(ctx, stdin)
}

// proxyEndpoint picks between a registered scoped session (the daemon owns the
// host's cwd/tools/policy) and plain query parameters on a shared endpoint.
func proxyEndpoint(ctx context.Context, info DaemonInfo, cfg mcpsession.SessionConfig) (string, string, error) {
	if proxyScoped(cfg) {
		resp, err := RegisterSession(ctx, info, cfg)
		if err != nil {
			return "", "", err
		}
		return resp.MCPURL, resp.SessionToken, nil
	}
	return info.BaseURL + MCPPath + proxyQuery(cfg, info.Token), "", nil
}

// proxyScoped reports whether cfg carries session values that must be pinned on
// the daemon side instead of being passed as query parameters.
func proxyScoped(cfg mcpsession.SessionConfig) bool {
	for _, v := range []string{
		cfg.Cwd, cfg.RawTools, cfg.Trim2Mode, cfg.MemoryDir, cfg.CanvasDir,
		cfg.SessionID, cfg.HostToken, cfg.RepoPath, cfg.BoardID, cfg.TurnID,
	} {
		if strings.TrimSpace(v) != "" {
			return true
		}
	}
	return len(cfg.Tools) > 0
}

func proxyQuery(cfg mcpsession.SessionConfig, token string) string {
	q := url.Values{}
	if token != "" {
		q.Set("token", token)
	}
	if cwd := strings.TrimSpace(cfg.Cwd); cwd != "" {
		q.Set("cwd", cwd)
	}
	if tools := proxyToolsSpec(cfg); tools != "" {
		q.Set("tools", tools)
	}
	if trim2 := strings.TrimSpace(cfg.Trim2Mode); trim2 != "" {
		q.Set("trim2", trim2)
	}
	if len(q) == 0 {
		return ""
	}
	return "?" + q.Encode()
}

func proxyToolsSpec(cfg mcpsession.SessionConfig) string {
	if raw := strings.TrimSpace(cfg.RawTools); raw != "" {
		return raw
	}
	if len(cfg.Tools) > 0 {
		return strings.Join(cfg.Tools, ",")
	}
	return ""
}

// proxy forwards stdio frames to one endpoint for the life of a session.
type proxy struct {
	out          io.Writer
	tracker      *pendingTracker
	endpoint     string
	sessionToken string
	sid          string
	info         DaemonInfo
	outMu        sync.Mutex
	idMu         sync.Mutex
}

// run pumps stdin frames until EOF, then waits for outstanding responses.
func (p *proxy) run(ctx context.Context, stdin io.Reader) error {
	br := bufio.NewReader(stdin)
	for {
		frame, err := readFrame(br)
		if len(frame) > 0 {
			for _, id := range frameRequests(frame) {
				p.tracker.add(id)
			}
			if ferr := p.forward(ctx, frame); ferr != nil {
				p.tracker.setEOF()
				return ferr
			}
		}
		if err != nil {
			break
		}
	}
	p.tracker.setEOF()
	select {
	case <-p.tracker.drained():
	case <-time.After(proxyDrainTimeout):
	case <-ctx.Done():
		return ctx.Err()
	}
	return nil
}

// forward POSTs one frame and writes every response it produces to stdout.
func (p *proxy) forward(ctx context.Context, frame []byte) error {
	req, err := p.newRequest(ctx, frame)
	if err != nil {
		return err
	}
	//nolint:bodyclose // CloseBody closes the response body below.
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer CloseBody(resp.Body)
	if sid := resp.Header.Get(SessionIDHeader); sid != "" {
		p.setSessionID(sid)
	}
	return p.pumpResponse(resp)
}

func (p *proxy) newRequest(ctx context.Context, frame []byte) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.endpoint, bytes.NewReader(ensureNewline(frame)))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	SetAuthHeaders(req, p.info)
	if p.sessionToken != "" {
		req.Header.Set(SessionHeader, p.sessionToken)
	}
	if sid := p.sessionID(); sid != "" {
		req.Header.Set(SessionIDHeader, sid)
	}
	return req, nil
}

// pumpResponse unpacks a Streamable HTTP response onto stdout.
func (p *proxy) pumpResponse(resp *http.Response) error {
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return fmt.Errorf("fabrik mcp: daemon rejected the request (HTTP %d)", resp.StatusCode)
	}
	if strings.HasPrefix(resp.Header.Get("Content-Type"), "text/event-stream") {
		return p.pumpSSE(resp.Body)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxProxyBody))
	if err != nil {
		return err
	}
	if len(bytes.TrimSpace(raw)) == 0 {
		// 202 Accepted: a notification with no answer.
		return nil
	}
	return p.writeFrames(raw)
}

// pumpSSE forwards each SSE data payload as one stdio frame.
func (p *proxy) pumpSSE(body io.Reader) error {
	sc := bufio.NewScanner(body)
	sc.Buffer(make([]byte, 0, 64<<10), maxProxyBody)
	var data []byte
	for sc.Scan() {
		line := sc.Text()
		if line == "" {
			if len(data) > 0 {
				if err := p.writeFrames(data); err != nil {
					return err
				}
				data = data[:0]
			}
			continue
		}
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		chunk := strings.TrimPrefix(strings.TrimPrefix(line, "data:"), " ")
		if len(data) > 0 {
			data = append(data, '\n')
		}
		data = append(data, chunk...)
	}
	if err := sc.Err(); err != nil {
		return err
	}
	if len(data) > 0 {
		return p.writeFrames(data)
	}
	return nil
}

// writeFrames writes one JSON value as a single stdio line and retires the
// request IDs it answers.
func (p *proxy) writeFrames(raw []byte) error {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 {
		return nil
	}
	p.outMu.Lock()
	_, err := p.out.Write(ensureNewline(raw))
	p.outMu.Unlock()
	if err != nil {
		return err
	}
	for _, id := range frameResponses(raw) {
		p.tracker.remove(id)
	}
	return nil
}

func (p *proxy) sessionID() string {
	p.idMu.Lock()
	defer p.idMu.Unlock()
	return p.sid
}

func (p *proxy) setSessionID(sid string) {
	p.idMu.Lock()
	defer p.idMu.Unlock()
	p.sid = sid
}

// releaseSession drops the scoped session on a context that outlives the run.
func (p *proxy) releaseSession(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, ProbeTimeout)
	defer cancel()
	DeleteSession(ctx, p.info, p.sessionToken)
}
