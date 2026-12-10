package canvasstore

import (
	"context"
	"fmt"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/store"
)

// IssueWakeup is one wakeup rule on an issue.
type IssueWakeup struct { //nolint:govet // fieldalignment: persisted row shape; order is documented.
	ID                string `json:"id"`
	RepoPath          string `json:"repo_path"`
	IssueID           string `json:"issue_id"`
	AgentID           string `json:"agent_id"`
	SquadID           string `json:"squad_id"`
	Kind              string `json:"kind"`
	TriggerConfigJSON string `json:"trigger_config_json"`
	Instruction       string `json:"instruction"`
	SystemRule        bool   `json:"system_rule"`
	Enabled           bool   `json:"enabled"`
	Status            string `json:"status"`
	FireCount         int    `json:"fire_count"`
	MaxFires          int    `json:"max_fires"`
	NextFireAt        string `json:"next_fire_at"`
	ExpiresAt         string `json:"expires_at"`
	OnTimeout         string `json:"on_timeout"`
	WorkflowStep      string `json:"workflow_step"`
	CreatedBy         string `json:"created_by"`
	LastFiredAt       string `json:"last_fired_at"`
	CreatedAt         string `json:"created_at"`
	UpdatedAt         string `json:"updated_at"`
}

// IssueWakeupInput carries create fields.
type IssueWakeupInput struct { //nolint:govet // fieldalignment: persisted row shape; order is documented.
	RepoPath          string
	IssueID           string
	AgentID           string
	SquadID           string
	Kind              string
	TriggerConfigJSON string
	Instruction       string
	SystemRule        bool
	MaxFires          int
	NextFireAt        string
	ExpiresAt         string
	OnTimeout         string
	CreatedBy         string
}

// IssueWakeupRun is one firing record.
type IssueWakeupRun struct {
	ID        string `json:"id"`
	WakeupID  string `json:"wakeup_id"`
	JobID     string `json:"job_id"`
	Outcome   string `json:"outcome"`
	Note      string `json:"note"`
	CreatedAt string `json:"created_at"`
}

func scanWakeup(scan func(dest ...any) error) (IssueWakeup, error) {
	var w IssueWakeup
	var systemRule, enabled int
	err := scan(&w.ID, &w.RepoPath, &w.IssueID, &w.AgentID, &w.SquadID, &w.Kind,
		&w.TriggerConfigJSON, &w.Instruction, &systemRule, &enabled, &w.Status,
		&w.FireCount, &w.MaxFires, &w.NextFireAt, &w.ExpiresAt, &w.OnTimeout,
		&w.WorkflowStep, &w.CreatedBy, &w.LastFiredAt, &w.CreatedAt, &w.UpdatedAt)
	if err != nil {
		return IssueWakeup{}, err
	}
	w.SystemRule = systemRule != 0
	w.Enabled = enabled != 0
	return w, nil
}

const wakeupSelectCols = `id, repo_path, issue_id, agent_id, squad_id, kind, trigger_config_json,
	instruction, system_rule, enabled, status, fire_count, max_fires, next_fire_at,
	expires_at, on_timeout, workflow_step, created_by, last_fired_at, created_at, updated_at`

// CreateIssueWakeup inserts a wakeup rule.
func CreateIssueWakeup(ctx context.Context, in IssueWakeupInput) (IssueWakeup, error) {
	if strings.TrimSpace(in.RepoPath) == "" || strings.TrimSpace(in.IssueID) == "" {
		return IssueWakeup{}, fmt.Errorf("fabrik: repo and issue are required")
	}
	kind := strings.ToLower(strings.TrimSpace(in.Kind))
	switch kind {
	case "at", "every", "cron", "event", "until_status", "until_children_done", "until_blockers_cleared":
	default:
		return IssueWakeup{}, fmt.Errorf("fabrik: unknown wakeup kind %q", in.Kind)
	}
	id, err := store.NewHashID("wu-")
	if err != nil {
		return IssueWakeup{}, err
	}
	ts := nowRFC3339()
	onTimeout := strings.TrimSpace(in.OnTimeout)
	if onTimeout == "" {
		onTimeout = "wake"
	}
	sysRule, enabled := 0, 1
	if in.SystemRule {
		sysRule = 1
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return IssueWakeup{}, err
	}
	defer releaseDB(db)
	if _, err := execWrite(ctx, db, `INSERT INTO canvas_issue_wakeups
		(id, repo_path, issue_id, agent_id, squad_id, kind, trigger_config_json, instruction,
		 system_rule, enabled, status, fire_count, max_fires, next_fire_at, expires_at, on_timeout,
		 workflow_step, created_by, last_fired_at, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'active', 0, ?, ?, ?, ?, '', ?, '', ?, ?)`,
		id, strings.TrimSpace(in.RepoPath), strings.TrimSpace(in.IssueID),
		strings.TrimSpace(in.AgentID), strings.TrimSpace(in.SquadID), kind,
		strings.TrimSpace(in.TriggerConfigJSON), strings.TrimSpace(in.Instruction),
		sysRule, enabled, in.MaxFires, strings.TrimSpace(in.NextFireAt),
		strings.TrimSpace(in.ExpiresAt), onTimeout, strings.TrimSpace(in.CreatedBy), ts, ts); err != nil {
		return IssueWakeup{}, err
	}
	return GetIssueWakeup(ctx, id)
}

// GetIssueWakeup fetches one wakeup.
func GetIssueWakeup(ctx context.Context, id string) (IssueWakeup, error) {
	db, err := ensureDB(ctx)
	if err != nil {
		return IssueWakeup{}, err
	}
	defer releaseDB(db)
	w, err := scanWakeup(db.QueryRowContext(ctx, `SELECT `+wakeupSelectCols+` FROM canvas_issue_wakeups WHERE id = ?`,
		strings.TrimSpace(id)).Scan)
	if err != nil {
		return IssueWakeup{}, fmt.Errorf("fabrik: wakeup %s not found", id)
	}
	return w, nil
}

// ListIssueWakeups lists wakeups for an issue.
func ListIssueWakeups(ctx context.Context, repoPath, issueID string) ([]IssueWakeup, error) {
	db, err := ensureDB(ctx)
	if err != nil {
		return nil, err
	}
	defer releaseDB(db)
	rows, err := db.QueryContext(ctx,
		`SELECT `+wakeupSelectCols+` FROM canvas_issue_wakeups WHERE repo_path = ? AND issue_id = ? ORDER BY created_at ASC`,
		strings.TrimSpace(repoPath), strings.TrimSpace(issueID))
	if err != nil {
		return nil, err
	}
	defer closeQuiet(rows)
	var out []IssueWakeup
	for rows.Next() {
		w, serr := scanWakeup(rows.Scan)
		if serr != nil {
			return nil, serr
		}
		out = append(out, w)
	}
	if out == nil {
		out = []IssueWakeup{}
	}
	return out, rows.Err()
}

// ToggleIssueWakeup enables/disables a wakeup.
func ToggleIssueWakeup(ctx context.Context, id string, enabled bool) (IssueWakeup, error) {
	db, err := ensureDB(ctx)
	if err != nil {
		return IssueWakeup{}, err
	}
	defer releaseDB(db)
	flag := 0
	if enabled {
		flag = 1
	}
	if _, err := execWrite(ctx, db, `UPDATE canvas_issue_wakeups SET enabled = ?, updated_at = ? WHERE id = ?`,
		flag, nowRFC3339(), strings.TrimSpace(id)); err != nil {
		return IssueWakeup{}, err
	}
	return GetIssueWakeup(ctx, id)
}

// UpdateIssueWakeupInstruction updates instruction text.
func UpdateIssueWakeupInstruction(ctx context.Context, id, instruction string) (IssueWakeup, error) {
	db, err := ensureDB(ctx)
	if err != nil {
		return IssueWakeup{}, err
	}
	defer releaseDB(db)
	if _, err := execWrite(ctx, db, `UPDATE canvas_issue_wakeups SET instruction = ?, updated_at = ? WHERE id = ?`,
		strings.TrimSpace(instruction), nowRFC3339(), strings.TrimSpace(id)); err != nil {
		return IssueWakeup{}, err
	}
	return GetIssueWakeup(ctx, id)
}

// DeleteIssueWakeup removes a wakeup and its runs.
func DeleteIssueWakeup(ctx context.Context, id string) error {
	db, err := ensureDB(ctx)
	if err != nil {
		return err
	}
	defer releaseDB(db)
	if _, err2 := execWrite(ctx, db, `DELETE FROM canvas_issue_wakeup_runs WHERE wakeup_id = ?`,
		strings.TrimSpace(id)); err2 != nil {
		return err2
	}
	_, err = execWrite(ctx, db, `DELETE FROM canvas_issue_wakeups WHERE id = ?`, strings.TrimSpace(id))
	return err
}

// DisableWakeupsForIssue disables all wakeups on an issue (close/cancel path).
func DisableWakeupsForIssue(ctx context.Context, repoPath, issueID string) error {
	db, err := ensureDB(ctx)
	if err != nil {
		return err
	}
	defer releaseDB(db)
	_, err = execWrite(ctx, db,
		`UPDATE canvas_issue_wakeups SET enabled = 0, status = 'disabled', updated_at = ? WHERE repo_path
				= ? AND issue_id = ?`,
		nowRFC3339(), strings.TrimSpace(repoPath), strings.TrimSpace(issueID))
	return err
}

// ListWakeupRuns lists firing history.
func ListWakeupRuns(ctx context.Context, wakeupID string) ([]IssueWakeupRun, error) {
	db, err := ensureDB(ctx)
	if err != nil {
		return nil, err
	}
	defer releaseDB(db)
	rows, err := db.QueryContext(ctx,
		`SELECT id, wakeup_id, job_id, outcome, note, created_at FROM canvas_issue_wakeup_runs WHERE
				wakeup_id = ? ORDER BY created_at ASC`, strings.TrimSpace(wakeupID))
	if err != nil {
		return nil, err
	}
	defer closeQuiet(rows)
	var out []IssueWakeupRun
	for rows.Next() {
		var r IssueWakeupRun
		if serr := rows.Scan(&r.ID, &r.WakeupID, &r.JobID, &r.Outcome, &r.Note, &r.CreatedAt); serr != nil {
			return nil, serr
		}
		out = append(out, r)
	}
	if out == nil {
		out = []IssueWakeupRun{}
	}
	return out, rows.Err()
}

// RecordWakeupRun appends a firing record and bumps fire_count.
func RecordWakeupRun(ctx context.Context, wakeupID, jobID, outcome, note string) (IssueWakeupRun, error) {
	id, err := store.NewHashID("wur-")
	if err != nil {
		return IssueWakeupRun{}, err
	}
	ts := nowRFC3339()
	db, err := ensureDB(ctx)
	if err != nil {
		return IssueWakeupRun{}, err
	}
	defer releaseDB(db)
	if _, err := execWrite(ctx, db,
		`INSERT INTO canvas_issue_wakeup_runs (id, wakeup_id, job_id, outcome, note, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
		id, strings.TrimSpace(wakeupID), strings.TrimSpace(jobID), strings.TrimSpace(outcome),
		strings.TrimSpace(note), ts); err != nil {
		return IssueWakeupRun{}, err
	}
	//nolint:errcheck // best-effort counter bump; the run row above is already stored.
	_, _ = execWrite(ctx, db,
		`UPDATE canvas_issue_wakeups SET fire_count = fire_count + 1, last_fired_at = ?, updated_at = ? WHERE id = ?`,
		ts, ts, strings.TrimSpace(wakeupID))
	return IssueWakeupRun{ID: id, WakeupID: strings.TrimSpace(wakeupID), JobID: strings.TrimSpace(jobID),
		Outcome: strings.TrimSpace(outcome), Note: strings.TrimSpace(note), CreatedAt: ts}, nil
}

// RecordWakeupCheckin logs a silent check-in (no issue comment).
func RecordWakeupCheckin(ctx context.Context, wakeupID, note string) (IssueWakeupRun, error) {
	return RecordWakeupRun(ctx, wakeupID, "", "silent_checkin", note)
}

// ListDueWakeups returns enabled time-based wakeups due at or before now.
func ListDueWakeups(ctx context.Context, now string) ([]IssueWakeup, error) {
	db, err := ensureDB(ctx)
	if err != nil {
		return nil, err
	}
	defer releaseDB(db)
	rows, err := db.QueryContext(ctx, `SELECT `+wakeupSelectCols+` FROM canvas_issue_wakeups
		WHERE enabled = 1 AND status = 'active' AND kind IN ('at','every','cron')
		AND next_fire_at != '' AND next_fire_at <= ? ORDER BY next_fire_at ASC`, now)
	if err != nil {
		return nil, err
	}
	defer closeQuiet(rows)
	var out []IssueWakeup
	for rows.Next() {
		w, serr := scanWakeup(rows.Scan)
		if serr != nil {
			return nil, serr
		}
		out = append(out, w)
	}
	if out == nil {
		out = []IssueWakeup{}
	}
	return out, rows.Err()
}

// TouchWakeupNextFire updates next_fire_at / status.
func TouchWakeupNextFire(ctx context.Context, id, nextFireAt, status string) error {
	db, err := ensureDB(ctx)
	if err != nil {
		return err
	}
	defer releaseDB(db)
	st := strings.TrimSpace(status)
	if st == "" {
		st = "active"
	}
	_, err = execWrite(ctx, db,
		`UPDATE canvas_issue_wakeups SET next_fire_at = ?, status = ?, updated_at = ? WHERE id = ?`,
		strings.TrimSpace(nextFireAt), st, nowRFC3339(), strings.TrimSpace(id))
	return err
}

// PauseWakeup pauses a repeating wakeup.
func PauseWakeup(ctx context.Context, id, reason string) error {
	db, err := ensureDB(ctx)
	if err != nil {
		return err
	}
	defer releaseDB(db)
	_ = reason
	_, err = execWrite(ctx, db, `UPDATE canvas_issue_wakeups SET status = 'paused', updated_at = ? WHERE id = ?`,
		nowRFC3339(), strings.TrimSpace(id))
	return err
}

// CountRecentWakeupRuns counts runs for a wakeup since cutoff.
func CountRecentWakeupRuns(ctx context.Context, wakeupID, since string) (int, error) {
	db, err := ensureDB(ctx)
	if err != nil {
		return 0, err
	}
	defer releaseDB(db)
	var n int
	if err := db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM canvas_issue_wakeup_runs WHERE wakeup_id = ? AND created_at >= ?`,
		strings.TrimSpace(wakeupID), since).Scan(&n); err != nil {
		return 0, err
	}
	return n, nil
}
