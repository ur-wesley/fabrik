package canvasstore

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/ideas"
)

// SetIdeaPositions stores map positions. Unknown or deleted ids are ignored so
// a stale map never fails a move.
func SetIdeaPositions(ctx context.Context, positions []ideas.Position) error {
	if len(positions) == 0 {
		return nil
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return err
	}
	defer releaseDB(db)
	tx, cleanup, err := beginWriteTx(ctx, db)
	if err != nil {
		return err
	}
	defer cleanup()
	for _, p := range positions {
		id := strings.TrimSpace(p.ID)
		if id == "" {
			return errors.New("fabrik: idea id is required")
		}
		if _, execErr := tx.ExecContext(ctx, `
			UPDATE ideas SET x = ?, y = ?, pinned = ?
			WHERE id = ? AND deleted_at IS NULL`,
			p.X, p.Y, boolToInt(p.Pinned), id); execErr != nil {
			return execErr
		}
	}
	return commitWriteTx(tx, cleanup)
}

// VisitIdea records that the user looked at an idea.
func VisitIdea(ctx context.Context, id string) error {
	id, err := requireID(id, "idea")
	if err != nil {
		return err
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return err
	}
	defer releaseDB(db)
	res, err := execWrite(ctx,
		db, `UPDATE ideas SET visited_at = ? WHERE id = ? AND deleted_at IS NULL`,
		nowRFC3339(), id)
	if err != nil {
		return err
	}
	return requireIdeaAffected(res, id)
}

// SetIdeaPrivate keeps an idea away from the AI. Going private clears label,
// concepts, question, AI tags and open suggestions; coming back queues it.
func SetIdeaPrivate(ctx context.Context, id string, private bool) error {
	id, err := requireID(id, "idea")
	if err != nil {
		return err
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return err
	}
	defer releaseDB(db)
	tx, cleanup, err := beginWriteTx(ctx, db)
	if err != nil {
		return err
	}
	defer cleanup()

	rec, err := getIdeaRecordQ(ctx, tx, id)
	if err != nil {
		return err
	}
	if rec.DeletedAt != "" {
		return fmt.Errorf("%w: %s", ErrIdeaNotFound, id)
	}
	if rec.Private == private {
		return nil
	}
	if err := updateIdeaPrivacyQ(ctx, tx, id, private, nowRFC3339()); err != nil {
		return err
	}
	return commitWriteTx(tx, cleanup)
}

func updateIdeaPrivacyQ(ctx context.Context, tx *sql.Tx, id string, private bool, ts string) error {
	if private {
		if err := clearIdeaAIDataQ(ctx, tx, id); err != nil {
			return err
		}
		if err := clearIdeaAIOriginQ(ctx, tx, id); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `
			UPDATE ideas SET private = 1, label = '', concepts_json = '[]',
			  question = '', ai_next_at = '', updated_at = ?
			WHERE id = ?`, ts, id)
		return err
	}
	_, err := tx.ExecContext(ctx, `
		UPDATE ideas SET private = 0, ai_status = ?, ai_attempts = 0,
		  ai_next_at = '', updated_at = ?
		WHERE id = ?`, string(ideas.AIPending), ts, id)
	return err
}

// DismissIdeaQuestion clears the open question and remembers it so a later AI
// answer cannot bring the same question back.
func DismissIdeaQuestion(ctx context.Context, id string) error {
	id, err := requireID(id, "idea")
	if err != nil {
		return err
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return err
	}
	defer releaseDB(db)
	tx, cleanup, err := beginWriteTx(ctx, db)
	if err != nil {
		return err
	}
	defer cleanup()

	rec, err := getIdeaRecordQ(ctx, tx, id)
	if err != nil {
		return err
	}
	if rec.DeletedAt != "" {
		return fmt.Errorf("%w: %s", ErrIdeaNotFound, id)
	}
	question := strings.TrimSpace(rec.Question)
	if question == "" {
		return nil
	}
	dismissed := parseIdeaStringList(rec.DismissedJSON)
	if !containsIdeaString(dismissed, question) {
		dismissed = append(dismissed, question)
	}
	raw, err := json.Marshal(dismissed)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE ideas SET question = '', dismissed_questions_json = ?, updated_at = ?
		WHERE id = ?`, string(raw), nowRFC3339(), id); err != nil {
		return err
	}
	return commitWriteTx(tx, cleanup)
}

// SetIdeaPromoted remembers the task or canvas thought created from an idea.
func SetIdeaPromoted(ctx context.Context, id, kind, ref string) error {
	id, err := requireID(id, "idea")
	if err != nil {
		return err
	}
	kind = strings.TrimSpace(kind)
	if kind != ideaPromotedTask && kind != ideaPromotedThought {
		return fmt.Errorf("fabrik: invalid promoted kind %q", kind)
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return err
	}
	defer releaseDB(db)
	res, err := execWrite(ctx, db, `
		UPDATE ideas SET promoted_kind = ?, promoted_ref = ?, updated_at = ?
		WHERE id = ? AND deleted_at IS NULL`,
		kind, strings.TrimSpace(ref), nowRFC3339(), id)
	if err != nil {
		return err
	}
	return requireIdeaAffected(res, id)
}

func normalizeIdeaTag(tag string) (string, error) {
	norm := ideas.NormalizeTag(tag)
	if norm == "" {
		return "", errors.New("fabrik: tag is required")
	}
	return norm, nil
}

func upsertIdeaTagQ(ctx context.Context, tx *sql.Tx, ideaID string, tag ideas.Tag, removed bool) error {
	var next int
	err := tx.QueryRowContext(ctx,
		`SELECT COALESCE(MAX(position), 0) + 1 FROM idea_tags WHERE idea_id = ?`,
		ideaID).Scan(&next)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO idea_tags (idea_id, tag, source, removed, position)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT(idea_id, tag) DO UPDATE SET
		  source = excluded.source, removed = excluded.removed`,
		ideaID, tag.Name, string(tag.Source), boolToInt(removed), next)
	return err
}

// AddIdeaTag adds a user tag. User tags are visible right away.
func AddIdeaTag(ctx context.Context, id, tag string) error {
	id, err := requireID(id, "idea")
	if err != nil {
		return err
	}
	norm, err := normalizeIdeaTag(tag)
	if err != nil {
		return err
	}
	return writeIdeaTagQ(ctx, id, ideas.Tag{Name: norm, Source: ideas.TagUser}, false)
}

// RemoveIdeaTag removes a tag and keeps a tombstone so the AI never adds it to
// this idea again.
func RemoveIdeaTag(ctx context.Context, id, tag string) error {
	id, err := requireID(id, "idea")
	if err != nil {
		return err
	}
	norm, err := normalizeIdeaTag(tag)
	if err != nil {
		return err
	}
	return writeIdeaTagQ(ctx, id, ideas.Tag{Name: norm, Source: ideas.TagUser}, true)
}

func writeIdeaTagQ(ctx context.Context, id string, tag ideas.Tag, removed bool) error {
	db, err := ensureDB(ctx)
	if err != nil {
		return err
	}
	defer releaseDB(db)
	tx, cleanup, err := beginWriteTx(ctx, db)
	if err != nil {
		return err
	}
	defer cleanup()
	if err := requireLiveIdeaQ(ctx, tx, id); err != nil {
		return err
	}
	if err := upsertIdeaTagQ(ctx, tx, id, tag, removed); err != nil {
		return err
	}
	return commitWriteTx(tx, cleanup)
}
