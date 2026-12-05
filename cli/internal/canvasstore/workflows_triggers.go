package canvasstore

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/flowcatalog"
	"github.com/ur-wesley/fabrik/cli/internal/store"
)

type WorkflowTriggerEvent struct {
	ID           string `json:"id"`
	WorkflowID   string `json:"workflow_id"`
	WorkflowSlug string `json:"workflow_slug"`
	RepoPath     string `json:"repo_path"`
	TriggerKind  string `json:"trigger_kind"`
	EventName    string `json:"event_name"`
	Outcome      string `json:"outcome"`
	Reason       string `json:"reason"`
	RunID        string `json:"run_id"`
	PayloadJSON  string `json:"payload_json"`
	CreatedAt    string `json:"created_at"`
}

type WorkflowRunCreateInput struct {
	WorkflowID         string
	RepoPath           string
	TriggerKind        string
	TriggerRef         string
	BoardID            string
	InputsJSON         string
	TriggerPayloadJSON string
}

// SetWorkflowEnabled updates the armed state in SQLite, definition_json, and repo YAML if applicable.
func SetWorkflowEnabled(ctx context.Context, id string, enabled bool) (Workflow, error) {
	db, err := ensureDB(ctx)
	if err != nil {
		return Workflow{}, err
	}
	defer releaseDB(db)

	wf, err := getWorkflowByIDWithDB(ctx, db, id)
	if err != nil {
		return Workflow{}, err
	}
	var def flowcatalog.PresetDefinition
	if uerr := json.Unmarshal([]byte(wf.DefinitionJSON), &def); uerr != nil {
		return Workflow{}, fmt.Errorf("fabrik: decode workflow definition: %w", uerr)
	}
	def.Enabled = enabled
	defJSON, err := encodeDefinition(def)
	if err != nil {
		return Workflow{}, err
	}
	ts := nowRFC3339()
	if _, err := db.ExecContext(ctx, `
		UPDATE canvas_workflows
		SET enabled = ?, definition_json = ?, updated_at = ?
		WHERE id = ?`, boolToInt(enabled), defJSON, ts, wf.ID); err != nil {
		return Workflow{}, err
	}
	if wf.Scope == WorkflowScopeRepo && strings.TrimSpace(wf.YAMLPath) != "" {
		if yerr := writeWorkflowYAML(wf.YAMLPath, def); yerr != nil {
			return Workflow{}, yerr
		}
	}
	return getWorkflowByIDWithDB(ctx, db, wf.ID)
}

// ListEnabledWorkflows returns all workflows armed for automatic triggers.
func ListEnabledWorkflows(ctx context.Context) ([]Workflow, error) {
	db, err := ensureDB(ctx)
	if err != nil {
		return nil, err
	}
	defer releaseDB(db)
	rows, err := db.QueryContext(ctx, `
		SELECT id, project_id, slug, title, description, scope, yaml_path, definition_json, enabled, created_at, updated_at
		FROM canvas_workflows WHERE enabled != 0 ORDER BY updated_at DESC`)
	if err != nil {
		return nil, err
	}
	defer closeQuiet(rows)
	var out []Workflow
	for rows.Next() {
		var w Workflow
		var project sql.NullString
		var enabled int
		if err := rows.Scan(
			&w.ID, &project, &w.Slug, &w.Title, &w.Description, &w.Scope,
			&w.YAMLPath, &w.DefinitionJSON, &enabled, &w.CreatedAt, &w.UpdatedAt,
		); err != nil {
			return nil, err
		}
		w.ProjectID = strPtr(project)
		w.Enabled = enabled != 0
		out = append(out, w)
	}
	return out, rows.Err()
}

// CreateWorkflowRunDetailed inserts a workflow run with serialized manual inputs and trigger payload.
func CreateWorkflowRunDetailed(ctx context.Context, in WorkflowRunCreateInput) (WorkflowRun, error) {
	db, err := ensureDB(ctx)
	if err != nil {
		return WorkflowRun{}, err
	}
	defer releaseDB(db)
	id, err := store.NewHashID("wr-")
	if err != nil {
		return WorkflowRun{}, err
	}
	ts := nowRFC3339()
	var board sql.NullString
	if strings.TrimSpace(in.BoardID) != "" {
		board = sql.NullString{String: strings.TrimSpace(in.BoardID), Valid: true}
	}
	inputsJSON := strings.TrimSpace(in.InputsJSON)
	if inputsJSON == "" {
		inputsJSON = "{}"
	}
	payloadJSON := strings.TrimSpace(in.TriggerPayloadJSON)
	if payloadJSON == "" {
		payloadJSON = "{}"
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO canvas_workflow_runs
			(id, workflow_id, board_id, repo_path, trigger_kind, trigger_ref, status,
			current_node_id, context_json, inputs_json, trigger_payload_json, started_at, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, 'queued', '', '{}', ?, ?, ?, ?, ?)`,
		id, in.WorkflowID, board, strings.TrimSpace(in.RepoPath), in.TriggerKind, in.TriggerRef,
		inputsJSON, payloadJSON, ts, ts, ts); err != nil {
		return WorkflowRun{}, err
	}
	return getWorkflowRunWithDB(ctx, db, id)
}

// RecordTriggerEvent inserts a trigger audit log entry.
func RecordTriggerEvent(ctx context.Context, ev WorkflowTriggerEvent) (WorkflowTriggerEvent, error) {
	db, err := ensureDB(ctx)
	if err != nil {
		return WorkflowTriggerEvent{}, err
	}
	defer releaseDB(db)
	if strings.TrimSpace(ev.ID) == "" {
		id, idErr := store.NewHashID("wte-")
		if idErr != nil {
			return WorkflowTriggerEvent{}, idErr
		}
		ev.ID = id
	}
	if strings.TrimSpace(ev.CreatedAt) == "" {
		ev.CreatedAt = nowRFC3339()
	}
	if strings.TrimSpace(ev.PayloadJSON) == "" {
		ev.PayloadJSON = "{}"
	}
	var wfID sql.NullString
	if strings.TrimSpace(ev.WorkflowID) != "" {
		wfID = sql.NullString{String: strings.TrimSpace(ev.WorkflowID), Valid: true}
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO canvas_workflow_trigger_events
			(id, workflow_id, workflow_slug, repo_path, trigger_kind, event_name, outcome,
				reason, run_id, payload_json, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		ev.ID, wfID, ev.WorkflowSlug, strings.TrimSpace(ev.RepoPath),
		ev.TriggerKind, ev.EventName, ev.Outcome, ev.Reason, ev.RunID, ev.PayloadJSON, ev.CreatedAt); err != nil {
		return WorkflowTriggerEvent{}, err
	}
	return ev, nil
}

// ListTriggerEvents returns recent trigger audit events (filtered by workflowID when non-empty).
func ListTriggerEvents(ctx context.Context, workflowID string, limit int) ([]WorkflowTriggerEvent, error) {
	if limit <= 0 {
		limit = 30
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return nil, err
	}
	defer releaseDB(db)
	var rows *sql.Rows
	if strings.TrimSpace(workflowID) == "" {
		rows, err = db.QueryContext(ctx, `
			SELECT id, COALESCE(workflow_id,''), workflow_slug, repo_path, trigger_kind, event_name,
				outcome, reason, run_id, payload_json, created_at
			FROM canvas_workflow_trigger_events ORDER BY created_at DESC LIMIT ?`, limit)
	} else {
		rows, err = db.QueryContext(ctx, `
			SELECT id, COALESCE(workflow_id,''), workflow_slug, repo_path, trigger_kind, event_name,
				outcome, reason, run_id, payload_json, created_at
			FROM canvas_workflow_trigger_events WHERE workflow_id = ? ORDER BY created_at DESC LIMIT ?`,
			strings.TrimSpace(workflowID), limit)
	}
	if err != nil {
		return nil, err
	}
	defer closeQuiet(rows)
	var out []WorkflowTriggerEvent
	for rows.Next() {
		var ev WorkflowTriggerEvent
		if err := rows.Scan(
			&ev.ID, &ev.WorkflowID, &ev.WorkflowSlug, &ev.RepoPath,
			&ev.TriggerKind, &ev.EventName, &ev.Outcome, &ev.Reason,
			&ev.RunID, &ev.PayloadJSON, &ev.CreatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, ev)
	}
	return out, rows.Err()
}
