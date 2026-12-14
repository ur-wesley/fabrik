package canvasstore

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/store"
)

// Delegated task statuses.
const (
	DelegatedStatusRunning   = "running"
	DelegatedStatusDone      = "done"
	DelegatedStatusFailed    = "failed"
	DelegatedStatusCancelled = "cancelled"
)

// DelegatedTask is a tracked async child thread spawned from a parent session.
type DelegatedTask struct { //nolint:govet // fieldalignment: persisted row shape; order is documented.
	ID                  string `json:"id"`
	ParentSessionID     string `json:"parent_session_id"`
	ParentTurnID        string `json:"parent_turn_id,omitempty"`
	ChildSessionID      string `json:"child_session_id"`
	BoardID             string `json:"board_id"`
	Agent               string `json:"agent"`
	Provider            string `json:"provider"`
	Model               string `json:"model"`
	Isolation           string `json:"isolation"`
	WorktreePath        string `json:"worktree_path,omitempty"`
	WorktreeBranch      string `json:"worktree_branch,omitempty"`
	Status              string `json:"status"`
	Summary             string `json:"summary,omitempty"`
	ErrorText           string `json:"error_text,omitempty"`
	DeliveredGeneration int    `json:"delivered_generation"`
	CreatedAt           string `json:"created_at"`
	UpdatedAt           string `json:"updated_at"`
}

// DelegatedTaskInput carries create-time fields.
type DelegatedTaskInput struct {
	ParentSessionID string
	ParentTurnID    string
	ChildSessionID  string
	BoardID         string
	Agent           string
	Provider        string
	Model           string
	Isolation       string
	WorktreePath    string
	WorktreeBranch  string
}

const delegatedTaskSelectCols = `
	id, parent_session_id, parent_turn_id, child_session_id, board_id,
	agent, provider, model, isolation, worktree_path, worktree_branch,
	status, summary, error_text, delivered_generation, created_at, updated_at`

func scanDelegatedTask(scan func(dest ...any) error) (DelegatedTask, error) {
	var t DelegatedTask
	if err := scan(&t.ID, &t.ParentSessionID, &t.ParentTurnID, &t.ChildSessionID, &t.BoardID,
		&t.Agent, &t.Provider, &t.Model, &t.Isolation, &t.WorktreePath, &t.WorktreeBranch,
		&t.Status, &t.Summary, &t.ErrorText, &t.DeliveredGeneration, &t.CreatedAt, &t.UpdatedAt); err != nil {
		return DelegatedTask{}, err
	}
	return t, nil
}

func normalizeDelegatedStatus(status string) (string, error) {
	s := strings.ToLower(strings.TrimSpace(status))
	switch s {
	case DelegatedStatusRunning, DelegatedStatusDone, DelegatedStatusFailed, DelegatedStatusCancelled:
		return s, nil
	case "":
		return DelegatedStatusRunning, nil
	default:
		return "", errors.New("fabrik: invalid delegated task status (want running|done|failed|cancelled)")
	}
}

func normalizeDelegatedAgent(agent string) (string, error) {
	a := strings.ToLower(strings.TrimSpace(agent))
	if a == "" {
		return "general", nil
	}
	for _, r := range a {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			continue
		}
		return "", errors.New("fabrik: invalid delegated agent name")
	}
	return a, nil
}

// CreateDelegatedTask inserts a tracked child delegation.
func CreateDelegatedTask(ctx context.Context, in DelegatedTaskInput) (DelegatedTask, error) {
	parent := strings.TrimSpace(in.ParentSessionID)
	child := strings.TrimSpace(in.ChildSessionID)
	board := strings.TrimSpace(in.BoardID)
	if parent == "" || child == "" || board == "" {
		return DelegatedTask{}, errors.New("fabrik: parent_session_id, child_session_id and board_id are required")
	}
	agent, err := normalizeDelegatedAgent(in.Agent)
	if err != nil {
		return DelegatedTask{}, err
	}
	provider, err := NormalizeACPProviderID(ctx, in.Provider)
	if err != nil {
		return DelegatedTask{}, err
	}
	model := strings.TrimSpace(in.Model)
	if model == "" {
		return DelegatedTask{}, errors.New("fabrik: model is required")
	}
	isolation := strings.TrimSpace(in.Isolation)
	if isolation == "" {
		isolation = QueueIsolationShared
	} else if _, err2 := NormalizeQueueIsolation(isolation); err2 != nil {
		return DelegatedTask{}, err
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return DelegatedTask{}, err
	}
	defer releaseDB(db)

	id, err := store.NewHashID("cdt-")
	if err != nil {
		return DelegatedTask{}, err
	}
	ts := nowRFC3339()
	if _, err := execWrite(ctx, db, `
		INSERT INTO canvas_delegated_tasks
		  (id, parent_session_id, parent_turn_id, child_session_id, board_id,
		   agent, provider, model, isolation, worktree_path, worktree_branch,
		   status, summary, error_text, delivered_generation, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, '', '', 0, ?, ?)`,
		id, parent, strings.TrimSpace(in.ParentTurnID), child, board,
		agent, provider, model, isolation,
		strings.TrimSpace(in.WorktreePath), strings.TrimSpace(in.WorktreeBranch),
		DelegatedStatusRunning, ts, ts); err != nil {
		return DelegatedTask{}, err
	}
	return DelegatedTask{
		ID: id, ParentSessionID: parent, ParentTurnID: strings.TrimSpace(in.ParentTurnID),
		ChildSessionID: child, BoardID: board, Agent: agent, Provider: provider,
		Model: model, Isolation: isolation,
		WorktreePath:   strings.TrimSpace(in.WorktreePath),
		WorktreeBranch: strings.TrimSpace(in.WorktreeBranch),
		Status:         DelegatedStatusRunning, CreatedAt: ts, UpdatedAt: ts,
	}, nil
}

// GetDelegatedTask fetches one delegated task by id.
func GetDelegatedTask(ctx context.Context, id string) (DelegatedTask, error) {
	id, err := requireID(id, "delegated task")
	if err != nil {
		return DelegatedTask{}, err
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return DelegatedTask{}, err
	}
	defer releaseDB(db)

	t, err := scanDelegatedTask(db.QueryRowContext(ctx, `
		SELECT `+delegatedTaskSelectCols+` FROM canvas_delegated_tasks WHERE id = ?`, id).Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return DelegatedTask{}, errors.New("fabrik: delegated task " + id + " not found")
	}
	return t, err
}

// ListDelegatedTasksByParent returns all delegated tasks spawned from a parent session.
func ListDelegatedTasksByParent(ctx context.Context, parentSessionID string) ([]DelegatedTask, error) {
	parentSessionID = strings.TrimSpace(parentSessionID)
	if parentSessionID == "" {
		return nil, errors.New("fabrik: parent session id is required")
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return nil, err
	}
	defer releaseDB(db)

	rows, err := db.QueryContext(ctx, `
		SELECT `+delegatedTaskSelectCols+` FROM canvas_delegated_tasks
		WHERE parent_session_id = ? ORDER BY created_at ASC`, parentSessionID)
	if err != nil {
		return nil, err
	}
	defer closeQuiet(rows)
	var out []DelegatedTask
	for rows.Next() {
		t, err := scanDelegatedTask(rows.Scan)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	if out == nil {
		out = []DelegatedTask{}
	}
	return out, rows.Err()
}

// ListDelegatedTasksByBoard returns all delegated tasks belonging to a board,
// newest first.
func ListDelegatedTasksByBoard(ctx context.Context, boardID string) ([]DelegatedTask, error) {
	boardID = strings.TrimSpace(boardID)
	if boardID == "" {
		return nil, errors.New("fabrik: board id is required")
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return nil, err
	}
	defer releaseDB(db)

	rows, err := db.QueryContext(ctx, `
		SELECT `+delegatedTaskSelectCols+` FROM canvas_delegated_tasks
		WHERE board_id = ? ORDER BY created_at DESC`, boardID)
	if err != nil {
		return nil, err
	}
	defer closeQuiet(rows)
	var out []DelegatedTask
	for rows.Next() {
		t, err := scanDelegatedTask(rows.Scan)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	if out == nil {
		out = []DelegatedTask{}
	}
	return out, rows.Err()
}

// ListRunningDelegatedTasks returns all delegated tasks currently running across all boards.
func ListRunningDelegatedTasks(ctx context.Context) ([]DelegatedTask, error) {
	db, err := ensureDB(ctx)
	if err != nil {
		return nil, err
	}
	defer releaseDB(db)

	rows, err := db.QueryContext(ctx, `
		SELECT `+delegatedTaskSelectCols+` FROM canvas_delegated_tasks
		WHERE status = ? ORDER BY created_at ASC`, DelegatedStatusRunning)
	if err != nil {
		return nil, err
	}
	defer closeQuiet(rows)
	var out []DelegatedTask
	for rows.Next() {
		t, err := scanDelegatedTask(rows.Scan)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	if out == nil {
		out = []DelegatedTask{}
	}
	return out, rows.Err()
}

// UpdateDelegatedTask patches status/summary/error/delivered_generation.
func UpdateDelegatedTask(ctx context.Context, id, status, summary, errorText string,
	deliveredGeneration int) (DelegatedTask, error) {
	id, err := requireID(id, "delegated task")
	if err != nil {
		return DelegatedTask{}, err
	}
	st, err := normalizeDelegatedStatus(status)
	if err != nil {
		return DelegatedTask{}, err
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return DelegatedTask{}, err
	}
	defer releaseDB(db)

	ts := nowRFC3339()
	res, err := execWrite(ctx, db, `
		UPDATE canvas_delegated_tasks
		SET status = ?, summary = ?, error_text = ?,
		    delivered_generation = MAX(delivered_generation, ?), updated_at = ?
		WHERE id = ?`,
		st, summary, errorText, max(0, deliveredGeneration), ts, id)
	if err != nil {
		return DelegatedTask{}, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return DelegatedTask{}, err
	}
	if n == 0 {
		return DelegatedTask{}, errors.New("fabrik: delegated task " + id + " not found")
	}
	return GetDelegatedTask(ctx, id)
}

// GetDelegatedTaskByChildSession fetches the delegation record that spawned a
// child session, if any. Used to walk delegation ancestry for depth limits.
func GetDelegatedTaskByChildSession(ctx context.Context, childSessionID string) (DelegatedTask, bool, error) {
	childSessionID = strings.TrimSpace(childSessionID)
	if childSessionID == "" {
		return DelegatedTask{}, false, errors.New("fabrik: child session id is required")
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return DelegatedTask{}, false, err
	}
	defer releaseDB(db)

	t, err := scanDelegatedTask(db.QueryRowContext(ctx, `
		SELECT `+delegatedTaskSelectCols+` FROM canvas_delegated_tasks
		WHERE child_session_id = ? ORDER BY created_at DESC LIMIT 1`, childSessionID).Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return DelegatedTask{}, false, nil
	}
	if err != nil {
		return DelegatedTask{}, false, err
	}
	return t, true, nil
}
