package canvasstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/ideas"
	"github.com/ur-wesley/fabrik/cli/internal/store"
)

// cleanedIdeaParagraph is one non-blank paragraph as stored: the body verbatim.
type cleanedIdeaParagraph struct {
	body    string
	private bool
}

// ideaPlacement is where one paragraph goes in the sheet after a save.
type ideaPlacement struct {
	Position int
	Body     string
	Private  bool
}

func cleanIdeaParagraphs(in []ideas.Paragraph) []cleanedIdeaParagraph {
	out := make([]cleanedIdeaParagraph, 0, len(in))
	for _, p := range in {
		if strings.TrimSpace(p.Body) == "" {
			continue
		}
		out = append(out, cleanedIdeaParagraph{body: p.Body, private: p.Private})
	}
	return out
}

func storedParagraphs(records []ideaRecord) []ideas.StoredParagraph {
	out := make([]ideas.StoredParagraph, 0, len(records))
	for _, r := range records {
		if r.DeletedAt != "" {
			continue
		}
		out = append(out, ideas.StoredParagraph{ID: r.ID, Body: r.Body})
	}
	for _, r := range records {
		if r.DeletedAt == "" {
			continue
		}
		out = append(out, ideas.StoredParagraph{ID: r.ID, Body: r.Body, Deleted: true})
	}
	return out
}

func lookupMatchedIdea(
	byID map[string]ideaRecord, kept map[string]bool, reconciled []string, index int,
) (ideaRecord, bool) {
	if index >= len(reconciled) {
		return ideaRecord{}, false
	}
	id := reconciled[index]
	if id == "" || kept[id] {
		return ideaRecord{}, false
	}
	rec, ok := byID[id]
	return rec, ok
}

// SaveIdeaSheet stores the whole sheet text and keeps idea identities in one
// transaction. Blank paragraphs are dropped. An empty new sheet is refused.
func SaveIdeaSheet(ctx context.Context, in ideas.SaveSheetInput) (ideas.Sheet, error) {
	sheetID := strings.TrimSpace(in.SheetID)
	paragraphs := cleanIdeaParagraphs(in.Paragraphs)
	if sheetID == "" && len(paragraphs) == 0 {
		return ideas.Sheet{}, errors.New("fabrik: idea sheet is empty")
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return ideas.Sheet{}, err
	}
	defer releaseDB(db)
	tx, cleanup, err := beginWriteTx(ctx, db)
	if err != nil {
		return ideas.Sheet{}, err
	}
	defer cleanup()

	created := sheetID == ""
	ts := nowRFC3339()
	if created {
		if in.BaseRevision != 0 {
			return ideas.Sheet{}, fmt.Errorf("%w: a new sheet starts at revision 0",
				ErrIdeaSheetConflict)
		}
		newID, idErr := store.NewHashID("is-")
		if idErr != nil {
			return ideas.Sheet{}, idErr
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO idea_sheets (id, revision, created_at, updated_at)
			VALUES (?, 1, ?, ?)`, newID, ts, ts); err != nil {
			return ideas.Sheet{}, err
		}
		sheetID = newID
	}
	if !created {
		if err := checkIdeaSheetRevisionQ(ctx, tx, sheetID, in.BaseRevision); err != nil {
			return ideas.Sheet{}, err
		}
	}
	if err := saveIdeaParagraphsQ(ctx, tx, sheetID, paragraphs, ts); err != nil {
		return ideas.Sheet{}, err
	}
	if !created {
		if err := bumpIdeaSheetRevision(ctx, tx, sheetID, ts); err != nil {
			return ideas.Sheet{}, err
		}
	}
	sheet, err := getIdeaSheetQ(ctx, tx, sheetID)
	if err != nil {
		return ideas.Sheet{}, err
	}
	if err := commitWriteTx(tx, cleanup); err != nil {
		return ideas.Sheet{}, err
	}
	return sheet, nil
}

func checkIdeaSheetRevisionQ(ctx context.Context, q sqlQuerier, sheetID string, base int) error {
	var revision int
	err := q.QueryRowContext(ctx,
		`SELECT revision FROM idea_sheets WHERE id = ?`, sheetID).Scan(&revision)
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("%w: sheet %s", ErrIdeaNotFound, sheetID)
	}
	if err != nil {
		return err
	}
	if revision != base {
		return fmt.Errorf("%w: sheet %s is at revision %d, save was based on %d",
			ErrIdeaSheetConflict, sheetID, revision, base)
	}
	return nil
}

func saveIdeaParagraphsQ(
	ctx context.Context, tx *sql.Tx, sheetID string,
	paragraphs []cleanedIdeaParagraph, ts string,
) error {
	existing, err := queryIdeaRecords(ctx, tx, `SELECT `+ideaSelectCols+`
		FROM ideas WHERE sheet_id = ? ORDER BY position ASC, id ASC`, sheetID)
	if err != nil {
		return err
	}
	next := make([]string, len(paragraphs))
	for i, p := range paragraphs {
		next[i] = p.body
	}
	reconciled := ideas.Reconcile(storedParagraphs(existing), next)
	byID := make(map[string]ideaRecord, len(existing))
	for _, r := range existing {
		byID[r.ID] = r
	}
	kept := make(map[string]bool, len(paragraphs))
	for i, p := range paragraphs {
		placement := ideaPlacement{Position: i, Body: p.body, Private: p.private}
		rec, matched := lookupMatchedIdea(byID, kept, reconciled, i)
		if matched {
			kept[rec.ID] = true
			if err := saveMatchedIdeaQ(ctx, tx, rec, placement); err != nil {
				return err
			}
			continue
		}
		if _, err := insertNewIdeaQ(ctx, tx, sheetID, placement); err != nil {
			return err
		}
	}
	for _, r := range existing {
		if r.DeletedAt != "" || kept[r.ID] {
			continue
		}
		if _, err := tx.ExecContext(ctx,
			`UPDATE ideas SET deleted_at = ?, updated_at = ? WHERE id = ?`,
			ts, ts, r.ID); err != nil {
			return err
		}
	}
	return nil
}

// saveMatchedIdeaQ updates one matched idea: a body change starts a new
// revision and clears the answer, going private clears AI data, a revived
// idea comes back with its tags and links.
func saveMatchedIdeaQ(ctx context.Context, tx *sql.Tx, rec ideaRecord, p ideaPlacement) error {
	ts := nowRFC3339()
	revived := rec.DeletedAt != ""
	bodyChanged := rec.Body != p.Body
	becamePrivate := !rec.Private && p.Private
	becamePublic := rec.Private && !p.Private
	if becamePrivate {
		if err := clearIdeaAIDataQ(ctx, tx, rec.ID); err != nil {
			return err
		}
		if err := clearIdeaAIOriginQ(ctx, tx, rec.ID); err != nil {
			return err
		}
	}
	revision := rec.Revision
	status := rec.AIStatus
	attempts := rec.AIAttempts
	nextAt := rec.AINextAt
	question := rec.Question
	label := rec.Label
	concepts := rec.ConceptsJSON
	if bodyChanged {
		revision++
		status = ideas.AIPending
		attempts = 0
		nextAt = ""
		question = ""
		label = "" // it named the old text
	}
	if becamePublic && !bodyChanged {
		status = ideas.AIPending
		attempts = 0
		nextAt = ""
	}
	if becamePrivate {
		label = ""
		concepts = "[]"
		question = ""
		nextAt = ""
	}
	updatedAt := rec.UpdatedAt
	if bodyChanged || becamePrivate || becamePublic || revived {
		updatedAt = ts
	}
	_, err := tx.ExecContext(ctx, `
		UPDATE ideas SET position = ?, body = ?, revision = ?, private = ?, label = ?,
		  concepts_json = ?, ai_status = ?, ai_attempts = ?, ai_next_at = ?,
		  question = ?, updated_at = ?, deleted_at = NULL
		WHERE id = ?`,
		p.Position, p.Body, revision, boolToInt(p.Private), label, concepts,
		string(status), attempts, nextAt, question, updatedAt, rec.ID)
	return err
}

func insertNewIdeaQ(ctx context.Context, tx *sql.Tx, sheetID string, p ideaPlacement) (string, error) {
	id, err := store.NewHashID("id-")
	if err != nil {
		return "", err
	}
	ts := nowRFC3339()
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO ideas
		  (id, sheet_id, position, body, revision, private, label, concepts_json,
		   pinned, ai_status, ai_attempts, ai_next_at, question,
		   dismissed_questions_json, promoted_kind, promoted_ref,
		   visited_at, created_at, updated_at)
		VALUES (?, ?, ?, ?, 1, ?, '', '[]', 0, ?, 0, '', '', '[]', '', '', ?, ?, ?)`,
		id, sheetID, p.Position, p.Body, boolToInt(p.Private), string(ideas.AIPending),
		ts, ts, ts); err != nil {
		return "", err
	}
	return id, nil
}

func getIdeaSheetQ(ctx context.Context, q sqlQuerier, id string) (ideas.Sheet, error) {
	var revision int
	err := q.QueryRowContext(ctx,
		`SELECT revision FROM idea_sheets WHERE id = ?`, id).Scan(&revision)
	if errors.Is(err, sql.ErrNoRows) {
		return ideas.Sheet{}, fmt.Errorf("%w: sheet %s", ErrIdeaNotFound, id)
	}
	if err != nil {
		return ideas.Sheet{}, err
	}
	recs, err := queryIdeaRecords(ctx, q, `SELECT `+ideaSelectCols+`
		FROM ideas WHERE sheet_id = ? AND deleted_at IS NULL
		ORDER BY position ASC, id ASC`, id)
	if err != nil {
		return ideas.Sheet{}, err
	}
	visible, err := loadVisibleTagsByIdea(ctx, q)
	if err != nil {
		return ideas.Sheet{}, err
	}
	out := ideas.Sheet{ID: id, Revision: revision, Ideas: make([]ideas.Idea, 0, len(recs))}
	for _, r := range recs {
		out.Ideas = append(out.Ideas, r.toIdea(visible[r.ID]))
	}
	return out, nil
}

// GetIdeaSheet returns one sheet with its live ideas in reading order.
func GetIdeaSheet(ctx context.Context, id string) (ideas.Sheet, error) {
	id, err := requireID(id, "idea sheet")
	if err != nil {
		return ideas.Sheet{}, err
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return ideas.Sheet{}, err
	}
	defer releaseDB(db)
	return getIdeaSheetQ(ctx, db, id)
}

// ListIdeas returns every live idea with visible tags and every non-rejected
// link between live ideas.
func ListIdeas(ctx context.Context) (ideas.Snapshot, error) {
	db, err := ensureDB(ctx)
	if err != nil {
		return ideas.Snapshot{}, err
	}
	defer releaseDB(db)
	recs, err := queryIdeaRecords(ctx, db, `SELECT `+ideaSelectCols+`
		FROM ideas WHERE deleted_at IS NULL ORDER BY created_at ASC, id ASC`)
	if err != nil {
		return ideas.Snapshot{}, err
	}
	visible, err := loadVisibleTagsByIdea(ctx, db)
	if err != nil {
		return ideas.Snapshot{}, err
	}
	links, err := listVisibleLinksQ(ctx, db)
	if err != nil {
		return ideas.Snapshot{}, err
	}
	out := ideas.Snapshot{
		Ideas: make([]ideas.Idea, 0, len(recs)),
		Links: links,
	}
	for _, r := range recs {
		out.Ideas = append(out.Ideas, r.toIdea(visible[r.ID]))
	}
	return out, nil
}
