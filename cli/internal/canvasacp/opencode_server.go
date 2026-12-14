package canvasacp

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	iexec "github.com/ur-wesley/fabrik/cli/internal/exec"
)

const maxOpenCodeStderrBytes = 64 << 10

const (
	// managedProcessShutdownTimeout bounds how long Close waits for the reaper
	// after asking the process tree to terminate. ConfigureProcessTree allows
	// taskkill up to 3s on Windows, so 5s covers a slow but successful kill.
	managedProcessShutdownTimeout = 5 * time.Second
	// managedProcessReapTimeout bounds the extra wait after a last-resort
	// single-PID kill, so Close never blocks a caller indefinitely.
	managedProcessReapTimeout = 2 * time.Second
)

// openCodeServerClient talks to a running `opencode serve` HTTP+SSE instance.
// Separated from subprocess management so httptest.Server can test it directly.
type openCodeServerClient struct {
	lastUsed    time.Time
	cancelProc  context.CancelFunc
	cmd         *exec.Cmd
	http        *http.Client
	reaped      chan struct{}
	closeDone   chan struct{}
	sseHTTP     *http.Client
	baseURL     string
	authHdr     string
	workDir     string
	cfgDir      string
	activeTurns int
	mu          sync.Mutex
	closed      bool
	closing     bool
}

type lockedBuffer struct {
	buf bytes.Buffer
	max int
	mu  sync.Mutex
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.max > 0 && len(p) >= b.max {
		b.buf.Reset()
		b.buf.Write(p[len(p)-b.max:])
		return len(p), nil
	}
	if _, err := b.buf.Write(p); err != nil {
		return 0, err
	}
	if b.max > 0 && b.buf.Len() > b.max {
		excess := b.buf.Len() - b.max
		data := append([]byte(nil), b.buf.Bytes()[excess:]...)
		b.buf.Reset()
		b.buf.Write(data)
	}
	return len(p), nil
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func newOpenCodeServerClient(baseURL, password string) *openCodeServerClient {
	auth := ""
	if password != "" {
		auth = "Basic " + base64.StdEncoding.EncodeToString([]byte("opencode:"+password))
	}
	return &openCodeServerClient{
		baseURL:  strings.TrimRight(baseURL, "/"),
		authHdr:  auth,
		http:     &http.Client{Timeout: 30 * time.Second},
		sseHTTP:  &http.Client{}, // no overall timeout for long-lived SSE streams
		lastUsed: time.Now(),
	}
}

func (c *openCodeServerClient) touch() {
	c.mu.Lock()
	c.lastUsed = time.Now()
	c.mu.Unlock()
}

func (c *openCodeServerClient) beginTurn() {
	c.mu.Lock()
	c.activeTurns++
	c.lastUsed = time.Now()
	c.mu.Unlock()
}

func (c *openCodeServerClient) endTurn() {
	c.mu.Lock()
	if c.activeTurns > 0 {
		c.activeTurns--
	}
	c.lastUsed = time.Now()
	c.mu.Unlock()
}

func (c *openCodeServerClient) idleInfo() (lastUsed time.Time, idle bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.lastUsed, c.activeTurns == 0
}

func startOpenCodeServer(
	ctx context.Context, bin, cfgDir, workDir string, env []string,
) (*openCodeServerClient, error) {
	port, err := freeLocalPort(ctx)
	if err != nil {
		return nil, fmt.Errorf("fabrik: allocate opencode port: %w", err)
	}
	pw, err := randomHex(16)
	if err != nil {
		return nil, fmt.Errorf("fabrik: generate opencode password: %w", err)
	}
	addr := fmt.Sprintf("127.0.0.1:%d", port)
	baseURL := "http://" + addr

	stderr := lockedBuffer{max: maxOpenCodeStderrBytes}

	// The server outlives the start call (Close stops it via procCancel + process tree kill),
	// so the command is detached from request cancellation.
	cmd, procCancel, reaped, waitDone, err := startManagedCommand(
		bin,
		[]string{"serve", "--hostname", "127.0.0.1", "--port", fmt.Sprintf("%d", port)},
		workDir,
		iexec.MergeEnv(os.Environ(), append(append([]string(nil), env...), "OPENCODE_SERVER_PASSWORD="+pw)),
		&stderr,
	)
	if err != nil {
		return nil, fmt.Errorf("fabrik: start opencode serve: %w", err)
	}

	client := newOpenCodeServerClient(baseURL, pw)
	client.cmd = cmd
	client.cancelProc = procCancel
	client.workDir = workDir
	client.cfgDir = cfgDir
	client.reaped = reaped

	if err := client.waitReady(ctx, waitDone, &stderr); err != nil {
		client.Close()
		return nil, err
	}
	return client, nil
}

// startManagedCommand starts a long-lived child process that must outlive this
// call. The process is placed in its own process group/console by
// iexec.ConfigureProcessTree, so cancelling the detached context (or Close)
// terminates the whole tree instead of leaving pipe-holding grandchildren
// behind. The returned channel is closed once cmd.Wait has reaped the process.
func startManagedCommand(
	bin string, args []string, dir string, env []string, stderr io.Writer,
) (*exec.Cmd, context.CancelFunc, chan struct{}, chan error, error) {
	procCtx, procCancel := context.WithCancel(context.Background())
	//nolint:gosec,contextcheck // G204: fixed server binary/args; detached ctx outlives the call.
	cmd := exec.CommandContext(procCtx, bin, args...)
	//nolint:contextcheck // ConfigureProcessTree's cmd.Cancel intentionally runs after ctx cancellation.
	iexec.ConfigureProcessTree(cmd)
	cmd.Dir = dir
	cmd.Env = env
	cmd.Stdout = io.Discard
	cmd.Stderr = stderr
	if err := cmd.Start(); err != nil {
		procCancel()
		return nil, nil, nil, nil, err
	}

	reaped := make(chan struct{})
	waitDone := make(chan error, 1)
	go func() {
		werr := cmd.Wait()
		close(reaped)
		waitDone <- werr
	}()
	return cmd, procCancel, reaped, waitDone, nil
}

func (c *openCodeServerClient) waitReady(ctx context.Context, waitDone <-chan error, stderr *lockedBuffer) error {
	deadline := time.Now().Add(15 * time.Second)
	backoff := []time.Duration{
		25 * time.Millisecond,
		50 * time.Millisecond,
		100 * time.Millisecond,
		150 * time.Millisecond,
	}
	attempt := 0
	for time.Now().Before(deadline) {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case err := <-waitDone:
			msg := strings.TrimSpace(stderr.String())
			if msg != "" {
				return fmt.Errorf("fabrik: opencode serve exited: %s", msg)
			}
			return fmt.Errorf("fabrik: opencode serve exited: %w", err)
		default:
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/api/session?limit=1", nil)
		if err == nil {
			c.applyAuth(req)
			resp, err := c.http.Do(req)
			if err == nil {
				cerr := resp.Body.Close()
				if cerr == nil && resp.StatusCode >= 200 && resp.StatusCode < 300 {
					return nil
				}
			}
		}
		delay := backoff[len(backoff)-1]
		if attempt < len(backoff) {
			delay = backoff[attempt]
		}
		attempt++
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case err := <-waitDone:
			timer.Stop()
			msg := strings.TrimSpace(stderr.String())
			if msg != "" {
				return fmt.Errorf("fabrik: opencode serve exited: %s", msg)
			}
			return fmt.Errorf("fabrik: opencode serve exited: %w", err)
		case <-timer.C:
		}
	}
	return fmt.Errorf("fabrik: opencode serve readiness timeout (%s)", strings.TrimSpace(stderr.String()))
}

// Close terminates the managed server and waits (bounded) until its process
// tree has been reaped. It is idempotent and safe under concurrent callers:
// later callers block until the first shutdown attempt finished.
func (c *openCodeServerClient) Close() {
	c.mu.Lock()
	if c.closeDone == nil {
		c.closeDone = make(chan struct{})
	}
	if c.closing {
		done := c.closeDone
		c.mu.Unlock()
		<-done
		return
	}
	c.closing = true
	c.closed = true
	cmd := c.cmd
	cancelProc := c.cancelProc
	reaped := c.reaped
	done := c.closeDone
	c.mu.Unlock()

	// Kill the tree while the parent is still alive: ConfigureProcessTree's
	// cmd.Cancel enumerates children (taskkill /T /F) or kills the process
	// group. A bare cmd.Process.Kill here would only remove the parent and
	// orphan grandchildren, which keeps the wait blocked and the checkout
	// undeletable. The kill runs before cancelProc so the exec watcher's
	// asynchronous Cancel cannot win with a partial tree.
	c.terminateProcessTree(cmd, reaped)
	if cancelProc != nil {
		cancelProc()
	}
	if !waitReaped(reaped, managedProcessShutdownTimeout) && cmd != nil && cmd.Process != nil {
		//nolint:errcheck,gosec // last resort: reap the direct child so Close still returns.
		_ = cmd.Process.Kill()
		waitReaped(reaped, managedProcessReapTimeout)
	}
	close(done)
}

// terminateProcessTree asks the configured tree killer to end cmd's whole
// process tree, falling back to a direct kill when no cancel hook is installed.
// It does nothing when the process was already reaped, which also keeps a
// recycled PID out of reach.
func (c *openCodeServerClient) terminateProcessTree(cmd *exec.Cmd, reaped <-chan struct{}) {
	if cmd == nil || cmd.Process == nil {
		return
	}
	if reaped != nil {
		select {
		case <-reaped:
			return
		default:
		}
	}
	if cmd.Cancel != nil {
		//nolint:errcheck,gosec // best effort: the exec watcher may run the same cancel concurrently.
		_ = cmd.Cancel()
		return
	}
	//nolint:errcheck,gosec // best effort: the server may have exited already.
	_ = cmd.Process.Kill()
}

// waitReaped reports whether reaped closed within d. A nil channel means the
// caller never started a process, so there is nothing to wait for.
func waitReaped(reaped <-chan struct{}, d time.Duration) bool {
	if reaped == nil {
		return true
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-reaped:
		return true
	case <-timer.C:
		return false
	}
}

func (c *openCodeServerClient) alive() bool {
	c.mu.Lock()
	closed := c.closed
	reaped := c.reaped
	c.mu.Unlock()
	if closed {
		return false
	}
	if reaped != nil {
		select {
		case <-reaped:
			return false
		default:
		}
	}
	return true
}

func (c *openCodeServerClient) applyAuth(req *http.Request) {
	if c.authHdr != "" {
		req.Header.Set("Authorization", c.authHdr)
	}
}

// openCodeAPIError is a non-2xx answer from the opencode server. Callers can
// tell a missing session (404) from a real failure, so a reaped provider server
// falls back to a fresh session instead of failing the turn.
type openCodeAPIError struct {
	Method string
	Path   string
	Body   string
	Status int
}

func (e *openCodeAPIError) Error() string {
	msg := strings.TrimSpace(e.Body)
	if msg == "" {
		msg = http.StatusText(e.Status)
	}
	return fmt.Sprintf("fabrik: opencode %s %s: %s", e.Method, e.Path, msg)
}

// isOpenCodeSessionGone reports whether err means the provider server does not
// know the session id (reaped server, restarted server or a deleted session).
func isOpenCodeSessionGone(err error) bool {
	var apiErr *openCodeAPIError
	if !errors.As(err, &apiErr) {
		return false
	}
	return apiErr.Status == http.StatusNotFound
}

func (c *openCodeServerClient) doJSON(ctx context.Context, method, path string, body any, out any) error {
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, reader)
	if err != nil {
		return err
	}
	c.applyAuth(req)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Accept", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	rawResp, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if cerr := resp.Body.Close(); cerr != nil && err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return &openCodeAPIError{
			Method: method,
			Path:   path,
			Status: resp.StatusCode,
			Body:   strings.TrimSpace(string(rawResp)),
		}
	}
	if out != nil && len(rawResp) > 0 {
		if err := json.Unmarshal(rawResp, out); err != nil {
			return fmt.Errorf("fabrik: decode opencode %s %s: %w", method, path, err)
		}
	}
	return nil
}

type openCodeModelRef struct {
	ProviderID string `json:"providerID"`
	ID         string `json:"id"`
	Variant    string `json:"variant,omitempty"`
}

func parseOpenCodeModelRef(model string, opts AdapterOptions, thinkingLevel string) *openCodeModelRef {
	m := strings.TrimSpace(model)
	if m == "" {
		return nil
	}
	variant := ""
	if idx := strings.Index(m, "#"); idx >= 0 {
		variant = strings.TrimSpace(m[idx+1:])
		m = strings.TrimSpace(m[:idx])
	} else {
		enabled, level := ResolveThinking(thinkingLevel, opts)
		if enabled {
			switch level {
			case "minimal", "low", "medium", "high", "xhigh", "max":
				variant = level
			}
		}
	}
	parts := strings.SplitN(m, "/", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return nil
	}
	return &openCodeModelRef{
		ProviderID: parts[0],
		ID:         parts[1],
		Variant:    variant,
	}
}

func (c *openCodeServerClient) createSession(
	ctx context.Context, modelRef *openCodeModelRef, agent, workDir string,
) (string, error) {
	return c.createSessionWithPermission(ctx, modelRef, agent, workDir, nil)
}

// createSessionWithPermission creates a provider session with an explicit
// permission payload. A restricted turn passes the deny-by-default map, so the
// session itself cannot execute what the restricted agent does not offer.
func (c *openCodeServerClient) createSessionWithPermission(
	ctx context.Context, modelRef *openCodeModelRef, agent, workDir string, permission map[string]any,
) (string, error) {
	payload := map[string]any{}
	if strings.TrimSpace(agent) != "" {
		payload["agent"] = strings.TrimSpace(agent)
	}
	if modelRef != nil {
		payload["model"] = modelRef
	}
	if strings.TrimSpace(workDir) != "" {
		payload["location"] = map[string]string{"directory": workDir}
	}
	if len(permission) > 0 {
		payload["permission"] = permission
	}
	var resp struct {
		ID   string `json:"id"`
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := c.doJSON(ctx, http.MethodPost, "/api/session", payload, &resp); err != nil {
		return "", err
	}
	sid := firstNonEmpty(resp.Data.ID, resp.ID)
	if sid == "" {
		return "", fmt.Errorf("fabrik: opencode create session returned empty id")
	}
	return sid, nil
}

func (c *openCodeServerClient) updateAgent(ctx context.Context, sessionID, agent string) error {
	if strings.TrimSpace(agent) == "" {
		return nil
	}
	return c.doJSON(ctx, http.MethodPost, "/api/session/"+sessionID+"/agent", map[string]any{
		"agent": strings.TrimSpace(agent),
	}, nil)
}

func (c *openCodeServerClient) updateModel(ctx context.Context, sessionID string, modelRef *openCodeModelRef) error {
	if modelRef == nil {
		return nil
	}
	return c.doJSON(ctx, http.MethodPost, "/api/session/"+sessionID+"/model", map[string]any{
		"model": modelRef,
	}, nil)
}

func (c *openCodeServerClient) replyForm(ctx context.Context, sessionID, formID string, answer map[string]any) error {
	return c.doJSON(ctx, http.MethodPost, "/api/session/"+sessionID+"/form/"+formID+"/reply", map[string]any{
		"answer": answer,
	}, nil)
}

func (c *openCodeServerClient) cancelForm(ctx context.Context, sessionID, formID string) error {
	return c.doJSON(ctx, http.MethodDelete, "/api/session/"+sessionID+"/form/"+formID, nil, nil)
}

func (c *openCodeServerClient) replyPermission(
	ctx context.Context, sessionID, requestID, decision, message string,
) error {
	payload := map[string]any{
		"decision": decision,
	}
	if strings.TrimSpace(message) != "" {
		payload["message"] = strings.TrimSpace(message)
	}
	return c.doJSON(ctx, http.MethodPost, "/api/session/"+sessionID+"/permission/"+requestID+"/reply", payload, nil)
}

func (c *openCodeServerClient) interruptSession(ctx context.Context, sessionID string) error {
	return c.doJSON(ctx, http.MethodPost, "/api/session/"+sessionID+"/interrupt", nil, nil)
}

func (c *openCodeServerClient) summarizeSession(ctx context.Context, sessionID string) error {
	return c.doJSON(ctx, http.MethodPost, "/api/session/"+sessionID+"/summarize", nil, nil)
}

func (c *openCodeServerClient) forkSession(
	ctx context.Context, sessionID, messageID string,
) (string, error) {
	var body any
	if msgID := strings.TrimSpace(messageID); msgID != "" {
		body = map[string]any{"messageID": msgID}
	}
	var resp struct {
		ID   string `json:"id"`
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := c.doJSON(ctx, http.MethodPost, "/api/session/"+sessionID+"/fork", body, &resp); err != nil {
		return "", err
	}
	forkID := firstNonEmpty(resp.Data.ID, resp.ID)
	if forkID == "" {
		return "", fmt.Errorf("fabrik: opencode fork session returned empty id")
	}
	return forkID, nil
}

func (c *openCodeServerClient) deleteSession(ctx context.Context, sessionID string) error {
	return c.doJSON(ctx, http.MethodDelete, "/api/session/"+sessionID, nil, nil)
}

type openCodeMessageTime struct {
	Created   int64 `json:"created"`
	Completed int64 `json:"completed"`
}

type openCodeSessionMessageInfo struct {
	ID     string               `json:"id"`
	Role   string               `json:"role"`
	Time   *openCodeMessageTime `json:"time"`
	Tokens json.RawMessage      `json:"tokens"`
	Usage  json.RawMessage      `json:"usage"`
}

type openCodeSessionMessage struct {
	Info      *openCodeSessionMessageInfo `json:"info"`
	Time      *openCodeMessageTime        `json:"time"`
	Parts     []json.RawMessage           `json:"parts"`
	Tokens    json.RawMessage             `json:"tokens"`
	Usage     json.RawMessage             `json:"usage"`
	ID        string                      `json:"id"`
	Role      string                      `json:"role"`
	Completed *bool                       `json:"completed"`
}

func (m openCodeSessionMessage) messageID() string {
	if id := strings.TrimSpace(m.ID); id != "" {
		return id
	}
	if m.Info != nil {
		return strings.TrimSpace(m.Info.ID)
	}
	return ""
}

func (m openCodeSessionMessage) messageRole() string {
	if role := strings.TrimSpace(m.Role); role != "" {
		return strings.ToLower(role)
	}
	if m.Info != nil {
		return strings.ToLower(strings.TrimSpace(m.Info.Role))
	}
	return ""
}

func (m openCodeSessionMessage) messageTime() *openCodeMessageTime {
	if m.Time != nil {
		return m.Time
	}
	if m.Info != nil {
		return m.Info.Time
	}
	return nil
}

// isCompleted reports whether a session message is finished. Assistant
// messages without a completion timestamp (or explicit completed=true) are
// still in flight and skipped as cut points.
func (m openCodeSessionMessage) isCompleted() bool {
	if m.Completed != nil {
		return *m.Completed
	}
	role := m.messageRole()
	if m.messageTime() != nil {
		if role == "assistant" {
			return m.messageTime().Completed > 0
		}
		return true
	}
	return role != "assistant"
}

func (m openCodeSessionMessage) tokensRaw() json.RawMessage {
	if len(m.Tokens) > 0 {
		return m.Tokens
	}
	if m.Info != nil && len(m.Info.Tokens) > 0 {
		return m.Info.Tokens
	}
	if len(m.Usage) > 0 {
		return m.Usage
	}
	if m.Info != nil && len(m.Info.Usage) > 0 {
		return m.Info.Usage
	}
	return nil
}

func decodeOpenCodeSessionMessages(raw json.RawMessage) ([]openCodeSessionMessage, error) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return nil, nil
	}
	var list []openCodeSessionMessage
	if err := json.Unmarshal(raw, &list); err == nil {
		return list, nil
	}
	var wrap struct {
		Messages []openCodeSessionMessage `json:"messages"`
		Data     []openCodeSessionMessage `json:"data"`
	}
	if err := json.Unmarshal(raw, &wrap); err != nil {
		return nil, err
	}
	if len(wrap.Data) > 0 {
		return wrap.Data, nil
	}
	return wrap.Messages, nil
}

func (c *openCodeServerClient) listSessionMessages(
	ctx context.Context, sessionID string,
) ([]openCodeSessionMessage, error) {
	var raw json.RawMessage
	if err := c.doJSON(ctx, http.MethodGet, "/api/session/"+sessionID+"/message", nil, &raw); err != nil {
		return nil, err
	}
	return decodeOpenCodeSessionMessages(raw)
}

func latestOpenCodeMessageID(messages []openCodeSessionMessage) string {
	for i := len(messages) - 1; i >= 0; i-- {
		if id := messages[i].messageID(); id != "" {
			return id
		}
	}
	return ""
}

func latestCompletedOpenCodeMessageID(messages []openCodeSessionMessage) string {
	for i := len(messages) - 1; i >= 0; i-- {
		if messages[i].isCompleted() {
			if id := messages[i].messageID(); id != "" {
				return id
			}
		}
	}
	return ""
}

func estimateOpenCodeMessagesTokens(messages []openCodeSessionMessage) int {
	for i := len(messages) - 1; i >= 0; i-- {
		raw := messages[i].tokensRaw()
		if len(raw) == 0 {
			continue
		}
		tm, ok := parseTokenMetrics(raw)
		if !ok {
			continue
		}
		total := int(tm.in + tm.cacheRead + tm.cacheWrite)
		if total > 0 {
			return total
		}
	}
	return 0
}

type openCodePromptRequest struct {
	emit            func(PatchEvent) error
	sessionID       string
	text            string
	agent           string
	parts           []map[string]any
	thinkingEnabled bool
}

func (c *openCodeServerClient) sendPromptAndStream(
	ctx context.Context,
	sessionID string,
	text string,
	thinkingEnabled bool,
	emit func(PatchEvent) error,
) error {
	return c.sendPromptAndStreamWithParts(ctx, openCodePromptRequest{
		sessionID:       sessionID,
		text:            text,
		thinkingEnabled: thinkingEnabled,
		emit:            emit,
	})
}

func (c *openCodeServerClient) sendPromptAndStreamWithParts(ctx context.Context, p openCodePromptRequest) error {
	sseCtx, cancelSSE := context.WithCancel(ctx)
	defer cancelSSE()

	req, err := http.NewRequestWithContext(sseCtx, http.MethodGet, c.baseURL+"/api/event", nil)
	if err != nil {
		return err
	}
	c.applyAuth(req)
	req.Header.Set("Accept", "text/event-stream")

	resp, err := c.sseHTTP.Do(req)
	if err != nil {
		return fmt.Errorf("fabrik: subscribe opencode events: %w", err)
	}
	streamErr := c.consumePromptStream(sseCtx, p, resp)
	if cerr := resp.Body.Close(); cerr != nil && streamErr == nil {
		return cerr
	}
	return streamErr
}

// consumePromptStream posts the prompt and scans the SSE stream to
// completion. The caller owns resp.Body.
func (c *openCodeServerClient) consumePromptStream(
	sseCtx context.Context, p openCodePromptRequest, resp *http.Response,
) error {
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("fabrik: subscribe opencode events: HTTP %d", resp.StatusCode)
	}

	payload := map[string]any{"text": p.text}
	if len(p.parts) > 0 {
		payload["parts"] = p.parts
	}
	if agent := strings.TrimSpace(p.agent); agent != "" {
		payload["agent"] = agent
	}
	if err := c.doJSON(sseCtx, http.MethodPost, "/api/session/"+p.sessionID+"/prompt", payload, nil); err != nil {
		return err
	}

	state := newOpenCodeSSEState(p.sessionID)
	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)

	grace := &sseGraceWatch{}
	defer grace.stop()

	var dataLines []string
	flushEvent := func() (done bool, err error) {
		if len(dataLines) == 0 {
			return false, nil
		}
		raw := strings.Join(dataLines, "\n")
		dataLines = dataLines[:0]
		return handleOpenCodeSSEData([]byte(raw), p.sessionID, p.thinkingEnabled, state, p.emit)
	}

	for scanner.Scan() {
		line := scanner.Text()
		if line == "" {
			done, err := flushEvent()
			if err != nil {
				return err
			}
			if done {
				return nil
			}
			grace.sync(state, resp.Body)
			continue
		}
		if strings.HasPrefix(line, ":") {
			continue
		}
		if strings.HasPrefix(line, "data:") {
			dataLines = append(dataLines, strings.TrimSpace(strings.TrimPrefix(line, "data:")))
		}
	}
	if grace.hasFired() {
		return nil
	}
	if len(dataLines) > 0 {
		done, err := flushEvent()
		if err != nil {
			return err
		}
		if done {
			return nil
		}
	}
	if err := scanner.Err(); err != nil && sseCtx.Err() == nil {
		return fmt.Errorf("fabrik: read opencode events: %w", err)
	}
	return sseCtx.Err()
}

// sseGraceWatch closes the SSE body once the parent has stayed idle past the
// grace window, unblocking a blocking scanner.Scan.
type sseGraceWatch struct {
	timer *time.Timer
	fired atomic.Bool
	mu    sync.Mutex
}

func (g *sseGraceWatch) stop() {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.timer != nil {
		g.timer.Stop()
		g.timer = nil
	}
}

func (g *sseGraceWatch) sync(state *openCodeSSEState, body io.Closer) {
	rem, shouldArm := state.graceRemaining()
	g.mu.Lock()
	defer g.mu.Unlock()
	if !shouldArm {
		if g.timer != nil {
			g.timer.Stop()
			g.timer = nil
		}
		return
	}
	if g.timer == nil {
		g.timer = time.AfterFunc(rem, func() {
			g.fired.Store(true)
			//nolint:errcheck,gosec // unblocks blocking scanner.Scan when parent remains idle past grace window
			body.Close()
		})
	}
}

func (g *sseGraceWatch) hasFired() bool {
	return g.fired.Load()
}

func freeLocalPort(ctx context.Context) (int, error) {
	lc := net.ListenConfig{}
	ln, err := lc.Listen(ctx, "tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer func() {
		//nolint:errcheck,gosec // the port is already captured; a close failure at this point has no caller-visible effect.
		ln.Close()
	}()
	addr, ok := ln.Addr().(*net.TCPAddr)
	if !ok {
		return 0, fmt.Errorf("fabrik: unexpected listener address %T", ln.Addr())
	}
	return addr.Port, nil
}

func randomHex(nBytes int) (string, error) {
	b := make([]byte, nBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
