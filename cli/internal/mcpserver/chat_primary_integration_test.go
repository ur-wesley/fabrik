// End-to-end regression for the primary chat agent interpreting ordinary Git
// requests (chat-action-routing §"Executing grouped commits faithfully").
//
// The test drives the real MCP chat client (fabrik_search/fabrik_call) through a
// temporary hostipc server backed by canvasapi.NewHostDispatchHandler, a
// temporary canvas store and a throwaway Git repository. It proves that:
//
//   - the exact original request reaches a grouped git_inspect/git_commit turn;
//   - the commit tool consumes the inspected snapshot and two ordered groups,
//     producing two verifiable commits whose contents match the proposed file
//     IDs while unrelated source stays byte-for-byte unchanged;
//   - a retried copy of that successful commit request replays the recorded
//     result instead of committing again;
//   - the exact feasibility question ("...would it be possible?") stays
//     refused even when the same live turn carries FULL Git access: with a new
//     dirty file, a fresh snapshot and the current quote, the host refuses
//     git_commit, implement and local_build at the intent stage, so the commit
//     never runs;
//   - a turn without the Git-write grant refuses git_commit with the missing
//     grant message, and a stale turn id / stale snapshot is rejected by the
//     live host.
package mcpserver

import (
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/hostipc"
)

const (
	// primaryGitRequest is the exact regression wording from the spec.
	primaryGitRequest = "git commit everything grouped logically and by change with a short concise conventional message."
	// primaryFlutterRequest is the original Flutter feasibility question that
	// must never authorize a mutation.
	primaryFlutterRequest = "i want to have a test build from the flutter code to the web, would it be possible?"
)

// primaryGit runs git in the disposable repository with a throwaway identity so
// commits work without touching the developer's global git config.
func primaryGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t",
		"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t",
	)
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "git %v: %s", args, out)
	return strings.TrimSpace(string(out))
}

// primaryWrite writes one repository file, creating parent directories.
func primaryWrite(t *testing.T, repo, rel, body string) {
	t.Helper()
	full := filepath.Join(repo, filepath.FromSlash(rel))
	require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o755))
	require.NoError(t, os.WriteFile(full, []byte(body), 0o644))
}

// primarySnapshot is the subset of the scoped Git snapshot the primary agent
// needs: an opaque snapshot id plus per-change ids (and their paths).
type primarySnapshot struct {
	ID      string
	Changes []map[string]any
}

// primaryParseSnapshot accepts both a bare snapshot object and one nested under
// "snapshot", keeping the assertion on the documented contract (id + changes).
func primaryParseSnapshot(t *testing.T, raw string) primarySnapshot {
	t.Helper()
	var root map[string]any
	require.NoError(t, json.Unmarshal([]byte(raw), &root), "git_inspect result JSON: %s", raw)
	obj := root
	if nested, ok := root["snapshot"].(map[string]any); ok {
		obj = nested
	}
	snap := primarySnapshot{}
	for _, key := range []string{"id", "snapshot_id"} {
		if id, ok := obj[key].(string); ok && strings.TrimSpace(id) != "" {
			snap.ID = strings.TrimSpace(id)
			break
		}
	}
	changes, _ := obj["changes"].([]any)
	for _, entry := range changes {
		change, ok := entry.(map[string]any)
		require.True(t, ok, "snapshot change must be an object, got %T in %s", entry, raw)
		snap.Changes = append(snap.Changes, change)
	}
	require.NotEmpty(t, snap.ID, "snapshot must carry an id: %s", raw)
	require.NotEmpty(t, snap.Changes, "snapshot must carry changes: %s", raw)
	return snap
}

// primaryChangeID returns the model-facing handle for one snapshot change.
func primaryChangeID(t *testing.T, change map[string]any, raw string) string {
	t.Helper()
	for _, key := range []string{"id", "change_id"} {
		if id, ok := change[key].(string); ok && strings.TrimSpace(id) != "" {
			return strings.TrimSpace(id)
		}
	}
	t.Fatalf("snapshot change carries no id: %v in %s", change, raw)
	return ""
}

// primaryChangePath returns the repository-relative path of one snapshot change.
func primaryChangePath(t *testing.T, repo string, change map[string]any, raw string) string {
	t.Helper()
	for _, key := range []string{"path", "file", "name"} {
		value, ok := change[key].(string)
		if !ok || strings.TrimSpace(value) == "" {
			continue
		}
		p := filepath.Clean(strings.TrimSpace(value))
		if filepath.IsAbs(p) {
			if rel, err := filepath.Rel(repo, p); err == nil {
				p = rel
			}
		}
		return filepath.ToSlash(strings.TrimPrefix(filepath.ToSlash(p), "./"))
	}
	t.Fatalf("snapshot change carries no path: %v in %s", change, raw)
	return ""
}

// primaryCallError calls a tool and returns the MCP error state (never fails on
// a refusal), so the test can assert that a forbidden operation was denied.
func primaryCallError(t *testing.T, cs *mcp.ClientSession, name string, args map[string]any) bool {
	t.Helper()
	res, err := cs.CallTool(t.Context(), &mcp.CallToolParams{Name: name, Arguments: args})
	require.NoError(t, err, "%s transport call must not fail", name)
	return res.IsError
}

// primaryRequireRefusal asserts that the host refused an action at one specific
// stage: the expected HTTP status plus a distinctive part of that stage's
// message. It keeps a generic 4xx (for example an invalid operation name) from
// passing as a policy denial.
func primaryRequireRefusal(t *testing.T, status int, decoded map[string]any, wantStatus int, wantError string) {
	t.Helper()
	require.Equal(t, wantStatus, status, "host refusal status for %v", decoded)
	require.False(t, boolField(decoded, "ok"), "a refused action must not report ok: %v", decoded)
	errText := stringField(decoded, "error")
	require.Contains(t, errText, wantError, "refusal must come from the expected stage: %v", decoded)
}

// primaryCommitCount reports how many commits the disposable repository has, so
// refusal and replay assertions can prove that history did not move.
func primaryCommitCount(t *testing.T, repo string) int {
	t.Helper()
	out := primaryGit(t, repo, "rev-list", "--count", "HEAD")
	n, err := strconv.Atoi(strings.TrimSpace(out))
	require.NoError(t, err, "commit count output: %q", out)
	return n
}

// primaryPostShip posts one raw ship action with a session token and returns the
// decoded response plus status code.
func primaryPostShip(t *testing.T, token string, payload map[string]any) (int, map[string]any) {
	t.Helper()
	client, err := hostipc.LoadClient("")
	require.NoError(t, err)
	raw, err := json.Marshal(payload)
	require.NoError(t, err)
	body, status, err := client.WithToken(token).Post(t.Context(), "/v1/ship", raw)
	require.NoError(t, err)
	var decoded map[string]any
	require.NoError(t, json.Unmarshal(body, &decoded), "host ship body: %s", body)
	return status, decoded
}

// TestPrimaryIntegrationChatGitGroupsThenFeasibilityQuestion is the full
// two-turn regression: grouped local commits under a clear request, then a
// read-only answer turn with every mutation path closed.
func TestPrimaryIntegrationChatGitGroupsThenFeasibilityQuestion(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	ctx := t.Context()

	// One throwaway commit identity and an isolated (empty) global config. These
	// apply to the test's own git invocations and to the real host commit
	// operations, which run in this process and inherit the environment.
	globalCfg := filepath.Join(t.TempDir(), "gitconfig")
	require.NoError(t, os.WriteFile(globalCfg, nil, 0o600))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", globalCfg)
	t.Setenv("GIT_AUTHOR_NAME", "t")
	t.Setenv("GIT_AUTHOR_EMAIL", "t@t")
	t.Setenv("GIT_COMMITTER_NAME", "t")
	t.Setenv("GIT_COMMITTER_EMAIL", "t@t")

	// Disposable repository: one untouched file plus two independent changes,
	// each paired with its own test file.
	repo := t.TempDir()
	primaryGit(t, repo, "init", "-b", "main")
	// Windows checkouts must never rewrite the byte content that is committed.
	primaryGit(t, repo, "config", "user.name", "t")
	primaryGit(t, repo, "config", "user.email", "t@t")
	primaryGit(t, repo, "config", "core.autocrlf", "false")
	primaryGit(t, repo, "config", "core.safecrlf", "false")
	primaryGit(t, repo, "config", "commit.gpgsign", "false")
	primaryWrite(t, repo, "README.md", "keep me\n")
	primaryGit(t, repo, "add", "-A")
	primaryGit(t, repo, "commit", "-m", "chore: init")

	alphaSource := "package alpha\n\nfunc Alpha() string { return \"alpha\" }\n"
	alphaTest := "package alpha\n\n// test for Alpha\n"
	betaSource := "package beta\n\nfunc Beta() string { return \"beta\" }\n"
	betaTest := "package beta\n\n// test for Beta\n"
	primaryWrite(t, repo, "alpha.go", alphaSource)
	primaryWrite(t, repo, "alpha_test.go", alphaTest)
	primaryWrite(t, repo, "beta.go", betaSource)
	primaryWrite(t, repo, "beta_test.go", betaTest)

	// Temporary canvas store: project -> board -> full-access general chat.
	canvasDir := t.TempDir()
	t.Setenv("FABRIK_CANVAS_DIR", canvasDir)
	t.Setenv("FABRIK_CANVAS_FAKE", "")
	canvasstore.ResetSharedPoolForTest()
	t.Cleanup(canvasstore.ResetSharedPoolForTest)

	project, err := canvasstore.CreateProject(ctx, "Primary integration", repo)
	require.NoError(t, err)
	board, err := canvasstore.CreateBoard(ctx, project.ID, "Primary board")
	require.NoError(t, err)
	sess, err := canvasstore.CreateACPSessionWithOptions(ctx, board.ID, "opencode", "test", "[]",
		canvasstore.CreateACPSessionOptions{Agent: "general", AccessMode: canvasstore.AccessModeFull})
	require.NoError(t, err)

	// Real host control plane over hostipc, in the temporary canvas dir.
	handlers := canvasapi.NewHostDispatchHandler(canvasapi.HostDispatchDeps{})
	host, err := hostipc.NewServer(canvasDir, &handlers)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, host.Close()) })
	token := host.MintSession(sess.ID, board.ID)
	t.Setenv("FABRIK_HOST_TOKEN", token)

	// Turn 1: the exact original request, granted an agent turn with Git write.
	msg, err := canvasstore.AppendChatMessage(ctx, sess.ID, "user", primaryGitRequest, "", "")
	require.NoError(t, err)
	turn1 := "turn-primary-1"
	require.NoError(t, canvasstore.BeginChatPolicy(ctx, sess.ID, turn1, msg.ID, "tools"))
	require.NoError(t, canvasstore.BeginAgentTurn(ctx, sess.ID, turn1, msg.ID, true))

	cfg := SessionConfig{
		RawTools: "chat", Cwd: repo, RepoPath: repo,
		SessionID: sess.ID, BoardID: board.ID, TurnID: turn1, HostToken: token,
	}
	cs := connectTestClient(t, NewServerWithConfig(cfg))

	// Discovery exposes both virtual Git tools on the write turn.
	found := callSessionTool(t, cs, "fabrik_search", map[string]any{"query": "git"})
	require.Contains(t, found, "git_inspect")
	require.Contains(t, found, "git_commit")

	// Inspect the active checkout through the real host dispatch.
	snapRaw := callSessionTool(t, cs, "fabrik_call", map[string]any{
		"tool": "git_inspect", "arguments": map[string]any{},
	})
	snap := primaryParseSnapshot(t, snapRaw)

	pathIDs := map[string]string{}
	for _, change := range snap.Changes {
		path := primaryChangePath(t, repo, change, snapRaw)
		pathIDs[path] = primaryChangeID(t, change, snapRaw)
	}
	changeIDFor := func(path string) string {
		id, ok := pathIDs[path]
		require.True(t, ok, "snapshot is missing change for %s (changes: %v)", path, pathIDs)
		return id
	}

	commitArgs := map[string]any{
		"snapshot_id": snap.ID,
		"groups": []map[string]any{
			{"subject": "feat: add alpha module", "ids": []string{changeIDFor("alpha.go"), changeIDFor("alpha_test.go")}},
			{"subject": "feat: add beta module", "ids": []string{changeIDFor("beta.go"), changeIDFor("beta_test.go")}},
		},
		// Evidence is the exact current user request, not a paraphrase.
		"evidence": primaryGitRequest,
	}
	commitRaw := callSessionTool(t, cs, "fabrik_call", map[string]any{
		"tool": "git_commit", "arguments": commitArgs,
	})
	require.NotContains(t, commitRaw, `"ok":false`, "git_commit reported a failure: %s", commitRaw)

	// Two ordered commits on top of the untouched initial commit.
	subjects := strings.Split(primaryGit(t, repo, "log", "--format=%s", "-3"), "\n")
	require.Equal(t,
		[]string{"feat: add beta module", "feat: add alpha module", "chore: init"},
		subjects, "commits must follow the proposed group order")

	// Each commit contains exactly the files of its group.
	betaFiles := strings.Fields(primaryGit(t, repo, "show", "--pretty=format:", "--name-only", "HEAD"))
	require.ElementsMatch(t, []string{"beta.go", "beta_test.go"}, betaFiles,
		"second commit must contain only the beta group")
	alphaFiles := strings.Fields(primaryGit(t, repo, "show", "--pretty=format:", "--name-only", "HEAD~1"))
	require.ElementsMatch(t, []string{"alpha.go", "alpha_test.go"}, alphaFiles,
		"first commit must contain only the alpha group")

	// Actual file contents match what was committed, and the tree is clean.
	assert.Equal(t, strings.TrimSpace(alphaSource), primaryGit(t, repo, "show", "HEAD~1:alpha.go"))
	assert.Equal(t, strings.TrimSpace(betaSource), primaryGit(t, repo, "show", "HEAD:beta.go"))
	assert.Empty(t, primaryGit(t, repo, "status", "--porcelain"), "working tree must be clean after the commits")

	// Unrelated source was not touched by the grouped operation.
	readme, err := os.ReadFile(filepath.Join(repo, "README.md"))
	require.NoError(t, err)
	assert.Equal(t, "keep me\n", string(readme), "unrelated source must stay unchanged")

	// A retried copy of the successful request replays the recorded result
	// instead of running the grouped commits a second time.
	status, decoded := primaryPostShip(t, token, map[string]any{
		"action": "chat_action", "operation": "git_commit", "turn_id": turn1,
		"snapshot_id": snap.ID, "groups": commitArgs["groups"], "evidence": primaryGitRequest,
	})
	require.Equal(t, http.StatusOK, status, "a retried commit must replay: %v", decoded)
	require.True(t, boolField(decoded, "ok"), "retried commit response: %v", decoded)
	require.True(t, boolField(decoded, "replayed"), "a retried commit must be marked as a replay: %v", decoded)
	require.Equal(t, 3, primaryCommitCount(t, repo), "a retried commit must not create another commit")

	// Turn 1 is complete; its finished turn id can no longer authorize anything.
	require.NoError(t, canvasstore.EndChatPolicy(ctx, sess.ID, turn1))
	staleTurnStatus, staleTurnBody := primaryPostShip(t, token, map[string]any{
		"action": "chat_action", "operation": "git_commit", "turn_id": turn1,
		"snapshot_id": snap.ID, "groups": commitArgs["groups"], "evidence": primaryGitRequest,
	})
	primaryRequireRefusal(t, staleTurnStatus, staleTurnBody, http.StatusConflict, "no longer active")

	// Turn 2: the exact feasibility question, but with FULL Git access and a
	// fresh dirty change. This is the hardest case: the commit operation is
	// offered on the turn, so only the current user words can refuse it.
	gammaSource := "package gamma\n\nfunc Gamma() string { return \"gamma\" }\n"
	primaryWrite(t, repo, "gamma.go", gammaSource)
	msg2, err := canvasstore.AppendChatMessage(ctx, sess.ID, "user", primaryFlutterRequest, "", "")
	require.NoError(t, err)
	turn2 := "turn-primary-2"
	require.NoError(t, canvasstore.BeginChatPolicy(ctx, sess.ID, turn2, msg2.ID, "tools"))
	require.NoError(t, canvasstore.BeginAgentTurn(ctx, sess.ID, turn2, msg2.ID, true))

	cfg2 := cfg
	cfg2.TurnID = turn2
	cs2 := connectTestClient(t, NewServerWithConfig(cfg2))

	fullAccessFound := callSessionTool(t, cs2, "fabrik_search", map[string]any{"query": "git"})
	require.Contains(t, fullAccessFound, "git_commit",
		"a full-access turn still offers the commit operation")

	snap2Raw := callSessionTool(t, cs2, "fabrik_call", map[string]any{
		"tool": "git_inspect", "arguments": map[string]any{},
	})
	snap2 := primaryParseSnapshot(t, snap2Raw)
	require.NotEqual(t, snap.ID, snap2.ID, "the new dirty change must produce a fresh snapshot")
	ids2 := map[string]string{}
	for _, change := range snap2.Changes {
		ids2[primaryChangePath(t, repo, change, snap2Raw)] = primaryChangeID(t, change, snap2Raw)
	}
	require.Contains(t, ids2, "gamma.go", "the live snapshot must include the new dirty change")

	gammaCommitArgs := map[string]any{
		"snapshot_id": snap2.ID,
		"groups": []map[string]any{
			{"subject": "feat: add gamma module", "ids": []string{ids2["gamma.go"]}},
		},
		// Evidence is the exact current user quote, so only intent can deny.
		"evidence": primaryFlutterRequest,
	}

	// The MCP surface refuses the call even though discovery offers it.
	require.True(t,
		primaryCallError(t, cs2, "fabrik_call", map[string]any{
			"tool": "git_commit", "arguments": gammaCommitArgs,
		}),
		"git_commit must be refused on a full-access feasibility question")

	// The raw host proves the exact denial stage: a valid operation with a live
	// snapshot and current words, refused by intent rather than by parsing.
	status, decoded = primaryPostShip(t, token, map[string]any{
		"action": "chat_action", "operation": "git_commit", "turn_id": turn2,
		"snapshot_id": snap2.ID, "groups": gammaCommitArgs["groups"],
		"evidence": primaryFlutterRequest,
	})
	primaryRequireRefusal(t, status, decoded, http.StatusForbidden,
		`does not authorize "git_commit"`)

	// implement and local_build would pass this turn's ceiling, so they only
	// fail at the same intent stage: valid names, current evidence, valid target.
	status, decoded = primaryPostShip(t, token, map[string]any{
		"action": "chat_action", "operation": "implement", "turn_id": turn2,
		"evidence": primaryFlutterRequest, "target": "web build support",
	})
	primaryRequireRefusal(t, status, decoded, http.StatusForbidden,
		`does not authorize "implement"`)

	status, decoded = primaryPostShip(t, token, map[string]any{
		"action": "chat_action", "operation": "local_build", "turn_id": turn2,
		"evidence": primaryFlutterRequest, "target": "go build ./...",
	})
	primaryRequireRefusal(t, status, decoded, http.StatusForbidden,
		`does not authorize "local_build"`)

	// No refusal committed anything: the new change is still dirty.
	require.Equal(t, 3, primaryCommitCount(t, repo), "refused feasibility actions must not commit")
	require.Contains(t, filepath.ToSlash(primaryGit(t, repo, "status", "--porcelain")), "gamma.go",
		"the refused change must stay uncommitted")

	// A turn without the Git-write grant refuses the commit by grant, not intent.
	msg3, err := canvasstore.AppendChatMessage(ctx, sess.ID, "user", primaryGitRequest, "", "")
	require.NoError(t, err)
	turn3 := "turn-primary-3"
	require.NoError(t, canvasstore.BeginChatPolicy(ctx, sess.ID, turn3, msg3.ID, "tools"))
	require.NoError(t, canvasstore.BeginAgentTurn(ctx, sess.ID, turn3, msg3.ID, false))

	cfg3 := cfg
	cfg3.TurnID = turn3
	cs3 := connectTestClient(t, NewServerWithConfig(cfg3))

	// Without the grant the model does not even discover the commit operation.
	noGrantFound := callSessionTool(t, cs3, "fabrik_search", map[string]any{"query": "git"})
	require.NotContains(t, noGrantFound, "git_commit",
		"a turn without Git writes must not offer the commit operation")
	require.True(t,
		primaryCallError(t, cs3, "fabrik_call", map[string]any{
			"tool": "git_commit", "arguments": gammaCommitArgs,
		}),
		"git_commit must be refused without the Git-write grant")

	status, decoded = primaryPostShip(t, token, map[string]any{
		"action": "chat_action", "operation": "git_commit", "turn_id": turn3,
		"snapshot_id": snap2.ID, "groups": gammaCommitArgs["groups"],
		"evidence": primaryGitRequest,
	})
	primaryRequireRefusal(t, status, decoded, http.StatusForbidden,
		"Git writes are disabled for this turn")
	require.Equal(t, 3, primaryCommitCount(t, repo), "a missing grant must not create a commit")

	// A stale snapshot on an otherwise authorized turn is refused by the host
	// before the first group runs.
	primaryWrite(t, repo, "delta.go", "package delta\n")
	msg4, err := canvasstore.AppendChatMessage(ctx, sess.ID, "user", primaryGitRequest, "", "")
	require.NoError(t, err)
	turn4 := "turn-primary-4"
	require.NoError(t, canvasstore.BeginChatPolicy(ctx, sess.ID, turn4, msg4.ID, "tools"))
	require.NoError(t, canvasstore.BeginAgentTurn(ctx, sess.ID, turn4, msg4.ID, true))

	status, decoded = primaryPostShip(t, token, map[string]any{
		"action": "chat_action", "operation": "git_commit", "turn_id": turn4,
		"snapshot_id": snap2.ID, "groups": gammaCommitArgs["groups"],
		"evidence": primaryGitRequest,
	})
	primaryRequireRefusal(t, status, decoded, http.StatusConflict,
		"checkout changed since it was inspected")

	require.Equal(t, 3, primaryCommitCount(t, repo), "a stale snapshot must not create a commit")

	// The stale refusal did not burn turn 4's commit slot: re-inspecting in the
	// same live turn and committing with the real snapshot id still succeeds.
	cfg4 := cfg
	cfg4.TurnID = turn4
	cs4 := connectTestClient(t, NewServerWithConfig(cfg4))
	freshRaw := callSessionTool(t, cs4, "fabrik_call", map[string]any{
		"tool": "git_inspect", "arguments": map[string]any{},
	})
	fresh := primaryParseSnapshot(t, freshRaw)
	freshIDs := make([]string, 0, len(fresh.Changes))
	for _, change := range fresh.Changes {
		freshIDs = append(freshIDs, primaryChangeID(t, change, freshRaw))
	}
	require.NotEmpty(t, freshIDs)
	turn4CommitRaw := callSessionTool(t, cs4, "fabrik_call", map[string]any{
		"tool": "git_commit",
		"arguments": map[string]any{
			"snapshot_id": fresh.ID,
			"groups":      []map[string]any{{"subject": "feat: add gamma and delta modules", "ids": freshIDs}},
			"evidence":    primaryGitRequest,
		},
	})
	require.NotContains(t, turn4CommitRaw, `"ok":false`, "turn 4 commit after re-inspect failed: %s", turn4CommitRaw)
	require.Equal(t, 4, primaryCommitCount(t, repo), "re-inspected commit in the same turn must succeed")
	committed := strings.Fields(primaryGit(t, repo, "show", "--pretty=format:", "--name-only", "HEAD"))
	require.ElementsMatch(t, []string{"gamma.go", "delta.go"}, committed)
	require.NoError(t, canvasstore.EndChatPolicy(ctx, sess.ID, turn4))
}
