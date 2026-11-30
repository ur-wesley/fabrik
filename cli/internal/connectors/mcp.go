package connectors

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	defaultCallTimeout = 45 * time.Second
	poolIdleTTL        = 2 * time.Minute
)

type pooledSession struct {
	session  *mcp.ClientSession
	lastUsed time.Time
	key      string
}

type sessionPool struct {
	mu      sync.Mutex
	entries map[string]*pooledSession
}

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
			schema, _ := json.Marshal(tool.InputSchema)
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
		_ = cs.Close()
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
	_ = cs.Close()
	return true
}

func (p *sessionPool) reapExpiredLocked(now time.Time) {
	for k, entry := range p.entries {
		if now.Sub(entry.lastUsed) > poolIdleTTL {
			delete(p.entries, k)
			go func(cs *mcp.ClientSession) { _ = cs.Close() }(entry.session)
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
		_ = cs.Close()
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
	// or command.Wait; avoid passing a short-lived request ctx so pooled sessions survive across calls.
	_ = ctx
	cmd := exec.Command(srv.Command[0], srv.Command[1:]...)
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
	_, _ = fmt.Fprintf(h, "%s|%s|%s\n", srv.Name, srv.Transport, srv.URL)
	for _, c := range srv.Command {
		_, _ = fmt.Fprintf(h, "cmd:%s\n", c)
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
			_, _ = fmt.Fprintf(h, "%s:%s=%s\n", prefix, k, m[k])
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
