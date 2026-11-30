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
	validHosts = map[string]bool{
		"cursor": true, "pi": true, "opencode": true, "antigravity": true, "fabrik-mcp": true,
	}
	validKinds = map[string]bool{
		"question": true, "tool": true, "agent": true, "skill": true, "turn": true,
	}
)

type Event struct {
	Host        string `json:"host"`
	Project     string `json:"project,omitempty"`
	HostSession string `json:"host_session,omitempty"`
	Kind        string `json:"kind"`
	Name        string `json:"name,omitempty"`
	Status      string `json:"status,omitempty"`
	DurationMs  int    `json:"duration_ms,omitempty"`
	BytesIn     int    `json:"bytes_in,omitempty"`
	BytesOut    int    `json:"bytes_out,omitempty"`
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
	host := strings.TrimSpace(ev.Host)
	if host == "" {
		return errors.New("fabrik: usage host is required")
	}
	if !validHosts[host] {
		return fmt.Errorf("fabrik: invalid usage host %q", host)
	}
	kind := strings.TrimSpace(ev.Kind)
	if kind == "" {
		return errors.New("fabrik: usage kind is required")
	}
	if !validKinds[kind] {
		return fmt.Errorf("fabrik: invalid usage kind %q", kind)
	}
	status := strings.TrimSpace(ev.Status)
	if status == "" {
		status = "ok"
	}
	if status != "ok" && status != "error" {
		return fmt.Errorf("fabrik: invalid usage status %q", status)
	}

	preview := ev.Preview
	if utf8.RuneCountInString(preview) > 512 {
		preview = string([]rune(preview)[:512])
	}

	project := strings.TrimSpace(ev.Project)
	if project == "" {
		cwd := ev.Cwd
		if cwd == "" {
			var err error
			cwd, err = os.Getwd()
			if err != nil {
				return err
			}
		}
		root, ok := store.RepoRoot(cwd)
		if ok {
			project = root
		}
	}

	db, err := memory.DB(ctx)
	if err != nil {
		return err
	}
	defer memory.CloseDB(db)

	actor := strings.TrimSpace(ev.Actor)
	if actor == "" && host != "fabrik-mcp" {
		actor = host
	}
	sessionID := sql.NullString{}
	if host == "fabrik-mcp" {
		actor = memory.NormalizeActor(actor)
		if _, err := memory.SessionStart(ctx, actor); err != nil {
			return err
		}
	}
	if actor != "" {
		if host != "fabrik-mcp" {
			if _, err := memory.SessionStart(ctx, actor); err != nil {
				return err
			}
		}
		sid, err := memory.OpenSessionID(ctx, actor)
		if err != nil {
			return err
		}
		if sid != "" {
			sessionID = sql.NullString{String: sid, Valid: true}
		}
	}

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

func RecordMCPTool(ctx context.Context, toolName string, duration time.Duration, isError bool, cwd string, actor string) error {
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
