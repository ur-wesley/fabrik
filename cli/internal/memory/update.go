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
	id := strings.TrimSpace(opt.ID)
	if id == "" {
		return Observation{}, errors.New("fabrik: observation id is required")
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return Observation{}, err
	}
	defer releaseDB(db)

	cur, err := Get(ctx, id)
	if err != nil {
		return Observation{}, err
	}
	title, body, kind, err := resolveUpdateContent(opt, cur)
	if err != nil {
		return Observation{}, err
	}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return Observation{}, err
	}
	topic, sym := resolveUpdateRefs(opt, cur)
	if persistErr := persistObservationUpdate(ctx, tx, id, title, body, kind, topic, sym); persistErr != nil {
		rollbackQuiet(tx)
		return Observation{}, persistErr
	}
	if commitErr := tx.Commit(); commitErr != nil {
		return Observation{}, commitErr
	}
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
	if _, err := tx.ExecContext(ctx, `
		UPDATE observations
		SET title = ?, body = ?, kind = ?, topic_key = ?, symbol_id = ?, updated_at = ?
		WHERE id = ? AND deleted_at IS NULL`,
		title, body, kind, topic, sym, time.Now().UTC().Format(time.RFC3339), id,
	); err != nil {
		return err
	}
	return insertFTS(ctx, tx, id, title, body)
}
