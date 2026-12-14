package usage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/ur-wesley/fabrik/cli/internal/listen"
	"github.com/ur-wesley/fabrik/cli/internal/memory"
	"github.com/ur-wesley/fabrik/cli/internal/store"
)

const (
	// mcpUsageQueueCapacity bounds the buffered MCP tool usage events. A full
	// queue drops events instead of delaying a tool response.
	mcpUsageQueueCapacity = 256
	// mcpUsageWriteTimeout bounds one background write so a stuck SQLite write
	// cannot wedge the writer forever.
	mcpUsageWriteTimeout = 10 * time.Second
)

var (
	//nolint:gochecknoglobals // read-only host allow-list, intentionally package-level.
	validHosts = map[string]bool{
		"cursor": true, "pi": true, "opencode": true, "antigravity": true, "fabrik-mcp": true,
	}
	//nolint:gochecknoglobals // read-only kind allow-list, intentionally package-level.
	validKinds = map[string]bool{
		"question": true, "tool": true, "agent": true, "skill": true, "turn": true,
	}
)

// Event holds usage event fields.
//
//nolint:govet // fieldalignment: stable JSON field order; layout churn not worth it.
type Event struct {
	DurationMs  int    `json:"duration_ms,omitempty"`
	BytesIn     int    `json:"bytes_in,omitempty"`
	BytesOut    int    `json:"bytes_out,omitempty"`
	Host        string `json:"host"`
	Project     string `json:"project,omitempty"`
	HostSession string `json:"host_session,omitempty"`
	Kind        string `json:"kind"`
	Name        string `json:"name,omitempty"`
	Status      string `json:"status,omitempty"`
	Preview     string `json:"preview,omitempty"`
	Actor       string `json:"actor,omitempty"`
	Cwd         string `json:"cwd,omitempty"`
}

func Disabled() bool {
	return strings.EqualFold(strings.TrimSpace(os.Getenv("FABRIK_USAGE")), "off")
}

func Record(ctx context.Context, ev Event) error {
	if Disabled() {
		return nil
	}
	host, kind, status, preview, err := normalizeUsageEvent(ev)
	if err != nil {
		return err
	}

	project := strings.TrimSpace(ev.Project)
	if project == "" {
		//nolint:contextcheck // store.RepoRoot shells out to git; no context API exists upstream.
		project = resolveUsageProject(ev.Cwd)
	}

	db, err := memory.DB(ctx)
	if err != nil {
		return err
	}
	defer memory.CloseDB(db)

	sessionID, actor, err := resolveUsageSession(ctx, host, ev.Actor)
	if err != nil {
		return err
	}

	return insertUsageEvent(ctx, db, host, project, sessionID, actor, kind, status, ev, preview)
}

func normalizeUsageEvent(ev Event) (host, kind, status, preview string, err error) {
	host = strings.TrimSpace(ev.Host)
	if host == "" {
		return "", "", "", "", errors.New("fabrik: usage host is required")
	}
	if !validHosts[host] {
		return "", "", "", "", fmt.Errorf("fabrik: invalid usage host %q", host)
	}
	kind = strings.TrimSpace(ev.Kind)
	if kind == "" {
		return "", "", "", "", errors.New("fabrik: usage kind is required")
	}
	if !validKinds[kind] {
		return "", "", "", "", fmt.Errorf("fabrik: invalid usage kind %q", kind)
	}
	status = strings.TrimSpace(ev.Status)
	if status == "" {
		status = "ok"
	}
	if status != "ok" && status != "error" {
		return "", "", "", "", fmt.Errorf("fabrik: invalid usage status %q", status)
	}
	preview = ev.Preview
	if utf8.RuneCountInString(preview) > 512 {
		preview = string([]rune(preview)[:512])
	}
	return host, kind, status, preview, nil
}

func resolveUsageProject(cwd string) string {
	dir := strings.TrimSpace(cwd)
	if dir == "" {
		var err error
		dir, err = os.Getwd()
		if err != nil {
			return ""
		}
	}
	root, ok := store.RepoRoot(dir)
	if ok {
		return root
	}
	return ""
}

func resolveUsageSession(
	ctx context.Context,
	host, rawActor string,
) (sql.NullString, string, error) {
	actor := strings.TrimSpace(rawActor)
	if actor == "" && host != "fabrik-mcp" {
		actor = host
	}
	if actor == "" {
		return sql.NullString{}, "", nil
	}
	if host == "fabrik-mcp" {
		actor = memory.NormalizeActor(actor)
	}
	if _, err := memory.SessionStart(ctx, actor); err != nil {
		return sql.NullString{}, "", err
	}
	sid, err := memory.OpenSessionID(ctx, actor)
	if err != nil {
		return sql.NullString{}, "", err
	}
	if sid == "" {
		return sql.NullString{}, actor, nil
	}
	return sql.NullString{String: sid, Valid: true}, actor, nil
}

func insertUsageEvent(
	ctx context.Context,
	db *sql.DB,
	host, project string,
	sessionID sql.NullString,
	_ string,
	kind, status string,
	ev Event,
	preview string,
) error {
	id, err := store.NewHashID("u-")
	if err != nil {
		return err
	}
	created := time.Now().UTC().Format(time.RFC3339)
	_, err = db.ExecContext(ctx, `
		INSERT INTO usage_events (
			id, created_at, host, project, session_id, host_session, kind, name,
			status, duration_ms, bytes_in, bytes_out, preview
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, created, host, project, sessionID, strings.TrimSpace(ev.HostSession),
		kind, strings.TrimSpace(ev.Name), status, ev.DurationMs, ev.BytesIn, ev.BytesOut, preview,
	)
	if err != nil {
		return err
	}
	//nolint:contextcheck // listen.SignalMemory is fire-and-forget with no context API; out of scope here.
	listen.SignalMemory()
	return nil
}

func RecordFromReader(ctx context.Context, r io.Reader) error {
	var ev Event
	if err := json.NewDecoder(r).Decode(&ev); err != nil {
		return fmt.Errorf("fabrik: usage record JSON: %w", err)
	}
	return Record(ctx, ev)
}

func RecordMCPTool(
	ctx context.Context,
	toolName string,
	duration time.Duration,
	isError bool,
	cwd string,
	actor string,
) error {
	if Disabled() {
		return nil
	}
	status := "ok"
	if isError {
		status = "error"
	}
	if ctx == nil {
		ctx = context.Background()
	}
	// Detach from the request lifetime: the tool response returns before this is
	// written, so a cancelled request context must not poison the background write.
	enqueueMCPUsage(context.WithoutCancel(ctx), Event{
		Host:       "fabrik-mcp",
		Kind:       "tool",
		Name:       toolName,
		Status:     status,
		DurationMs: int(duration.Milliseconds()),
		Cwd:        cwd,
		Actor:      actor,
	})
	return nil
}

// mcpUsageJob is one queued MCP tool usage write.
type mcpUsageJob struct {
	ctx context.Context
	ev  Event
}

// mcpUsageQueue is the bounded, single-writer queue that keeps SQLite usage
// writes off the MCP tool response path.
type mcpUsageQueue struct {
	jobs     chan mcpUsageJob
	inflight sync.WaitGroup
	dropped  atomic.Uint64
}

var (
	mcpUsageOnce sync.Once //nolint:gochecknoglobals // lazy queue bootstrap, process-wide.
	//nolint:gochecknoglobals // set once inside mcpUsageOnce.
	mcpUsageQP atomic.Pointer[mcpUsageQueue]
	//nolint:gochecknoglobals // test seam: replaces the SQLite write in the writer loop.
	mcpUsageWriteForTest atomic.Pointer[mcpUsageWriteHook]
)

// mcpUsageWriteHook wraps the optional test replacement for Record.
type mcpUsageWriteHook struct {
	fn func(ctx context.Context, ev Event)
}

func mcpUsageQueueHandle() *mcpUsageQueue {
	if q := mcpUsageQP.Load(); q != nil {
		return q
	}
	mcpUsageOnce.Do(func() {
		q := &mcpUsageQueue{jobs: make(chan mcpUsageJob, mcpUsageQueueCapacity)}
		mcpUsageQP.Store(q)
		go q.run()
	})
	return mcpUsageQP.Load()
}

func (q *mcpUsageQueue) run() {
	for job := range q.jobs {
		q.runJob(job)
	}
}

// runJob writes one queued event. The timeout is detached from the request so a
// cancelled tool request can never poison the write, and Done is always paired.
func (q *mcpUsageQueue) runJob(job mcpUsageJob) {
	defer q.inflight.Done()
	ctx, cancel := context.WithTimeout(job.ctx, mcpUsageWriteTimeout)
	defer cancel()
	if hook := mcpUsageWriteForTest.Load(); hook != nil {
		hook.fn(ctx, job.ev)
		return
	}
	//nolint:errcheck // best-effort telemetry; failures must never surface
	_ = Record(ctx, job.ev)
}

// enqueueMCPUsage never blocks: a full queue drops the event and counts it.
func enqueueMCPUsage(ctx context.Context, ev Event) {
	q := mcpUsageQueueHandle()
	q.inflight.Add(1)
	select {
	case q.jobs <- mcpUsageJob{ctx: ctx, ev: ev}:
	default:
		q.inflight.Done()
		q.dropped.Add(1)
	}
}

// FlushMCPUsage waits until every queued MCP tool usage write finished, bounded
// by ctx. Long-lived hosts call it on graceful shutdown; tests use it so the
// background writer is deterministic.
func FlushMCPUsage(ctx context.Context) error {
	q := mcpUsageQP.Load()
	if q == nil {
		return nil
	}
	done := make(chan struct{})
	go func() {
		q.inflight.Wait()
		close(done)
	}()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// DroppedMCPUsage reports how many MCP tool usage events were dropped because
// the queue was full. It is a health signal, not an error path.
func DroppedMCPUsage() uint64 {
	q := mcpUsageQP.Load()
	if q == nil {
		return 0
	}
	return q.dropped.Load()
}

// SetMCPUsageWriterForTest replaces the queue's SQLite writer, so tests can
// observe queueing without touching a store. Pass nil to restore the real writer.
func SetMCPUsageWriterForTest(fn func(ctx context.Context, ev Event)) {
	if fn == nil {
		mcpUsageWriteForTest.Store(nil)
		return
	}
	mcpUsageWriteForTest.Store(&mcpUsageWriteHook{fn: fn})
}

// ResetMCPUsageForTest restores the real writer and clears the drop counter.
func ResetMCPUsageForTest() {
	mcpUsageWriteForTest.Store(nil)
	if q := mcpUsageQP.Load(); q != nil {
		q.dropped.Store(0)
	}
}
