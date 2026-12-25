package canvasstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/ideas"
)

// ErrIdeaSheetConflict reports a save based on a stale sheet revision.
var ErrIdeaSheetConflict = errors.New("fabrik: idea sheet conflict")

// ErrIdeaNotFound reports an idea or sheet that does not exist (or is deleted).
var ErrIdeaNotFound = errors.New("fabrik: idea not found")

const (
	ideaPromotedTask    = "task"
	ideaPromotedThought = "thought"
	ideaTimeLayout      = "2006-01-02T15:04:05.000000000Z"
	ideaDailyLimitMax   = 1000
)

// ideaSelectCols is the fixed column list scanned by scanIdeaRecord.
const ideaSelectCols = `
	id, sheet_id, position, body, revision, private, label, concepts_json,
	x, y, pinned, ai_status, ai_attempts, ai_next_at, question,
	dismissed_questions_json, promoted_kind, promoted_ref, visited_at,
	created_at, updated_at, COALESCE(deleted_at, ''), ai_provider, ai_model`

// ideaRecord is one row of ideas, including columns the domain Idea hides.
type ideaRecord struct {
	X, Y          *float64
	ID            string
	SheetID       string
	Body          string
	Label         string
	ConceptsJSON  string
	AIStatus      ideas.AIStatus
	AINextAt      string
	Question      string
	DismissedJSON string
	PromotedKind  string
	PromotedRef   string
	VisitedAt     string
	CreatedAt     string
	UpdatedAt     string
	DeletedAt     string
	AIProvider    string
	AIModel       string
	Position      int
	Revision      int
	AIAttempts    int
	Private       bool
	Pinned        bool
}

func floatPtr(ns sql.NullFloat64) *float64 {
	if !ns.Valid {
		return nil
	}
	v := ns.Float64
	return &v
}

func formatIdeaTime(t time.Time) string {
	return t.UTC().Format(ideaTimeLayout)
}

func parseIdeaTime(raw string) (time.Time, bool) {
	at, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(raw))
	if err != nil {
		return time.Time{}, false
	}
	return at, true
}

func ideaNextAtDue(raw string, now time.Time) bool {
	if strings.TrimSpace(raw) == "" {
		return true
	}
	at, ok := parseIdeaTime(raw)
	if !ok {
		return true
	}
	return !at.After(now)
}

func parseIdeaConcepts(raw string) []string {
	var out []string
	unmarshalQuiet(raw, &out)
	if out == nil {
		out = []string{}
	}
	return out
}

func parseIdeaStringList(raw string) []string {
	var out []string
	unmarshalQuiet(raw, &out)
	if out == nil {
		out = []string{}
	}
	return out
}

func containsIdeaString(list []string, value string) bool {
	for _, item := range list {
		if item == value {
			return true
		}
	}
	return false
}

func orderIdeaPair(a, b string) (string, string) {
	if a <= b {
		return a, b
	}
	return b, a
}

func scanIdeaRecord(scan func(dest ...any) error) (ideaRecord, error) {
	var r ideaRecord
	var x, y sql.NullFloat64
	var private, pinned int
	if err := scan(&r.ID, &r.SheetID, &r.Position, &r.Body, &r.Revision, &private,
		&r.Label, &r.ConceptsJSON, &x, &y, &pinned, &r.AIStatus, &r.AIAttempts,
		&r.AINextAt, &r.Question, &r.DismissedJSON, &r.PromotedKind, &r.PromotedRef,
		&r.VisitedAt, &r.CreatedAt, &r.UpdatedAt, &r.DeletedAt,
		&r.AIProvider, &r.AIModel); err != nil {
		return ideaRecord{}, err
	}
	r.Private = private == 1
	r.Pinned = pinned == 1
	r.X = floatPtr(x)
	r.Y = floatPtr(y)
	return r, nil
}

func (r ideaRecord) toIdea(tags []ideas.Tag) ideas.Idea {
	if tags == nil {
		tags = []ideas.Tag{}
	}
	return ideas.Idea{
		ID: r.ID, SheetID: r.SheetID, Body: r.Body, Label: r.Label,
		Question: r.Question, PromotedKind: r.PromotedKind,
		PromotedRef: r.PromotedRef, AIStatus: r.AIStatus,
		AIProvider: r.AIProvider, AIModel: r.AIModel,
		VisitedAt: r.VisitedAt, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
		X: r.X, Y: r.Y, Tags: tags, Concepts: parseIdeaConcepts(r.ConceptsJSON),
		Position: r.Position, Revision: r.Revision, Private: r.Private,
		Pinned: r.Pinned,
	}
}

func queryIdeaRecords(ctx context.Context, q sqlQuerier, query string, args ...any) ([]ideaRecord, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer closeQuiet(rows)
	var out []ideaRecord
	for rows.Next() {
		r, scanErr := scanIdeaRecord(rows.Scan)
		if scanErr != nil {
			return nil, scanErr
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func getIdeaRecordQ(ctx context.Context, q sqlQuerier, id string) (ideaRecord, error) {
	row := q.QueryRowContext(ctx, `SELECT `+ideaSelectCols+` FROM ideas WHERE id = ?`, id)
	r, err := scanIdeaRecord(row.Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return ideaRecord{}, fmt.Errorf("%w: %s", ErrIdeaNotFound, id)
	}
	return r, err
}

func requireLiveIdeaQ(ctx context.Context, q sqlQuerier, id string) error {
	var one int
	err := q.QueryRowContext(ctx,
		`SELECT 1 FROM ideas WHERE id = ? AND deleted_at IS NULL`, id).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("%w: %s", ErrIdeaNotFound, id)
	}
	return err
}

func requireIdeaAffected(res sql.Result, id string) error {
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("%w: %s", ErrIdeaNotFound, id)
	}
	return nil
}

// loadRawTagsByIdea returns every active tag per idea, AI tags included. With
// liveOnly, tags of soft-deleted ideas are left out.
func loadRawTagsByIdea(ctx context.Context, q sqlQuerier, liveOnly bool) (map[string][]ideas.Tag, error) {
	query := `SELECT t.idea_id, t.tag, t.source FROM idea_tags t`
	if liveOnly {
		query += ` JOIN ideas i ON i.id = t.idea_id AND i.deleted_at IS NULL`
	}
	query += ` WHERE t.removed = 0 ORDER BY t.idea_id ASC, t.position ASC, t.tag ASC`
	rows, err := q.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer closeQuiet(rows)
	out := make(map[string][]ideas.Tag)
	for rows.Next() {
		var ideaID, tag, source string
		if scanErr := rows.Scan(&ideaID, &tag, &source); scanErr != nil {
			return nil, scanErr
		}
		out[ideaID] = append(out[ideaID], ideas.Tag{Name: tag, Source: ideas.TagSource(source)})
	}
	return out, rows.Err()
}

func loadVisibleTagsByIdea(ctx context.Context, q sqlQuerier) (map[string][]ideas.Tag, error) {
	raw, err := loadRawTagsByIdea(ctx, q, true)
	if err != nil {
		return nil, err
	}
	return ideas.VisibleTags(raw), nil
}

// clearIdeaAIDataQ drops the AI tags and open suggestions of one idea. Own and
// rejected links and user tags stay; the caller clears label/concepts/question.
func clearIdeaAIDataQ(ctx context.Context, tx *sql.Tx, ideaID string) error {
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM idea_tags WHERE idea_id = ? AND source = ? AND removed = 0`,
		ideaID, string(ideas.TagAI)); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx,
		`DELETE FROM idea_links WHERE state = ? AND (a_id = ? OR b_id = ?)`,
		string(ideas.LinkSuggested), ideaID, ideaID)
	return err
}

func densifySheetPositions(ctx context.Context, tx *sql.Tx, sheetID string) error {
	live, err := queryIdeaRecords(ctx, tx, `SELECT `+ideaSelectCols+`
		FROM ideas WHERE sheet_id = ? AND deleted_at IS NULL
		ORDER BY position ASC, id ASC`, sheetID)
	if err != nil {
		return err
	}
	for i, r := range live {
		if r.Position == i {
			continue
		}
		if _, execErr := tx.ExecContext(ctx,
			`UPDATE ideas SET position = ? WHERE id = ?`, i, r.ID); execErr != nil {
			return execErr
		}
	}
	return nil
}

func bumpIdeaSheetRevision(ctx context.Context, tx *sql.Tx, sheetID, ts string) error {
	_, err := tx.ExecContext(ctx,
		`UPDATE idea_sheets SET revision = revision + 1, updated_at = ? WHERE id = ?`,
		ts, sheetID)
	return err
}
