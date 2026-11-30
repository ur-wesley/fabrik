package connectors

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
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
	defaultCallTimeout  = 45 * time.Second
	defaultProbeTimeout = 3 * time.Second
	poolIdleTTL         = 2 * time.Minute
)

type pooledSession struct {
	session  *mcp.ClientSession
	lastUsed time.Time
	key      string
}

type sessionPool struct {
	entries map[string]*pooledSession
	mu      sync.Mutex
}

//nolint:gochecknoglobals // defaultPool is the process-wide MCP session cache; closed via ClosePooledSessions.
var defaultPool = &sessionPool{
	entries: make(map[string]*pooledSession),
}

// ListTools connects to an MCP server (reusing pooled sessions) and returns tool metadata.
func ListTools(ctx context.Context, srv DiscoveredServer) ([]MCPTool, error) {
	var out []MCPTool
	err := withSession(ctx, srv, func(callCtx context.Context, cs *mcp.ClientSession) error {
		res, err := cs.ListTools(callCtx, nil)
		if err != nil {
			return err
		}
		out = make([]MCPTool, 0, len(res.Tools))
		for _, tool := range res.Tools {
			schema, merr := json.Marshal(tool.InputSchema)
			if merr != nil {
				return merr
			}
			item := MCPTool{
				Name:        tool.Name,
				Title:       toolTitle(tool),
				Description: tool.Description,
				InputSchema: schema,
				ResourceURI: toolResourceURI(tool),
			}
			if tool.Annotations != nil {
				item.ReadOnly = tool.Annotations.ReadOnlyHint
				if tool.Annotations.DestructiveHint != nil {
					item.Destructive = *tool.Annotations.DestructiveHint
				} else {
					item.Destructive = !item.ReadOnly
				}
			}
			out = append(out, item)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// CallTool invokes one MCP tool with JSON arguments and returns both text and structured content.
func CallTool(ctx context.Context, srv DiscoveredServer, toolName string, args map[string]any) (MCPToolResult, error) {
	var out MCPToolResult
	err := withSession(ctx, srv, func(callCtx context.Context, cs *mcp.ClientSession) error {
		res, err := cs.CallTool(callCtx, &mcp.CallToolParams{Name: toolName, Arguments: args})
		if err != nil {
			return err
		}
		out = MCPToolResult{
			IsError:           res.IsError,
			StructuredContent: res.StructuredContent,
		}
		for _, c := range res.Content {
			switch typed := c.(type) {
			case *mcp.TextContent:
				out.Content = append(out.Content, MCPContent{Type: "text", Text: typed.Text})
			case *mcp.ResourceLink:
				out.Content = append(out.Content, MCPContent{Type: "resource_link", Text: typed.URI})
			}
		}
		return nil
	})
	if err != nil {
		return MCPToolResult{}, err
	}
	return out, nil
}

// ListResources enumerates available resources on an MCP server.
func ListResources(ctx context.Context, srv DiscoveredServer) ([]MCPResource, error) {
	var out []MCPResource
	err := withSession(ctx, srv, func(callCtx context.Context, cs *mcp.ClientSession) error {
		res, err := cs.ListResources(callCtx, nil)
		if err != nil {
			return err
		}
		out = make([]MCPResource, 0, len(res.Resources))
		for _, r := range res.Resources {
			out = append(out, MCPResource{
				URI:         r.URI,
				Name:        r.Name,
				Title:       r.Title,
				Description: r.Description,
				MIMEType:    r.MIMEType,
			})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// ReadResource reads a resource (such as a ui:// MCP App document) from an MCP server.
func ReadResource(ctx context.Context, srv DiscoveredServer, uri string) (MCPResourceContent, error) {
	var out MCPResourceContent
	err := withSession(ctx, srv, func(callCtx context.Context, cs *mcp.ClientSession) error {
		res, err := cs.ReadResource(callCtx, &mcp.ReadResourceParams{URI: uri})
		if err != nil {
			return err
		}
		for _, item := range res.Contents {
			if item == nil {
				continue
			}
			out = MCPResourceContent{
				URI:      item.URI,
				MIMEType: item.MIMEType,
				Text:     item.Text,
			}
			if len(item.Blob) > 0 {
				out.BlobBase64 = base64.StdEncoding.EncodeToString(item.Blob)
			}
			return nil
		}
		return fmt.Errorf("fabrik: resource %q returned empty contents", uri)
	})
	if err != nil {
		return MCPResourceContent{}, err
	}
	return out, nil
}

// ClosePooledSessions closes all cached MCP sessions (intended for shutdown/tests).
func ClosePooledSessions() {
	defaultPool.closeAll()
}

// ValidateServer checks that an MCP server configuration has a reachable target
// (valid HTTP/SSE URL or resolvable command binary) without executing the server.
func ValidateServer(srv DiscoveredServer) error {
	rawURL := strings.TrimSpace(srv.URL)
	if rawURL != "" {
		if strings.Contains(rawURL, "${") {
			return fmt.Errorf("unresolved template placeholder in URL")
		}
		parsed, err := url.ParseRequestURI(rawURL)
		if err != nil || parsed.Host == "" {
			return fmt.Errorf("invalid URL %q", rawURL)
		}
		scheme := strings.ToLower(parsed.Scheme)
		if scheme != "http" && scheme != "https" {
			return fmt.Errorf("unsupported URL scheme %q", parsed.Scheme)
		}
		return nil
	}
	if len(srv.Command) == 0 || strings.TrimSpace(srv.Command[0]) == "" {
		return fmt.Errorf("no command or URL configured")
	}
	bin := strings.TrimSpace(srv.Command[0])
	if strings.Contains(bin, "${") {
		return fmt.Errorf("unresolved template placeholder in command")
	}
	if strings.ContainsAny(bin, `/\`) {
		info, err := os.Stat(bin)
		if err != nil || info.IsDir() {
			return fmt.Errorf("command not found: %s", bin)
		}
		return nil
	}
	if _, err := exec.LookPath(bin); err != nil {
		return fmt.Errorf("command not found: %s", bin)
	}
	return nil
}

// ProbeServer validates and dials an ephemeral MCP session to verify the server initializes cleanly.
func ProbeServer(ctx context.Context, srv DiscoveredServer) error {
	if err := ValidateServer(srv); err != nil {
		return err
	}
	if ctx == nil {
		return fmt.Errorf("fabrik: MCP probe requires a context")
	}
	if _, hasDeadline := ctx.Deadline(); !hasDeadline {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, defaultProbeTimeout)
		defer cancel()
	}
	cs, err := dial(ctx, srv)
	if err != nil {
		return err
	}
	defer closeQuiet(cs)
	initRes := cs.InitializeResult()
	if initRes == nil || initRes.Capabilities == nil || initRes.Capabilities.Tools != nil {
		if _, err := cs.ListTools(ctx, nil); err != nil {
			return err
		}
	}
	return nil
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

func (p *sessionPool) acquire(ctx context.Context, key string, srv DiscoveredServer) (*mcp.ClientSession, error) {
	now := time.Now()
	p.mu.Lock()
	p.reapExpiredLocked(now)
	if entry, ok := p.entries[key]; ok {
		entry.lastUsed = now
		cs := entry.session
		p.mu.Unlock()
		return cs, nil
	}
	p.mu.Unlock()

	cs, err := dial(ctx, srv)
	if err != nil {
		return nil, err
	}

	p.mu.Lock()
	if existing, ok := p.entries[key]; ok {
		existing.lastUsed = time.Now()
		winner := existing.session
		p.mu.Unlock()
		closeQuiet(cs)
		return winner, nil
	}
	p.entries[key] = &pooledSession{
		session:  cs,
		lastUsed: time.Now(),
		key:      key,
	}
	p.mu.Unlock()
	return cs, nil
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
	p.mu.Unlock()
	closeQuiet(cs)
	return true
}

func (p *sessionPool) reapExpiredLocked(now time.Time) {
	for k, entry := range p.entries {
		if now.Sub(entry.lastUsed) > poolIdleTTL {
			delete(p.entries, k)
			go func(cs *mcp.ClientSession) { closeQuiet(cs) }(entry.session)
		}
	}
}

func (p *sessionPool) closeAll() {
	p.mu.Lock()
	sessions := make([]*mcp.ClientSession, 0, len(p.entries))
	for k, entry := range p.entries {
		sessions = append(sessions, entry.session)
		delete(p.entries, k)
	}
	p.mu.Unlock()
	for _, cs := range sessions {
		closeQuiet(cs)
	}
}

func dial(ctx context.Context, srv DiscoveredServer) (*mcp.ClientSession, error) {
	c := mcp.NewClient(&mcp.Implementation{Name: "fabrik-flow", Version: "1"}, nil)
	transport, err := buildTransport(ctx, srv)
	if err != nil {
		return nil, err
	}
	cs, err := c.Connect(ctx, transport, nil)
	if err != nil {
		return nil, err
	}
	return cs, nil
}

func buildTransport(ctx context.Context, srv DiscoveredServer) (mcp.Transport, error) {
	rawURL := strings.TrimSpace(srv.URL)
	if rawURL != "" {
		httpClient := buildHTTPClient(srv.Headers)
		kind := strings.ToLower(strings.TrimSpace(srv.Transport))
		if kind == "sse" || (kind == "" && inferURLTransport(rawURL) == "sse") {
			return &mcp.SSEClientTransport{
				Endpoint:   rawURL,
				HTTPClient: httpClient,
			}, nil
		}
		return &mcp.StreamableClientTransport{
			Endpoint:             rawURL,
			HTTPClient:           httpClient,
			DisableStandaloneSSE: true,
		}, nil
	}
	if len(srv.Command) == 0 {
		return nil, fmt.Errorf("fabrik: MCP server %q has no command or URL", srv.Name)
	}
	// Note: CommandTransport ties process lifetime to the Connect ctx only during handshake,
	// or command.Wait; pooled sessions survive across calls, so the server process uses a
	// cancellation-detached context while still inheriting request values.
	// #nosec G204 -- srv.Command comes from local MCP config discovery; ValidateServer checks the binary first.
	cmd := exec.CommandContext(context.WithoutCancel(ctx), srv.Command[0], srv.Command[1:]...)
	iexec.HideWindow(cmd)
	cmd.Env = os.Environ()
	for k, v := range srv.Env {
		cmd.Env = append(cmd.Env, k+"="+v)
	}
	return &mcp.CommandTransport{Command: cmd}, nil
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

func toolTitle(tool *mcp.Tool) string {
	if tool == nil {
		return ""
	}
	if strings.TrimSpace(tool.Title) != "" {
		return strings.TrimSpace(tool.Title)
	}
	if tool.Annotations != nil && strings.TrimSpace(tool.Annotations.Title) != "" {
		return strings.TrimSpace(tool.Annotations.Title)
	}
	return ""
}

func toolResourceURI(tool *mcp.Tool) string {
	if tool == nil || len(tool.Meta) == 0 {
		return ""
	}
	if ui, ok := tool.Meta["ui"].(map[string]any); ok {
		if uri, ok := ui["resourceUri"].(string); ok && strings.HasPrefix(uri, "ui://") {
			return uri
		}
	}
	if uri, ok := tool.Meta["ui/resourceUri"].(string); ok && strings.HasPrefix(uri, "ui://") {
		return uri
	}
	return ""
}
