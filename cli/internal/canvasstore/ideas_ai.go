package canvasstore

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/ideas"
)

// PendingIdeas returns live, non-private ideas waiting for the AI whose next
// attempt is due, oldest change first. Tags are raw (AI tags included).
func PendingIdeas(ctx context.Context, now time.Time, limit int) ([]ideas.Idea, error) {
	db, err := ensureDB(ctx)
	if err != nil {
		return nil, err
	}
	defer releaseDB(db)
	recs, err := queryIdeaRecords(ctx, db, `SELECT `+ideaSelectCols+`
		FROM ideas WHERE deleted_at IS NULL AND private = 0 AND ai_status = ?
		ORDER BY updated_at ASC, id ASC`, string(ideas.AIPending))
	if err != nil {
		return nil, err
	}
	tags, err := loadRawTagsByIdea(ctx, db, true)
	if err != nil {
		return nil, err
	}
	out := make([]ideas.Idea, 0, len(recs))
	for _, r := range recs {
		if limit > 0 && len(out) >= limit {
			break
		}
		if !ideaNextAtDue(r.AINextAt, now) {
			continue
		}
		out = append(out, r.toIdea(tags[r.ID]))
	}
	return out, nil
}

// AIContextIdeas returns every live non-private idea with raw tags and
// concepts, for choosing AI context. Private and deleted ideas never appear.
func AIContextIdeas(ctx context.Context) ([]ideas.Idea, error) {
	db, err := ensureDB(ctx)
	if err != nil {
		return nil, err
	}
	defer releaseDB(db)
	recs, err := queryIdeaRecords(ctx, db, `SELECT `+ideaSelectCols+`
		FROM ideas WHERE deleted_at IS NULL AND private = 0
		ORDER BY created_at ASC, id ASC`)
	if err != nil {
		return nil, err
	}
	tags, err := loadRawTagsByIdea(ctx, db, true)
	if err != nil {
		return nil, err
	}
	out := make([]ideas.Idea, 0, len(recs))
	for _, r := range recs {
		out = append(out, r.toIdea(tags[r.ID]))
	}
	return out, nil
}

// ideaTagState is the tag bookkeeping of one idea while AI tags are added.
type ideaTagState struct {
	active  map[string]bool
	removed map[string]bool
	aiCount int
	nextPos int
}

func loadIdeaTagState(ctx context.Context, q sqlQuerier, ideaID string) (ideaTagState, error) {
	rows, err := q.QueryContext(ctx,
		`SELECT tag, source, removed, position FROM idea_tags WHERE idea_id = ?`, ideaID)
	if err != nil {
		return ideaTagState{}, err
	}
	defer closeQuiet(rows)
	st := ideaTagState{active: map[string]bool{}, removed: map[string]bool{}}
	for rows.Next() {
		var tag, source string
		var removed, pos int
		if scanErr := rows.Scan(&tag, &source, &removed, &pos); scanErr != nil {
			return ideaTagState{}, scanErr
		}
		if pos+1 > st.nextPos {
			st.nextPos = pos + 1
		}
		if removed == 1 {
			st.removed[tag] = true
			continue
		}
		st.active[tag] = true
		if source == string(ideas.TagAI) {
			st.aiCount++
		}
	}
	return st, rows.Err()
}

// addAITagsQ adds normalized AI tags that are neither removed nor present,
// capped at ideas.MaxTagsPerIdea active AI tags per idea.
func addAITagsQ(ctx context.Context, tx *sql.Tx, ideaID string, tags []string) error {
	st, err := loadIdeaTagState(ctx, tx, ideaID)
	if err != nil {
		return err
	}
	for _, raw := range tags {
		if st.aiCount >= ideas.MaxTagsPerIdea {
			break
		}
		norm := ideas.NormalizeTag(raw)
		if norm == "" || st.removed[norm] || st.active[norm] {
			continue
		}
		if _, execErr := tx.ExecContext(ctx, `
			INSERT INTO idea_tags (idea_id, tag, source, removed, position)
			VALUES (?, ?, ?, 0, ?)`,
			ideaID, norm, string(ideas.TagAI), st.nextPos); execErr != nil {
			return execErr
		}
		st.nextPos++
		st.aiCount++
		st.active[norm] = true
	}
	return nil
}

// AddLocalIdeaTags adds locally matched tags as AI tags. A different revision
// or a private/deleted idea is silently ignored: the match is stale.
func AddLocalIdeaTags(ctx context.Context, id string, revision int, tags []string) error {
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
	if rec.DeletedAt != "" || rec.Private || rec.Revision != revision {
		return nil
	}
	if err := addAITagsQ(ctx, tx, id, tags); err != nil {
		return err
	}
	return commitWriteTx(tx, cleanup)
}

// ApplyIdeaEnrichments stores the validated answers of one AI call in one
// transaction and returns the IDs it accepted. An answer whose idea is gone,
// private or at a different revision is skipped. Open suggestions of all
// accepted ideas are cleared before new ones are added, so two ideas of the
// same batch can suggest each other.
func ApplyIdeaEnrichments(ctx context.Context, batch []ideas.Enrichment) ([]string, error) {
	db, err := ensureDB(ctx)
	if err != nil {
		return nil, err
	}
	defer releaseDB(db)
	tx, cleanup, err := beginWriteTx(ctx, db)
	if err != nil {
		return nil, err
	}
	defer cleanup()
	ts := nowRFC3339()
	accepted := make([]ideas.Enrichment, 0, len(batch))
	applied := make([]string, 0, len(batch))
	for _, e := range batch {
		ok, applyErr := applyEnrichmentQ(ctx, tx, e)
		if applyErr != nil {
			return nil, applyErr
		}
		if !ok {
			continue
		}
		accepted = append(accepted, e)
		applied = append(applied, e.IdeaID)
	}
	for _, e := range accepted {
		if err := applyEnrichmentLinksQ(ctx, tx, e.IdeaID, e.Links, ts); err != nil {
			return nil, err
		}
	}
	if err := commitWriteTx(tx, cleanup); err != nil {
		return nil, err
	}
	return applied, nil
}

// applyEnrichmentQ stores everything but the links and clears the idea's old AI
// tags and open suggestions. updated_at stays: it tracks the user's changes.
func applyEnrichmentQ(ctx context.Context, tx *sql.Tx, e ideas.Enrichment) (bool, error) {
	rec, err := getIdeaRecordQ(ctx, tx, e.IdeaID)
	if errors.Is(err, ErrIdeaNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if rec.DeletedAt != "" || rec.Private || rec.Revision != e.Revision {
		return false, nil
	}
	label := rec.Label
	if trimmed := strings.TrimSpace(e.Label); trimmed != "" {
		label = trimmed
	}
	question := rec.Question
	if q := strings.TrimSpace(e.Question); q != "" &&
		!containsIdeaString(parseIdeaStringList(rec.DismissedJSON), q) {
		question = q
	}
	concepts := e.Concepts
	if concepts == nil {
		concepts = []string{}
	}
	conceptsJSON, err := json.Marshal(concepts)
	if err != nil {
		return false, err
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE ideas SET label = ?, concepts_json = ?, question = ?,
		  ai_status = ?, ai_attempts = 0, ai_next_at = '',
		  ai_provider = COALESCE(NULLIF(?, ''), ai_provider),
		  ai_model = COALESCE(NULLIF(?, ''), ai_model)
		WHERE id = ?`,
		label, string(conceptsJSON), question, string(ideas.AIDone),
		e.Provider, e.Model, rec.ID); err != nil {
		return false, err
	}
	if err := clearIdeaAIDataQ(ctx, tx, rec.ID); err != nil {
		return false, err
	}
	if err := addAITagsQ(ctx, tx, rec.ID, e.Tags); err != nil {
		return false, err
	}
	return true, nil
}

func applyEnrichmentLinksQ(
	ctx context.Context, tx *sql.Tx, ideaID string,
	suggestions []ideas.LinkSuggestion, ts string,
) error {
	seen := make(map[string]bool, len(suggestions))
	for _, s := range suggestions {
		targetID := strings.TrimSpace(s.TargetID)
		if targetID == "" || targetID == ideaID {
			continue
		}
		a, b := orderIdeaPair(ideaID, targetID)
		key := a + "\x00" + b
		if seen[key] {
			continue
		}
		ok, err := enrichmentTargetAllowedQ(ctx, tx, targetID)
		if err != nil {
			return err
		}
		if !ok {
			continue
		}
		taken, err := ideaLinkPairTakenQ(ctx, tx, a, b)
		if err != nil {
			return err
		}
		if taken {
			continue
		}
		roomA, err := ideaLinkHasSuggestRoomQ(ctx, tx, ideaID)
		if err != nil {
			return err
		}
		if !roomA {
			continue
		}
		roomB, err := ideaLinkHasSuggestRoomQ(ctx, tx, targetID)
		if err != nil {
			return err
		}
		if !roomB {
			continue
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO idea_links (a_id, b_id, state, relation, reason, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?)`,
			a, b, string(ideas.LinkSuggested), string(s.Relation), s.Reason, ts, ts); err != nil {
			return err
		}
		seen[key] = true
	}
	return nil
}

func enrichmentTargetAllowedQ(ctx context.Context, q sqlQuerier, id string) (bool, error) {
	var private int
	var deleted sql.NullString
	err := q.QueryRowContext(ctx,
		`SELECT private, deleted_at FROM ideas WHERE id = ?`, id).Scan(&private, &deleted)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if deleted.Valid {
		return false, nil
	}
	return private == 0, nil
}

func ideaLinkPairTakenQ(ctx context.Context, q sqlQuerier, a, b string) (bool, error) {
	var n int
	err := q.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM idea_links WHERE a_id = ? AND b_id = ?`, a, b).Scan(&n)
	return n > 0, err
}

func ideaLinkHasSuggestRoomQ(ctx context.Context, q sqlQuerier, ideaID string) (bool, error) {
	var n int
	err := q.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM idea_links
		WHERE state = ? AND (a_id = ? OR b_id = ?)`,
		string(ideas.LinkSuggested), ideaID, ideaID).Scan(&n)
	if err != nil {
		return false, err
	}
	return n < ideas.MaxOpenLinksPerIdea, nil
}
