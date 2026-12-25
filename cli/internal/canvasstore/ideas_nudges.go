package canvasstore

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/ur-wesley/fabrik/cli/internal/ideas"
)

// GetIdea returns one live idea.
func GetIdea(ctx context.Context, id string) (ideas.Idea, error) {
	db, err := ensureDB(ctx)
	if err != nil {
		return ideas.Idea{}, err
	}
	defer releaseDB(db)
	if err := requireLiveIdeaQ(ctx, db, id); err != nil {
		return ideas.Idea{}, err
	}
	rec, err := getIdeaRecordQ(ctx, db, id)
	if err != nil {
		return ideas.Idea{}, err
	}
	return rec.toIdea(nil), nil
}

// GetIdeaNudges returns the stored questions and directions for the idea's
// current text. Without any, both lists are empty.
func GetIdeaNudges(ctx context.Context, id string) (ideas.Nudges, error) {
	out := ideas.Nudges{IdeaID: id, Questions: []string{}, Directions: []string{}}
	db, err := ensureDB(ctx)
	if err != nil {
		return out, err
	}
	defer releaseDB(db)
	var questions, directions string
	err = db.QueryRowContext(ctx, `
		SELECT n.revision, n.questions_json, n.directions_json, n.provider, n.model, n.created_at
		FROM idea_nudges n JOIN ideas i ON i.id = n.idea_id
		WHERE n.idea_id = ? AND n.revision = i.revision AND i.private = 0 AND i.deleted_at IS NULL`, id).
		Scan(&out.Revision, &questions, &directions, &out.Provider, &out.Model, &out.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return out, nil
	}
	if err != nil {
		return out, err
	}
	out.Questions = parseIdeaStringList(questions)
	out.Directions = parseIdeaStringList(directions)
	return out, nil
}

// SaveIdeaNudges replaces the stored questions and directions. It reports false
// and stores nothing when the idea changed, was deleted or became private.
func SaveIdeaNudges(ctx context.Context, in ideas.Nudges) (bool, error) {
	questions, err := json.Marshal(in.Questions)
	if err != nil {
		return false, err
	}
	directions, err := json.Marshal(in.Directions)
	if err != nil {
		return false, err
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return false, err
	}
	defer releaseDB(db)
	res, err := execWrite(ctx, db, `
		INSERT INTO idea_nudges
		  (idea_id, revision, questions_json, directions_json, provider, model, created_at)
		SELECT id, revision, ?, ?, ?, ?, ? FROM ideas
		WHERE id = ? AND revision = ? AND private = 0 AND deleted_at IS NULL
		ON CONFLICT(idea_id) DO UPDATE SET
		  revision = excluded.revision, questions_json = excluded.questions_json,
		  directions_json = excluded.directions_json, provider = excluded.provider,
		  model = excluded.model, created_at = excluded.created_at`,
		string(questions), string(directions), in.Provider, in.Model, in.CreatedAt,
		in.IdeaID, in.Revision)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// clearIdeaAIOriginQ forgets nudges and the answering model of an idea that
// became private.
func clearIdeaAIOriginQ(ctx context.Context, tx *sql.Tx, id string) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM idea_nudges WHERE idea_id = ?`, id); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx,
		`UPDATE ideas SET ai_provider = '', ai_model = '' WHERE id = ?`, id)
	return err
}
