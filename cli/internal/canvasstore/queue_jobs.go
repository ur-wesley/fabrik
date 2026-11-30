package canvasstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/store"
)

// QueueJob is one unit of work in the Tracker queue.
type QueueJob struct {
	ID              string   `json:"id"`
	BoardID         string   `json:"board_id"`
	RepoPath        string   `json:"repo_path"`
	ThoughtID       *string  `json:"thought_id,omitempty"`
	IssueID         *string  `json:"issue_id,omitempty"`
	Title           string   `json:"title"`
	Kind            string   `json:"kind"`
	Lane            string   `json:"lane"`
	Provider        string   `json:"provider"`
	Model           string   `json:"model"`
	Status          string   `json:"status"`
	Position        int      `json:"position"`
	LogText         string   `json:"log_text"`
	DiffText        string   `json:"diff_text"`
	TokensIn        int      `json:"tokens_in"`
	TokensOut       int      `json:"tokens_out"`
	ErrorText       string   `json:"error_text"`
	StartedAt       *string  `json:"started_at,omitempty"`
	FinishedAt      *string  `json:"finished_at,omitempty"`
	CreatedAt       string   `json:"created_at"`
	UpdatedAt       string   `json:"updated_at"`
	RunID           string   `json:"run_id,omitempty"`
	DependsOnJobID  string   `json:"depends_on_job_id,omitempty"`
	StepIndex       int      `json:"step_index"`
	DependsOnJobIDs []string `json:"depends_on_job_ids,omitempty"`
	Wave            int      `json:"wave"`
	FailPolicy       string   `json:"fail_policy,omitempty"`
	Isolation        string   `json:"isolation,omitempty"`
	WorktreePath     string   `json:"worktree_path,omitempty"`
	BlockedByJobID   string            `json:"blocked_by_job_id,omitempty"`
	Agent            string            `json:"agent,omitempty"`
	AllowedSubagents []string          `json:"allowed_subagents,omitempty"`
	SubagentModels   map[string]string `json:"subagent_models,omitempty"`
}

// QueueJobInput carries writable queue fields on create.
type QueueJobInput struct {
	RepoPath         string
	ThoughtID        string
	IssueID          string
	Title            string
	Kind             string
	Lane             string
	Provider         string
	Model            string
	Status           string
	Position         int
	RunID            string
	DependsOnJobID   string
	StepIndex        int
	DependsOnJobIDs  []string
	Wave             int
	FailPolicy       string
	Isolation        string
	Agent            string
	AllowedSubagents []string
	SubagentModels   map[string]string
}

// QueueJobUpdate carries mutable queue fields on update.
type QueueJobUpdate struct {
	Title               string
	Kind                string
	Lane                string
	Provider            string
	Model               string
	Status              string
	Position            int
	HasPos              bool
	LogText             string
	DiffText            string
	TokensIn            int
	TokensOut           int
	HasTokens           bool
	ErrorText           string
	StartedAt           string
	FinishedAt          string
	DependsOnJobID      string
	DependsOnJobIDs     []string
	HasDependsOn        bool
	Wave                int
	HasWave             bool
	FailPolicy          string
	Isolation           string
	WorktreePath        string
	HasWorktreePath     bool
	BlockedByJobID      string
	HasBlockedBy        bool
	Agent               string
	HasAgent            bool
	AllowedSubagents    []string
	HasAllowedSubagents bool
	SubagentModels      map[string]string
	HasSubagentModels   bool
}

// CheckpointInput carries incremental output fields for an active queue job.
type CheckpointInput struct {
	LogText   string
	DiffText  string
	TokensIn  int
	TokensOut int
}

const queueJobSelectCols = `
		id, board_id, repo_path, thought_id, issue_id, title, kind, lane, provider, model, status,
		position, log_text, diff_text, tokens_in, tokens_out, error_text,
		started_at, finished_at, created_at, updated_at,
		run_id, depends_on_job_id, step_index,
		depends_on_job_ids_json, wave, fail_policy, isolation, worktree_path, blocked_by_job_id,
		agent, allowed_subagents_json, subagent_models_json`

type queueJobScanNulls struct {
	thought            sql.NullString
	issue              sql.NullString
	started            sql.NullString
	finished           sql.NullString
	depsJSON           string
	subagentsJSON      string
	subagentModelsJSON string
}

func scanQueueJob(scan func(dest ...any) error) (QueueJob, error) {
	var q QueueJob
	var n queueJobScanNulls
	if err := scan(&q.ID, &q.BoardID, &q.RepoPath, &n.thought, &n.issue, &q.Title, &q.Kind, &q.Lane,
		&q.Provider, &q.Model, &q.Status, &q.Position, &q.LogText, &q.DiffText,
		&q.TokensIn, &q.TokensOut, &q.ErrorText, &n.started, &n.finished, &q.CreatedAt, &q.UpdatedAt,
		&q.RunID, &q.DependsOnJobID, &q.StepIndex,
		&n.depsJSON, &q.Wave, &q.FailPolicy, &q.Isolation, &q.WorktreePath, &q.BlockedByJobID,
		&q.Agent, &n.subagentsJSON, &n.subagentModelsJSON); err != nil {
		return QueueJob{}, err
	}
	finalizeQueueJobScan(&q, n)
	return q, nil
}

func finalizeQueueJobScan(q *QueueJob, n queueJobScanNulls) {
	q.ThoughtID = optStr(n.thought)
	q.IssueID = optStr(n.issue)
	q.StartedAt = optStr(n.started)
	q.FinishedAt = optStr(n.finished)
	q.DependsOnJobIDs, q.DependsOnJobID = syncQueueDeps(q.DependsOnJobID, decodeQueueDepsJSON(n.depsJSON))
	q.Agent = strings.TrimSpace(q.Agent)
	q.AllowedSubagents = decodeQueueDepsJSON(n.subagentsJSON)
	q.SubagentModels = decodeSubagentModelsJSON(n.subagentModelsJSON)
	if strings.TrimSpace(q.FailPolicy) == "" {
		q.FailPolicy = QueueFailPolicyDAG
	}
	if strings.TrimSpace(q.Isolation) == "" {
		q.Isolation = QueueIsolationShared
	}
}

func scanQueueJobRows(rows *sql.Rows) ([]QueueJob, error) {
	defer rows.Close()
	var out []QueueJob
	for rows.Next() {
		q, err := scanQueueJob(rows.Scan)
		if err != nil {
			return nil, err
		}
		out = append(out, q)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if out == nil {
		out = []QueueJob{}
	}
	return out, nil
}

func getQueueJobTx(ctx context.Context, q sqlQuerier, id string) (QueueJob, error) {
	return scanQueueJob(q.QueryRowContext(ctx, `
		SELECT `+queueJobSelectCols+`
		FROM canvas_queue_jobs WHERE id = ?`, id).Scan)
}

func listQueueJobsTx(ctx context.Context, q sqlQuerier, boardID string) ([]QueueJob, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT `+queueJobSelectCols+`
		FROM canvas_queue_jobs WHERE board_id = ?
		ORDER BY run_id ASC, step_index ASC, position ASC, created_at ASC`, boardID)
	if err != nil {
		return nil, err
	}
	return scanQueueJobRows(rows)
}

// CreateQueueJob enqueues one job on a board. Position defaults to tail.
func CreateQueueJob(ctx context.Context, boardID string, in QueueJobInput) (QueueJob, error) {
	boardID = strings.TrimSpace(boardID)
	if boardID == "" {
		return QueueJob{}, errors.New("fabrik: board id is required")
	}
	kind, err := NormalizeQueueKind(in.Kind)
	if err != nil {
		return QueueJob{}, err
	}
	lane := DefaultLaneForKind(kind)
	if strings.TrimSpace(in.Lane) != "" {
		lane, err = NormalizeQueueLane(in.Lane)
		if err != nil {
			return QueueJob{}, err
		}
	}
	status, err := NormalizeQueueStatus(in.Status)
	if err != nil {
		return QueueJob{}, err
	}
	failPolicy, err := NormalizeQueueFailPolicy(in.FailPolicy)
	if err != nil {
		return QueueJob{}, err
	}
	isolation, err := NormalizeQueueIsolation(in.Isolation)
	if err != nil {
		return QueueJob{}, err
	}
	if err := validateQueueKindLane(kind, lane, isolation); err != nil {
		return QueueJob{}, err
	}
	agent, err := NormalizeBuildAgent(in.Agent)
	if err != nil {
		return QueueJob{}, err
	}
	var allowedSubagents []string
	if in.AllowedSubagents != nil {
		allowedSubagents, err = NormalizeAllowedSubagents(in.AllowedSubagents)
		if err != nil {
			return QueueJob{}, err
		}
	}
	subagentsJSON := encodeQueueDepsJSON(allowedSubagents)
	var subagentModels map[string]string
	if len(in.SubagentModels) > 0 {
		subagentModels, err = NormalizeSubagentModels(in.SubagentModels)
		if err != nil {
			return QueueJob{}, err
		}
	}
	subagentModelsJSON := encodeSubagentModelsJSON(subagentModels)
	if len(subagentModels) == 0 {
		subagentModels = nil
	}
	thought := nullTrimmed(in.ThoughtID)
	issue := nullTrimmed(in.IssueID)
	depIDs, depPrimary := syncQueueDeps(in.DependsOnJobID, in.DependsOnJobIDs)
	depsJSON := encodeQueueDepsJSON(depIDs)
	wave := in.Wave
	if wave < 0 {
		wave = 0
	}
	id, err := store.NewHashID("cq-")
	if err != nil {
		return QueueJob{}, err
	}

	db, err := ensureDB(ctx)
	if err != nil {
		return QueueJob{}, err
	}
	defer releaseDB(db)

	tx, cleanup, err := beginWriteTx(ctx, db)
	if err != nil {
		return QueueJob{}, err
	}
	defer cleanup()

	if err := requireNullExists(ctx, tx, "canvas_boards", "canvas board", sql.NullString{String: boardID, Valid: true}); err != nil {
		return QueueJob{}, err
	}
	if err := requireNullExists(ctx, tx, "canvas_thoughts", "canvas thought", thought); err != nil {
		return QueueJob{}, err
	}
	if err := validateQueueDepsTx(ctx, tx, boardID, id, depIDs); err != nil {
		return QueueJob{}, err
	}
	pos := in.Position
	if pos < 0 {
		pos = 0
	}
	if in.Position == 0 {
		var max sql.NullInt64
		if qerr := tx.QueryRowContext(ctx, `SELECT MAX(position) FROM canvas_queue_jobs WHERE board_id = ?`, boardID).Scan(&max); qerr != nil {
			return QueueJob{}, qerr
		}
		if max.Valid {
			pos = int(max.Int64) + 1
		}
	}
	title := strings.TrimSpace(in.Title)
	repoPath := strings.TrimSpace(in.RepoPath)
	provider := strings.TrimSpace(in.Provider)
	model := strings.TrimSpace(in.Model)
	ts := nowRFC3339()
	runID := strings.TrimSpace(in.RunID)
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO canvas_queue_jobs
		  (id, board_id, repo_path, thought_id, issue_id, title, kind, lane, provider, model, status,
		   position, log_text, diff_text, tokens_in, tokens_out, error_text, created_at, updated_at,
		   run_id, depends_on_job_id, step_index, depends_on_job_ids_json, wave, fail_policy, isolation,
		   agent, allowed_subagents_json, subagent_models_json)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, '', '', 0, 0, '', ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, boardID, repoPath, thought, issue, title, kind, lane,
		provider, model, status, pos, ts, ts,
		runID, depPrimary, in.StepIndex, depsJSON, wave, failPolicy, isolation,
		agent, subagentsJSON, subagentModelsJSON); err != nil {
		return QueueJob{}, err
	}
	if err := tx.Commit(); err != nil {
		return QueueJob{}, err
	}
	return QueueJob{
		ID: id, BoardID: boardID, RepoPath: repoPath,
		ThoughtID: optStr(thought), IssueID: optStr(issue), Title: title, Kind: kind, Lane: lane,
		Provider: provider, Model: model, Status: status, Position: pos,
		RunID: runID, DependsOnJobID: depPrimary, StepIndex: in.StepIndex,
		DependsOnJobIDs: depIDs, Wave: wave, FailPolicy: failPolicy, Isolation: isolation,
		Agent: agent, AllowedSubagents: allowedSubagents, SubagentModels: subagentModels,
		CreatedAt: ts, UpdatedAt: ts,
	}, nil
}

// GetQueueJob fetches a queue job by id.
func GetQueueJob(ctx context.Context, id string) (QueueJob, error) {
	id, err := requireID(id, "queue job")
	if err != nil {
		return QueueJob{}, err
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return QueueJob{}, err
	}
	defer releaseDB(db)

	q, err := getQueueJobTx(ctx, db, id)
	if errors.Is(err, sql.ErrNoRows) {
		return QueueJob{}, fmt.Errorf("fabrik: queue job %s not found", id)
	}
	return q, err
}

// ListQueueJobs returns all jobs of a board ordered by position, then creation.
func ListQueueJobs(ctx context.Context, boardID string) ([]QueueJob, error) {
	boardID = strings.TrimSpace(boardID)
	if boardID == "" {
		return nil, errors.New("fabrik: board id is required")
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return nil, err
	}
	defer releaseDB(db)
	return listQueueJobsTx(ctx, db, boardID)
}

// ListRunningQueueJobs returns all queue jobs currently marked running across all boards.
func ListRunningQueueJobs(ctx context.Context) ([]QueueJob, error) {
	db, err := ensureDB(ctx)
	if err != nil {
		return nil, err
	}
	defer releaseDB(db)

	rows, err := db.QueryContext(ctx, `
		SELECT `+queueJobSelectCols+`
		FROM canvas_queue_jobs WHERE status = ?
		ORDER BY created_at ASC`, QueueStatusRunning)
	if err != nil {
		return nil, err
	}
	return scanQueueJobRows(rows)
}
