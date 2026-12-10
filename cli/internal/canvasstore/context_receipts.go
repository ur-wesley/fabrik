package canvasstore

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
)

// RunContextReceipt records which brief + skills were materialized for a run.
type RunContextReceipt struct { //nolint:govet // fieldalignment: persisted row shape; order is documented.
	JobID             string   `json:"job_id"`
	AgentID           string   `json:"agent_id"`
	SquadID           string   `json:"squad_id"`
	BriefSHA256       string   `json:"brief_sha256"`
	Skills            []string `json:"skills"`
	MaterializedPaths []string `json:"materialized_paths"`
	CreatedAt         string   `json:"created_at"`
}

// SaveRunContextReceipt upserts a receipt row keyed by job id.
func SaveRunContextReceipt(ctx context.Context, r RunContextReceipt) (RunContextReceipt, error) {
	r.JobID = strings.TrimSpace(r.JobID)
	if r.JobID == "" {
		return RunContextReceipt{}, errors.New("fabrik: job id is required")
	}
	if r.Skills == nil {
		r.Skills = []string{}
	}
	if r.MaterializedPaths == nil {
		r.MaterializedPaths = []string{}
	}
	skillsJSON, err := json.Marshal(r.Skills)
	if err != nil {
		return RunContextReceipt{}, err
	}
	pathsJSON, err := json.Marshal(r.MaterializedPaths)
	if err != nil {
		return RunContextReceipt{}, err
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return RunContextReceipt{}, err
	}
	defer releaseDB(db)
	ts := nowRFC3339()
	if _, err := execWrite(ctx, db, `
		INSERT INTO canvas_run_context_receipts (job_id, agent_id, squad_id, brief_sha256, skills_json,
			materialized_paths_json, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(job_id) DO UPDATE SET agent_id = excluded.agent_id, squad_id = excluded.squad_id,
		  brief_sha256 = excluded.brief_sha256, skills_json = excluded.skills_json,
		  materialized_paths_json = excluded.materialized_paths_json`,
		r.JobID, strings.TrimSpace(r.AgentID), strings.TrimSpace(r.SquadID),
		strings.TrimSpace(r.BriefSHA256), string(skillsJSON), string(pathsJSON), ts); err != nil {
		return RunContextReceipt{}, err
	}
	return GetRunContextReceipt(ctx, r.JobID)
}

// GetRunContextReceipt fetches a receipt by job id.
func GetRunContextReceipt(ctx context.Context, jobID string) (RunContextReceipt, error) {
	jobID = strings.TrimSpace(jobID)
	if jobID == "" {
		return RunContextReceipt{}, errors.New("fabrik: job id is required")
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return RunContextReceipt{}, err
	}
	defer releaseDB(db)
	var r RunContextReceipt
	var skillsJSON, pathsJSON string
	err = db.QueryRowContext(ctx, `
		SELECT job_id, agent_id, squad_id, brief_sha256, skills_json, materialized_paths_json, created_at
		FROM canvas_run_context_receipts WHERE job_id = ?`, jobID).Scan(
		&r.JobID, &r.AgentID, &r.SquadID, &r.BriefSHA256, &skillsJSON, &pathsJSON, &r.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return RunContextReceipt{}, errors.New("fabrik: context receipt " + jobID + " not found")
	}
	if err != nil {
		return RunContextReceipt{}, err
	}
	unmarshalQuiet(skillsJSON, &r.Skills)
	unmarshalQuiet(pathsJSON, &r.MaterializedPaths)
	if r.Skills == nil {
		r.Skills = []string{}
	}
	if r.MaterializedPaths == nil {
		r.MaterializedPaths = []string{}
	}
	return r, nil
}
