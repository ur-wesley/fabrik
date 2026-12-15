package memory

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ur-wesley/fabrik/cli/internal/listen"
)

type UpdateOptions struct {
	Title    *string
	Body     *string
	Kind     *string
	TopicKey *string
	SymbolID *string
	ID       string
}

func Update(ctx context.Context, opt UpdateOptions) (Observation, error) {
	return updateWithHook(ctx, opt, nil)
}

// updateWithHook is Update with an optional test seam invoked after the
// observation row is read inside the transaction and before it is updated.
func updateWithHook(
	ctx context.Context, opt UpdateOptions, afterRead func(context.Context, *sql.Tx, string) error,
) (Observation, error) {
	id := strings.TrimSpace(opt.ID)
	if id == "" {
		return Observation{}, errors.New("fabrik: observation id is required")
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return Observation{}, err
	}
	defer releaseDB(db)

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return Observation{}, err
	}
	committed := false
	defer func() {
		if !committed {
			rollbackQuiet(tx)
		}
	}()

	// Read the current row inside the same immediate transaction as the
	// update: a stale read taken outside the tx could merge onto a row that
	// was tombstoned or edited concurrently.
	cur, err := scanObservationRow(tx.QueryRowContext(ctx, `
		SELECT id, session_id, project, kind, title, body, topic_key, symbol_id, created_at, updated_at
		FROM observations WHERE id = ? AND deleted_at IS NULL`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Observation{}, ErrNotFound
	}
	if err != nil {
		return Observation{}, err
	}

	title, body, kind, err := resolveUpdateContent(opt, cur)
	if err != nil {
		return Observation{}, err
	}
	topic, sym := resolveUpdateRefs(opt, cur)

	if afterRead != nil {
		if hookErr := afterRead(ctx, tx, id); hookErr != nil {
			return Observation{}, hookErr
		}
	}
	if persistErr := persistObservationUpdate(ctx, tx, id, title, body, kind, topic, sym); persistErr != nil {
		return Observation{}, persistErr
	}
	if commitErr := tx.Commit(); commitErr != nil {
		return Observation{}, commitErr
	}
	committed = true
	listen.SignalMemory() //nolint:contextcheck // no ctx API.
	return Get(ctx, id)
}

// resolveUpdateContent merges the supplied field overrides onto the current
// observation, validating the result.
func resolveUpdateContent(opt UpdateOptions, cur Observation) (string, string, string, error) {
	title := cur.Title
	body := cur.Body
	kind := cur.Kind
	if opt.Title != nil {
		title = strings.TrimSpace(*opt.Title)
		if title == "" {
			return "", "", "", errors.New("fabrik: title cannot be empty")
		}
		if utf8.RuneCountInString(title) > 200 {
			return "", "", "", errors.New("fabrik: title must be at most 200 runes")
		}
	}
	if opt.Body != nil {
		body = strings.TrimSpace(*opt.Body)
		if body == "" {
			return "", "", "", errors.New("fabrik: body cannot be empty")
		}
		if utf8.RuneCountInString(body) > 16000 {
			return "", "", "", errors.New("fabrik: body must be at most 16000 runes")
		}
	}
	if opt.Kind != nil {
		kind = *opt.Kind
		if !validKinds[kind] {
			return "", "", "", fmt.Errorf("fabrik: invalid kind %q", kind)
		}
	}
	return title, body, kind, nil
}

// resolveUpdateRefs merges the supplied nullable references onto the current
// observation, treating blank overrides as NULL.
func resolveUpdateRefs(opt UpdateOptions, cur Observation) (topic, sym sql.NullString) {
	if opt.TopicKey != nil {
		if t := strings.TrimSpace(*opt.TopicKey); t != "" {
			topic = sql.NullString{String: t, Valid: true}
		}
	} else if cur.TopicKey != nil {
		topic = sql.NullString{String: *cur.TopicKey, Valid: true}
	}
	if opt.SymbolID != nil {
		if s := strings.TrimSpace(*opt.SymbolID); s != "" {
			sym = sql.NullString{String: s, Valid: true}
		}
	} else if cur.SymbolID != nil {
		sym = sql.NullString{String: *cur.SymbolID, Valid: true}
	}
	return topic, sym
}

// persistObservationUpdate writes the merged observation row and rebuilds its
// FTS index entry.
func persistObservationUpdate(
	ctx context.Context, tx *sql.Tx, id, title, body, kind string, topic, sym sql.NullString,
) error {
	// Remove the old index entry while the content row still holds the old
	// title/body (external-content FTS5 deletes read the content row).
	if err := removeFTS(ctx, tx, id); err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, `
		UPDATE observations
		SET title = ?, body = ?, kind = ?, topic_key = ?, symbol_id = ?, updated_at = ?
		WHERE id = ? AND deleted_at IS NULL`,
		title, body, kind, topic, sym, time.Now().UTC().Format(time.RFC3339), id,
	)
	if err != nil {
		return err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		// The row was tombstoned (or vanished) after the in-tx read. Rolled
		// back by the caller; never insert an FTS entry for a missing row.
		return ErrNotFound
	}
	return insertFTS(ctx, tx, id, title, body)
}
