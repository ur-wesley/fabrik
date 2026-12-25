package canvasstore

import (
	"context"
	"database/sql"
	"time"
)

// DeleteIdea soft-deletes an idea, closes the gap in the sheet and bumps the
// sheet revision. Deleting an already deleted idea is a no-op.
func DeleteIdea(ctx context.Context, id string) error {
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
		return nil
	}
	ts := nowRFC3339()
	if _, err := tx.ExecContext(ctx,
		`UPDATE ideas SET deleted_at = ?, updated_at = ? WHERE id = ?`,
		ts, ts, id); err != nil {
		return err
	}
	if err := densifySheetPositions(ctx, tx, rec.SheetID); err != nil {
		return err
	}
	if err := bumpIdeaSheetRevision(ctx, tx, rec.SheetID, ts); err != nil {
		return err
	}
	return commitWriteTx(tx, cleanup)
}

// RestoreIdea undoes DeleteIdea: it puts the idea back near its old position,
// keeps the positions dense and bumps the sheet revision.
func RestoreIdea(ctx context.Context, id string) error {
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
	if rec.DeletedAt == "" {
		return nil
	}
	live, err := queryIdeaRecords(ctx, tx, `SELECT `+ideaSelectCols+`
		FROM ideas WHERE sheet_id = ? AND deleted_at IS NULL
		ORDER BY position ASC, id ASC`, rec.SheetID)
	if err != nil {
		return err
	}
	at := rec.Position
	if at < 0 {
		at = 0
	}
	if at > len(live) {
		at = len(live)
	}
	for i, r := range live {
		want := i
		if i >= at {
			want = i + 1
		}
		if r.Position == want {
			continue
		}
		if _, execErr := tx.ExecContext(ctx,
			`UPDATE ideas SET position = ? WHERE id = ?`, want, r.ID); execErr != nil {
			return execErr
		}
	}
	ts := nowRFC3339()
	if _, err := tx.ExecContext(ctx, `
		UPDATE ideas SET deleted_at = NULL, position = ?, updated_at = ?
		WHERE id = ?`, at, ts, id); err != nil {
		return err
	}
	if err := bumpIdeaSheetRevision(ctx, tx, rec.SheetID, ts); err != nil {
		return err
	}
	return commitWriteTx(tx, cleanup)
}

// PurgeDeletedIdeas removes ideas deleted before the cutoff, together with
// their tags and links, and returns how many ideas were removed.
func PurgeDeletedIdeas(ctx context.Context, before time.Time) (int, error) {
	db, err := ensureDB(ctx)
	if err != nil {
		return 0, err
	}
	defer releaseDB(db)
	tx, cleanup, err := beginWriteTx(ctx, db)
	if err != nil {
		return 0, err
	}
	defer cleanup()
	recs, err := queryIdeaRecords(ctx, tx, `SELECT `+ideaSelectCols+`
		FROM ideas WHERE deleted_at IS NOT NULL`)
	if err != nil {
		return 0, err
	}
	purged := 0
	for _, rec := range recs {
		at, ok := parseIdeaTime(rec.DeletedAt)
		if !ok || !at.Before(before) {
			continue
		}
		if err := purgeIdeaQ(ctx, tx, rec.ID); err != nil {
			return 0, err
		}
		purged++
	}
	if err := commitWriteTx(tx, cleanup); err != nil {
		return 0, err
	}
	return purged, nil
}

func purgeIdeaQ(ctx context.Context, tx *sql.Tx, id string) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM idea_tags WHERE idea_id = ?`, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM idea_links WHERE a_id = ? OR b_id = ?`, id, id); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `DELETE FROM ideas WHERE id = ?`, id)
	return err
}
