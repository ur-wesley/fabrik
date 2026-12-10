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
type QueueJob struct { //nolint:govet // fieldalignment: persisted row shape; order is documented.
	StartedAt        *string           `json:"started_at,omitempty"`
	SubagentModels   map[string]string `json:"subagent_models,omitempty"`
	FinishedAt       *string           `json:"finished_at,omitempty"`
	ThoughtID        *string           `json:"thought_id,omitempty"`
	IssueID          *string           `json:"issue_id,omitempty"`
	ErrorText        string            `json:"error_text"`
	RepoPath         string            `json:"repo_path"`
	Lane             string            `json:"lane"`
	Provider         string            `json:"provider"`
	Model            string            `json:"model"`
	Status           string            `json:"status"`
	BoardID          string            `json:"board_id"`
	LogText          string            `json:"log_text"`
	DiffText         string            `json:"diff_text"`
	Agent            string            `json:"agent,omitempty"`
	BlockedByJobID   string            `json:"blocked_by_job_id,omitempty"`
	OriginSessionID  string            `json:"origin_session_id,omitempty"`
	OriginTurnID     string            `json:"origin_turn_id,omitempty"`
	ID               string            `json:"id"`
	Title            string            `json:"title"`
	Kind             string            `json:"kind"`
	CreatedAt        string            `json:"created_at"`
	UpdatedAt        string            `json:"updated_at"`
	RunID            string            `json:"run_id,omitempty"`
	DependsOnJobID   string            `json:"depends_on_job_id,omitempty"`
	WorktreePath     string            `json:"worktree_path,omitempty"`
	Isolation        string            `json:"isolation,omitempty"`
	FailPolicy       string            `json:"fail_policy,omitempty"`
	DependsOnJobIDs  []string          `json:"depends_on_job_ids,omitempty"`
	AllowedSubagents []string          `json:"allowed_subagents,omitempty"`
	Wave             int               `json:"wave"`
	StepIndex        int               `json:"step_index"`
	TokensOut        int               `json:"tokens_out"`
	TokensIn         int               `json:"tokens_in"`
	Position         int               `json:"position"`
	// Phase 3A attribution & steering fields (canvas 033).
	AgentProfileID      string   `json:"agent_profile_id,omitempty"`
	SquadID             string   `json:"squad_id,omitempty"`
	IsLeaderRun         bool     `json:"is_leader_run,omitempty"`
	TriggerKind         string   `json:"trigger_kind,omitempty"`
	TriggerRefID        string   `json:"trigger_ref_id,omitempty"`
	WorkflowStep        string   `json:"workflow_step,omitempty"`
	SessionID           string   `json:"session_id,omitempty"`
	ProviderSessionID   string   `json:"provider_session_id,omitempty"`
	FailureCode         string   `json:"failure_code,omitempty"`
	Attempt             int      `json:"attempt,omitempty"`
	MaxAttempts         int      `json:"max_attempts,omitempty"`
	RetryOfJobID        string   `json:"retry_of_job_id,omitempty"`
	CacheRead           int      `json:"cache_read,omitempty"`
	CacheWrite          int      `json:"cache_write,omitempty"`
	CostUSD             float64  `json:"cost_usd,omitempty"`
	CoalescedCommentIDs []string `json:"coalesced_comment_ids,omitempty"`
}

// QueueJobInput carries writable queue fields on create.
type QueueJobInput struct { //nolint:govet // fieldalignment: persisted row shape; order is documented.
	SubagentModels    map[string]string
	RunID             string
	DependsOnJobID    string
	Title             string
	RepoPath          string
	Lane              string
	Provider          string
	Model             string
	Status            string
	IssueID           string
	ThoughtID         string
	Kind              string
	Agent             string
	Isolation         string
	FailPolicy        string
	OriginSessionID   string
	OriginTurnID      string
	DependsOnJobIDs   []string
	AllowedSubagents  []string
	Wave              int
	StepIndex         int
	Position          int
	AgentProfileID    string
	SquadID           string
	IsLeaderRun       bool
	TriggerKind       string
	TriggerRefID      string
	WorkflowStep      string
	SessionID         string
	ProviderSessionID string
	FailureCode       string
	Attempt           int
	MaxAttempts       int
	RetryOfJobID      string
	CacheRead         int
	CacheWrite        int
	CostUSD           float64
}

// QueueJobUpdate carries mutable queue fields on update.
type QueueJobUpdate struct { //nolint:govet // fieldalignment: persisted row shape; order is documented.
	SubagentModels       map[string]string
	DependsOnJobID       string
	BlockedByJobID       string
	Provider             string
	Model                string
	Status               string
	Kind                 string
	Agent                string
	LogText              string
	FinishedAt           string
	Title                string
	WorktreePath         string
	Isolation            string
	ErrorText            string
	StartedAt            string
	Lane                 string
	FailPolicy           string
	DiffText             string
	DependsOnJobIDs      []string
	AllowedSubagents     []string
	TokensIn             int
	Position             int
	Wave                 int
	TokensOut            int
	HasTokens            bool
	HasWorktreePath      bool
	HasBlockedBy         bool
	HasPos               bool
	HasAgent             bool
	HasDependsOn         bool
	HasAllowedSubagents  bool
	HasWave              bool
	HasSubagentModels    bool
	AgentProfileID       string
	HasAgentProfileID    bool
	SquadID              string
	HasSquadID           bool
	TriggerKind          string
	TriggerRefID         string
	WorkflowStep         string
	SessionID            string
	ProviderSessionID    string
	HasProviderSessionID bool
	FailureCode          string
	Attempt              int
	HasAttempt           bool
	MaxAttempts          int
	HasMaxAttempts       bool
	CacheRead            int
	HasCacheRead         bool
	CacheWrite           int
	HasCacheWrite        bool
	CostUSD              float64
	HasCostUSD           bool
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
		agent, allowed_subagents_json, subagent_models_json,
		origin_session_id, origin_turn_id,
		agent_profile_id, squad_id, is_leader_run, trigger_kind, trigger_ref_id, workflow_step,
		session_id, provider_session_id, failure_code, attempt, max_attempts, retry_of_job_id,
		cache_read, cache_write, cost_usd, coalesced_comment_ids_json`

type queueJobScanNulls struct {
	depsJSON           string
	subagentsJSON      string
	subagentModelsJSON string
	coalescedJSON      string
	thought            sql.NullString
	issue              sql.NullString
	started            sql.NullString
	finished           sql.NullString
}

func scanQueueJob(scan func(dest ...any) error) (QueueJob, error) {
	var q QueueJob
	var n queueJobScanNulls
	var isLeader int
	if err := scan(&q.ID, &q.BoardID, &q.RepoPath, &n.thought, &n.issue, &q.Title, &q.Kind, &q.Lane,
		&q.Provider, &q.Model, &q.Status, &q.Position, &q.LogText, &q.DiffText,
		&q.TokensIn, &q.TokensOut, &q.ErrorText, &n.started, &n.finished, &q.CreatedAt, &q.UpdatedAt,
		&q.RunID, &q.DependsOnJobID, &q.StepIndex,
		&n.depsJSON, &q.Wave, &q.FailPolicy, &q.Isolation, &q.WorktreePath, &q.BlockedByJobID,
		&q.Agent, &n.subagentsJSON, &n.subagentModelsJSON,
		&q.OriginSessionID, &q.OriginTurnID,
		&q.AgentProfileID, &q.SquadID, &isLeader, &q.TriggerKind, &q.TriggerRefID, &q.WorkflowStep,
		&q.SessionID, &q.ProviderSessionID, &q.FailureCode, &q.Attempt, &q.MaxAttempts, &q.RetryOfJobID,
		&q.CacheRead, &q.CacheWrite, &q.CostUSD, &n.coalescedJSON); err != nil {
		return QueueJob{}, err
	}
	q.IsLeaderRun = isLeader != 0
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
	q.CoalescedCommentIDs = decodeQueueDepsJSON(n.coalescedJSON)
	if strings.TrimSpace(q.FailPolicy) == "" {
		q.FailPolicy = QueueFailPolicyDAG
	}
	if strings.TrimSpace(q.Isolation) == "" {
		q.Isolation = QueueIsolationShared
	}
	if q.Attempt == 0 {
		q.Attempt = 1
	}
	if q.MaxAttempts == 0 {
		q.MaxAttempts = 2
	}
}

func scanQueueJobRows(rows *sql.Rows) ([]QueueJob, error) {
	defer closeQuiet(rows)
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

// queueCreateNorm carries validated create-time queue fields.
type queueCreateNorm struct {
	subagentModels   map[string]string
	kind             string
	lane             string
	status           string
	failPolicy       string
	isolation        string
	agent            string
	allowedSubagents []string
}

// CreateQueueJob enqueues one job on a board. Position defaults to tail.
func CreateQueueJob(ctx context.Context, boardID string, in QueueJobInput) (QueueJob, error) {
	boardID = strings.TrimSpace(boardID)
	if boardID == "" {
		return QueueJob{}, errors.New("fabrik: board id is required")
	}
	norm, err := normalizeQueueCreateInput(in)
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

	id, err := store.NewHashID("cq-")
	if err != nil {
		return QueueJob{}, err
	}
	if refsErr := requireQueueCreateRefs(ctx, tx, boardID, id, in); refsErr != nil {
		return QueueJob{}, refsErr
	}
	pos, err := resolveQueuePositionTx(ctx, tx, boardID, in.Position)
	if err != nil {
		return QueueJob{}, err
	}
	ts := nowRFC3339()
	if err := insertQueueJobTx(ctx, tx, queueInsertRow{
		id: id, boardID: boardID, in: in, norm: norm, pos: pos, ts: ts,
	}); err != nil {
		return QueueJob{}, err
	}
	// Best-effort outbox record inside the same transaction (never fails the create).
	//nolint:errcheck // the caller already wrote; the change log is best-effort.
	_ = mustAppendChangeTx(ctx, tx, boardID, "queue_job", id, "create")
	if err := tx.Commit(); err != nil {
		return QueueJob{}, err
	}
	return assembleQueueJob(id, boardID, in, norm, pos, ts), nil
}

// normalizeQueueCreateInput validates taxonomy, agent and subagent fields.
func normalizeQueueCreateInput(in QueueJobInput) (queueCreateNorm, error) {
	var norm queueCreateNorm
	var err error
	if norm.kind, err = NormalizeQueueKind(in.Kind); err != nil {
		return queueCreateNorm{}, err
	}
	norm.lane = DefaultLaneForKind(norm.kind)
	if strings.TrimSpace(in.Lane) != "" {
		if norm.lane, err = NormalizeQueueLane(in.Lane); err != nil {
			return queueCreateNorm{}, err
		}
	}
	if norm.status, err = NormalizeQueueStatus(in.Status); err != nil {
		return queueCreateNorm{}, err
	}
	if norm.failPolicy, err = NormalizeQueueFailPolicy(in.FailPolicy); err != nil {
		return queueCreateNorm{}, err
	}
	if norm.isolation, err = NormalizeQueueIsolation(in.Isolation); err != nil {
		return queueCreateNorm{}, err
	}
	if err = validateQueueKindLane(norm.kind, norm.lane, norm.isolation); err != nil {
		return queueCreateNorm{}, err
	}
	if norm.agent, err = NormalizeBuildAgent(in.Agent); err != nil {
		return queueCreateNorm{}, err
	}
	if in.AllowedSubagents != nil {
		if norm.allowedSubagents, err = NormalizeAllowedSubagents(in.AllowedSubagents); err != nil {
			return queueCreateNorm{}, err
		}
	}
	norm.subagentModels, err = normalizeQueueSubagentModels(in.SubagentModels)
	if err != nil {
		return queueCreateNorm{}, err
	}
	return norm, nil
}

// normalizeQueueSubagentModels validates the subagent model map (nil when empty).
func normalizeQueueSubagentModels(models map[string]string) (map[string]string, error) {
	if len(models) == 0 {
		return nil, nil
	}
	return NormalizeSubagentModels(models)
}

// requireQueueCreateRefs validates board/thought existence and queue dependencies.
func requireQueueCreateRefs(
	ctx context.Context,
	tx *sql.Tx,
	boardID, jobID string,
	in QueueJobInput,
) error {
	depIDs, _ := syncQueueDeps(in.DependsOnJobID, in.DependsOnJobIDs)
	if err := requireNullExists(ctx, tx, "canvas_boards", "canvas board",
		sql.NullString{String: boardID, Valid: true}); err != nil {
		return err
	}
	if err := requireNullExists(ctx, tx, "canvas_thoughts", "canvas thought", nullTrimmed(in.ThoughtID)); err != nil {
		return err
	}
	return validateQueueDepsTx(ctx, tx, boardID, jobID, depIDs)
}

// resolveQueuePositionTx maps requested position to a stored one (tail when 0).
func resolveQueuePositionTx(ctx context.Context, tx *sql.Tx, boardID string, want int) (int, error) {
	pos := want
	if pos < 0 {
		pos = 0
	}
	if want != 0 {
		return pos, nil
	}
	var max sql.NullInt64
	maxQuery := `SELECT MAX(position) FROM canvas_queue_jobs WHERE board_id = ?`
	if qerr := tx.QueryRowContext(ctx, maxQuery, boardID).Scan(&max); qerr != nil {
		return 0, qerr
	}
	if max.Valid {
		pos = int(max.Int64) + 1
	}
	return pos, nil
}

// queueInsertRow bundles one queue INSERT.
type queueInsertRow struct {
	id      string
	boardID string
	ts      string
	norm    queueCreateNorm
	in      QueueJobInput
	pos     int
}

// insertQueueJobTx writes the queue row inside the caller's transaction.
func insertQueueJobTx(ctx context.Context, tx *sql.Tx, row queueInsertRow) error {
	thought := nullTrimmed(row.in.ThoughtID)
	issue := nullTrimmed(row.in.IssueID)
	depIDs, depPrimary := syncQueueDeps(row.in.DependsOnJobID, row.in.DependsOnJobIDs)
	subagentsJSON := encodeQueueDepsJSON(row.norm.allowedSubagents)
	subagentModelsJSON := encodeSubagentModelsJSON(row.norm.subagentModels)
	attempt := row.in.Attempt
	if attempt == 0 {
		attempt = 1
	}
	maxAttempts := row.in.MaxAttempts
	if maxAttempts == 0 {
		maxAttempts = 2
	}
	isLeader := 0
	if row.in.IsLeaderRun {
		isLeader = 1
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO canvas_queue_jobs
		  (id, board_id, repo_path, thought_id, issue_id, title, kind, lane, provider, model, status,
		   position, log_text, diff_text, tokens_in, tokens_out, error_text, created_at, updated_at,
		   run_id, depends_on_job_id, step_index, depends_on_job_ids_json, wave, fail_policy, isolation,
		   agent, allowed_subagents_json, subagent_models_json,
		   origin_session_id, origin_turn_id,
		   agent_profile_id, squad_id, is_leader_run, trigger_kind, trigger_ref_id, workflow_step,
		   session_id, provider_session_id, failure_code, attempt, max_attempts, retry_of_job_id,
		   cache_read, cache_write, cost_usd, coalesced_comment_ids_json)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, '', '', 0, 0, '', ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?,
			?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, '[]')`,
		row.id, row.boardID, strings.TrimSpace(row.in.RepoPath), thought, issue,
		strings.TrimSpace(row.in.Title), row.norm.kind, row.norm.lane,
		strings.TrimSpace(row.in.Provider), strings.TrimSpace(row.in.Model),
		row.norm.status, row.pos, row.ts, row.ts,
		strings.TrimSpace(row.in.RunID), depPrimary, row.in.StepIndex,
		encodeQueueDepsJSON(depIDs), queueWave(row.in.Wave), row.norm.failPolicy, row.norm.isolation,
		row.norm.agent, subagentsJSON, subagentModelsJSON,
		strings.TrimSpace(row.in.OriginSessionID), strings.TrimSpace(row.in.OriginTurnID),
		strings.TrimSpace(row.in.AgentProfileID), strings.TrimSpace(row.in.SquadID), isLeader,
		strings.TrimSpace(row.in.TriggerKind), strings.TrimSpace(row.in.TriggerRefID), strings.TrimSpace(row.in.WorkflowStep),
		strings.TrimSpace(row.in.SessionID), strings.TrimSpace(row.in.ProviderSessionID),
		strings.TrimSpace(row.in.FailureCode),
		attempt, maxAttempts, strings.TrimSpace(row.in.RetryOfJobID),
		row.in.CacheRead, row.in.CacheWrite, row.in.CostUSD); err != nil {
		return err
	}
	return nil
}

// queueWave clamps negative waves to zero.
func queueWave(wave int) int {
	if wave < 0 {
		return 0
	}
	return wave
}

// assembleQueueJob builds the created row for the caller.
func assembleQueueJob(
	id, boardID string,
	in QueueJobInput,
	norm queueCreateNorm,
	pos int,
	ts string,
) QueueJob {
	thought := nullTrimmed(in.ThoughtID)
	issue := nullTrimmed(in.IssueID)
	depIDs, depPrimary := syncQueueDeps(in.DependsOnJobID, in.DependsOnJobIDs)
	attempt := in.Attempt
	if attempt == 0 {
		attempt = 1
	}
	maxAttempts := in.MaxAttempts
	if maxAttempts == 0 {
		maxAttempts = 2
	}
	return QueueJob{
		ID: id, BoardID: boardID, RepoPath: strings.TrimSpace(in.RepoPath),
		ThoughtID: optStr(thought), IssueID: optStr(issue),
		Title: strings.TrimSpace(in.Title), Kind: norm.kind, Lane: norm.lane,
		Provider: strings.TrimSpace(in.Provider), Model: strings.TrimSpace(in.Model),
		Status: norm.status, Position: pos,
		RunID: strings.TrimSpace(in.RunID), DependsOnJobID: depPrimary, StepIndex: in.StepIndex,
		DependsOnJobIDs: depIDs, Wave: queueWave(in.Wave),
		FailPolicy: norm.failPolicy, Isolation: norm.isolation,
		Agent: norm.agent, AllowedSubagents: norm.allowedSubagents, SubagentModels: norm.subagentModels,
		OriginSessionID: strings.TrimSpace(in.OriginSessionID),
		OriginTurnID:    strings.TrimSpace(in.OriginTurnID),
		AgentProfileID:  strings.TrimSpace(in.AgentProfileID), SquadID: strings.TrimSpace(in.SquadID),
		IsLeaderRun: in.IsLeaderRun, TriggerKind: strings.TrimSpace(in.TriggerKind),
		TriggerRefID: strings.TrimSpace(in.TriggerRefID), WorkflowStep: strings.TrimSpace(in.WorkflowStep),
		SessionID: strings.TrimSpace(in.SessionID), ProviderSessionID: strings.TrimSpace(in.ProviderSessionID),
		FailureCode: strings.TrimSpace(in.FailureCode), Attempt: attempt, MaxAttempts: maxAttempts,
		RetryOfJobID: strings.TrimSpace(in.RetryOfJobID), CacheRead: in.CacheRead, CacheWrite: in.CacheWrite,
		CostUSD:   in.CostUSD,
		CreatedAt: ts, UpdatedAt: ts,
	}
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
