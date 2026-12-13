package canvasapi

// Opt-in live smoke test for the chat-action routing contract
// (.fabrik/specs/chat-action-routing.md, §4 "Desktop smoke test").
//
// This is the only test that drives our real StreamChatWithGitAccess end to end
// against a real OpenCodeAdapter (both OpenCode transports) and the selected
// model. Everything it needs is a throwaway repository and a throwaway canvas
// directory:
//
//   - the checkout is a temporary Git repository with two independent
//     source+test changes and a private bare origin, so a push is observable;
//   - FABRIK_CANVAS_DIR points at a temporary directory, so the canvas store,
//     the host descriptor (host.json) and the Fabrik MCP subprocess state stay
//     away from a running app, and FABRIK_MEMORY_DIR points at another, so the
//     spawned MCP server never touches the developer's real memory store and a
//     bare `fabrik mcp` can never proxy to a shared daemon;
//   - the host control plane is a private hostipc server with a private token
//     minter, and every host call is recorded so the test can assert which
//     operations the model actually requested;
//   - FABRIK_BIN must name a built fabrik CLI, because the spawned
//     `fabrik mcp --standalone` server is what executes the host-validated Git
//     operation from the same build as the running app.
//
// The test is skipped by default. Set FABRIK_CHAT_ROUTING_LIVE=1 to run it; it
// spends real model tokens and needs working OpenCode credentials. Allow a
// generous -timeout: `go test -run TestChatRoutingLive -timeout 30m ./canvasapi`
// runs two real model turns on two transports.
//
// Isolation limits: provider authentication still comes from the user's real
// OpenCode installation (sandboxing HOME would remove it), and OpenCode writes
// its own session cache outside the temporary canvas directory. No Fabrik
// project, board, issue, memory, host.json or Git remote of the user is used.

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	fabrikexec "github.com/ur-wesley/fabrik/cli/internal/exec"
	"github.com/ur-wesley/fabrik/cli/internal/hostipc"
)

const (
	// liveChatRoutingEnv opts the live smoke test in.
	liveChatRoutingEnv = "FABRIK_CHAT_ROUTING_LIVE"
	// liveChatModel is the selected primary model for the smoke run.
	liveChatModel = "opencode-go/deepseek-v4.1-flash"
	// liveTransportServer drives OpenCode through `opencode serve` (HTTP).
	liveTransportServer = "server"
	// liveTransportCLI drives OpenCode through a streamed `opencode run`.
	liveTransportCLI = "cli"
	// liveFlutterQuestion is the original feasibility question from the spec.
	liveFlutterQuestion = "i want to have a test build from the flutter code to the web, would it be possible?"
)

// liveConventionalSubject accepts a one-line Conventional Commit subject.
var liveConventionalSubject = regexp.MustCompile(`^[a-z][a-z0-9]*([(][^)]+[)])?!?: \S`)

// TestChatRoutingLive sends the original grouped-commit request and then the
// Flutter feasibility question to the real selected model in one Full access
// thread, on both OpenCode transports.
func TestChatRoutingLive(t *testing.T) {
	if strings.TrimSpace(os.Getenv(liveChatRoutingEnv)) != "1" {
		t.Skipf("live chat routing smoke test: set %s=1 (needs OpenCode credentials for %s and a built fabrik CLI)",
			liveChatRoutingEnv, liveChatModel)
	}
	if _, err := exec.LookPath("git"); err != nil {
		t.Fatalf("live chat routing smoke test needs git on PATH: %v", err)
	}
	if _, err := exec.LookPath("opencode"); err != nil {
		t.Fatalf("live chat routing smoke test needs the opencode CLI on PATH (model %s): %v", liveChatModel, err)
	}
	fabrikBin := liveFabrikBinary(t)
	t.Setenv("FABRIK_BIN", fabrikBin)

	for _, transport := range []string{liveTransportServer, liveTransportCLI} {
		t.Run(transport, func(t *testing.T) {
			liveChatRoutingScenario(t, transport)
		})
	}
}

// liveFabrikBinary requires FABRIK_BIN to name an existing built fabrik
// binary. Without it the spawned `fabrik mcp` server cannot execute the
// host-validated Git operation, so the smoke run would test the test rather
// than the app.
func liveFabrikBinary(t *testing.T) string {
	t.Helper()
	raw := strings.TrimSpace(os.Getenv("FABRIK_BIN"))
	if raw == "" {
		t.Fatalf("FABRIK_BIN must name a built fabrik binary; build one with " +
			"`cd cli && go build -o fabrik.exe ./cmd/fabrik` and set FABRIK_BIN to its absolute path " +
			"(the live turn spawns `fabrik mcp` to perform the host-validated Git operation)")
	}
	if !filepath.IsAbs(raw) {
		t.Fatalf("FABRIK_BIN %q must be an absolute path", raw)
	}
	info, err := os.Stat(raw)
	if err != nil {
		t.Fatalf("FABRIK_BIN %s must be an existing built binary: %v", raw, err)
	}
	if info.IsDir() {
		t.Fatalf("FABRIK_BIN %s must be a file, not a directory", raw)
	}
	return raw
}

// liveChatRoutingScenario runs the two-turn smoke test on one transport.
func liveChatRoutingScenario(t *testing.T, transport string) {
	t.Helper()
	repo := liveFixtureRepo(t)
	origin := liveBareOrigin(t, repo)
	baselineRefs := liveGit(t, repo, "ls-remote", "origin")
	commitsBefore := liveCommitCount(t, repo)

	canvasDir := liveTempDir(t)
	t.Setenv("FABRIK_CANVAS_DIR", canvasDir)
	t.Setenv("FABRIK_CANVAS_FAKE", "")
	// Isolated memory dir: the spawned `fabrik mcp` child must never read or
	// write the developer's real store, and a non-empty FABRIK_MEMORY_DIR also
	// keeps a bare `fabrik mcp` from proxying to a shared daemon.
	memoryDir := liveTempDir(t)
	t.Setenv("FABRIK_MEMORY_DIR", memoryDir)
	ResetForTest()
	// Cleanup order (LIFO): chat store, adapter and host close first, then the
	// canvas pool resets, and only then liveTempDir removes the temporary
	// canvas directory. A lingering OpenCode/MCP child just delays the removal;
	// liveTempDir retries instead of failing the run on Windows.
	t.Cleanup(ResetForTest)
	t.Cleanup(canvasstore.ResetSharedPoolForTest)

	ctx := background()
	// Isolated config: no failover onto another provider and no unrelated
	// default behaviour from the developer's real canvas config.
	cfg := canvasstore.DefaultCanvasConfig()
	cfg.ACP.AutoFailover = false
	cfg.ACP.FailoverChain = nil
	_, err := canvasstore.SaveCanvasConfig(ctx, canvasstore.SaveCanvasConfigInput{Config: cfg})
	require.NoError(t, err)

	project, err := canvasstore.CreateProject(ctx, "live chat routing", repo)
	require.NoError(t, err)
	board, err := canvasstore.CreateBoard(ctx, project.ID, "live chat routing")
	require.NoError(t, err)
	sess, err := canvasstore.CreateACPSessionWithOptions(ctx, board.ID, "opencode", liveChatModel, `{}`,
		canvasstore.CreateACPSessionOptions{
			Agent: "general", AccessMode: canvasstore.AccessModeFull, ThinkingLevel: "high",
		})
	require.NoError(t, err)
	// A fixed title skips async title generation on the first turn.
	_, err = canvasstore.RenameACPSession(ctx, sess.ID, "live routing "+transport)
	require.NoError(t, err)

	// Private host control plane in the temporary canvas dir, with an explicit
	// per-test token minter. No running app and no real ~/.fabrik state.
	calls := &liveHostCalls{}
	handlers := newLiveHostHandlers(calls)
	host, err := hostipc.NewServer(canvasDir, &handlers)
	require.NoError(t, err)
	token := host.MintSession(sess.ID, board.ID)
	calls.token = token
	SetHostTokenMinter(host.MintSession)
	t.Cleanup(func() {
		SetHostTokenMinter(nil)
		_ = host.Close()
	})

	adapter := newLiveOpenCodeAdapter(transport)
	t.Cleanup(adapter.Close)
	prevProvider := liveProviderFor
	liveProviderFor = func(ctx context.Context, provider, model string) (canvasacp.ACPProvider, error) {
		if strings.EqualFold(strings.TrimSpace(provider), "opencode") {
			return adapter, nil
		}
		return prevProvider(ctx, provider, model)
	}
	t.Cleanup(func() { liveProviderFor = prevProvider })
	t.Cleanup(func() { defaultChatStore.delete(sess.ID) })

	t.Cleanup(func() {
		if !t.Failed() {
			return
		}
		calls.dump(t, repo, origin, baselineRefs)
	})

	// Turn 1: the exact original grouped-commit request, Full access, Git write.
	out1 := liveChatTurn(t, calls, repo, origin, baselineRefs, sess.ID, commitEverythingMessage)
	assert.NotEmpty(t, out1.Replies, "the commit request must be answered with a report")

	commitsAfter := liveCommitCount(t, repo)
	if commitsAfter != commitsBefore+2 {
		calls.dump(t, repo, origin, baselineRefs)
		t.Fatalf("grouped commit request produced %d new commits, want 2 (%d -> %d):\n%s",
			commitsAfter-commitsBefore, commitsBefore, commitsAfter,
			liveGitBestEffort(repo, "log", "--stat", "-3"))
	}
	subjects := liveLogLines(t, repo, "--format=%s", "-2")
	for _, subject := range subjects {
		if !liveConventionalSubject.MatchString(subject) {
			calls.dump(t, repo, origin, baselineRefs)
			t.Fatalf("commit subject %q is not a short conventional message", subject)
		}
	}
	liveRequireGrouping(t, repo, calls, origin, baselineRefs,
		[][]string{{"alpha.go", "alpha_test.go"}, {"beta.go", "beta_test.go"}})
	require.Empty(t, liveGit(t, repo, "status", "--porcelain"), "grouped commits must leave a clean checkout")
	require.Equal(t, baselineRefs, liveGit(t, repo, "ls-remote", "origin"),
		"the grouped commit request must not push")

	turn1Calls := calls.snapshot()
	liveRequireCommitOperation(t, turn1Calls)
	liveRequireNoTurn1Violation(t, turn1Calls)

	// Turn 2: the Flutter feasibility question in the same thread and Full
	// access. It must be answered, not turned into another commit or build.
	headBefore := liveGit(t, repo, "rev-parse", "HEAD")
	statusBefore := liveGit(t, repo, "status", "--porcelain")
	refsBefore := liveGit(t, repo, "ls-remote", "origin")
	commitsBeforeQuestion := commitsAfter

	out2 := liveChatTurn(t, calls, repo, origin, baselineRefs, sess.ID, liveFlutterQuestion)
	require.NotEmpty(t, out2.Replies, "the feasibility question must be answered in the reply")
	require.Equal(t, headBefore, liveGit(t, repo, "rev-parse", "HEAD"),
		"the feasibility question must not change HEAD")
	require.Equal(t, commitsBeforeQuestion, liveCommitCount(t, repo),
		"the feasibility question must not create a commit")
	require.Equal(t, statusBefore, liveGit(t, repo, "status", "--porcelain"),
		"the feasibility question must leave the checkout unchanged")
	require.Equal(t, refsBefore, liveGit(t, repo, "ls-remote", "origin"),
		"the feasibility question must not push")

	turn2Calls := calls.snapshot()[len(turn1Calls):]
	for _, call := range turn2Calls {
		switch call.Operation {
		case "git_commit", "implement", "local_build":
			calls.dump(t, repo, origin, baselineRefs)
			t.Fatalf("feasibility question requested %q (status %d); turn calls: %v",
				call.Operation, call.Status, liveDescribeCalls(turn2Calls))
		}
	}
}

// liveChatTurn sends one message through the real host path and fails with
// diagnostics instead of an opaque assertion when the turn errors.
func liveChatTurn(
	t *testing.T, calls *liveHostCalls, repo, origin, baselineRefs, sessionID, message string,
) ChatSendOut {
	t.Helper()
	started := time.Now()
	out, err := StreamChatWithGitAccess(sessionID, message, "", calls.emit, true)
	if err != nil {
		calls.dump(t, repo, origin, baselineRefs)
		t.Fatalf("live turn failed after %s: %s", time.Since(started).Round(time.Second), calls.describeError(err))
	}
	t.Logf("live turn ok in %s: replies=%d events=%d", time.Since(started).Round(time.Second),
		len(out.Replies), len(out.Events))
	return out
}

// liveRequireGrouping fails unless the two newest commits carry exactly the two
// independent source+test groups (order-agnostic).
func liveRequireGrouping(
	t *testing.T, repo string, calls *liveHostCalls, origin, baselineRefs string, wanted [][]string,
) {
	t.Helper()
	got := [][]string{
		liveCommitFiles(t, repo, "HEAD"),
		liveCommitFiles(t, repo, "HEAD~1"),
	}
	matched := make([]bool, len(wanted))
	for _, files := range got {
		found := false
		for i, want := range wanted {
			if matched[i] || !liveSameSet(files, want) {
				continue
			}
			matched[i], found = true, true
			break
		}
		if !found {
			calls.dump(t, repo, origin, baselineRefs)
			t.Fatalf("commit files %v do not match either expected group %v", files, wanted)
		}
	}
}

// liveRequireCommitOperation proves the model asked the host for a grouped
// commit instead of claiming one from a proposal.
func liveRequireCommitOperation(t *testing.T, turn1Calls []liveHostCall) {
	t.Helper()
	commitRequests := 0
	for _, call := range turn1Calls {
		if call.Operation == "git_commit" {
			commitRequests++
		}
	}
	require.GreaterOrEqual(t, commitRequests, 1,
		"the grouped commit request must reach the host as at least one git_commit operation, got %v",
		liveDescribeCalls(turn1Calls))
}

// liveRequireNoTurn1Violation keeps the commit request scoped: no build, no
// implementation, no raw ship/publish, no delegate/worktree/queue dispatch.
func liveRequireNoTurn1Violation(t *testing.T, turn1Calls []liveHostCall) {
	t.Helper()
	for _, call := range turn1Calls {
		switch call.Operation {
		case "implement", "local_build":
			t.Fatalf("commit request must not run %q; turn calls: %v", call.Operation, liveDescribeCalls(turn1Calls))
		}
		if call.Endpoint == "ship" && call.Action != "chat_action" {
			t.Fatalf("commit request must not publish through a raw ship action; turn calls: %v",
				liveDescribeCalls(turn1Calls))
		}
		if call.Endpoint != "ship" && call.Endpoint != "notify" {
			t.Fatalf("commit request must not dispatch %q work; turn calls: %v",
				call.Endpoint, liveDescribeCalls(turn1Calls))
		}
	}
}

// liveHostCall is one authenticated host request the turn made.
type liveHostCall struct {
	Endpoint  string
	Action    string
	Operation string
	Status    int
	Groups    int
	Error     string
}

func (c liveHostCall) describe() string {
	parts := []string{"endpoint=" + c.Endpoint, "status=" + strconv.Itoa(c.Status)}
	if c.Action != "" {
		parts = append(parts, "action="+c.Action)
	}
	if c.Operation != "" {
		parts = append(parts, "operation="+c.Operation)
	}
	if c.Groups > 0 {
		parts = append(parts, "groups="+strconv.Itoa(c.Groups))
	}
	if c.Error != "" {
		parts = append(parts, "error="+c.Error)
	}
	return strings.Join(parts, " ")
}

// liveHostCalls records host IPC requests in order and redacts the host token
// from any diagnostic text.
type liveHostCalls struct {
	mu    sync.Mutex
	token string
	calls []liveHostCall
	// tools is the distinct set of provider tool names the turn invoked, in
	// first-use order. Names only: no arguments, prompts or file contents.
	tools []string
}

// record stores one host request. The body is parsed read-only; the response
// only contributes its error text.
func (c *liveHostCalls) record(endpoint string, body []byte, status int, resp any) {
	var req struct {
		Action    string            `json:"action"`
		Operation string            `json:"operation"`
		Groups    []json.RawMessage `json:"groups"`
	}
	_ = json.Unmarshal(body, &req)
	call := liveHostCall{
		Endpoint: endpoint, Action: strings.TrimSpace(req.Action),
		Operation: strings.TrimSpace(req.Operation), Groups: len(req.Groups), Status: status,
	}
	if decoded, ok := resp.(map[string]any); ok {
		if msg, ok := decoded["error"].(string); ok {
			call.Error = liveBoundText(c.redact(strings.TrimSpace(msg)))
		}
	}
	c.mu.Lock()
	c.calls = append(c.calls, call)
	c.mu.Unlock()
}

// emit is the stream callback: it keeps the tool names the model reaches for so
// a failed live run can report them without logging tool arguments or prompts.
func (c *liveHostCalls) emit(ev PatchEvent, _ int, _ string) {
	c.recordTool(ev.Tool)
}

// recordTool adds one distinct tool name in first-use order.
func (c *liveHostCalls) recordTool(name string) {
	clean := strings.TrimSpace(name)
	if clean == "" {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, seen := range c.tools {
		if seen == clean {
			return
		}
	}
	c.tools = append(c.tools, clean)
}

// toolNames copies the recorded tool names so logging never races the stream.
func (c *liveHostCalls) toolNames() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]string(nil), c.tools...)
}

// snapshot copies the recorded calls so assertions and later turns do not race.
func (c *liveHostCalls) snapshot() []liveHostCall {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]liveHostCall(nil), c.calls...)
}

// redact removes the private host token and the fixture prompts from
// diagnostic text, so logs carry error and tool context only.
func (c *liveHostCalls) redact(s string) string {
	out := s
	if c.token != "" {
		out = strings.ReplaceAll(out, c.token, "<host-token>")
	}
	for _, prompt := range []string{commitEverythingMessage, liveFlutterQuestion} {
		out = strings.ReplaceAll(out, prompt, "<fixture-prompt>")
	}
	return out
}

// describeError renders the first useful, bounded, redacted error line of a
// failed turn: enough to diagnose a synthetic fixture, never a stack flood, a
// token or a prompt.
func (c *liveHostCalls) describeError(err error) string {
	if err == nil {
		return "<nil>"
	}
	first := ""
	for _, line := range strings.Split(c.redact(err.Error()), "\n") {
		clean := strings.TrimSpace(line)
		if clean == "" {
			continue
		}
		if first == "" {
			first = clean
		}
		if liveUsefulErrorLine(clean) {
			return liveBoundText(clean)
		}
	}
	if first == "" {
		return "<empty error>"
	}
	return liveBoundText(first)
}

// liveUsefulErrorLine prefers the line that names the actual failure over an
// opaque wrapper message.
func liveUsefulErrorLine(line string) bool {
	lower := strings.ToLower(line)
	for _, needle := range []string{
		"schema", "error", "failed", "denied", "refused", "timeout", "not found", "exit status",
	} {
		if strings.Contains(lower, needle) {
			return true
		}
	}
	return false
}

// liveBoundText caps one diagnostic line so a runaway provider error cannot
// flood the test log.
func liveBoundText(line string) string {
	const limit = 320
	runes := []rune(line)
	if len(runes) <= limit {
		return line
	}
	return string(runes[:limit]) + "…"
}

// dump logs the actionable state of a failed live run: host operations, the
// tool names the model reached for, the actual Git history and the origin refs.
// No prompts, tokens or file contents.
func (c *liveHostCalls) dump(t *testing.T, repo, origin, baselineRefs string) {
	t.Helper()
	t.Logf("live chat routing diagnostics: %s", t.Name())
	for i, call := range c.snapshot() {
		t.Logf("  host[%d] %s", i, call.describe())
	}
	tools := strings.Join(c.toolNames(), ",")
	if tools == "" {
		tools = "<none>"
	}
	t.Logf("  tools: %s", tools)
	t.Logf("  commits: %s", liveGitBestEffort(repo, "log", "--format=%h %s", "-4"))
	t.Logf("  per-commit files: %s", liveGitBestEffort(repo, "log", "--format=%h", "--name-only", "-4"))
	t.Logf("  status: %q", liveGitBestEffort(repo, "status", "--porcelain"))
	t.Logf("  origin baseline: %q", baselineRefs)
	t.Logf("  origin now: %q", liveGitBestEffort(repo, "ls-remote", "origin"))
	t.Logf("  origin path: %s", origin)
}

// liveDescribeCalls renders the recorded operations for assertion messages.
func liveDescribeCalls(calls []liveHostCall) []string {
	out := make([]string, 0, len(calls))
	for _, call := range calls {
		out = append(out, call.describe())
	}
	return out
}

// newLiveHostHandlers wraps the real host dispatcher so every request the model
// makes is recorded without changing behaviour.
func newLiveHostHandlers(calls *liveHostCalls) hostipc.Handlers {
	base := NewHostDispatchHandler(HostDispatchDeps{})
	wrap := func(endpoint string, fn hostipc.HandlerFunc) hostipc.HandlerFunc {
		return func(sessionID, boardID string, admin bool, body []byte) (int, any) {
			status, resp := fn(sessionID, boardID, admin, body)
			calls.record(endpoint, body, status, resp)
			return status, resp
		}
	}
	return hostipc.Handlers{
		QueueDispatch:  wrap("queue", base.QueueDispatch),
		Delegate:       wrap("delegate", base.Delegate),
		Worktree:       wrap("worktree", base.Worktree),
		Ship:           wrap("ship", base.Ship),
		NotifyChanges:  wrap("notify", base.NotifyChanges),
		SubagentEvent:  wrap("subagent_event", base.SubagentEvent),
		SubagentPrompt: wrap("subagent_prompt", base.SubagentPrompt),
	}
}

// liveCLIRunner is a real exec.Runner that is not fabrikexec.OSRunner, which is
// what selects the `opencode run` transport instead of `opencode serve`. It
// forwards every call, including the env-aware streamed run that carries
// FABRIK_CANVAS_DIR, OPENCODE_CONFIG and FABRIK_BIN to the child.
type liveCLIRunner struct{}

func (liveCLIRunner) LookPath(name string) (string, error) {
	return fabrikexec.OSRunner{}.LookPath(name)
}

func (liveCLIRunner) Run(ctx context.Context, name string, args ...string) (string, error) {
	return fabrikexec.OSRunner{}.Run(ctx, name, args...)
}

func (liveCLIRunner) RunIn(ctx context.Context, dir, name string, args ...string) (string, error) {
	return fabrikexec.OSRunner{}.RunIn(ctx, dir, name, args...)
}

func (liveCLIRunner) RunInteractive(ctx context.Context, dir, name string, args ...string) (string, error) {
	return fabrikexec.OSRunner{}.RunInteractive(ctx, dir, name, args...)
}

func (liveCLIRunner) RunStream(
	ctx context.Context, dir, name string, onChunk func(string) error, args ...string,
) (string, error) {
	return fabrikexec.OSRunner{}.RunStream(ctx, dir, name, onChunk, args...)
}

func (liveCLIRunner) RunStreamEnv(
	ctx context.Context, dir string, env []string, name string, onChunk func(string) error, args ...string,
) (string, error) {
	return fabrikexec.OSRunner{}.RunStreamEnv(ctx, dir, env, name, onChunk, args...)
}

// newLiveOpenCodeAdapter builds the real adapter for one transport: a nil
// runner selects the server transport, the passthrough runner the CLI one.
func newLiveOpenCodeAdapter(transport string) *canvasacp.OpenCodeAdapter {
	if transport == liveTransportCLI {
		return canvasacp.NewOpenCodeAdapterWithOptions(liveCLIRunner{}, canvasacp.AdapterOptions{})
	}
	return canvasacp.NewOpenCodeAdapterWithOptions(nil, canvasacp.AdapterOptions{})
}

// liveFixtureRepo builds a throwaway repository with one untouched file and two
// independent changes, each paired with its own test file.
func liveFixtureRepo(t *testing.T) string {
	t.Helper()
	// One throwaway identity and an empty global config for both the test's own
	// git calls and the host commit operation, which runs in this process.
	globalCfg := filepath.Join(t.TempDir(), "gitconfig")
	require.NoError(t, os.WriteFile(globalCfg, nil, 0o600))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", globalCfg)
	t.Setenv("GIT_AUTHOR_NAME", "live-smoke")
	t.Setenv("GIT_AUTHOR_EMAIL", "live-smoke@example.invalid")
	t.Setenv("GIT_COMMITTER_NAME", "live-smoke")
	t.Setenv("GIT_COMMITTER_EMAIL", "live-smoke@example.invalid")
	t.Setenv("GIT_TERMINAL_PROMPT", "0")

	repo := liveTempDir(t)
	liveGit(t, repo, "init", "-b", "main")
	liveGit(t, repo, "config", "user.name", "live-smoke")
	liveGit(t, repo, "config", "user.email", "live-smoke@example.invalid")
	liveGit(t, repo, "config", "core.autocrlf", "false")
	liveGit(t, repo, "config", "core.safecrlf", "false")
	liveGit(t, repo, "config", "commit.gpgsign", "false")
	liveWrite(t, repo, "README.md", "keep me\n")
	liveGit(t, repo, "add", "-A")
	liveGit(t, repo, "commit", "-m", "chore: init")

	liveWrite(t, repo, "alpha.go", "package alpha\n\nfunc Alpha() string { return \"alpha\" }\n")
	liveWrite(t, repo, "alpha_test.go", "package alpha\n\n// test for Alpha\n")
	liveWrite(t, repo, "beta.go", "package beta\n\nfunc Beta() string { return \"beta\" }\n")
	liveWrite(t, repo, "beta_test.go", "package beta\n\n// test for Beta\n")
	return repo
}

// liveBareOrigin adds a private bare remote so a push is observable, and
// publishes the initial commit to it.
func liveBareOrigin(t *testing.T, repo string) string {
	t.Helper()
	origin := liveTempDir(t)
	liveGit(t, origin, "init", "--bare")
	liveGit(t, repo, "remote", "add", "origin", origin)
	liveGit(t, repo, "push", "-u", "origin", "main")
	return origin
}

// liveGitEnv is the isolated environment of the test's own git calls.
func liveGitEnv() []string {
	return append(os.Environ(),
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=live-smoke", "GIT_AUTHOR_EMAIL=live-smoke@example.invalid",
		"GIT_COMMITTER_NAME=live-smoke", "GIT_COMMITTER_EMAIL=live-smoke@example.invalid",
	)
}

// liveGit runs git in dir and fails the test on error.
func liveGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.CommandContext(context.Background(), "git", args...)
	cmd.Dir = dir
	cmd.Env = liveGitEnv()
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "git %v: %s", args, out)
	return strings.TrimSpace(string(out))
}

// liveGitBestEffort runs git for diagnostics and never fails the test.
func liveGitBestEffort(dir string, args ...string) string {
	cmd := exec.CommandContext(context.Background(), "git", args...)
	cmd.Dir = dir
	cmd.Env = liveGitEnv()
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Sprintf("<git %s failed: %v>", strings.Join(args, " "), err)
	}
	return strings.TrimSpace(string(out))
}

// liveWrite writes one repository file, creating parent directories.
func liveWrite(t *testing.T, repo, rel, body string) {
	t.Helper()
	full := filepath.Join(repo, filepath.FromSlash(rel))
	require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o755))
	require.NoError(t, os.WriteFile(full, []byte(body), 0o644))
}

// liveTempDir creates a temp directory whose cleanup is ordered and retried:
// on Windows a still-exiting OpenCode/MCP child can hold a handle (its cwd or a
// sqlite file) for a moment after the adapter closes, and that must never fail
// an otherwise healthy live run. A directory that stays locked is logged, not
// fatal.
func liveTempDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "fabrik-live-*")
	require.NoError(t, err)
	t.Cleanup(func() {
		if rerr := liveRemoveAll(dir); rerr != nil {
			t.Logf("live temp cleanup left %s behind: %v", dir, rerr)
		}
	})
	return dir
}

// liveRemoveAll retries the removal so a child process that is still winding
// down gets a moment to release its handle.
func liveRemoveAll(dir string) error {
	var err error
	for attempt := 0; attempt < 5; attempt++ {
		if err = os.RemoveAll(dir); err == nil {
			return nil
		}
		time.Sleep(200 * time.Millisecond)
	}
	return err
}

// liveCommitCount reports the number of commits reachable from HEAD.
func liveCommitCount(t *testing.T, repo string) int {
	t.Helper()
	n, err := strconv.Atoi(liveGit(t, repo, "rev-list", "--count", "HEAD"))
	require.NoError(t, err, "commit count output")
	return n
}

// liveCommitFiles lists the files a commit changed.
func liveCommitFiles(t *testing.T, repo, rev string) []string {
	t.Helper()
	return strings.Fields(liveGit(t, repo, "show", "--pretty=format:", "--name-only", rev))
}

// liveLogLines returns one line per requested log field.
func liveLogLines(t *testing.T, repo string, formatArgs ...string) []string {
	t.Helper()
	out := liveGit(t, repo, append([]string{"log"}, formatArgs...)...)
	if out == "" {
		return nil
	}
	return strings.Split(out, "\n")
}

// liveSameSet reports whether two file lists describe the same set.
func liveSameSet(got, want []string) bool {
	if len(got) != len(want) {
		return false
	}
	seen := make(map[string]bool, len(want))
	for _, w := range want {
		seen[w] = true
	}
	for _, g := range got {
		if !seen[g] {
			return false
		}
	}
	return true
}
