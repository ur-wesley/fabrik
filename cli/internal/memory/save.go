package memory

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ur-wesley/fabrik/cli/internal/listen"
	"github.com/ur-wesley/fabrik/cli/internal/store"
)

var (
	validKinds = map[string]bool{ //nolint:gochecknoglobals // lookup table, intentionally package-level and read-only.
		"decision": true, "bugfix": true, "pattern": true, "discovery": true, "handoff": true, "prompt": true,
	}
)

type SaveOptions struct {
	Title         string
	Body          string
	Kind          string
	TopicKey      string
	CapturePrompt string
	SymbolID      string
	Cwd           string
	Actor         string
}

func Save(ctx context.Context, opt SaveOptions) (Observation, error) {
	return saveWithID(ctx, opt, store.NewHashID)
}

func saveWithID(
	ctx context.Context, opt SaveOptions, newID func(string) (string, error),
) (Observation, error) {
	title, body, kind, err := normalizeSaveInput(opt)
	if err != nil {
		return Observation{}, err
	}

	db, err := ensureDB(ctx)
	if err != nil {
		return Observation{}, err
	}
	defer releaseDB(db)

	project, err := resolveCwdProject(opt.Cwd) //nolint:contextcheck // no ctx API.
	if err != nil {
		return Observation{}, err
	}

	sessionID, err := currentOpenSessionID(ctx, db, opt.Actor)
	if err != nil {
		return Observation{}, err
	}
	sym, topic := saveOptionalRefs(opt)

	for attempt := 0; attempt < maxIDAttempts; attempt++ {
		id, idErr := newID("o-")
		if idErr != nil {
			return Observation{}, idErr
		}
		created := time.Now().UTC().Format(time.RFC3339)
		tx, txErr := db.BeginTx(ctx, nil)
		if txErr != nil {
			return Observation{}, txErr
		}
		if persistErr := persistSaveObservation(
			ctx, tx, id, sessionID, topic, sym, project, kind, title, body, created,
		); persistErr != nil {
			rollbackQuiet(tx)
			if isUniqueConstraintError(persistErr) && attempt < maxIDAttempts-1 {
				continue
			}
			return Observation{}, persistErr
		}
		if commitErr := tx.Commit(); commitErr != nil {
			if isUniqueConstraintError(commitErr) && attempt < maxIDAttempts-1 {
				continue
			}
			return Observation{}, commitErr
		}

		listen.SignalMemory() //nolint:contextcheck // no ctx API.

		o := Observation{
			ID: id, Project: project, Kind: kind, Title: title, Body: body,
			CreatedAt: created, UpdatedAt: created,
		}
		if sessionID.Valid {
			o.SessionID = &sessionID.String
		}
		if sym.Valid {
			o.SymbolID = &sym.String
		}
		if topic.Valid {
			o.TopicKey = &topic.String
		}
		return o, nil
	}
	return Observation{}, errors.New("fabrik: could not allocate a unique observation id")
}

// normalizeSaveInput trims and validates the user-supplied save fields,
// applying the default kind when none is given.
func normalizeSaveInput(opt SaveOptions) (string, string, string, error) {
	title := strings.TrimSpace(opt.Title)
	body := strings.TrimSpace(opt.Body)
	if cap := strings.TrimSpace(opt.CapturePrompt); cap != "" && body == "" {
		body = cap
	}
	if title == "" {
		return "", "", "", errors.New("fabrik: --title is required")
	}
	if body == "" {
		return "", "", "", errors.New("fabrik: --body is required")
	}
	if utf8.RuneCountInString(title) > 200 {
		return "", "", "", errors.New("fabrik: --title must be at most 200 runes")
	}
	if utf8.RuneCountInString(body) > 16000 {
		return "", "", "", errors.New("fabrik: --body must be at most 16000 runes")
	}
	kind := opt.Kind
	if kind == "" {
		kind = "discovery"
	}
	if !validKinds[kind] {
		return "", "", "", fmt.Errorf("fabrik: invalid --kind %q", kind)
	}
	return title, body, kind, nil
}

// currentOpenSessionID returns the open session id attributed to actor, if
// any, without failing when no session row exists yet. A non-empty actor only
// matches sessions owned by that normalized actor; when the caller supplies no
// actor at all we fall back to the most recent open session for compatibility
// with callers that do not track identities.
func currentOpenSessionID(ctx context.Context, db *sql.DB, actor string) (sql.NullString, error) {
	rawActor := strings.TrimSpace(actor)
	normalized := NormalizeActor(rawActor)
	var sid string
	err := db.QueryRowContext(ctx, `
		SELECT id FROM sessions
		WHERE ended_at IS NULL AND actor = ?
		ORDER BY started_at DESC LIMIT 1`, normalized).Scan(&sid)
	if errors.Is(err, sql.ErrNoRows) && rawActor == "" {
		err = db.QueryRowContext(ctx, `
			SELECT id FROM sessions
			WHERE ended_at IS NULL
			ORDER BY started_at DESC LIMIT 1`).Scan(&sid)
	}
	if err == nil {
		return sql.NullString{String: sid, Valid: true}, nil
	}
	if errors.Is(err, sql.ErrNoRows) {
		return sql.NullString{}, nil
	}
	return sql.NullString{}, err
}

// saveOptionalRefs converts optional string fields to nullable columns,
// treating blank values as NULL.
func saveOptionalRefs(opt SaveOptions) (sym, topic sql.NullString) {
	if opt.SymbolID != "" {
		sym = sql.NullString{String: opt.SymbolID, Valid: true}
	}
	if opt.TopicKey != "" {
		topic = sql.NullString{String: strings.TrimSpace(opt.TopicKey), Valid: true}
	}
	return sym, topic
}

// persistSaveObservation inserts the observation row and its FTS index entry.
func persistSaveObservation(
	ctx context.Context,
	tx *sql.Tx,
	id string,
	sessionID, topic, sym sql.NullString,
	project, kind, title, body, created string,
) error {
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO observations
		  (id, session_id, project, kind, title, body, topic_key, symbol_id, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, sessionID, project, kind, title, body, topic, sym, created, created,
	); err != nil {
		return err
	}
	var rowid int64
	if err := tx.QueryRowContext(
		ctx, `SELECT rowid FROM observations WHERE id = ?`, id,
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

func PrintObservationJSON(w io.Writer, o Observation) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(o)
}
