package scheduler

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/flowcatalog"
	"github.com/ur-wesley/fabrik/cli/internal/issuestore"
)

func TestTopoSortDetectsCycle(t *testing.T) {
	def := flowcatalog.PresetDefinition{
		Nodes: []flowcatalog.PresetNode{{ID: "a"}, {ID: "b"}},
		Edges: []flowcatalog.PresetEdge{
			{From: "a", To: "b"},
			{From: "b", To: "a"},
		},
	}
	_, err := topoSort(def)
	require.Error(t, err)
}

func TestCompileSubagentPrompt(t *testing.T) {
	p, err := CompileSubagentPrompt("subagent.builder", []string{"tdd"}, nil, "fix bug")
	require.NoError(t, err)
	require.Contains(t, p, "Builder")
	require.Contains(t, p, "tdd")
}

func TestWorkflowSandboxRequiresGUI(t *testing.T) {
	var def flowcatalog.PresetDefinition
	for _, p := range flowcatalog.BuiltinPresets() {
		if p.Slug == "sandbox-ci-verify" {
			def = p
			break
		}
	}
	require.NotEmpty(t, def.Slug)
	engine := &WorkflowEngine{Pool: NewParallelPool(2)}
	err := engine.Run(context.Background(), def, WorkflowRunOptions{RunID: "wr-test", RepoPath: "."})
	require.Error(t, err)
	require.Contains(t, err.Error(), "GUI")
}

func TestTopoSortAllowsFailRetryLoop(t *testing.T) {
	var def flowcatalog.PresetDefinition
	for _, p := range flowcatalog.BuiltinPresets() {
		if p.Slug == "ai-tdd-auto-heal" {
			def = p
			break
		}
	}
	require.NotEmpty(t, def.Slug)
	order, err := topoSort(def)
	require.NoError(t, err)
	require.Len(t, order, len(def.Nodes))
}

func TestDetectRepoGateCommands(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/test\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "package.json"),
		[]byte(`{"scripts":{"test":"bun test","lint":"oxlint","build":"vite build"}}`), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "bun.lock"), []byte(""), 0o644))

	cmds := DetectRepoGateCommands(dir, "full")
	require.Contains(t, cmds, "go test ./...")
	require.Contains(t, cmds, "go vet ./...")
	require.Contains(t, cmds, "go build ./...")
	require.Contains(t, cmds, "bun test")
	require.Contains(t, cmds, "bun run lint")
	require.Contains(t, cmds, "bun run build")

	fast := DetectRepoGateCommands(dir, "fast")
	require.Contains(t, fast, "go test ./...")
	require.NotContains(t, fast, "go build ./...")
}

func TestRunGitHygieneCheckDetectsConflictMarker(t *testing.T) {
	dir := t.TempDir()
	ctx := context.Background()
	runGit := func(args ...string) {
		cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
		out, err := cmd.CombinedOutput()
		require.NoError(t, err, string(out))
	}
	runGit("init")
	runGit("config", "user.email", "test@example.com")
	runGit("config", "user.name", "Test")
	require.NoError(t, os.WriteFile(filepath.Join(dir, "ok.txt"), []byte("hello\n"), 0o644))
	runGit("add", "ok.txt")
	runGit("commit", "-m", "init")

	hygieneNode := flowcatalog.PresetNode{ID: "n_h", Kind: "control.quality_gate"}
	_, port, err := RunGitHygieneCheck(context.Background(), dir, hygieneNode)
	require.NoError(t, err)
	require.Equal(t, "pass", port)

	require.NoError(t, os.WriteFile(filepath.Join(dir, "bad.txt"),
		[]byte("<<<<<<< HEAD\na\n=======\nb\n>>>>>>> main\n"), 0o644))
	out, port, err := RunGitHygieneCheck(context.Background(), dir, hygieneNode)
	require.Error(t, err)
	require.Equal(t, "fail", port)
	require.Contains(t, out.Stderr, "conflict marker")
}

func TestWorkflowConditionalRoutingAndNotify(t *testing.T) {
	var notified []WorkflowNotifyEvent
	def := flowcatalog.PresetDefinition{
		Slug: "cond-test",
		Nodes: []flowcatalog.PresetNode{
			{ID: "t", Kind: "trigger.manual", Title: "Start"},
			{ID: "c", Kind: "control.condition", Title: "Check", Config: map[string]any{
				"field": "trigger.issue", "op": "contains", "value": "fab-1",
			}},
			{ID: "ok", Kind: "connector.notify", Title: "True Branch", Config: map[string]any{"title": "Matched"}},
			{ID: "no", Kind: "connector.notify", Title: "False Branch", Config: map[string]any{"title": "Missed"}},
		},
		Edges: []flowcatalog.PresetEdge{
			{ID: "e1", From: "t", FromPort: "out", To: "c", ToPort: "in"},
			{ID: "e2", From: "c", FromPort: "true", To: "ok", ToPort: "in"},
			{ID: "e3", From: "c", FromPort: "false", To: "no", ToPort: "in"},
		},
	}
	engine := &WorkflowEngine{
		Pool: NewParallelPool(2),
		Notify: func(_ context.Context, ev WorkflowNotifyEvent) {
			notified = append(notified, ev)
		},
	}
	err := engine.Run(context.Background(), def, WorkflowRunOptions{RunID: "wr-1", RepoPath: ".", IssueID: "fab-1"})
	require.NoError(t, err)
	require.Len(t, notified, 1)
	require.Equal(t, "Matched", notified[0].Title)
}

func TestWorkflowBoundedRetryLoopHealsOnSecondAttempt(t *testing.T) {
	dir := t.TempDir()
	ctx := context.Background()
	marker := filepath.Join(dir, "healed.txt")
	var diagCalls atomic.Int32
	def := flowcatalog.PresetDefinition{
		Slug: "heal-test",
		Nodes: []flowcatalog.PresetNode{
			{ID: "t", Kind: "trigger.manual", Title: "Start"},
			{ID: "b", Kind: "subagent.builder", Title: "Build", Config: map[string]any{"dry_run": true}},
			{ID: "g", Kind: "control.quality_gate", Title: "Gate", Config: map[string]any{
				"commands":    []any{"test -f " + filepath.ToSlash(marker)},
				"max_retries": 2,
			}},
			{ID: "d", Kind: "subagent.explore", Title: "Diagnose"},
			{ID: "n", Kind: "connector.notify", Title: "Done"},
		},
		Edges: []flowcatalog.PresetEdge{
			{ID: "e1", From: "t", FromPort: "out", To: "b", ToPort: "in"},
			{ID: "e2", From: "b", FromPort: "out", To: "g", ToPort: "in"},
			{ID: "e3", From: "g", FromPort: "pass", To: "n", ToPort: "in"},
			{ID: "e4", From: "g", FromPort: "fail", To: "d", ToPort: "in"},
			{ID: "e5", From: "d", FromPort: "out", To: "b", ToPort: "in"},
		},
	}
	// On Windows `test -f` may not exist, so use `go version` vs missing file
	// via Go-written file check using `connector.app_cli`?
	// Better: use `go test`? Wait - let's use a cross-platform command:
	// `go env GOROOT` always passes, or create marker in SubagentRunner!
	// Let's use `git -C <dir> rev-parse --verify HEAD`? Even simpler:
	// `go run` or check a file with powershell/sh?
	// Let's replace command with cross-platform `git -C <dir> status`
	// or `fabrik`? Wait: `runCondition` or `SubagentRunner`!
	// Let's use `git -C <dir> rev-parse --verify HEAD` which fails before
	// commit and passes after Diagnose writes + commits? No, simpler:
	// use `gofmt -l <dir>` or `git -C <dir> diff --exit-code`!
	// Wait: `git -C <dir> diff --exit-code` exits 1 when a file is modified
	// and 0 after `Diagnose` restores it! Let's test with `go`? Actually
	// `connectors.RunShell` runs `sh` or `powershell`, or single-binary
	// commands. Let's use `git` which is installed everywhere!
	runGit := func(args ...string) {
		cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
		require.NoError(t, cmd.Run())
	}
	runGit("init")
	runGit("config", "user.email", "t@example.com")
	runGit("config", "user.name", "T")
	require.NoError(t, os.WriteFile(filepath.Join(dir, "f.txt"), []byte("clean\n"), 0o644))
	runGit("add", "f.txt")
	runGit("commit", "-m", "init")
	// Dirty the file so initial gate fails (`git diff --exit-code` exits 1)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "f.txt"), []byte("broken\n"), 0o644))

	def.Nodes[2].Config["commands"] = []any{"git diff --exit-code"}
	var passed bool
	engine := &WorkflowEngine{
		Pool: NewParallelPool(2),
		SubagentRunner: func(_ context.Context, req SubagentRunRequest) (StepOutput, error) {
			if req.Node.ID == "d" {
				diagCalls.Add(1)
				require.NoError(t, os.WriteFile(filepath.Join(dir, "f.txt"), []byte("clean\n"), 0o644))
			}
			return StepOutput{Status: StepStatusPassed, Stdout: "ok"}, nil
		},
		Notify: func(_ context.Context, _ WorkflowNotifyEvent) {
			passed = true
		},
	}
	err := engine.Run(context.Background(), def, WorkflowRunOptions{RunID: "wr-heal", RepoPath: dir})
	require.NoError(t, err)
	require.Equal(t, int32(1), diagCalls.Load())
	require.True(t, passed)
}

func TestTriggerIssueReadyAutoPicksTopReadyIssue(t *testing.T) {
	dir := t.TempDir()
	ctx := context.Background()
	db, err := issuestore.Open(ctx, dir)
	require.NoError(t, err)
	iss, err := db.Create(ctx, issuestore.CreateInput{Title: "First ready task", Kind: "task"})
	require.NoError(t, err)
	require.NoError(t, db.Close())

	def := flowcatalog.PresetDefinition{
		Slug: "auto-issue-test",
		Nodes: []flowcatalog.PresetNode{
			{ID: "t", Kind: "trigger.issue_ready", Title: "Ready Issue"},
			{ID: "c", Kind: "fabrik.issue_ops", Title: "Claim", Config: map[string]any{"op": "claim"}},
		},
		Edges: []flowcatalog.PresetEdge{
			{ID: "e1", From: "t", FromPort: "out", To: "c", ToPort: "in"},
		},
	}

	engine := &WorkflowEngine{Pool: NewParallelPool(2)}
	require.NoError(t, engine.Run(ctx, def, WorkflowRunOptions{RunID: "wr-auto-issue", RepoPath: dir}))

	db2, err := issuestore.Open(ctx, dir)
	require.NoError(t, err)
	defer closeQuiet(db2)
	updated, err := db2.Get(ctx, iss.ID)
	require.NoError(t, err)
	require.Equal(t, "active", updated.Status)
}

func TestDetectRepoGateCommandsIncludesGuiModule(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "cli"), 0o755))
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "gui"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "cli", "go.mod"), []byte("module example.com/cli\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "gui", "go.mod"), []byte("module example.com/gui\n"), 0o644))

	cmds := DetectRepoGateCommands(dir, "lint")
	require.Contains(t, cmds, "cd cli && go vet ./...")
	require.Contains(t, cmds, "cd gui && go vet ./...")
}

func TestForEachIssueIterateMode(t *testing.T) {
	dir := t.TempDir()
	ctx := context.Background()
	db, err := issuestore.Open(ctx, dir)
	require.NoError(t, err)
	i1, err := db.Create(ctx, issuestore.CreateInput{Title: "Task 1", Kind: "task"})
	require.NoError(t, err)
	i2, err := db.Create(ctx, issuestore.CreateInput{Title: "Task 2", Kind: "task"})
	require.NoError(t, err)
	require.NoError(t, db.Close())

	def := flowcatalog.PresetDefinition{
		Slug:  "foreach-iter-test",
		Title: "Foreach Iter",
		Nodes: []flowcatalog.PresetNode{
			{ID: "t", Kind: "trigger.manual", Title: "Start"},
			{ID: "fe", Kind: "control.foreach_issue", Title: "Each Task", Config: map[string]any{
				"mode": "iterate", "kind": "task",
			}},
			{ID: "c", Kind: "fabrik.issue_ops", Title: "Claim", Config: map[string]any{"op": "claim"}},
		},
		Edges: []flowcatalog.PresetEdge{
			{ID: "e1", From: "t", FromPort: "out", To: "fe", ToPort: "in"},
			{ID: "e2", From: "fe", FromPort: "out", To: "c", ToPort: "in"},
		},
	}

	engine := &WorkflowEngine{Pool: NewParallelPool(2)}
	require.NoError(t, engine.Run(ctx, def, WorkflowRunOptions{RunID: "wr-fe", RepoPath: dir}))

	db2, err := issuestore.Open(ctx, dir)
	require.NoError(t, err)
	defer closeQuiet(db2)
	g1, err := db2.Get(ctx, i1.ID)
	require.NoError(t, err)
	g2, err := db2.Get(ctx, i2.ID)
	require.NoError(t, err)
	require.Equal(t, "active", g1.Status)
	require.Equal(t, "active", g2.Status)
}

func TestWorkflowEngineExecutesParallelFanOutBatch(t *testing.T) {
	dir := t.TempDir()
	ctx := context.Background()

	def := flowcatalog.PresetDefinition{
		ID:    "flow-par",
		Slug:  "flow-par",
		Title: "Parallel Fan-Out",
		Nodes: []flowcatalog.PresetNode{
			{ID: "t", Kind: "trigger.manual", Title: "Start"},
			{ID: "a", Kind: "subagent.explore", Title: "Scout A"},
			{ID: "b", Kind: "subagent.researcher", Title: "Scout B"},
		},
		Edges: []flowcatalog.PresetEdge{
			{ID: "e1", From: "t", FromPort: "out", To: "a", ToPort: "in"},
			{ID: "e2", From: "t", FromPort: "out", To: "b", ToPort: "in"},
		},
	}

	var ranA, ranB atomic.Bool
	engine := &WorkflowEngine{
		Pool: NewParallelPool(2),
		Emit: func(ev WorkflowEvent) {
			if ev.Status == "passed" && ev.NodeID == "a" {
				ranA.Store(true)
			}
			if ev.Status == "passed" && ev.NodeID == "b" {
				ranB.Store(true)
			}
		},
	}
	require.NoError(t, engine.Run(ctx, def, WorkflowRunOptions{RunID: "wr-par", RepoPath: dir, DryRun: true}))
	require.True(t, ranA.Load(), "parallel node a should pass")
	require.True(t, ranB.Load(), "parallel node b should pass")
}
