package memory

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/clierr"
	"github.com/ur-wesley/fabrik/cli/internal/listen"
	"github.com/ur-wesley/fabrik/cli/internal/store"
)

var ErrNoOpenSession = errors.New("fabrik: no open session")

type SessionStartResult struct {
	Session
	Created bool `json:"created"`
}

type SessionSummaryOptions struct {
	Goal            string
	Discoveries     string
	Accomplished    string
	NextSteps       string
	Files           string
	Cwd             string
	Actor           string
	GoalSet         bool
	DiscoveriesSet  bool
	AccomplishedSet bool
	NextStepsSet    bool
	FilesSet        bool
}

func SessionStart(ctx context.Context, actor string) (SessionStartResult, error) {
	return sessionStartWithID(ctx, actor, store.NewHashID)
}

func sessionStartWithID(
	ctx context.Context, actor string, newID func(string) (string, error),
) (SessionStartResult, error) {
	actor = NormalizeActor(actor)
	db, err := ensureDB(ctx)
	if err != nil {
		return SessionStartResult{}, err
	}
	defer releaseDB(db)

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return SessionStartResult{}, err
	}
	committed := false
	defer func() {
		if !committed {
			rollbackQuiet(tx)
		}
	}()

	const openSessionQuery = `
		SELECT id, actor, started_at, ended_at, goal, discoveries, accomplished, next_steps, files
		FROM sessions WHERE ended_at IS NULL AND actor = ? ORDER BY started_at DESC LIMIT 1`
	existing, err := scanSessionRowQuery(ctx, tx, openSessionQuery, actor)
	if err == nil {
		return SessionStartResult{Session: *existing, Created: false}, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return SessionStartResult{}, err
	}

	for attempt := 0; attempt < maxIDAttempts; attempt++ {
		id, idErr := newID("s-")
		if idErr != nil {
			return SessionStartResult{}, idErr
		}
		started := time.Now().UTC().Format(time.RFC3339)
		_, execErr := tx.ExecContext(ctx, `INSERT INTO sessions (id, actor, started_at) VALUES (?, ?, ?)`, id, actor, started)
		if execErr != nil {
			if isOpenSessionActorConflict(execErr) {
				// Another process opened the actor's session first: return it.
				if sess, scanErr := scanSessionRowQuery(ctx, tx, openSessionQuery, actor); scanErr == nil {
					return SessionStartResult{Session: *sess, Created: false}, nil
				}
			}
			if isUniqueConstraintError(execErr) && attempt < maxIDAttempts-1 {
				continue
			}
			return SessionStartResult{}, execErr
		}
		if commitErr := tx.Commit(); commitErr != nil {
			return SessionStartResult{}, commitErr
		}
		committed = true
		listen.SignalMemory() //nolint:contextcheck // no ctx API.
		return SessionStartResult{
			Session: Session{ID: id, Actor: actor, StartedAt: started},
			Created: true,
		}, nil
	}
	return SessionStartResult{}, errors.New("fabrik: could not allocate a unique session id")
}

func SessionSummary(ctx context.Context, opt SessionSummaryOptions) (Session, error) {
	actor := NormalizeActor(opt.Actor)
	if !opt.GoalSet && !opt.DiscoveriesSet && !opt.AccomplishedSet && !opt.NextStepsSet && !opt.FilesSet {
		return Session{}, clierr.Usage(
			"fabrik: at least one of --goal, --discoveries, --accomplished, --next, or --files is required",
		)
	}

	db, err := ensureDB(ctx)
	if err != nil {
		return Session{}, err
	}
	defer releaseDB(db)

	s, err := scanSessionRow(ctx, db, `
		SELECT id, actor, started_at, ended_at, goal, discoveries, accomplished, next_steps, files
		FROM sessions WHERE ended_at IS NULL AND actor = ? ORDER BY started_at DESC LIMIT 1`, actor)
	if errors.Is(err, sql.ErrNoRows) {
		return Session{}, ErrNoOpenSession
	}
	if err != nil {
		return Session{}, err
	}

	applySessionSummaryFields(s, opt)

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return Session{}, err
	}
	if _, execErr := tx.ExecContext(ctx, `
		UPDATE sessions SET goal = ?, discoveries = ?, accomplished = ?, next_steps = ?, files = ?
		WHERE id = ?`,
		s.Goal, s.Discoveries, s.Accomplished, s.NextSteps, s.Files, s.ID,
	); execErr != nil {
		rollbackQuiet(tx)
		return Session{}, execErr
	}

	project, err := resolveCwdProject(opt.Cwd) //nolint:contextcheck // no ctx API.
	if err != nil {
		rollbackQuiet(tx)
		return Session{}, err
	}
	if handoffErr := insertHandoffObservation(ctx, tx, s, project); handoffErr != nil {
		rollbackQuiet(tx)
		return Session{}, handoffErr
	}
	if commitErr := tx.Commit(); commitErr != nil {
		return Session{}, commitErr
	}

	listen.SignalMemory() //nolint:contextcheck // no ctx API.
	return *s, nil
}

// applySessionSummaryFields copies the flagged summary fields onto the session.
func applySessionSummaryFields(s *Session, opt SessionSummaryOptions) {
	if opt.GoalSet {
		s.Goal = opt.Goal
	}
	if opt.DiscoveriesSet {
		s.Discoveries = opt.Discoveries
	}
	if opt.AccomplishedSet {
		s.Accomplished = opt.Accomplished
	}
	if opt.NextStepsSet {
		s.NextSteps = opt.NextSteps
	}
	if opt.FilesSet {
		s.Files = opt.Files
	}
}

// insertHandoffObservation persists the handoff observation distilled from the
// session summary together with its FTS index entry.
func insertHandoffObservation(ctx context.Context, tx *sql.Tx, s *Session, project string) error {
	title := "Session handoff"
	if strings.TrimSpace(s.Goal) != "" {
		title = strings.TrimSpace(s.Goal)
	}
	body := formatHandoffBody(*s)
	created := time.Now().UTC().Format(time.RFC3339)

	for attempt := 0; attempt < maxIDAttempts; attempt++ {
		obsID, err := store.NewHashID("o-")
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO observations (id, session_id, project, kind, title, body, created_at)
			VALUES (?, ?, ?, 'handoff', ?, ?, ?)`,
			obsID, s.ID, project, title, body, created,
		); err != nil {
			if isUniqueConstraintError(err) && attempt < maxIDAttempts-1 {
				continue
			}
			return err
		}
		var rowid int64
		if err := tx.QueryRowContext(
			ctx, `SELECT rowid FROM observations WHERE id = ?`, obsID,
		).Scan(&rowid); err != nil {
			return err
		}
		if _, err := tx.ExecContext(
			ctx,
			`INSERT INTO observations_fts (rowid, title, body) VALUES (?, ?, ?)`,
			rowid, title, body,
		); err != nil {
			return err
		}
		return nil
	}
	return errors.New("fabrik: could not allocate a unique observation id")
}

func SessionEnd(ctx context.Context, actor string) (Session, error) {
	actor = NormalizeActor(actor)
	db, err := ensureDB(ctx)
	if err != nil {
		return Session{}, err
	}
	defer releaseDB(db)

	s, err := scanSessionRow(ctx, db, `
		SELECT id, actor, started_at, ended_at, goal, discoveries, accomplished, next_steps, files
		FROM sessions WHERE ended_at IS NULL AND actor = ? ORDER BY started_at DESC LIMIT 1`, actor)
	if errors.Is(err, sql.ErrNoRows) {
		return Session{}, ErrNoOpenSession
	}
	if err != nil {
		return Session{}, err
	}

	ended := time.Now().UTC().Format(time.RFC3339)
	_, err = db.ExecContext(ctx, `UPDATE sessions SET ended_at = ? WHERE id = ?`, ended, s.ID)
	if err != nil {
		return Session{}, err
	}
	s.EndedAt = &ended
	listen.SignalMemory() //nolint:contextcheck // no ctx API.
	return *s, nil
}

func formatHandoffBody(s Session) string {
	var b strings.Builder
	if s.Goal != "" {
		b.WriteString("Goal: ")
		b.WriteString(s.Goal)
		b.WriteByte('\n')
	}
	if s.Discoveries != "" {
		b.WriteString("Discoveries: ")
		b.WriteString(s.Discoveries)
		b.WriteByte('\n')
	}
	if s.Accomplished != "" {
		b.WriteString("Accomplished: ")
		b.WriteString(s.Accomplished)
		b.WriteByte('\n')
	}
	if s.NextSteps != "" {
		b.WriteString("Next: ")
		b.WriteString(s.NextSteps)
		b.WriteByte('\n')
	}
	if s.Files != "" {
		b.WriteString("Files:\n")
		b.WriteString(s.Files)
		if !strings.HasSuffix(s.Files, "\n") {
			b.WriteByte('\n')
		}
	}
	return strings.TrimRight(b.String(), "\n")
}

func PrintSessionStartJSON(w io.Writer, r SessionStartResult) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(r)
}

func PrintSessionJSON(w io.Writer, s Session) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(s)
}

func PrintSessionStart(w io.Writer, r SessionStartResult) {
	state := "existing"
	if r.Created {
		state = "created"
	}
	writef(w, "session %s (%s)\n", r.ID, state)
}

func PrintSession(w io.Writer, s Session) {
	state := "open"
	if s.EndedAt != nil {
		state = "closed"
	}
	writef(w, "session %s (%s)\n", s.ID, state)
}
