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
	"time"
	"unicode/utf8"

	"github.com/ur-wesley/fabrik/cli/internal/listen"
	"github.com/ur-wesley/fabrik/cli/internal/memory"
	"github.com/ur-wesley/fabrik/cli/internal/store"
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
	status := "ok"
	if isError {
		status = "error"
	}
	return Record(ctx, Event{
		Host:       "fabrik-mcp",
		Kind:       "tool",
		Name:       toolName,
		Status:     status,
		DurationMs: int(duration.Milliseconds()),
		Cwd:        cwd,
		Actor:      actor,
	})
}
