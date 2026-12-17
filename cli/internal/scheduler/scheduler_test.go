package scheduler

import (
	"context"
	"fmt"
	"os"
	osexec "os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/issuestore"
	"github.com/ur-wesley/fabrik/cli/internal/memory"
)

func useTempCanvas(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("FABRIK_CANVAS_DIR", dir)
	memDir := t.TempDir()
	t.Setenv("FABRIK_MEMORY_DIR", memDir)
	canvasstore.ResetSharedPoolForTest()
	t.Cleanup(canvasstore.ResetSharedPoolForTest)
}

func setupBoard(t *testing.T, ctx context.Context) (string, canvasstore.Board) {
	t.Helper()
	p, err := canvasstore.CreateProject(ctx, "Sched", "")
	require.NoError(t, err)
	b, err := canvasstore.CreateBoard(ctx, p.ID, "Sched Board")
	require.NoError(t, err)
	return p.ID, b
}

// --- Parallel pool ---------------------------------------------------------

func TestParallelPoolConcurrency(t *testing.T) {
	p := NewParallelPool(2)
	assert.Equal(t, 2, p.Concurrency())
	ctx := context.Background()

	var cur, maxSeen atomic.Int32
	var mu sync.Mutex
	seen := map[int]bool{}
	for i := 0; i < 6; i++ {
		require.NoError(t, p.Submit(ctx, "discuss", func(_ context.Context) error {
			c := cur.Add(1)
			for {
				m := maxSeen.Load()
				if c <= m || maxSeen.CompareAndSwap(m, c) {
					break
				}
			}
			time.Sleep(20 * time.Millisecond)
			cur.Add(-1)
			mu.Lock()
			seen[i] = true
			mu.Unlock()
			return nil
		}))
	}
	errs := p.Wait()
	require.Empty(t, errs)
	mu.Lock()
	require.Len(t, seen, 6)
	mu.Unlock()
	require.LessOrEqual(t, int(maxSeen.Load()), 2, "pool must cap concurrency")
	require.LessOrEqual(t, p.MaxSeen(), 2)
}

func TestParallelPoolRejectsSequential(t *testing.T) {
	p := NewParallelPool(2)
	ctx := context.Background()
	require.Error(t, p.Submit(ctx, "build", func(_ context.Context) error { return nil }))
	require.Error(t, p.Submit(ctx, "verify", func(_ context.Context) error { return nil }))
	require.NoError(t, p.Submit(ctx, "thread", func(_ context.Context) error { return nil }))
	require.NoError(t, p.Submit(ctx, "improve", func(_ context.Context) error { return nil }))
	require.NoError(t, p.Submit(ctx, "drop-triage", func(_ context.Context) error { return nil }))
	require.Empty(t, p.Wait())
}

func TestParallelPoolCollectsErrors(t *testing.T) {
	p := NewParallelPool(4)
	ctx := context.Background()
	require.NoError(t, p.Submit(ctx, "discuss", func(_ context.Context) error { return fmt.Errorf("boom") }))
	require.NoError(t, p.Submit(ctx, "thread", func(_ context.Context) error { return nil }))
	errs := p.Wait()
	require.Len(t, errs, 1)
}

// --- Sequential queue ------------------------------------------------------

func initIssueRepo(t *testing.T) string {
	t.Helper()
	repo := t.TempDir()
	ctx := context.Background()
	st, err := issuestore.Open(ctx, repo)
	require.NoError(t, err)
	created, err := st.Create(ctx, issuestore.CreateInput{Title: "Build me", Body: "body", Kind: "task"})
	require.NoError(t, err)
	require.NotEmpty(t, created.ID)
	closeQuiet(st)
	// Keep repo path; return repo + issue id via lookup.
	issues, err := func() ([]issuestore.Issue, error) {
		s2, serr := issuestore.Open(ctx, repo)
		if serr != nil {
			return nil, serr
		}
		defer closeQuiet(s2)
		return s2.List(ctx, "")
	}()
	require.NoError(t, err)
	require.NotEmpty(t, issues)
	return repo
}

func TestSequentialQueueFIFOAndClaim(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()
	_, b := setupBoard(t, ctx)
	repo := initIssueRepo(t)

	// Resolve issue id.
	st, err := issuestore.Open(ctx, repo)
	require.NoError(t, err)
	list, err := st.List(ctx, "")
	require.NoError(t, err)
	require.NotEmpty(t, list)
	issueID := list[0].ID
	closeQuiet(st)

	th, err := canvasstore.CreateThought(ctx, b.ID, canvasstore.ThoughtInput{Kind: "task", Title: "T"})
	require.NoError(t, err)

	var order []string
	var mu sync.Mutex
	exec := func(_ context.Context, job canvasstore.QueueJob) (string, string, error) {
		mu.Lock()
		order = append(order, job.ID)
		mu.Unlock()
		time.Sleep(10 * time.Millisecond)
		return "log-" + job.ID, "diff-" + job.ID, nil
	}
	var events []QueueEvent
	q := NewSequentialQueue(func(ev QueueEvent) { events = append(events, ev) }, exec)

	j1, err := Enqueue(ctx, b.ID, canvasstore.QueueJobInput{RepoPath: repo, ThoughtID: th.ID,
		IssueID: issueID, Kind: "build"})
	require.NoError(t, err)
	j2, err := Enqueue(ctx, b.ID, canvasstore.QueueJobInput{RepoPath: repo, ThoughtID: th.ID, Kind: "build"})
	require.NoError(t, err)
	j3, err := Enqueue(ctx, b.ID, canvasstore.QueueJobInput{RepoPath: repo, ThoughtID: th.ID,
		IssueID: issueID, Kind: "verify"})
	require.NoError(t, err)

	require.Error(t, func() error {
		_, cerr := Enqueue(ctx, b.ID, canvasstore.QueueJobInput{Kind: "discuss", Lane: "parallel"})
		return cerr
	}())

	require.NoError(t, q.ProcessBoard(ctx, b.ID))

	mu.Lock()
	require.Equal(t, []string{j1.ID, j2.ID, j3.ID}, order, "strict FIFO order")
	mu.Unlock()

	for _, id := range []string{j1.ID, j2.ID, j3.ID} {
		got, gerr := canvasstore.GetQueueJob(ctx, id)
		require.NoError(t, gerr)
		assert.Equal(t, canvasstore.QueueStatusDone, got.Status)
		require.Contains(t, got.LogText, "log-")
	}
	// Build claimed the issue; verify closed it.
	st2, err := issuestore.Open(ctx, repo)
	require.NoError(t, err)
	iss, err := st2.Get(ctx, issueID)
	require.NoError(t, err)
	assert.Equal(t, "done", iss.Status, "verify success closes the issue")
	closeQuiet(st2)

	// Events cover running/done + issue claim/close.
	kinds := map[string]int{}
	for _, e := range events {
		kinds[e.Event]++
	}
	require.GreaterOrEqual(t, kinds[QueueEventRunning], 3)
	require.GreaterOrEqual(t, kinds[QueueEventDone], 3)
	require.GreaterOrEqual(t, kinds[QueueEventIssueClaimed], 1)
	require.GreaterOrEqual(t, kinds[QueueEventIssueClosed], 1)
}

func TestProcessBoardFailTogetherBatch(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()
	_, b := setupBoard(t, ctx)
	runID := "cqr-test-batch"
	failCalls := 0
	q := NewSequentialQueue(nil, func(_ context.Context, job canvasstore.QueueJob) (string, string, error) {
		if failCalls == 0 {
			failCalls++
			return "", "", fmt.Errorf("boom")
		}
		return "ok", "", nil
	})
	j1, err := canvasstore.CreateQueueJob(ctx, b.ID, canvasstore.QueueJobInput{
		Kind: "build", Lane: "sequential", Status: "queued", RunID: runID, StepIndex: 0,
	})
	require.NoError(t, err)
	j2, err := canvasstore.CreateQueueJob(ctx, b.ID, canvasstore.QueueJobInput{
		Kind: "build", Lane: "sequential", Status: "queued", RunID: runID, StepIndex: 1, DependsOnJobID: j1.ID,
	})
	require.NoError(t, err)
	require.Error(t, q.ProcessBoard(ctx, b.ID))
	got2, err := canvasstore.GetQueueJob(ctx, j2.ID)
	require.NoError(t, err)
	assert.Equal(t, canvasstore.QueueStatusFailed, got2.Status)
	assert.Contains(t, got2.ErrorText, "blocked:")
}

func TestSequentialQueueOneActivePerRepo(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()
	_, b := setupBoard(t, ctx)
	repo := t.TempDir()
	th, err := canvasstore.CreateThought(ctx, b.ID, canvasstore.ThoughtInput{Kind: "build", Title: "B"})
	require.NoError(t, err)

	q := NewSequentialQueue(nil, func(_ context.Context, job canvasstore.QueueJob) (string, string, error) {
		time.Sleep(15 * time.Millisecond)
		return "ok", "", nil
	})
	for i := 0; i < 4; i++ {
		_, err = Enqueue(ctx, b.ID, canvasstore.QueueJobInput{RepoPath: repo, ThoughtID: th.ID, Kind: "build"})
		require.NoError(t, err)
	}
	// Concurrent drains on the same repo must never overlap.
	var wg sync.WaitGroup
	for i := 0; i < 3; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if perr := q.ProcessBoard(context.Background(), b.ID); perr != nil {
				t.Error(perr)
			}
		}()
	}
	wg.Wait()
	require.LessOrEqual(t, q.MaxActiveSeen(repo), 1, "1 active worker per repo")
	jobs, err := canvasstore.ListQueueJobs(ctx, b.ID)
	require.NoError(t, err)
	done := 0
	for _, j := range jobs {
		if j.Status == canvasstore.QueueStatusDone {
			done++
		}
	}
	require.Equal(t, 4, done)
}

func TestSequentialQueueOneActivePerRepoAcrossBoardsAndInstances(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()
	p, err := canvasstore.CreateProject(ctx, "SharedRepo", "")
	require.NoError(t, err)
	b1, err := canvasstore.CreateBoard(ctx, p.ID, "Board 1")
	require.NoError(t, err)
	b2, err := canvasstore.CreateBoard(ctx, p.ID, "Board 2")
	require.NoError(t, err)

	repo := t.TempDir()
	variantRepo := repo + string(filepath.Separator) + "."
	if filepath.Separator == '\\' {
		variantRepo = strings.ToUpper(variantRepo)
	}
	require.Equal(t, normalizeRepoKey(repo), normalizeRepoKey(variantRepo))

	th1, err := canvasstore.CreateThought(ctx, b1.ID, canvasstore.ThoughtInput{Kind: "build", Title: "B1"})
	require.NoError(t, err)
	th2, err := canvasstore.CreateThought(ctx, b2.ID, canvasstore.ThoughtInput{Kind: "build", Title: "B2"})
	require.NoError(t, err)

	for i := 0; i < 3; i++ {
		_, err := Enqueue(ctx, b1.ID, canvasstore.QueueJobInput{RepoPath: repo, ThoughtID: th1.ID, Kind: "build"})
		require.NoError(t, err)
		_, err = Enqueue(ctx, b2.ID, canvasstore.QueueJobInput{RepoPath: variantRepo, ThoughtID: th2.ID, Kind: "build"})
		require.NoError(t, err)
	}

	var cur, maxSeen atomic.Int32
	exec := func(_ context.Context, _ canvasstore.QueueJob) (string, string, error) {
		c := cur.Add(1)
		for {
			m := maxSeen.Load()
			if c <= m || maxSeen.CompareAndSwap(m, c) {
				break
			}
		}
		time.Sleep(20 * time.Millisecond)
		cur.Add(-1)
		return "ok", "", nil
	}

	q1 := NewSequentialQueue(nil, exec)
	q2 := NewSequentialQueue(nil, exec)

	var wg sync.WaitGroup
	var err1, err2 error
	wg.Add(2)
	go func() {
		defer wg.Done()
		err1 = q1.ProcessBoard(context.Background(), b1.ID)
	}()
	go func() {
		defer wg.Done()
		err2 = q2.ProcessBoard(context.Background(), b2.ID)
	}()
	wg.Wait()

	require.NoError(t, err1)
	require.NoError(t, err2)
	require.Equal(t, int32(1), maxSeen.Load(), "separate SequentialQueue instances on same repo must serialize")
}

func TestSequentialQueueFailureMarksFailed(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()
	_, b := setupBoard(t, ctx)
	th, err := canvasstore.CreateThought(ctx, b.ID, canvasstore.ThoughtInput{Kind: "build", Title: "B"})
	require.NoError(t, err)
	q := NewSequentialQueue(nil, func(_ context.Context, job canvasstore.QueueJob) (string, string, error) {
		return "partial", "", fmt.Errorf("compile error")
	})
	j, err := Enqueue(ctx, b.ID, canvasstore.QueueJobInput{ThoughtID: th.ID, Kind: "build"})
	require.NoError(t, err)
	require.Error(t, q.ProcessBoard(ctx, b.ID))
	got, err := canvasstore.GetQueueJob(ctx, j.ID)
	require.NoError(t, err)
	assert.Equal(t, canvasstore.QueueStatusFailed, got.Status)
	assert.Contains(t, got.ErrorText, "compile")
}

// --- Rollup ----------------------------------------------------------------

func TestRollupOutcomeWithMemory(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()
	_, b := setupBoard(t, ctx)
	discuss, err := canvasstore.CreateThought(ctx, b.ID, canvasstore.ThoughtInput{
		Kind: "discuss", Title: "Auth design", Body: "use JWT with rotation",
	})
	require.NoError(t, err)
	target, err := canvasstore.CreateThought(ctx, b.ID, canvasstore.ThoughtInput{
		Kind: "thread", Title: "Main thread", Body: "base",
	})
	require.NoError(t, err)

	out, err := RollupOutcome(ctx, b.ID, discuss.ID, target.ID,
		RollupOptions{Summary: "decided JWT", PersistMemory: true, MemoryTitle: "Auth decision"})
	require.NoError(t, err)
	require.NotEmpty(t, out.ID)
	assert.Equal(t, canvasstore.OutcomeStatusRolledUp, out.Status)
	require.NotNil(t, out.TargetThoughtID)
	require.NotNil(t, out.MemObsID, "memory persistence must link obs id")

	// Edge created.
	edges, err := canvasstore.ListEdges(ctx, b.ID)
	require.NoError(t, err)
	found := false
	for _, e := range edges {
		if e.FromID == discuss.ID && e.ToID == target.ID && e.Kind == canvasstore.EdgeKindRollup {
			found = true
		}
	}
	require.True(t, found, "rollup edge missing")

	// Target context updated.
	got, err := canvasstore.GetThought(ctx, target.ID)
	require.NoError(t, err)
	require.Contains(t, got.Body, "decided JWT")

	// Memory row exists (FABRIK_MEMORY_DIR isolated).
	memPath := os.Getenv("FABRIK_MEMORY_DIR")
	require.NotEmpty(t, memPath)
	entries, err := os.ReadDir(memPath)
	require.NoError(t, err)
	require.NotEmpty(t, entries, "memory.db should exist")

	// Outcome stored.
	stored, err := canvasstore.GetOutcome(ctx, out.ID)
	require.NoError(t, err)
	assert.Equal(t, "decided JWT", stored.Summary)
}

func TestRollupOutcomeValidation(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()
	_, b := setupBoard(t, ctx)
	a, err := canvasstore.CreateThought(ctx, b.ID, canvasstore.ThoughtInput{Kind: "discuss", Title: "A", Body: "x"})
	require.NoError(t, err)
	require.Error(t, func() error {
		_, rerr := RollupOutcome(ctx, b.ID, a.ID, a.ID, RollupOptions{Summary: "s"})
		return rerr
	}())
	require.Error(t, func() error {
		_, rerr := RollupOutcome(ctx, b.ID, "missing", a.ID, RollupOptions{Summary: "s"})
		return rerr
	}())
	empty, err := canvasstore.CreateThought(ctx, b.ID, canvasstore.ThoughtInput{Kind: "discuss", Title: "E", Body: ""})
	require.NoError(t, err)
	_ = empty
}

func TestRollupOutcomeSummarizerAndFallbackAndCwd(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()
	_, b := setupBoard(t, ctx)

	discuss, err := canvasstore.CreateThought(ctx, b.ID, canvasstore.ThoughtInput{
		Kind: "discuss", Title: "Token refresh", Body: "discuss rotation",
	})
	require.NoError(t, err)
	target, err := canvasstore.CreateThought(ctx, b.ID, canvasstore.ThoughtInput{
		Kind: "thread", Title: "Auth Flow", Body: "initial context",
	})
	require.NoError(t, err)

	sess, err := canvasstore.CreateACPSession(ctx, b.ID, "opencode", "mock-1", "{}")
	require.NoError(t, err)
	_, err = canvasstore.AppendChatMessage(ctx, sess.ID, "user", "Should we rotate refresh tokens?", "", "")
	require.NoError(t, err)
	_, err = canvasstore.AppendChatMessage(ctx, sess.ID, "assistant",
		"Deterministic fallback body: rotate on every use with reuse detection.", "", "")
	require.NoError(t, err)

	// 1. Summarizer succeeds -> distilled AI summary used & memory observation attributed to RepoPath.
	customRepo := filepath.Join(t.TempDir(), "custom-rollup-repo")
	require.NoError(t, os.MkdirAll(filepath.Join(customRepo, ".fabrik"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(customRepo, ".fabrik", "issues.db"), nil, 0o644))

	var seenRepo, seenSession string
	var seenMsgCount int
	outAI, err := RollupOutcome(ctx, b.ID, discuss.ID, target.ID, RollupOptions{
		SessionID:     sess.ID,
		RepoPath:      customRepo,
		PersistMemory: true,
		MemoryTitle:   "Refresh token rotation",
		MemoryKind:    "decision",
		Summarizer: func(
			_ context.Context, _ string, repoPath, sessionID string, msgs []canvasstore.ChatMessage,
		) (string, error) {
			seenRepo = repoPath
			seenSession = sessionID
			seenMsgCount = len(msgs)
			return "AI summary: rotate refresh tokens on every use.", nil
		},
	})
	require.NoError(t, err)
	assert.Equal(t, customRepo, seenRepo)
	assert.Equal(t, sess.ID, seenSession)
	assert.Equal(t, 2, seenMsgCount)
	assert.Equal(t, "AI summary: rotate refresh tokens on every use.", outAI.Summary)
	require.NotNil(t, outAI.MemObsID)
	obs, err := memory.Get(ctx, *outAI.MemObsID)
	require.NoError(t, err)
	assert.Equal(t, customRepo, obs.Project)

	// 2. Summarizer errors -> falls back cleanly to deterministic transcript summary.
	discuss2, err := canvasstore.CreateThought(ctx, b.ID, canvasstore.ThoughtInput{
		Kind: "discuss", Title: "Token refresh 2", Body: "fallback check",
	})
	require.NoError(t, err)
	outFallback, err := RollupOutcome(ctx, b.ID, discuss2.ID, target.ID, RollupOptions{
		SessionID: sess.ID,
		Summarizer: func(context.Context, string, string, string, []canvasstore.ChatMessage) (string, error) {
			return "", fmt.Errorf("provider offline")
		},
	})
	require.NoError(t, err)
	assert.Contains(t, outFallback.Summary, "Deterministic fallback body: rotate on every use")
}

// --- Triage ----------------------------------------------------------------

func TestTriageDropItems(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()
	projectID, b := setupBoard(t, ctx)
	th, err := canvasstore.CreateThought(ctx, b.ID, canvasstore.ThoughtInput{
		Kind: "thread", Title: "Auth service", Body: "JWT rotation redis",
	})
	require.NoError(t, err)
	_, err = canvasstore.CreateBranch(ctx, b.ID, "auth", "", "")
	require.NoError(t, err)

	d1, err := canvasstore.CreateDropItem(ctx, projectID, canvasstore.DropItemInput{BoardID: b.ID,
		Body: "Auth must never store passwords in plain text", Status: "unsorted"})
	require.NoError(t, err)
	d2, err := canvasstore.CreateDropItem(ctx, projectID, canvasstore.DropItemInput{BoardID: b.ID,
		Body: "completely unrelated cooking recipe pasta", Status: "unsorted"})
	require.NoError(t, err)
	d3, err := canvasstore.CreateDropItem(ctx, projectID, canvasstore.DropItemInput{BoardID: b.ID,
		Body:   "JWT rotation needs refresh token handling in auth service",
		Status: "unsorted",
	})
	require.NoError(t, err)

	sugs, err := TriageDropItems(ctx, b.ID)
	require.NoError(t, err)
	require.Len(t, sugs, 3)
	byDrop := map[string]TriageSuggestion{}
	for _, s := range sugs {
		byDrop[s.DropItemID] = s
	}
	require.Contains(t, byDrop, d1.ID)
	require.Contains(t, byDrop, d2.ID)
	require.Contains(t, byDrop, d3.ID)
	assert.Equal(t, TriageActionConstraint, byDrop[d1.ID].Action)
	require.NotNil(t, byDrop[d1.ID].TargetThoughtID)
	assert.Equal(t, th.ID, *byDrop[d1.ID].TargetThoughtID)
	assert.Equal(t, TriageActionNewRoot, byDrop[d2.ID].Action)

	require.NoError(t, ApplyTriageSuggestions(ctx, b.ID, sugs))
	for _, id := range []string{d1.ID, d2.ID, d3.ID} {
		got, gerr := canvasstore.GetDropItem(ctx, id)
		require.NoError(t, gerr)
		assert.Equal(t, canvasstore.DropStatusTriaged, got.Status)
	}
	// new_root created a thought.
	thoughts, err := canvasstore.ListThoughts(ctx, b.ID)
	require.NoError(t, err)
	require.GreaterOrEqual(t, len(thoughts), 2)
}

// --- Improve scan ----------------------------------------------------------

func TestScanImproveItems(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()
	_, b := setupBoard(t, ctx)
	repo := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(repo, ".fabrik"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(repo, "main.go"),
		[]byte("package main\n// TODO: refactor this\nfunc main() {}\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(repo, "secret.go"),
		[]byte("package main\nvar password = \"123\"\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(repo, "clean.go"),
		[]byte("package main\n// perform perfect check\nfunc perform() {}\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(repo, "widget.tsx"),
		[]byte("export function Widget() { return <div dangerouslySetInnerHTML={{ __html: 'x' }} />; }\n"),
		0o644))

	items, err := ScanImproveItems(ctx, b.ID, repo)
	require.NoError(t, err)
	require.NotEmpty(t, items)
	cats := map[string]bool{}
	for _, it := range items {
		cats[it.Category] = true
		if it.FilePath != "" {
			assert.NotEmpty(t, it.CodeSnippet, "expected non-empty snippet for %s", it.Title)
			assert.GreaterOrEqual(t, it.LineStart, 1)
			assert.GreaterOrEqual(t, it.LineEnd, it.LineStart)
		}
		if it.Category == canvasstore.ImproveCategoryPerformance {
			assert.NotContains(t, it.Title, "clean.go", "perform/perfect words must not trigger performance false positive")
		}
	}
	require.True(t, cats["tests"] || cats["tech-debt"], "expected tests or tech-debt, got %v", cats)
	require.True(t, cats["security"], "expected security findings for password and dangerouslySetInnerHTML, got %v", cats)

	// Re-scanning the same repo must deduplicate (0 net-new rows).
	rescan, err := ScanImproveItems(ctx, b.ID, repo)
	require.NoError(t, err)
	assert.Empty(t, rescan, "re-scan must not duplicate existing items")

	// Dismissing an item and re-scanning must NOT resurrect it.
	dismissTarget := items[0]
	_, err = canvasstore.UpdateImproveItem(ctx, dismissTarget.ID, canvasstore.ImproveItemInput{
		RepoPath: dismissTarget.RepoPath, Category: dismissTarget.Category, Title: dismissTarget.Title,
		Rationale: dismissTarget.Rationale, FilePath: dismissTarget.FilePath,
		LineStart: dismissTarget.LineStart, LineEnd: dismissTarget.LineEnd,
		CodeSnippet: dismissTarget.CodeSnippet, Status: canvasstore.ImproveStatusDismissed,
	})
	require.NoError(t, err)
	rescanAfterDismiss, err := ScanImproveItems(ctx, b.ID, repo)
	require.NoError(t, err)
	assert.Empty(t, rescanAfterDismiss, "dismissed item must not be resurrected by scan")

	// Import as root + idempotency check.
	importTarget := items[1]
	th, err := ImportImproveAsRoot(ctx, b.ID, importTarget.ID, false, "")
	require.NoError(t, err)
	require.NotEmpty(t, th.ID)
	assert.Equal(t, canvasstore.ThoughtKindRoot, th.Kind)
	stored, err := canvasstore.GetImproveItem(ctx, importTarget.ID)
	require.NoError(t, err)
	assert.Equal(t, canvasstore.ImproveStatusImported, stored.Status)
	require.NotNil(t, stored.RootThoughtID)

	// Calling ImportImproveAsRoot a second time without createIssue must return the same thought.
	thAgain, err := ImportImproveAsRoot(ctx, b.ID, importTarget.ID, false, "")
	require.NoError(t, err)
	assert.Equal(t, th.ID, thAgain.ID)

	// Calling ImportImproveAsRoot with createIssue=true on an already-imported item attaches issue to existing thought.
	thWithIssue, err := ImportImproveAsRoot(ctx, b.ID, importTarget.ID, true, repo)
	require.NoError(t, err)
	assert.Equal(t, th.ID, thWithIssue.ID)
	require.NotNil(t, thWithIssue.IssueID)

	// Nested backslash/special-char file_path must still produce valid JSON file_refs.
	nested, err := canvasstore.CreateImproveItem(ctx, b.ID, canvasstore.ImproveItemInput{
		RepoPath: repo,
		Category: canvasstore.ImproveCategoryTechDebt,
		Title:    "Nested Windows path",
		FilePath: `cli\internal\sub\file "1".go`,
	})
	require.NoError(t, err)
	nestedThought, err := ImportImproveAsRoot(ctx, b.ID, nested.ID, false, "")
	require.NoError(t, err)
	assert.Contains(t, nestedThought.FileRefsJSON, "cli/internal/sub/file")
}

func TestScanImproveFallback(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()
	_, b := setupBoard(t, ctx)
	items, err := ScanImproveItems(ctx, b.ID, "")
	require.NoError(t, err)
	require.NotEmpty(t, items, "fallback must emit items for empty repo")

	again, err := ScanImproveItems(ctx, b.ID, "")
	require.NoError(t, err)
	assert.Empty(t, again, "fallback scan must also deduplicate on repeat")
}

// --- OpenIssueAsRoot -------------------------------------------------------

func TestOpenIssueAsRoot(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()
	_, b := setupBoard(t, ctx)
	repo := t.TempDir()
	st, err := issuestore.Open(ctx, repo)
	require.NoError(t, err)
	created, err := st.Create(ctx, issuestore.CreateInput{Title: "Explore auth", Body: "deep dive",
		Acceptance: "done when JWT works", Kind: "task"})
	require.NoError(t, err)
	closeQuiet(st)

	th, err := OpenIssueAsRoot(ctx, b.ID, repo, created.ID)
	require.NoError(t, err)
	require.NotEmpty(t, th.ID)
	assert.Equal(t, canvasstore.ThoughtKindRoot, th.Kind)
	require.NotNil(t, th.IssueID)
	assert.Equal(t, created.ID, *th.IssueID)
	require.Contains(t, th.Body, "done when JWT works")

	// Second call focuses the same thought (no duplicate).
	th2, err := OpenIssueAsRoot(ctx, b.ID, repo, created.ID)
	require.NoError(t, err)
	assert.Equal(t, th.ID, th2.ID)

	thoughts, err := canvasstore.ListThoughts(ctx, b.ID)
	require.NoError(t, err)
	count := 0
	for _, x := range thoughts {
		if x.IssueID != nil && strings.TrimSpace(*x.IssueID) == created.ID {
			count++
		}
	}
	assert.Equal(t, 1, count, "must stay 1:1")
}

func TestSequentialQueueCancelActiveJobAndProgressEvents(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()
	_, b := setupBoard(t, ctx)
	th, err := canvasstore.CreateThought(ctx, b.ID, canvasstore.ThoughtInput{Kind: "build", Title: "B"})
	require.NoError(t, err)

	started := make(chan string, 1)
	var events []QueueEvent
	var mu sync.Mutex
	q := NewSequentialQueue(func(ev QueueEvent) {
		mu.Lock()
		events = append(events, ev)
		mu.Unlock()
	}, func(execCtx context.Context, job canvasstore.QueueJob) (string, string, error) {
		EmitQueueEvent(execCtx, QueueEvent{
			JobID:   job.ID,
			BoardID: job.BoardID,
			Kind:    job.Kind,
			Status:  job.Status,
			Event:   QueueEventStream,
			Phase:   "tool",
			Job:     job,
		})
		if job.Position == 1 {
			started <- job.ID
			<-execCtx.Done()
			return "partial log", "", execCtx.Err()
		}
		return "second ok", "", nil
	})

	j1, err := Enqueue(ctx, b.ID, canvasstore.QueueJobInput{ThoughtID: th.ID, Kind: "build", Position: 1})
	require.NoError(t, err)
	j2, err := Enqueue(ctx, b.ID, canvasstore.QueueJobInput{ThoughtID: th.ID, Kind: "build", Position: 2})
	require.NoError(t, err)

	doneCh := make(chan error, 1)
	go func() {
		doneCh <- q.ProcessBoard(ctx, b.ID)
	}()

	activeID := <-started
	require.Equal(t, j1.ID, activeID)
	require.True(t, CancelActiveJob(j1.ID))

	require.NoError(t, <-doneCh)

	got1, err := canvasstore.GetQueueJob(ctx, j1.ID)
	require.NoError(t, err)
	assert.Equal(t, canvasstore.QueueStatusCancelled, got1.Status)
	assert.Contains(t, got1.LogText, "partial log")

	got2, err := canvasstore.GetQueueJob(ctx, j2.ID)
	require.NoError(t, err)
	assert.Equal(t, canvasstore.QueueStatusDone, got2.Status)

	mu.Lock()
	defer mu.Unlock()
	var sawStream, sawCancelled, sawProgress bool
	for _, ev := range events {
		if ev.Event == QueueEventStream && ev.Phase == "tool" {
			sawStream = true
		}
		if ev.Event == QueueEventCancelled && ev.JobID == j1.ID {
			sawCancelled = true
		}
		if ev.QueueTotal == 2 && ev.QueueIndex >= 1 {
			sawProgress = true
		}
	}
	assert.True(t, sawStream, "expected stream event")
	assert.True(t, sawCancelled, "expected cancelled event")
	assert.True(t, sawProgress, "expected queue progress indices")
}

func TestEnqueueLinksCanvasBuildNodeAndIssue(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()
	repo := initIssueRepo(t)
	p, err := canvasstore.CreateProject(ctx, "Linked", repo)
	require.NoError(t, err)
	b, err := canvasstore.CreateBoard(ctx, p.ID, "Linked Board")
	require.NoError(t, err)

	// Capture the pre-existing seed issue before standalone creates a new one.
	st, err := issuestore.Open(ctx, repo)
	require.NoError(t, err)
	issues, err := st.List(ctx, "")
	require.NoError(t, err)
	closeQuiet(st)
	require.NotEmpty(t, issues)
	existingIssueID := issues[0].ID

	// 1. Standalone enqueue (no thought, no issue) -> auto-creates issue + build node.
	standalone, err := Enqueue(ctx, b.ID, canvasstore.QueueJobInput{
		Kind:  "build",
		Title: "Standalone Build",
	})
	require.NoError(t, err)
	require.NotNil(t, standalone.ThoughtID)
	require.NotNil(t, standalone.IssueID)
	standaloneTh, err := canvasstore.GetThought(ctx, *standalone.ThoughtID)
	require.NoError(t, err)
	assert.Equal(t, canvasstore.ThoughtKindBuild, standaloneTh.Kind)
	require.NotNil(t, standaloneTh.IssueID)
	assert.Equal(t, *standalone.IssueID, *standaloneTh.IssueID)

	// 2. Tasks-style enqueue (IssueID only) -> opens/links 1:1 root node without spawning extra build twin.
	fromTask, err := Enqueue(ctx, b.ID, canvasstore.QueueJobInput{
		RepoPath: repo,
		IssueID:  existingIssueID,
		Kind:     "build",
	})
	require.NoError(t, err)
	require.NotNil(t, fromTask.ThoughtID)
	require.NotNil(t, fromTask.IssueID)
	assert.Equal(t, existingIssueID, *fromTask.IssueID)
	taskBuildTh, err := canvasstore.GetThought(ctx, *fromTask.ThoughtID)
	require.NoError(t, err)
	assert.Equal(t, canvasstore.ThoughtKindRoot, taskBuildTh.Kind)

	// 3. Re-enqueuing verify on the same issue reuses the same node without spawning a build twin.
	verifyRun, err := Enqueue(ctx, b.ID, canvasstore.QueueJobInput{
		RepoPath: repo,
		IssueID:  existingIssueID,
		Kind:     "verify",
	})
	require.NoError(t, err)
	require.NotNil(t, verifyRun.ThoughtID)
	assert.Equal(t, *fromTask.ThoughtID, *verifyRun.ThoughtID, "verify must reuse linked thought")

	// 4. Enqueue verify on an unlinked feature/spec does NOT auto-create a task issue or build twin.
	unlinkedFeature, err := canvasstore.CreateThought(ctx, b.ID, canvasstore.ThoughtInput{
		Kind:  canvasstore.ThoughtKindFeature,
		Title: "Verify Only Feature",
	})
	require.NoError(t, err)
	vOnly, err := Enqueue(ctx, b.ID, canvasstore.QueueJobInput{
		RepoPath:  repo,
		ThoughtID: unlinkedFeature.ID,
		Kind:      "verify",
	})
	require.NoError(t, err)
	require.NotNil(t, vOnly.ThoughtID)
	assert.Equal(t, unlinkedFeature.ID, *vOnly.ThoughtID)
	assert.Nil(t, vOnly.IssueID, "verify alone must not spawn an auto-tracked task issue")

	// 5. Enqueue build from Graph spec without issue -> attaches job directly to spec
	// and smart-creates feature issue with spec body.
	specTh, err := canvasstore.CreateThought(ctx, b.ID, canvasstore.ThoughtInput{
		Kind:  canvasstore.ThoughtKindSpec,
		Title: "Checkout Spec",
		Body:  "Implement checkout flow",
	})
	require.NoError(t, err)
	gBuild1, err := Enqueue(ctx, b.ID, canvasstore.QueueJobInput{
		RepoPath:  repo,
		ThoughtID: specTh.ID,
		Kind:      "build",
	})
	require.NoError(t, err)
	require.NotNil(t, gBuild1.ThoughtID)
	assert.Equal(t, specTh.ID, *gBuild1.ThoughtID, "build job must track directly on source thought")
	require.NotNil(t, gBuild1.IssueID)

	stCheck, err := issuestore.Open(ctx, repo)
	require.NoError(t, err)
	createdSpecIssue, err := stCheck.Get(ctx, *gBuild1.IssueID)
	closeQuiet(stCheck)
	require.NoError(t, err)
	assert.Equal(t, "feature", createdSpecIssue.Kind)
	assert.Equal(t, "Implement checkout flow", createdSpecIssue.Body)

	gBuild2, err := Enqueue(ctx, b.ID, canvasstore.QueueJobInput{
		RepoPath:  repo,
		ThoughtID: specTh.ID,
		Kind:      "verify",
	})
	require.NoError(t, err)
	require.NotNil(t, gBuild2.ThoughtID)
	assert.Equal(t, specTh.ID, *gBuild2.ThoughtID)

	edges, err := canvasstore.ListEdges(ctx, b.ID)
	require.NoError(t, err)
	allThoughts, err := canvasstore.ListThoughts(ctx, b.ID)
	require.NoError(t, err)
	buildCount := 0
	for _, item := range allThoughts {
		if item.Kind == canvasstore.ThoughtKindBuild {
			buildCount++
		}
	}
	assert.Equal(t, 1, buildCount, "only the standalone enqueue should create a build node")
	for _, e := range edges {
		assert.NotEqual(t, specTh.ID, e.FromID, "spec must not spawn build child edges")
	}
}

func TestProcessBoardParallelPoolAndMultiRepoConcurrency(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()
	_, b := setupBoard(t, ctx)

	repo1 := t.TempDir()
	repo2 := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(repo1, "a.go"), []byte("package main\n// TODO: test\n"), 0o644))

	var parCur, parMax atomic.Int32
	var seqCur, seqMax atomic.Int32
	seqTwo := make(chan struct{})
	var seqTwoOnce sync.Once
	parTwo := make(chan struct{})
	var parTwoOnce sync.Once
	q := NewSequentialQueue(nil, func(_ context.Context, job canvasstore.QueueJob) (string, string, error) {
		c := seqCur.Add(1)
		for {
			m := seqMax.Load()
			if c <= m || seqMax.CompareAndSwap(m, c) {
				break
			}
		}
		if c >= 2 {
			seqTwoOnce.Do(func() { close(seqTwo) })
		} else {
			select {
			case <-seqTwo:
			case <-time.After(2 * time.Second):
			}
		}
		time.Sleep(50 * time.Millisecond)
		seqCur.Add(-1)
		return "seq-" + job.ID, "", nil
	})
	q.SetParallelExecutor(func(_ context.Context, job canvasstore.QueueJob) (string, string, error) {
		c := parCur.Add(1)
		for {
			m := parMax.Load()
			if c <= m || parMax.CompareAndSwap(m, c) {
				break
			}
		}
		if c >= 2 {
			parTwoOnce.Do(func() { close(parTwo) })
		} else {
			select {
			case <-parTwo:
			case <-time.After(2 * time.Second):
			}
		}
		time.Sleep(50 * time.Millisecond)
		parCur.Add(-1)
		return "par-" + job.ID, "", nil
	})

	// Enqueue 2 builds on repo1, 1 build on repo2, plus 3 parallel discuss/improve/drop-triage jobs.
	_, err := Enqueue(ctx, b.ID, canvasstore.QueueJobInput{RepoPath: repo1, Kind: "build", Title: "R1-A"})
	require.NoError(t, err)
	_, err = Enqueue(ctx, b.ID, canvasstore.QueueJobInput{RepoPath: repo1, Kind: "build", Title: "R1-B"})
	require.NoError(t, err)
	_, err = Enqueue(ctx, b.ID, canvasstore.QueueJobInput{RepoPath: repo2, Kind: "build", Title: "R2-A"})
	require.NoError(t, err)

	p1, err := EnqueueParallel(ctx, b.ID, canvasstore.QueueJobInput{Kind: "discuss", Title: "D1"})
	require.NoError(t, err)
	p2, err := EnqueueParallel(ctx, b.ID, canvasstore.QueueJobInput{Kind: "thread", Title: "T1"})
	require.NoError(t, err)
	p3, err := EnqueueParallel(ctx, b.ID, canvasstore.QueueJobInput{RepoPath: repo1, Kind: "improve", Title: "Imp1"})
	require.NoError(t, err)

	require.NoError(t, q.ProcessBoard(ctx, b.ID))

	assert.Equal(t, 1, q.MaxActiveSeen(repo1), "same repo must strictly serialize")
	assert.Equal(t, 1, q.MaxActiveSeen(repo2), "second repo must serialize on itself")
	assert.GreaterOrEqual(t, int(seqMax.Load()), 2, "distinct repos should run concurrently")
	assert.GreaterOrEqual(t, int(parMax.Load()), 2, "parallel discuss/thread jobs should run concurrently")

	for _, pid := range []string{p1.ID, p2.ID, p3.ID} {
		got, gerr := canvasstore.GetQueueJob(ctx, pid)
		require.NoError(t, gerr)
		assert.Equal(t, canvasstore.QueueStatusDone, got.Status)
		assert.NotEmpty(t, got.LogText)
	}
}

func TestProcessBoardWorktreeIsolationParallelBuilds(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()
	_, b := setupBoard(t, ctx)

	repo := t.TempDir()
	runGit := func(args ...string) {
		t.Helper()
		cmd := osexec.CommandContext(ctx, "git", args...)
		cmd.Dir = repo
		out, err := cmd.CombinedOutput()
		require.NoError(t, err, "git %v: %s", args, string(out))
	}
	runGit("init")
	runGit("config", "user.email", "test@example.com")
	runGit("config", "user.name", "Test")
	require.NoError(t, os.WriteFile(filepath.Join(repo, "base.txt"), []byte("hello\n"), 0o644))
	runGit("add", "base.txt")
	runGit("commit", "-m", "init")

	var cur, maxSeen, arrived atomic.Int32
	bothArrived := make(chan struct{})
	q := NewSequentialQueue(nil, func(_ context.Context, job canvasstore.QueueJob) (string, string, error) {
		c := cur.Add(1)
		for {
			m := maxSeen.Load()
			if c <= m || maxSeen.CompareAndSwap(m, c) {
				break
			}
		}
		require.NotEmpty(t, job.WorktreePath, "isolated build must receive worktree path")
		require.NoError(t, os.WriteFile(filepath.Join(job.WorktreePath, "base.txt"),
			[]byte("changed by "+job.ID+"\n"), 0o644))
		if arrived.Add(1) == 2 {
			close(bothArrived)
		}
		select {
		case <-bothArrived:
		case <-time.After(5 * time.Second):
		}
		cur.Add(-1)
		return "done in wt", "", nil
	})

	j1, err := Enqueue(ctx, b.ID, canvasstore.QueueJobInput{
		RepoPath: repo, Kind: "build", Title: "WT-1", Isolation: canvasstore.QueueIsolationWorktree,
	})
	require.NoError(t, err)
	j2, err := Enqueue(ctx, b.ID, canvasstore.QueueJobInput{
		RepoPath: repo, Kind: "build", Title: "WT-2", Isolation: canvasstore.QueueIsolationWorktree,
	})
	require.NoError(t, err)

	require.NoError(t, q.ProcessBoard(ctx, b.ID))
	assert.Equal(t, int32(2), maxSeen.Load(), "isolated worktree builds must run concurrently")

	for _, id := range []string{j1.ID, j2.ID} {
		got, gerr := canvasstore.GetQueueJob(ctx, id)
		require.NoError(t, gerr)
		assert.Equal(t, canvasstore.QueueStatusDone, got.Status)
		assert.Contains(t, got.DiffText, "changed by "+id)
		assert.Contains(t, got.LogText, "worktree branch:")
		_, statErr := os.Stat(got.WorktreePath)
		assert.True(t, os.IsNotExist(statErr), "temporary worktree should be cleaned up")
	}
}

func TestBoardPauseResumeMidRunWakeAndOrphanRecovery(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()
	_, b := setupBoard(t, ctx)

	started1 := make(chan struct{}, 1)
	release1 := make(chan struct{})
	q := NewSequentialQueue(nil, func(_ context.Context, job canvasstore.QueueJob) (string, string, error) {
		if job.Title == "First" {
			select {
			case started1 <- struct{}{}:
			default:
			}
			<-release1
		}
		return "ok", "", nil
	})

	j1, err := Enqueue(ctx, b.ID, canvasstore.QueueJobInput{Kind: "build", Title: "First"})
	require.NoError(t, err)
	j2, err := Enqueue(ctx, b.ID, canvasstore.QueueJobInput{Kind: "build", Title: "Second", DependsOnJobID: j1.ID})
	require.NoError(t, err)

	doneCh := make(chan error, 1)
	go func() {
		doneCh <- q.ProcessBoard(ctx, b.ID)
	}()

	<-started1
	// Mid-run enqueue must wake coordinator and run after pause/resume.
	j3, err := Enqueue(ctx, b.ID, canvasstore.QueueJobInput{Kind: "build", Title: "Third"})
	require.NoError(t, err)

	st, err := PauseBoard(ctx, b.ID, false)
	require.NoError(t, err)
	assert.True(t, st.Paused)

	close(release1)
	require.NoError(t, <-doneCh)

	got1, gerr1 := canvasstore.GetQueueJob(ctx, j1.ID)
	require.NoError(t, gerr1)
	got2, gerr2 := canvasstore.GetQueueJob(ctx, j2.ID)
	require.NoError(t, gerr2)
	got3, gerr3 := canvasstore.GetQueueJob(ctx, j3.ID)
	require.NoError(t, gerr3)
	assert.Equal(t, canvasstore.QueueStatusDone, got1.Status)
	assert.Equal(t, canvasstore.QueueStatusQueued, got2.Status, "paused board must not dispatch j2")
	assert.Equal(t, canvasstore.QueueStatusQueued, got3.Status, "paused board must not dispatch j3")

	st, err = ResumeBoard(ctx, b.ID)
	require.NoError(t, err)
	assert.False(t, st.Paused)
	require.NoError(t, q.ProcessBoard(ctx, b.ID))

	got2, gerr := canvasstore.GetQueueJob(ctx, j2.ID)
	require.NoError(t, gerr)
	got3, gerr = canvasstore.GetQueueJob(ctx, j3.ID)
	require.NoError(t, gerr)
	assert.Equal(t, canvasstore.QueueStatusDone, got2.Status)
	assert.Equal(t, canvasstore.QueueStatusDone, got3.Status)

	// Startup orphan recovery test.
	orphan, err := canvasstore.CreateQueueJob(ctx, b.ID,
		canvasstore.QueueJobInput{Kind: "build", Status: "running", Title: "Orphan"})
	require.NoError(t, err)
	recovered, err := RecoverOrphanedRunningJobs(ctx)
	require.NoError(t, err)
	assert.Equal(t, 1, recovered)
	gotOrphan, oerr := canvasstore.GetQueueJob(ctx, orphan.ID)
	require.NoError(t, oerr)
	assert.Equal(t, canvasstore.QueueStatusFailed, gotOrphan.Status)
	assert.Contains(t, gotOrphan.ErrorText, "interrupted:")
}

func TestSubtreeVerifyPassClosesAllClaimedChildTaskIssues(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()
	repo := initIssueRepo(t)
	p, err := canvasstore.CreateProject(ctx, "SubtreeClose", repo)
	require.NoError(t, err)
	board, err := canvasstore.CreateBoard(ctx, p.ID, "Main")
	require.NoError(t, err)

	st, err := issuestore.Open(ctx, repo)
	require.NoError(t, err)
	feat, err := st.Create(ctx, issuestore.CreateInput{Title: "Parent Feature", Kind: "feature"})
	require.NoError(t, err)
	taskA, err := st.Create(ctx, issuestore.CreateInput{Title: "Child Task A", Kind: "task"})
	require.NoError(t, err)
	taskB, err := st.Create(ctx, issuestore.CreateInput{Title: "Child Task B", Kind: "task"})
	require.NoError(t, err)
	closeQuiet(st)

	root, err := canvasstore.CreateThought(ctx, board.ID, canvasstore.ThoughtInput{
		Kind: canvasstore.ThoughtKindSpec, Title: "Feature Spec",
	})
	require.NoError(t, err)
	_, err = canvasstore.LinkThoughtIssue(ctx, root.ID, feat.ID, repo)
	require.NoError(t, err)
	childA, err := canvasstore.CreateThought(ctx, board.ID, canvasstore.ThoughtInput{
		Kind: canvasstore.ThoughtKindTask, Title: "Task A",
	})
	require.NoError(t, err)
	_, err = canvasstore.LinkThoughtIssue(ctx, childA.ID, taskA.ID, repo)
	require.NoError(t, err)
	childB, err := canvasstore.CreateThought(ctx, board.ID, canvasstore.ThoughtInput{
		Kind: canvasstore.ThoughtKindTask, Title: "Task B",
	})
	require.NoError(t, err)
	_, err = canvasstore.LinkThoughtIssue(ctx, childB.ID, taskB.ID, repo)
	require.NoError(t, err)
	_, err = canvasstore.CreateEdge(ctx, board.ID, root.ID, childA.ID, canvasstore.EdgeKindImplements, false, 1)
	require.NoError(t, err)
	_, err = canvasstore.CreateEdge(ctx, board.ID, root.ID, childB.ID, canvasstore.EdgeKindImplements, false, 1)
	require.NoError(t, err)

	_, err = PlanAndEnqueueSubtreeBuild(ctx, board.ID, SubtreeBuildInput{
		RepoPath: repo, ThoughtID: root.ID, Provider: "opencode", Model: "mock",
	})
	require.NoError(t, err)

	q := NewSequentialQueue(nil, func(_ context.Context, job canvasstore.QueueJob) (string, string, error) {
		return "done-" + job.Kind, "", nil
	})
	require.NoError(t, q.ProcessBoard(ctx, board.ID))

	stCheck, err := issuestore.Open(ctx, repo)
	require.NoError(t, err)
	defer closeQuiet(stCheck)
	for _, iid := range []string{feat.ID, taskA.ID, taskB.ID} {
		iss, gerr := stCheck.Get(ctx, iid)
		require.NoError(t, gerr)
		assert.Equal(t, "done", iss.Status, "verify pass must close issue %s", iid)
	}
}

func TestVerifyFailureTriggersBoundedFixLoopAndCapsRetries(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()
	repo := initIssueRepo(t)
	p, err := canvasstore.CreateProject(ctx, "FixLoop", repo)
	require.NoError(t, err)
	board, err := canvasstore.CreateBoard(ctx, p.ID, "Main")
	require.NoError(t, err)

	st, err := issuestore.Open(ctx, repo)
	require.NoError(t, err)
	iss, err := st.Create(ctx, issuestore.CreateInput{Title: "Verify fixable task", Kind: "task"})
	require.NoError(t, err)
	closeQuiet(st)

	// 1. Verify fails once, triggers Fix build, then Verify passes on retry.
	var verifyCalls atomic.Int32
	var fixSeen atomic.Bool
	q := NewSequentialQueue(nil, func(_ context.Context, job canvasstore.QueueJob) (string, string, error) {
		if job.Kind == canvasstore.QueueKindBuild && strings.HasPrefix(job.Title, verifyFixBuildPrefix) {
			fixSeen.Store(true)
			return "fixed build", "", nil
		}
		if job.Kind == canvasstore.QueueKindVerify {
			if verifyCalls.Add(1) == 1 {
				return "lint error", "", fmt.Errorf("lint failed")
			}
			return "verified clean", "", nil
		}
		return "ok", "", nil
	})
	q.SetVerifyFixAttempts(2)

	_, err = Enqueue(ctx, board.ID, canvasstore.QueueJobInput{
		RepoPath: repo, IssueID: iss.ID, Kind: canvasstore.QueueKindVerify, Title: "Verify: Auth",
	})
	require.NoError(t, err)
	require.NoError(t, q.ProcessBoard(ctx, board.ID))
	assert.True(t, fixSeen.Load(), "verify failure should trigger a fix build")
	assert.Equal(t, int32(2), verifyCalls.Load(), "verify should run initially and once after fix")

	stCheck, err := issuestore.Open(ctx, repo)
	require.NoError(t, err)
	gotIss, err := stCheck.Get(ctx, iss.ID)
	closeQuiet(stCheck)
	require.NoError(t, err)
	assert.Equal(t, "done", gotIss.Status, "retry verify pass should close linked issue")

	// 2. Always-failing verify stops after configured max attempts and returns error.
	board2, err := canvasstore.CreateBoard(ctx, p.ID, "Exhausted")
	require.NoError(t, err)
	var verifyCount2 atomic.Int32
	var fixCount2 atomic.Int32
	q2 := NewSequentialQueue(nil, func(_ context.Context, job canvasstore.QueueJob) (string, string, error) {
		if job.Kind == canvasstore.QueueKindBuild && strings.HasPrefix(job.Title, verifyFixBuildPrefix) {
			fixCount2.Add(1)
			return "attempt fix", "", nil
		}
		if job.Kind == canvasstore.QueueKindVerify {
			verifyCount2.Add(1)
			return "still broken", "", fmt.Errorf("tests failed")
		}
		return "ok", "", nil
	})
	q2.SetVerifyFixAttempts(1)
	_, err = Enqueue(ctx, board2.ID, canvasstore.QueueJobInput{
		RepoPath: repo, Kind: canvasstore.QueueKindVerify, Title: "Verify: Broken",
	})
	require.NoError(t, err)
	require.Error(t, q2.ProcessBoard(ctx, board2.ID))
	assert.Equal(t, int32(1), fixCount2.Load(), "max 1 fix build attempt expected")
	assert.Equal(t, int32(2), verifyCount2.Load(), "initial verify + 1 re-verify expected")
}

func TestPostBuildVerifyTriggersImproveAndRunsDeepScanner(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()
	repo := initIssueRepo(t)
	require.NoError(t, os.WriteFile(filepath.Join(repo, "app.go"), []byte("package app\n// TODO: check cleanup\n"), 0o644))
	p, err := canvasstore.CreateProject(ctx, "PostBuildImprove", repo)
	require.NoError(t, err)
	board, err := canvasstore.CreateBoard(ctx, p.ID, "Main")
	require.NoError(t, err)

	// 1. Completed build triggers parallel improve scan + deep scanner callback.
	var deepCalled atomic.Int32
	q := NewSequentialQueue(nil, func(_ context.Context, _ canvasstore.QueueJob) (string, string, error) {
		return "built ok", "", nil
	})
	q.SetPostBuildImprove(true)
	q.SetImproveDeepScanner(func(ctx context.Context, boardID, rp, _, _ string) ([]canvasstore.ImproveItem, error) {
		deepCalled.Add(1)
		return UpsertImproveFindings(ctx, boardID, rp, []ImproveFinding{{
			Category:  canvasstore.ImproveCategorySecurity,
			Title:     "Deep AI finding",
			Rationale: "Verified via mock ACP deep scan",
			File:      "app.go",
			LineStart: 1,
			LineEnd:   2,
		}})
	})
	_, err = Enqueue(ctx, board.ID, canvasstore.QueueJobInput{
		RepoPath: repo, Kind: canvasstore.QueueKindBuild, Title: "Build Feature",
	})
	require.NoError(t, err)
	require.NoError(t, q.ProcessBoard(ctx, board.ID))
	assert.Equal(t, int32(1), deepCalled.Load(), "post-build improve job should invoke deep scanner")

	items, err := canvasstore.ListImproveItems(ctx, board.ID)
	require.NoError(t, err)
	require.NotEmpty(t, items)

	// 2. When deep scanner fails/offline, parallel improve still succeeds with static fallback.
	board2, err := canvasstore.CreateBoard(ctx, p.ID, "OfflineFallback")
	require.NoError(t, err)
	q2 := NewSequentialQueue(nil, func(_ context.Context, _ canvasstore.QueueJob) (string, string, error) {
		return "verified ok", "", nil
	})
	q2.SetPostBuildImprove(true)
	q2.SetImproveDeepScanner(func(context.Context, string, string, string, string) ([]canvasstore.ImproveItem, error) {
		return nil, fmt.Errorf("acp offline")
	})
	_, err = Enqueue(ctx, board2.ID, canvasstore.QueueJobInput{
		RepoPath: repo, Kind: canvasstore.QueueKindVerify, Title: "Verify Feature",
	})
	require.NoError(t, err)
	require.NoError(t, q2.ProcessBoard(ctx, board2.ID))

	fallbackItems, err := canvasstore.ListImproveItems(ctx, board2.ID)
	require.NoError(t, err)
	require.NotEmpty(t, fallbackItems, "static/graph improve scan must populate items even when ACP fails")

	jobs2, err := canvasstore.ListQueueJobs(ctx, board2.ID)
	require.NoError(t, err)
	var impJob *canvasstore.QueueJob
	for i := range jobs2 {
		if jobs2[i].Kind == canvasstore.QueueKindImprove {
			impJob = &jobs2[i]
		}
	}
	require.NotNil(t, impJob)
	assert.Equal(t, canvasstore.QueueStatusDone, impJob.Status)
	assert.Contains(t, impJob.LogText, "AI deep scan skipped")
}
