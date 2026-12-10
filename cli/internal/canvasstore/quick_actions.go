package canvasstore

import (
	"context"
	"fmt"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/store"
)

// QuickAction is one saved agent prompt button.
type QuickAction struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	TargetType string `json:"target_type"`
	TargetID   string `json:"target_id"`
	Prompt     string `json:"prompt"`
	ArchivedAt string `json:"archived_at,omitempty"`
	CreatedAt  string `json:"created_at"`
	UpdatedAt  string `json:"updated_at"`
}

// QuickActionInput carries create/update fields.
type QuickActionInput struct {
	Name       string
	TargetType string
	TargetID   string
	Prompt     string
}

func normalizeQuickTarget(t string) string {
	v := strings.ToLower(strings.TrimSpace(t))
	switch v {
	case "agent", "squad", "none", "":
		if v == "" {
			return "none"
		}
		return v
	default:
		return "none"
	}
}

// ListQuickActions returns non-archived actions (includeArchived includes all).
func ListQuickActions(ctx context.Context, includeArchived bool) ([]QuickAction, error) {
	db, err := ensureDB(ctx)
	if err != nil {
		return nil, err
	}
	defer releaseDB(db)
	q := `SELECT id, name, target_type, target_id, prompt, archived_at, created_at, updated_at FROM canvas_quick_actions`
	if !includeArchived {
		q += ` WHERE archived_at = ''`
	}
	q += ` ORDER BY name ASC`
	rows, err := db.QueryContext(ctx, q)
	if err != nil {
		return nil, err
	}
	defer closeQuiet(rows)
	var out []QuickAction
	for rows.Next() {
		var a QuickAction
		if serr := rows.Scan(&a.ID, &a.Name, &a.TargetType, &a.TargetID, &a.Prompt, &a.ArchivedAt,
			&a.CreatedAt, &a.UpdatedAt); serr != nil {
			return nil, serr
		}
		out = append(out, a)
	}
	if out == nil {
		out = []QuickAction{}
	}
	return out, rows.Err()
}

// CreateQuickAction inserts a quick action.
func CreateQuickAction(ctx context.Context, in QuickActionInput) (QuickAction, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return QuickAction{}, fmt.Errorf("fabrik: quick action name is required")
	}
	id, err := store.NewHashID("qa-")
	if err != nil {
		return QuickAction{}, err
	}
	ts := nowRFC3339()
	db, err := ensureDB(ctx)
	if err != nil {
		return QuickAction{}, err
	}
	defer releaseDB(db)
	tt := normalizeQuickTarget(in.TargetType)
	if _, err := execWrite(ctx, db,
		`INSERT INTO canvas_quick_actions (id, name, target_type, target_id, prompt, archived_at,
				created_at, updated_at) VALUES (?, ?, ?, ?, ?, '', ?, ?)`,
		id, name, tt, strings.TrimSpace(in.TargetID), in.Prompt, ts, ts); err != nil {
		return QuickAction{}, err
	}
	return QuickAction{ID: id, Name: name, TargetType: tt, TargetID: strings.TrimSpace(in.TargetID),
		Prompt: in.Prompt, CreatedAt: ts, UpdatedAt: ts}, nil
}

// UpdateQuickAction patches name/target/prompt.
func UpdateQuickAction(ctx context.Context, id string, in QuickActionInput) (QuickAction, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return QuickAction{}, fmt.Errorf("fabrik: quick action id is required")
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return QuickAction{}, err
	}
	defer releaseDB(db)
	var cur QuickAction
	if err := db.QueryRowContext(ctx,
		`SELECT id, name, target_type, target_id, prompt, archived_at, created_at, updated_at FROM
				canvas_quick_actions WHERE id = ?`, id).Scan(
		&cur.ID, &cur.Name, &cur.TargetType, &cur.TargetID, &cur.Prompt, &cur.ArchivedAt,
		&cur.CreatedAt, &cur.UpdatedAt); err != nil {
		return QuickAction{}, err
	}
	if strings.TrimSpace(in.Name) != "" {
		cur.Name = strings.TrimSpace(in.Name)
	}
	if strings.TrimSpace(in.TargetType) != "" {
		cur.TargetType = normalizeQuickTarget(in.TargetType)
		cur.TargetID = strings.TrimSpace(in.TargetID)
	} else if strings.TrimSpace(in.TargetID) != "" {
		cur.TargetID = strings.TrimSpace(in.TargetID)
	}
	if in.Prompt != "" {
		cur.Prompt = in.Prompt
	}
	cur.UpdatedAt = nowRFC3339()
	if _, err := execWrite(ctx, db,
		`UPDATE canvas_quick_actions SET name = ?, target_type = ?, target_id = ?, prompt = ?, updated_at = ? WHERE id = ?`,
		cur.Name, cur.TargetType, cur.TargetID, cur.Prompt, cur.UpdatedAt, id); err != nil {
		return QuickAction{}, err
	}
	return cur, nil
}

// ArchiveQuickAction marks archived; RestoreQuickAction clears it.
func ArchiveQuickAction(ctx context.Context, id string) (QuickAction, error) {
	return setQuickArchived(ctx, id, nowRFC3339())
}

// RestoreQuickAction clears archived_at.
func RestoreQuickAction(ctx context.Context, id string) (QuickAction, error) {
	return setQuickArchived(ctx, id, "")
}

func setQuickArchived(ctx context.Context, id, val string) (QuickAction, error) {
	db, err := ensureDB(ctx)
	if err != nil {
		return QuickAction{}, err
	}
	defer releaseDB(db)
	ts := nowRFC3339()
	if _, err := execWrite(ctx, db, `UPDATE canvas_quick_actions SET archived_at = ?, updated_at = ? WHERE id = ?`,
		val, ts, strings.TrimSpace(id)); err != nil {
		return QuickAction{}, err
	}
	var cur QuickAction
	if err := db.QueryRowContext(ctx,
		`SELECT id, name, target_type, target_id, prompt, archived_at, created_at, updated_at FROM
				canvas_quick_actions WHERE id = ?`, strings.TrimSpace(id)).Scan(
		&cur.ID, &cur.Name, &cur.TargetType, &cur.TargetID, &cur.Prompt, &cur.ArchivedAt,
		&cur.CreatedAt, &cur.UpdatedAt); err != nil {
		return QuickAction{}, err
	}
	return cur, nil
}

// GetQuickAction fetches one action.
func GetQuickAction(ctx context.Context, id string) (QuickAction, error) {
	db, err := ensureDB(ctx)
	if err != nil {
		return QuickAction{}, err
	}
	defer releaseDB(db)
	var cur QuickAction
	if err := db.QueryRowContext(ctx,
		`SELECT id, name, target_type, target_id, prompt, archived_at, created_at, updated_at FROM
				canvas_quick_actions WHERE id = ?`, strings.TrimSpace(id)).Scan(
		&cur.ID, &cur.Name, &cur.TargetType, &cur.TargetID, &cur.Prompt, &cur.ArchivedAt,
		&cur.CreatedAt, &cur.UpdatedAt); err != nil {
		return QuickAction{}, err
	}
	return cur, nil
}
