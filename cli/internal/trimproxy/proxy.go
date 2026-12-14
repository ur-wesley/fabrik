package trimproxy

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/trim2"
)

const (
	defaultAnthropicUpstream = "https://api.anthropic.com"
	defaultOpenAIUpstream    = "https://api.openai.com"
	maxRequestBodyBytes      = 32 << 20 // 32 MiB
	maxCCREntries            = 50
	cavemanMarker            = "[fabrik-caveman-out:"
)

// Config controls input (trim2) and output (Caveman) compression.
type Config struct {
	InMode     string `json:"in_mode"`
	OutMode    string `json:"out_mode"`
	InEnabled  bool   `json:"in_enabled"`
	OutEnabled bool   `json:"out_enabled"`
}

// Status reports live proxy state and cumulative session savings.
type Status struct {
	BaseURL       string `json:"base_url,omitempty"`
	InMode        string `json:"in_mode"`
	OutMode       string `json:"out_mode"`
	RequestsTotal int64  `json:"requests_total"`
	TrimmedCalls  int64  `json:"trimmed_calls"`
	SavedLines    int64  `json:"saved_lines"`
	SavedChars    int64  `json:"saved_chars"`
	Running       bool   `json:"running"`
	InEnabled     bool   `json:"in_enabled"`
	OutEnabled    bool   `json:"out_enabled"`
}

// CCREntry stores one original payload before trim2 compression for recovery.
type CCREntry struct {
	ID        string    `json:"id"`
	CreatedAt time.Time `json:"created_at"`
	Original  string    `json:"original"`
	Saved     int       `json:"saved_lines"`
}

// NormalizeInMode maps UI/config values to a valid trim2.Points key.
func NormalizeInMode(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "safe", "conservative":
		return "conservative"
	case "balanced":
		return "balanced"
	case "aggressive":
		return "aggressive"
	case "max":
		return "max"
	case "smart_max", "auto", "":
		return "smart_max"
	default:
		return "smart_max"
	}
}

// NormalizeOutMode maps UI/config values to lite | full | ultra.
func NormalizeOutMode(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "lite":
		return "lite"
	case "ultra":
		return "ultra"
	case "full", "":
		return "full"
	default:
		return "full"
	}
}

// CavemanDirective returns the concise-output instruction for the given mode.
func CavemanDirective(mode string) string {
	m := NormalizeOutMode(mode)
	switch m {
	case "lite":
		return cavemanMarker + m +
			"] Respond concisely: drop filler, pleasantries, and repetition. " +
			"Preserve exact code, paths, commands, and errors."
	case "ultra":
		return cavemanMarker + m +
			"] Caveman ultra mode: terse telegraphic fragments only, " +
			"zero filler, zero preamble. " +
			"Preserve exact code blocks, file paths, commands, " +
			"and error messages verbatim."
	default:
		return cavemanMarker + m +
			"] Respond in terse caveman style: cut filler words, " +
			"throat-clearing, and hedging. " +
			"Keep code blocks, file paths, commands, and errors byte-for-byte exact."
	}
}

// Manager runs an optional loopback HTTP reverse proxy for LLM API traffic.
type Manager struct { //nolint:govet // fieldalignment: singleton, readability wins
	mu       sync.RWMutex
	cfg      Config
	ln       net.Listener
	srv      *http.Server
	baseURL  string
	client   *http.Client
	ccr      []CCREntry
	cache    *blockCache
	requests atomic.Int64
	trimmed  atomic.Int64
	lines    atomic.Int64
	chars    atomic.Int64
}

// DefaultManager is the process-wide proxy manager used by canvasapi/GUI.
var DefaultManager = NewManager() //nolint:gochecknoglobals // singleton like http.DefaultClient

// NewManager creates an idle proxy manager.
func NewManager() *Manager {
	return &Manager{
		cfg: Config{
			InMode:  "smart_max",
			OutMode: "full",
		},
		client: &http.Client{
			Timeout: 0, // streaming responses may run for minutes
		},
		cache: newBlockCache(defaultBlockCacheEntries, defaultBlockCacheBytes),
	}
}

// Apply starts, updates, or stops the loopback proxy according to cfg.
func (m *Manager) Apply(cfg Config) error {
	return m.ApplyContext(context.Background(), cfg)
}

// ApplyContext starts, updates, or stops the loopback proxy according to cfg using ctx to bind.
func (m *Manager) ApplyContext(ctx context.Context, cfg Config) error {
	cfg.InMode = NormalizeInMode(cfg.InMode)
	cfg.OutMode = NormalizeOutMode(cfg.OutMode)

	m.mu.Lock()
	defer m.mu.Unlock()
	m.cfg = cfg

	if !cfg.InEnabled && !cfg.OutEnabled {
		return m.stopLocked()
	}
	if m.ln != nil {
		return nil
	}
	lc := net.ListenConfig{}
	ln, err := lc.Listen(ctx, "tcp", "127.0.0.1:0")
	if err != nil {
		return fmt.Errorf("trimproxy listen: %w", err)
	}
	srv := &http.Server{
		Handler:           m,
		ReadHeaderTimeout: 10 * time.Second,
	}
	m.ln = ln
	m.srv = srv
	m.baseURL = "http://" + ln.Addr().String()
	go func() {
		if serveErr := srv.Serve(ln); serveErr != nil &&
			serveErr != http.ErrServerClosed {
			return
		}
	}()
	return nil
}

// Stop shuts down the loopback proxy if running.
func (m *Manager) Stop() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.stopLocked()
}

func (m *Manager) stopLocked() error {
	if m.srv == nil {
		return nil
	}
	err := m.srv.Close()
	m.srv = nil
	m.ln = nil
	m.baseURL = ""
	return err
}

// BaseURL returns the active loopback URL (e.g. http://127.0.0.1:54321) or "".
func (m *Manager) BaseURL() string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.baseURL
}

// Status returns a snapshot of proxy state and cumulative savings.
func (m *Manager) Status() Status {
	m.mu.RLock()
	cfg := m.cfg
	running := m.ln != nil
	base := m.baseURL
	m.mu.RUnlock()
	return Status{
		Running:       running,
		BaseURL:       base,
		InEnabled:     cfg.InEnabled,
		InMode:        cfg.InMode,
		OutEnabled:    cfg.OutEnabled,
		OutMode:       cfg.OutMode,
		RequestsTotal: m.requests.Load(),
		TrimmedCalls:  m.trimmed.Load(),
		SavedLines:    m.lines.Load(),
		SavedChars:    m.chars.Load(),
	}
}

// Recover returns the stored original payload for a CCR id, if still buffered.
func (m *Manager) Recover(id string) (CCREntry, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for i := len(m.ccr) - 1; i >= 0; i-- {
		if m.ccr[i].ID == id {
			return m.ccr[i], true
		}
	}
	return CCREntry{}, false
}

const (
	maxCCREntryBytes = 2 << 20
	maxCCRTotalBytes = 32 << 20
)

func (m *Manager) recordCCR(orig string, savedLines, savedChars int) string {
	sum := sha256.Sum256([]byte(orig))
	id := hex.EncodeToString(sum[:6])

	m.trimmed.Add(1)
	m.lines.Add(int64(savedLines))
	m.chars.Add(int64(savedChars))

	if len(orig) > maxCCREntryBytes {
		return id
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	for i := len(m.ccr) - 1; i >= 0; i-- {
		if m.ccr[i].ID == id {
			// The same block was trimmed again (usually a cache hit on a
			// resent history turn); keep one recoverable copy.
			return id
		}
	}
	if len(m.ccr) >= maxCCREntries {
		copy(m.ccr, m.ccr[1:])
		m.ccr[len(m.ccr)-1] = CCREntry{
			ID:        id,
			CreatedAt: time.Now(),
			Original:  orig,
			Saved:     savedLines,
		}
	} else {
		m.ccr = append(m.ccr, CCREntry{
			ID:        id,
			CreatedAt: time.Now(),
			Original:  orig,
			Saved:     savedLines,
		})
	}
	total := 0
	for _, entry := range m.ccr {
		total += len(entry.Original)
	}
	for len(m.ccr) > 1 && total > maxCCRTotalBytes {
		total -= len(m.ccr[0].Original)
		m.ccr[0] = CCREntry{}
		m.ccr = m.ccr[1:]
	}
	return id
}

func (m *Manager) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	m.requests.Add(1)

	m.mu.RLock()
	cfg := m.cfg
	m.mu.RUnlock()

	upstream := resolveUpstream(r)
	target, err := url.Parse(upstream)
	if err != nil {
		http.Error(w, "invalid upstream", http.StatusBadGateway)
		return
	}

	var bodyBytes []byte
	if r.Body != nil {
		bodyBytes, err = io.ReadAll(io.LimitReader(r.Body, maxRequestBodyBytes))
		if cerr := r.Body.Close(); cerr != nil && err == nil {
			err = cerr
		}
		if err != nil {
			http.Error(w, "read request body failed", http.StatusBadRequest)
			return
		}
	}

	isJSON := r.Method == http.MethodPost && len(bodyBytes) > 0 &&
		strings.Contains(strings.ToLower(r.Header.Get("Content-Type")), "application/json")
	if isJSON {
		if rewritten, ok := m.rewriteJSONBody(r.URL.Path, bodyBytes, cfg); ok {
			bodyBytes = rewritten
		}
	}

	outURL := *r.URL
	outURL.Scheme = target.Scheme
	outURL.Host = target.Host
	if basePath := strings.TrimRight(target.Path, "/"); basePath != "" && !strings.HasPrefix(outURL.Path, basePath) {
		outURL.Path = basePath + outURL.Path
	}

	// Loopback proxy to user-configured upstream (header or default).
	upstreamURL := outURL.String()
	req, err := http.NewRequestWithContext(r.Context(), r.Method, upstreamURL, bytes.NewReader(bodyBytes)) //nolint:gosec
	if err != nil {
		http.Error(w, "build upstream request failed", http.StatusBadGateway)
		return
	}
	copyHeaders(req.Header, r.Header)
	req.Header.Del("Host")
	req.Header.Del("X-Fabrik-Upstream")
	req.ContentLength = int64(len(bodyBytes))

	// Upstream is loopback or user-configured; client timeout is 0 for streams.
	resp, err := m.client.Do(req) //nolint:gosec
	if err != nil {
		http.Error(w, fmt.Sprintf("upstream error: %v", err), http.StatusBadGateway)
		return
	}
	defer func() {
		if cerr := resp.Body.Close(); cerr != nil {
			return
		}
	}()

	copyHeaders(w.Header(), resp.Header)
	w.WriteHeader(resp.StatusCode)
	streamBody(w, resp.Body)
}

func resolveUpstream(r *http.Request) string {
	if custom := strings.TrimSpace(r.Header.Get("X-Fabrik-Upstream")); custom != "" {
		return strings.TrimRight(custom, "/")
	}
	isAnthropic := strings.HasPrefix(r.URL.Path, "/v1/messages") ||
		r.Header.Get("x-api-key") != "" ||
		r.Header.Get("anthropic-version") != ""
	if isAnthropic {
		return defaultAnthropicUpstream
	}
	return defaultOpenAIUpstream
}

func copyHeaders(dst, src http.Header) {
	for k, vals := range src {
		for _, v := range vals {
			dst.Add(k, v)
		}
	}
}

func streamBody(w http.ResponseWriter, body io.Reader) {
	flusher, canFlush := w.(http.Flusher)
	buf := make([]byte, 32*1024)
	for {
		n, err := body.Read(buf)
		if n > 0 {
			if _, werr := w.Write(buf[:n]); werr != nil {
				return
			}
			if canFlush {
				flusher.Flush()
			}
		}
		if err != nil {
			return
		}
	}
}

func (m *Manager) rewriteJSONBody(path string, raw []byte, cfg Config) ([]byte, bool) {
	if !cfg.InEnabled && !cfg.OutEnabled {
		return nil, false
	}
	// The output directive is a pure string append, so when it is already in
	// the body there is nothing left to rewrite and no reason to parse.
	needsDirective := cfg.OutEnabled && !bytes.Contains(raw, []byte(cavemanMarker))
	if !cfg.InEnabled && !needsDirective {
		return nil, false
	}
	// Every input-trimming path is keyed off a tool result block; a request
	// without one can only need the directive (handled above).
	if cfg.InEnabled && !needsDirective && !couldHaveToolResult(raw) {
		return nil, false
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, false
	}
	changed := false
	isAnthropic := strings.Contains(path, "/messages") && !strings.Contains(path, "/chat/completions")
	if isAnthropic {
		changed = m.rewriteAnthropic(doc, cfg)
	} else {
		changed = m.rewriteOpenAI(doc, cfg)
	}

	if !changed {
		return nil, false
	}
	out, err := json.Marshal(doc)
	if err != nil {
		return nil, false
	}
	return out, true
}

// couldHaveToolResult is a conservative pre-check: it reports whether the raw
// body contains any key the trimming paths look for. A false result means no
// tool_result, tool message or function_call_output can be present.
func couldHaveToolResult(raw []byte) bool {
	return bytes.Contains(raw, []byte("tool")) || bytes.Contains(raw, []byte("function_call_output"))
}

func (m *Manager) rewriteAnthropic(doc map[string]any, cfg Config) bool {
	query := extractAnthropicQuery(doc)
	inChanged := cfg.InEnabled && trimAnthropicMessages(doc, query, cfg.InMode, m)
	outChanged := cfg.OutEnabled && injectAnthropicSystem(doc, CavemanDirective(cfg.OutMode))
	return inChanged || outChanged
}

func (m *Manager) rewriteOpenAI(doc map[string]any, cfg Config) bool {
	query := extractOpenAIQuery(doc)
	inChanged := cfg.InEnabled && trimOpenAIMessages(doc, query, cfg.InMode, m)
	outChanged := cfg.OutEnabled && injectOpenAISystem(doc, CavemanDirective(cfg.OutMode))
	return inChanged || outChanged
}

func extractAnthropicQuery(doc map[string]any) string {
	msgs, ok := doc["messages"].([]any)
	if !ok {
		return ""
	}
	for i := len(msgs) - 1; i >= 0; i-- {
		msg, ok := msgs[i].(map[string]any)
		if !ok || msg["role"] != "user" {
			continue
		}
		if txt := extractTextContent(msg["content"]); txt != "" {
			return txt
		}
	}
	return ""
}

func extractOpenAIQuery(doc map[string]any) string {
	msgs, ok := doc["messages"].([]any)
	if ok {
		for i := len(msgs) - 1; i >= 0; i-- {
			msg, ok := msgs[i].(map[string]any)
			if !ok || msg["role"] != "user" {
				continue
			}
			if txt := extractTextContent(msg["content"]); txt != "" {
				return txt
			}
		}
	}
	if inp, ok := doc["input"].(string); ok {
		return strings.TrimSpace(inp)
	}
	return ""
}

func extractTextContent(content any) string {
	switch v := content.(type) {
	case string:
		return strings.TrimSpace(v)
	case []any:
		var parts []string
		for _, item := range v {
			block, ok := item.(map[string]any)
			if !ok {
				continue
			}
			if block["type"] == "text" {
				if t, ok := block["text"].(string); ok && strings.TrimSpace(t) != "" {
					parts = append(parts, strings.TrimSpace(t))
				}
			}
		}
		return strings.Join(parts, "\n")
	default:
		return ""
	}
}

func trimAnthropicMessages(doc map[string]any, query, mode string, m *Manager) bool {
	if strings.TrimSpace(query) == "" {
		return false
	}
	msgs, ok := doc["messages"].([]any)
	if !ok {
		return false
	}
	changed := false
	opts := trim2.Options{Point: NormalizeInMode(mode), AnnotateOmitted: true}
	for _, rawMsg := range msgs {
		msg, ok := rawMsg.(map[string]any)
		if !ok {
			continue
		}
		blocks, ok := msg["content"].([]any)
		if !ok {
			continue
		}
		for _, rawBlock := range blocks {
			block, ok := rawBlock.(map[string]any)
			if !ok || block["type"] != "tool_result" {
				continue
			}
			switch c := block["content"].(type) {
			case string:
				if trimmed, ok := compressBlock(c, query, opts, m); ok {
					block["content"] = trimmed
					changed = true
				}
			case []any:
				for _, sub := range c {
					subMap, ok := sub.(map[string]any)
					if !ok || subMap["type"] != "text" {
						continue
					}
					if txt, ok := subMap["text"].(string); ok {
						if trimmed, ok := compressBlock(txt, query, opts, m); ok {
							subMap["text"] = trimmed
							changed = true
						}
					}
				}
			}
		}
	}
	return changed
}

func trimOpenAIMessages(doc map[string]any, query, mode string, m *Manager) bool {
	if strings.TrimSpace(query) == "" {
		return false
	}
	changed := false
	opts := trim2.Options{Point: NormalizeInMode(mode), AnnotateOmitted: true}
	if msgs, ok := doc["messages"].([]any); ok {
		for _, rawMsg := range msgs {
			msg, ok := rawMsg.(map[string]any)
			if !ok || msg["role"] != "tool" {
				continue
			}
			if txt, ok := msg["content"].(string); ok {
				if trimmed, ok := compressBlock(txt, query, opts, m); ok {
					msg["content"] = trimmed
					changed = true
				}
			}
		}
	}
	if inputs, ok := doc["input"].([]any); ok {
		for _, rawItem := range inputs {
			item, ok := rawItem.(map[string]any)
			if !ok || item["type"] != "function_call_output" {
				continue
			}
			if txt, ok := item["output"].(string); ok {
				if trimmed, ok := compressBlock(txt, query, opts, m); ok {
					item["output"] = trimmed
					changed = true
				}
			}
		}
	}
	return changed
}

func compressBlock(text, query string, opts trim2.Options, m *Manager) (string, bool) {
	if len(text) < 512 {
		return "", false
	}
	key := blockKeyFor(text, query, opts.Point)
	if v, ok := m.cache.get(key); ok {
		if !v.changed {
			return "", false
		}
		// The block still counts toward this request's savings and must stay
		// recoverable by id, even though trim2 did not rerun.
		m.recordCCR(text, v.removedLines, v.savedChars)
		return v.output, true
	}
	res := trim2.Compress(text, query, opts)
	if res.Unchanged || res.RemovedLines <= 0 || len(res.Output) >= len(text) {
		m.cache.put(key, blockValue{})
		return "", false
	}
	savedChars := len(text) - len(res.Output)
	m.recordCCR(text, res.RemovedLines, savedChars)
	m.cache.put(key, blockValue{
		output:       res.Output,
		removedLines: res.RemovedLines,
		savedChars:   savedChars,
		changed:      true,
	})
	return res.Output, true
}

func injectAnthropicSystem(doc map[string]any, directive string) bool {
	switch sys := doc["system"].(type) {
	case nil:
		doc["system"] = directive
		return true
	case string:
		if strings.Contains(sys, cavemanMarker) {
			return false
		}
		if strings.TrimSpace(sys) == "" {
			doc["system"] = directive
		} else {
			doc["system"] = sys + "\n\n" + directive
		}
		return true
	case []any:
		for _, item := range sys {
			if b, ok := item.(map[string]any); ok {
				if t, ok := b["text"].(string); ok && strings.Contains(t, cavemanMarker) {
					return false
				}
			}
		}
		doc["system"] = append(sys, map[string]any{"type": "text", "text": directive})
		return true
	default:
		return false
	}
}

func injectOpenAISystem(doc map[string]any, directive string) bool {
	if msgs, ok := doc["messages"].([]any); ok {
		for _, rawMsg := range msgs {
			msg, ok := rawMsg.(map[string]any)
			if !ok {
				continue
			}
			if msg["role"] == "system" || msg["role"] == "developer" {
				if txt, ok := msg["content"].(string); ok && strings.Contains(txt, cavemanMarker) {
					return false
				}
			}
		}
		sysMsg := map[string]any{"role": "system", "content": directive}
		doc["messages"] = append([]any{sysMsg}, msgs...)
		return true
	}
	if instr, ok := doc["instructions"].(string); ok {
		if strings.Contains(instr, cavemanMarker) {
			return false
		}
		doc["instructions"] = strings.TrimSpace(instr + "\n\n" + directive)
		return true
	}
	return false
}
