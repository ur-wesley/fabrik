package canvasstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

type resolvedQueueUpdate struct { //nolint:govet // fieldalignment: persisted row shape; order is documented.
	subagentModels    map[string]string
	failPolicy        string
	isolation         string
	provider          string
	model             string
	status            string
	diffText          string
	depPrimary        string
	agent             string
	title             string
	logText           string
	lane              string
	kind              string
	errText           string
	worktreePath      string
	blockedBy         string
	finished          sql.NullString
	allowedSubagents  []string
	started           sql.NullString
	depIDs            []string
	wave              int
	tokensIn          int
	tokensOut         int
	pos               int
	agentProfileID    string
	squadID           string
	triggerKind       string
	triggerRefID      string
	workflowStep      string
	sessionID         string
	providerSessionID string
	failureCode       string
	attempt           int
	maxAttempts       int
	cacheRead         int
	cacheWrite        int
	costUSD           float64
}

func validateQueueUpdateAllowed(cur QueueJob, in QueueJobUpdate) (string, bool, error) {
	if isTerminalQueueStatus(cur.Status) {
		return "", false, fmt.Errorf("fabrik: cannot update terminal queue job %s (status %s)", cur.ID, cur.Status)
	}
	status := cur.Status
	if strings.TrimSpace(in.Status) != "" {
		var err error
		status, err = NormalizeQueueStatus(in.Status)
		if err != nil {
			return "", false, err
		}
		if cur.Status == QueueStatusRunning && status == QueueStatusQueued {
			return "", false, fmt.Errorf("fabrik: cannot revert running queue job %s to queued", cur.ID)
		}
	}
	depsProvided := in.HasDependsOn || strings.TrimSpace(in.DependsOnJobID) != "" || len(in.DependsOnJobIDs) > 0
	subagentsProvided := in.HasAllowedSubagents || in.AllowedSubagents != nil
	subagentModelsProvided := in.HasSubagentModels || in.SubagentModels != nil
	agentProvided := in.HasAgent || strings.TrimSpace(in.Agent) != ""
	if cur.Status != QueueStatusQueued {
		if strings.TrimSpace(in.Kind) != "" ||
			strings.TrimSpace(in.Lane) != "" ||
			strings.TrimSpace(in.Provider) != "" ||
			strings.TrimSpace(in.Model) != "" ||
			agentProvided ||
			subagentsProvided ||
			subagentModelsProvided ||
			in.HasPos ||
			depsProvided ||
			in.HasWave ||
			strings.TrimSpace(in.FailPolicy) != "" ||
			strings.TrimSpace(in.Isolation) != "" {
			return "", false, fmt.Errorf("fabrik: cannot change queue job %s configuration while %s", cur.ID, cur.Status)
		}
	}
	return status, depsProvided, nil
}

func resolveQueueUpdate(ctx context.Context, tx *sql.Tx, cur QueueJob, in QueueJobUpdate) (resolvedQueueUpdate, error) {
	status, depsProvided, err := validateQueueUpdateAllowed(cur, in)
	if err != nil {
		return resolvedQueueUpdate{}, err
	}
	r := seedResolvedQueueUpdate(cur, status)
	if err := applyQueueTaxonomyUpdate(&r, in); err != nil {
		return resolvedQueueUpdate{}, err
	}
	if cur.Status == QueueStatusQueued {
		if err := validateQueueKindLane(r.kind, r.lane, r.isolation); err != nil {
			return resolvedQueueUpdate{}, err
		}
	}
	if err := applyQueueRefsUpdate(ctx, tx, cur, in, depsProvided, &r); err != nil {
		return resolvedQueueUpdate{}, err
	}
	applyQueueProgressUpdate(cur, in, &r)
	return r, nil
}

// seedResolvedQueueUpdate copies current values into the update accumulator.
func seedResolvedQueueUpdate(cur QueueJob, status string) resolvedQueueUpdate {
	return resolvedQueueUpdate{
		title: cur.Title, kind: cur.Kind, lane: cur.Lane, provider: cur.Provider,
		model: cur.Model, status: status, pos: cur.Position, wave: cur.Wave,
		depIDs: cur.DependsOnJobIDs, depPrimary: cur.DependsOnJobID,
		failPolicy: cur.FailPolicy, isolation: cur.Isolation,
		worktreePath: cur.WorktreePath, blockedBy: cur.BlockedByJobID,
		agent: cur.Agent, allowedSubagents: cur.AllowedSubagents, subagentModels: cur.SubagentModels,
		logText: cur.LogText, diffText: cur.DiffText,
		tokensIn: cur.TokensIn, tokensOut: cur.TokensOut, errText: cur.ErrorText,
		agentProfileID: cur.AgentProfileID, squadID: cur.SquadID,
		triggerKind: cur.TriggerKind, triggerRefID: cur.TriggerRefID, workflowStep: cur.WorkflowStep,
		sessionID: cur.SessionID, providerSessionID: cur.ProviderSessionID, failureCode: cur.FailureCode,
		attempt: cur.Attempt, maxAttempts: cur.MaxAttempts,
		cacheRead: cur.CacheRead, cacheWrite: cur.CacheWrite, costUSD: cur.CostUSD,
	}
}

// applyQueueTaxonomyUpdate overlays kind/lane/agent/model taxonomy fields.
func applyQueueTaxonomyUpdate(r *resolvedQueueUpdate, in QueueJobUpdate) error {
	if s := strings.TrimSpace(in.Title); s != "" {
		r.title = s
	}
	if strings.TrimSpace(in.Kind) != "" {
		kind, err := NormalizeQueueKind(in.Kind)
		if err != nil {
			return err
		}
		r.kind = kind
	}
	if strings.TrimSpace(in.Lane) != "" {
		lane, err := NormalizeQueueLane(in.Lane)
		if err != nil {
			return err
		}
		r.lane = lane
	}
	if s := strings.TrimSpace(in.Provider); s != "" {
		r.provider = s
	}
	if s := strings.TrimSpace(in.Model); s != "" {
		r.model = s
	}
	if in.HasAgent || strings.TrimSpace(in.Agent) != "" {
		agent, err := NormalizeBuildAgent(in.Agent)
		if err != nil {
			return err
		}
		r.agent = agent
	}
	if in.HasAllowedSubagents || in.AllowedSubagents != nil {
		allowed, err := NormalizeAllowedSubagents(in.AllowedSubagents)
		if err != nil {
			return err
		}
		r.allowedSubagents = allowed
	}
	if in.HasSubagentModels || in.SubagentModels != nil {
		models, err := NormalizeSubagentModels(in.SubagentModels)
		if err != nil {
			return err
		}
		r.subagentModels = models
	}
	if strings.TrimSpace(in.FailPolicy) != "" {
		failPolicy, err := NormalizeQueueFailPolicy(in.FailPolicy)
		if err != nil {
			return err
		}
		r.failPolicy = failPolicy
	}
	if strings.TrimSpace(in.Isolation) != "" {
		isolation, err := NormalizeQueueIsolation(in.Isolation)
		if err != nil {
			return err
		}
		r.isolation = isolation
	}
	return nil
}

// applyQueueRefsUpdate overlays position/wave/dependency/worktree references.
func applyQueueRefsUpdate(
	ctx context.Context,
	tx *sql.Tx,
	cur QueueJob,
	in QueueJobUpdate,
	depsProvided bool,
	r *resolvedQueueUpdate,
) error {
	if in.HasPos {
		r.pos = max(0, in.Position)
	}
	if in.HasWave {
		r.wave = max(0, in.Wave)
	}
	if depsProvided {
		r.depIDs, r.depPrimary = syncQueueDeps(in.DependsOnJobID, in.DependsOnJobIDs)
		if err := validateQueueDepsTx(ctx, tx, cur.BoardID, cur.ID, r.depIDs); err != nil {
			return err
		}
	}
	if in.HasWorktreePath || strings.TrimSpace(in.WorktreePath) != "" {
		r.worktreePath = strings.TrimSpace(in.WorktreePath)
	}
	if in.HasBlockedBy || strings.TrimSpace(in.BlockedByJobID) != "" {
		r.blockedBy = strings.TrimSpace(in.BlockedByJobID)
	}
	return nil
}

// applyQueueProgressUpdate overlays logs/tokens/error/markers onto the accumulator.
func applyQueueProgressUpdate(cur QueueJob, in QueueJobUpdate, r *resolvedQueueUpdate) {
	if in.LogText != "" {
		r.logText = in.LogText
	}
	if in.DiffText != "" {
		r.diffText = in.DiffText
	}
	if in.HasTokens {
		r.tokensIn = max(r.tokensIn, in.TokensIn)
		r.tokensOut = max(r.tokensOut, in.TokensOut)
	}
	if in.ErrorText != "" {
		r.errText = in.ErrorText
	}
	if cur.StartedAt != nil {
		r.started = sql.NullString{String: *cur.StartedAt, Valid: true}
	}
	if s := nullTrimmed(in.StartedAt); s.Valid {
		r.started = s
	}
	if cur.FinishedAt != nil {
		r.finished = sql.NullString{String: *cur.FinishedAt, Valid: true}
	}
	if s := nullTrimmed(in.FinishedAt); s.Valid {
		r.finished = s
	}
	if in.HasAgentProfileID || in.AgentProfileID != "" {
		r.agentProfileID = strings.TrimSpace(in.AgentProfileID)
	}
	if in.HasSquadID || in.SquadID != "" {
		r.squadID = strings.TrimSpace(in.SquadID)
	}
	if in.TriggerKind != "" {
		r.triggerKind = strings.TrimSpace(in.TriggerKind)
	}
	if in.TriggerRefID != "" {
		r.triggerRefID = strings.TrimSpace(in.TriggerRefID)
	}
	if in.WorkflowStep != "" {
		r.workflowStep = strings.TrimSpace(in.WorkflowStep)
	}
	if in.SessionID != "" {
		r.sessionID = strings.TrimSpace(in.SessionID)
	}
	if in.HasProviderSessionID || in.ProviderSessionID != "" {
		r.providerSessionID = strings.TrimSpace(in.ProviderSessionID)
	}
	if in.FailureCode != "" {
		r.failureCode = strings.TrimSpace(in.FailureCode)
	}
	if in.HasAttempt {
		r.attempt = in.Attempt
	}
	if in.HasMaxAttempts {
		r.maxAttempts = in.MaxAttempts
	}
	if in.HasCacheRead {
		r.cacheRead = in.CacheRead
	}
	if in.HasCacheWrite {
		r.cacheWrite = in.CacheWrite
	}
	if in.HasCostUSD {
		r.costUSD = in.CostUSD
	}
}

// UpdateQueueJob patches kind/lane/status/position/logs/tokens/error/markers.
func UpdateQueueJob(ctx context.Context, id string, in QueueJobUpdate) (QueueJob, error) {
	id, err := requireID(id, "queue job")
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

	cur, err := getQueueJobTx(ctx, tx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return QueueJob{}, fmt.Errorf("fabrik: queue job %s not found", id)
	}
	if err != nil {
		return QueueJob{}, err
	}
	r, err := resolveQueueUpdate(ctx, tx, cur, in)
	if err != nil {
		return QueueJob{}, err
	}

	now := nowRFC3339()
	if r.status == QueueStatusRunning && !r.started.Valid {
		r.started = sql.NullString{String: now, Valid: true}
	}
	if isTerminalQueueStatus(r.status) && !r.finished.Valid {
		r.finished = sql.NullString{String: now, Valid: true}
	}

	if _, execErr := tx.ExecContext(ctx, `
		UPDATE canvas_queue_jobs
		SET title = ?, kind = ?, lane = ?, provider = ?, model = ?,
		    status = ?, position = ?, log_text = ?, diff_text = ?,
		    tokens_in = ?, tokens_out = ?, error_text = ?,
		    depends_on_job_id = ?, depends_on_job_ids_json = ?, wave = ?,
		    fail_policy = ?, isolation = ?, worktree_path = ?, blocked_by_job_id = ?,
		    agent = ?, allowed_subagents_json = ?, subagent_models_json = ?,
		    started_at = ?, finished_at = ?, updated_at = ?,
		    agent_profile_id = ?, squad_id = ?, trigger_kind = ?, trigger_ref_id = ?, workflow_step = ?,
		    session_id = ?, provider_session_id = ?, failure_code = ?,
		    attempt = ?, max_attempts = ?, cache_read = ?, cache_write = ?, cost_usd = ?
		WHERE id = ?`,
		r.title, r.kind, r.lane, r.provider, r.model, r.status, r.pos, r.logText, r.diffText,
		r.tokensIn, r.tokensOut, r.errText,
		r.depPrimary, encodeQueueDepsJSON(r.depIDs), r.wave, r.failPolicy, r.isolation,
		r.worktreePath, r.blockedBy,
		r.agent, encodeQueueDepsJSON(r.allowedSubagents), encodeSubagentModelsJSON(r.subagentModels),
		r.started, r.finished, now,
		r.agentProfileID, r.squadID, r.triggerKind, r.triggerRefID, r.workflowStep,
		r.sessionID, r.providerSessionID, r.failureCode,
		r.attempt, r.maxAttempts, r.cacheRead, r.cacheWrite, r.costUSD, id); execErr != nil {
		return QueueJob{}, execErr
	}
	updated, err := getQueueJobTx(ctx, tx, id)
	if err != nil {
		return QueueJob{}, err
	}
	// Best-effort outbox record inside the same transaction (never fails the update).
	//nolint:errcheck // the caller already wrote; the change log is best-effort.
	_ = mustAppendChangeTx(ctx, tx, updated.BoardID, "queue_job", id, "update")
	if err := tx.Commit(); err != nil {
		return QueueJob{}, err
	}
	return updated, nil
}

// ClaimQueueJobForRun atomically claims a queued job for execution, stamping started_at and worktree_path.
func ClaimQueueJobForRun(ctx context.Context, id, worktreePath string) (QueueJob, bool, error) {
	id, err := requireID(id, "queue job")
	if err != nil {
		return QueueJob{}, false, err
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return QueueJob{}, false, err
	}
	defer releaseDB(db)

	tx, cleanup, err := beginWriteTx(ctx, db)
	if err != nil {
		return QueueJob{}, false, err
	}
	defer cleanup()

	now := nowRFC3339()
	res, err := tx.ExecContext(ctx, `
		UPDATE canvas_queue_jobs
		SET status = ?, started_at = COALESCE(started_at, ?), worktree_path = ?, updated_at = ?
		WHERE id = ? AND status = ?`,
		QueueStatusRunning, now, strings.TrimSpace(worktreePath), now, id, QueueStatusQueued)
	if err != nil {
		return QueueJob{}, false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return QueueJob{}, false, err
	}
	if n == 0 {
		if _, gerr := getQueueJobTx(ctx, tx, id); errors.Is(gerr, sql.ErrNoRows) {
			return QueueJob{}, false, fmt.Errorf("fabrik: queue job %s not found", id)
		} else if gerr != nil {
			return QueueJob{}, false, gerr
		}
		return QueueJob{}, false, nil
	}
	job, err := getQueueJobTx(ctx, tx, id)
	if err != nil {
		return QueueJob{}, false, err
	}
	//nolint:errcheck // the caller already wrote; the change log is best-effort.
	_ = mustAppendChangeTx(ctx, tx, job.BoardID, "queue_job", id, "start")
	if err := tx.Commit(); err != nil {
		return QueueJob{}, false, err
	}
	return job, true, nil
}

// CheckpointQueueJob atomically persists incremental logs, diff, and monotonic tokens while running.
func CheckpointQueueJob(ctx context.Context, id string, in CheckpointInput) error {
	id, err := requireID(id, "queue job")
	if err != nil {
		return err
	}
	tokIn := max(0, in.TokensIn)
	tokOut := max(0, in.TokensOut)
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

	res, err := tx.ExecContext(ctx, `
		UPDATE canvas_queue_jobs
		SET log_text = CASE WHEN ? != '' THEN ? ELSE log_text END,
		    diff_text = CASE WHEN ? != '' THEN ? ELSE diff_text END,
		    tokens_in = MAX(tokens_in, ?),
		    tokens_out = MAX(tokens_out, ?),
		    updated_at = ?
		WHERE id = ? AND status = ?`,
		in.LogText, in.LogText, in.DiffText, in.DiffText, tokIn, tokOut, nowRFC3339(), id, QueueStatusRunning)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		ok, rerr := rowExistsTx(ctx, tx, "canvas_queue_jobs", id)
		if rerr != nil {
			return rerr
		}
		if !ok {
			return fmt.Errorf("fabrik: queue job %s not found", id)
		}
	}
	return tx.Commit()
}

// CancelQueueJobIfActive atomically cancels a queued or running job without overwriting terminal states.
func CancelQueueJobIfActive(ctx context.Context, id, reason string) (QueueJob, bool, error) {
	id, err := requireID(id, "queue job")
	if err != nil {
		return QueueJob{}, false, err
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return QueueJob{}, false, err
	}
	defer releaseDB(db)

	tx, cleanup, err := beginWriteTx(ctx, db)
	if err != nil {
		return QueueJob{}, false, err
	}
	defer cleanup()

	now := nowRFC3339()
	trimmedReason := strings.TrimSpace(reason)
	res, err := tx.ExecContext(ctx, `
		UPDATE canvas_queue_jobs
		SET status = ?,
		    error_text = CASE WHEN ? != '' THEN ? ELSE error_text END,
		    finished_at = COALESCE(finished_at, ?),
		    updated_at = ?
		WHERE id = ? AND status IN (?, ?)`,
		QueueStatusCancelled, trimmedReason, trimmedReason, now, now, id, QueueStatusQueued, QueueStatusRunning)
	if err != nil {
		return QueueJob{}, false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return QueueJob{}, false, err
	}
	job, err := getQueueJobTx(ctx, tx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return QueueJob{}, false, fmt.Errorf("fabrik: queue job %s not found", id)
	}
	if err != nil {
		return QueueJob{}, false, err
	}
	if n == 1 {
		//nolint:errcheck // the caller already wrote; the change log is best-effort.
		_ = mustAppendChangeTx(ctx, tx, job.BoardID, "queue_job", id, "cancel")
	}
	if err := tx.Commit(); err != nil {
		return QueueJob{}, false, err
	}
	return job, n == 1, nil
}
