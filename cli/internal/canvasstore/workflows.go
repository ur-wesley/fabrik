package canvasstore

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/ur-wesley/fabrik/cli/internal/fileutil"
	"github.com/ur-wesley/fabrik/cli/internal/flowcatalog"
	"github.com/ur-wesley/fabrik/cli/internal/store"
)

const (
	WorkflowScopeRepo   = "repo"
	WorkflowScopeGlobal = "global"
	WorkflowScopePreset = "preset"
)

type Workflow struct {
	ID             string  `json:"id"`
	ProjectID      *string `json:"project_id,omitempty"`
	Slug           string  `json:"slug"`
	Title          string  `json:"title"`
	Description    string  `json:"description"`
	Scope          string  `json:"scope"`
	YAMLPath       string  `json:"yaml_path"`
	DefinitionJSON string  `json:"definition_json"`
	Enabled        bool    `json:"enabled"`
	CreatedAt      string  `json:"created_at"`
	UpdatedAt      string  `json:"updated_at"`
}

type WorkflowRun struct {
	Status             string `json:"status"`
	CurrentNodeID      string `json:"current_node_id"`
	BoardID            string `json:"board_id,omitempty"`
	RepoPath           string `json:"repo_path"`
	TriggerKind        string `json:"trigger_kind"`
	TriggerRef         string `json:"trigger_ref"`
	WorkflowID         string `json:"workflow_id"`
	UpdatedAt          string `json:"updated_at"`
	ID                 string `json:"id"`
	CreatedAt          string `json:"created_at"`
	ContextJSON        string `json:"context_json"`
	InputsJSON         string `json:"inputs_json"`
	TriggerPayloadJSON string `json:"trigger_payload_json"`
	StartedAt          string `json:"started_at,omitempty"`
	FinishedAt         string `json:"finished_at,omitempty"`
	TokensIn           int    `json:"tokens_in"`
	TokensOut          int    `json:"tokens_out"`
}

type WorkflowStepRun struct {
	SessionID  string `json:"session_id,omitempty"`
	OutputJSON string `json:"output_json"`
	NodeID     string `json:"node_id"`
	InputJSON  string `json:"input_json"`
	Title      string `json:"title"`
	Status     string `json:"status"`
	UpdatedAt  string `json:"updated_at"`
	QueueJobID string `json:"queue_job_id,omitempty"`
	RunID      string `json:"run_id"`
	ID         string `json:"id"`
	NodeKind   string `json:"node_kind"`
	DiffText   string `json:"diff_text"`
	ErrorText  string `json:"error_text"`
	CreatedAt  string `json:"created_at"`
	FinishedAt string `json:"finished_at,omitempty"`
	StartedAt  string `json:"started_at,omitempty"`
	TokensOut  int    `json:"tokens_out"`
	TokensIn   int    `json:"tokens_in"`
	Attempt    int    `json:"attempt"`
}

type MCPConnector struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	Transport       string `json:"transport"`
	CommandJSON     string `json:"command_json"`
	URL             string `json:"url"`
	EnvJSON         string `json:"env_json"`
	Source          string `json:"source"`
	CachedToolsJSON string `json:"cached_tools_json"`
	UpdatedAt       string `json:"updated_at"`
	Enabled         bool   `json:"enabled"`
}

type WorkflowSaveInput struct {
	ProjectID   string
	Slug        string
	Title       string
	Description string
	Scope       string
	RepoRoot    string
	Definition  flowcatalog.PresetDefinition
	WriteYAML   bool
}

func scanWorkflow(row *sql.Row) (Workflow, error) {
	var w Workflow
	var project sql.NullString
	var enabled int
	if err := row.Scan(&w.ID, &project, &w.Slug, &w.Title, &w.Description, &w.Scope,
		&w.YAMLPath, &w.DefinitionJSON, &enabled, &w.CreatedAt, &w.UpdatedAt); err != nil {
		return Workflow{}, err
	}
	w.ProjectID = strPtr(project)
	w.Enabled = enabled != 0
	return w, nil
}

func encodeDefinition(def flowcatalog.PresetDefinition) (string, error) {
	b, err := json.Marshal(def)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func workflowYAMLPath(scope, repoRoot, slug string) (string, error) {
	slug = strings.TrimSpace(slug)
	if err := flowcatalog.ValidateSlug(slug); err != nil {
		return "", fmt.Errorf("fabrik: %w", err)
	}
	var baseDir string
	switch strings.TrimSpace(scope) {
	case WorkflowScopeGlobal:
		dir, err := store.GlobalFlowsDir()
		if err != nil {
			return "", err
		}
		baseDir = dir
	case WorkflowScopeRepo:
		if strings.TrimSpace(repoRoot) == "" {
			return "", errors.New("fabrik: repo root required for repo-scoped workflow")
		}
		baseDir = store.RepoFlowsDir(repoRoot)
	default:
		return "", nil
	}
	absBase, err := filepath.Abs(baseDir)
	if err != nil {
		return "", err
	}
	target := filepath.Join(absBase, slug+".yaml")
	rel, err := filepath.Rel(absBase, target)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("fabrik: workflow path %q escapes flows directory", slug)
	}
	return target, nil
}

func writeWorkflowYAML(path string, def flowcatalog.PresetDefinition) error {
	if path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), fileutil.DirPerm); err != nil {
		return err
	}
	b, err := yaml.Marshal(def)
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, fileutil.ConfigPerm)
}

// SaveWorkflow upserts a workflow and optionally writes YAML alongside SQLite.
func SaveWorkflow(ctx context.Context, in WorkflowSaveInput) (Workflow, error) {
	slug := strings.TrimSpace(in.Slug)
	if err := flowcatalog.ValidateSlug(slug); err != nil {
		return Workflow{}, fmt.Errorf("fabrik: %w", err)
	}
	scope := strings.TrimSpace(in.Scope)
	if scope == "" {
		scope = WorkflowScopeRepo
	}
	defJSON, err := encodeDefinition(in.Definition)
	if err != nil {
		return Workflow{}, err
	}
	yamlPath, err := workflowYAMLPath(scope, in.RepoRoot, slug)
	if err != nil {
		return Workflow{}, err
	}
	if in.WriteYAML && yamlPath != "" {
		if yamlErr := writeWorkflowYAML(yamlPath, in.Definition); yamlErr != nil {
			return Workflow{}, yamlErr
		}
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return Workflow{}, err
	}
	defer releaseDB(db)

	ts := nowRFC3339()
	var project sql.NullString
	if strings.TrimSpace(in.ProjectID) != "" {
		project = sql.NullString{String: strings.TrimSpace(in.ProjectID), Valid: true}
	}
	var existingID string
	q := `SELECT id FROM canvas_workflows WHERE slug = ? AND COALESCE(project_id,'') = COALESCE(?, '')`
	queryErr := db.QueryRowContext(ctx, q, slug, nullString(project)).Scan(&existingID)
	if queryErr != nil && !errors.Is(queryErr, sql.ErrNoRows) {
		return Workflow{}, queryErr
	}
	if existingID != "" {
		_, err = db.ExecContext(ctx, `
			UPDATE canvas_workflows
			SET title=?, description=?, scope=?, yaml_path=?, definition_json=?, enabled=?, updated_at=?
			WHERE id=?`,
			strings.TrimSpace(in.Title), strings.TrimSpace(in.Description), scope, yamlPath, defJSON,
			boolToInt(in.Definition.Enabled), ts, existingID)
		if err != nil {
			return Workflow{}, err
		}
		return getWorkflowByIDWithDB(ctx, db, existingID)
	}
	id, err := store.NewHashID("fw-")
	if err != nil {
		return Workflow{}, err
	}
	const insertWorkflow = `INSERT INTO canvas_workflows
		(id, project_id, slug, title, description, scope, yaml_path, definition_json, enabled, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`
	if _, err := db.ExecContext(ctx, insertWorkflow,
		id, project, slug,
		strings.TrimSpace(in.Title), strings.TrimSpace(in.Description),
		scope, yamlPath, defJSON, boolToInt(in.Definition.Enabled), ts, ts); err != nil {
		return Workflow{}, err
	}
	return getWorkflowByIDWithDB(ctx, db, id)
}

func nullString(v sql.NullString) any {
	if v.Valid {
		return v.String
	}
	return nil
}

func GetWorkflowByID(ctx context.Context, id string) (Workflow, error) {
	db, err := ensureDB(ctx)
	if err != nil {
		return Workflow{}, err
	}
	defer releaseDB(db)
	return getWorkflowByIDWithDB(ctx, db, id)
}

func getWorkflowByIDWithDB(ctx context.Context, db *sql.DB, id string) (Workflow, error) {
	return scanWorkflow(db.QueryRowContext(ctx, `
		SELECT id, project_id, slug, title, description, scope, yaml_path, definition_json, enabled, created_at, updated_at
		FROM canvas_workflows WHERE id = ?`, strings.TrimSpace(id)))
}

func GetWorkflowBySlug(ctx context.Context, projectID, slug string) (Workflow, error) {
	db, err := ensureDB(ctx)
	if err != nil {
		return Workflow{}, err
	}
	defer releaseDB(db)
	var project sql.NullString
	if strings.TrimSpace(projectID) != "" {
		project = sql.NullString{String: strings.TrimSpace(projectID), Valid: true}
	}
	return scanWorkflow(db.QueryRowContext(ctx, `
		SELECT id, project_id, slug, title, description, scope, yaml_path, definition_json, enabled, created_at, updated_at
		FROM canvas_workflows WHERE slug = ? AND COALESCE(project_id,'') = COALESCE(?, '')`, slug, nullString(project)))
}

func ListWorkflows(ctx context.Context, projectID string) ([]Workflow, error) {
	db, err := ensureDB(ctx)
	if err != nil {
		return nil, err
	}
	defer releaseDB(db)
	var rows *sql.Rows
	if strings.TrimSpace(projectID) == "" {
		rows, err = db.QueryContext(ctx, `
			SELECT id, project_id, slug, title, description, scope, yaml_path, definition_json, enabled, created_at, updated_at
			FROM canvas_workflows ORDER BY updated_at DESC`)
	} else {
		rows, err = db.QueryContext(ctx, `
			SELECT id, project_id, slug, title, description, scope, yaml_path, definition_json, enabled, created_at, updated_at
			FROM canvas_workflows WHERE project_id = ? OR project_id IS NULL ORDER BY updated_at DESC`, projectID)
	}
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

func DeleteWorkflow(ctx context.Context, id string) error {
	db, err := ensureDB(ctx)
	if err != nil {
		return err
	}
	defer releaseDB(db)
	res, err := db.ExecContext(ctx, `DELETE FROM canvas_workflows WHERE id = ?`, strings.TrimSpace(id))
	if err != nil {
		return err
	}
	n, rowsErr := res.RowsAffected()
	if rowsErr != nil {
		return rowsErr
	}
	if n == 0 {
		return fmt.Errorf("fabrik: workflow %s not found", id)
	}
	return nil
}

// SeedPresetWorkflows inserts built-in presets and prunes obsolete built-in preset rows,
// preserving the user's armed (enabled) flag on existing presets.
func SeedPresetWorkflows(ctx context.Context) error {
	existingEnabled := map[string]bool{}
	if existing, lerr := ListWorkflows(ctx, ""); lerr == nil {
		for _, w := range existing {
			if w.Scope == WorkflowScopePreset {
				existingEnabled[w.Slug] = w.Enabled
			}
		}
	}
	presets := flowcatalog.BuiltinPresets()
	keep := make(map[string]bool, len(presets))
	for _, preset := range presets {
		keep[preset.Slug] = true
		if en, ok := existingEnabled[preset.Slug]; ok {
			preset.Enabled = en
		}
		_, err := SaveWorkflow(ctx, WorkflowSaveInput{
			Slug:        preset.Slug,
			Title:       preset.Title,
			Description: preset.Description,
			Scope:       WorkflowScopePreset,
			Definition:  preset,
			WriteYAML:   false,
		})
		if err != nil {
			return err
		}
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return err
	}
	defer releaseDB(db)
	rows, err := db.QueryContext(ctx, `
		SELECT id, slug FROM canvas_workflows WHERE scope = ? AND project_id IS NULL`,
		WorkflowScopePreset)
	if err != nil {
		return err
	}
	var staleIDs []string
	for rows.Next() {
		var id, slug string
		if scanErr := rows.Scan(&id, &slug); scanErr == nil && !keep[slug] {
			staleIDs = append(staleIDs, id)
		}
	}
	if rowsErr := rows.Err(); rowsErr != nil {
		closeQuiet(rows)
		return rowsErr
	}
	closeQuiet(rows)
	for _, id := range staleIDs {
		if _, execErr := db.ExecContext(ctx, `DELETE FROM canvas_workflows WHERE id = ?`, id); execErr != nil {
			return execErr
		}
	}
	return nil
}

// SyncWorkflowFromYAML loads a repo or global YAML file into SQLite.
func SyncWorkflowFromYAML(ctx context.Context, path, projectID, scope, repoRoot string) (Workflow, error) {
	//nolint:gosec // G304: path is resolved by repo/global flow sync callers, never raw user input.
	b, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return Workflow{}, err
	}
	var def flowcatalog.PresetDefinition
	if err := yaml.Unmarshal(b, &def); err != nil {
		return Workflow{}, fmt.Errorf("%s: %w", path, err)
	}
	if strings.TrimSpace(def.Slug) == "" {
		def.Slug = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	}
	return SaveWorkflow(ctx, WorkflowSaveInput{
		ProjectID:   projectID,
		Slug:        def.Slug,
		Title:       def.Title,
		Description: def.Description,
		Scope:       scope,
		RepoRoot:    repoRoot,
		Definition:  def,
		WriteYAML:   false,
	})
}

// SyncRepoWorkflows walks .fabrik/flows/*.yaml in repoRoot.
func SyncRepoWorkflows(ctx context.Context, repoRoot, projectID string) ([]Workflow, error) {
	dir := store.RepoFlowsDir(repoRoot)
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []Workflow
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".yaml") {
			continue
		}
		w, err := SyncWorkflowFromYAML(ctx, filepath.Join(dir, e.Name()), projectID, WorkflowScopeRepo, repoRoot)
		if err != nil {
			return out, err
		}
		out = append(out, w)
	}
	return out, nil
}

func CreateWorkflowRun(
	ctx context.Context,
	workflowID, repoPath, triggerKind, triggerRef, boardID string,
) (WorkflowRun, error) {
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
	if strings.TrimSpace(boardID) != "" {
		board = sql.NullString{String: boardID, Valid: true}
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO canvas_workflow_runs
			(id, workflow_id, board_id, repo_path, trigger_kind, trigger_ref, status,
			current_node_id, context_json, started_at, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, 'queued', '', '{}', ?, ?, ?)`,
		id, workflowID, board, strings.TrimSpace(repoPath), triggerKind, triggerRef, ts, ts, ts); err != nil {
		return WorkflowRun{}, err
	}
	return getWorkflowRunWithDB(ctx, db, id)
}

func GetWorkflowRun(ctx context.Context, id string) (WorkflowRun, error) {
	db, err := ensureDB(ctx)
	if err != nil {
		return WorkflowRun{}, err
	}
	defer releaseDB(db)
	return getWorkflowRunWithDB(ctx, db, id)
}

func getWorkflowRunWithDB(ctx context.Context, db *sql.DB, id string) (WorkflowRun, error) {
	var r WorkflowRun
	var board sql.NullString
	var started, finished sql.NullString
	err := db.QueryRowContext(ctx, `
		SELECT id, workflow_id, board_id, repo_path, trigger_kind, trigger_ref, status, current_node_id,
			context_json, inputs_json, trigger_payload_json,
			tokens_in, tokens_out, started_at, finished_at, created_at, updated_at
		FROM canvas_workflow_runs WHERE id = ?`, id).Scan(
		&r.ID, &r.WorkflowID, &board, &r.RepoPath, &r.TriggerKind, &r.TriggerRef, &r.Status, &r.CurrentNodeID,
		&r.ContextJSON, &r.InputsJSON, &r.TriggerPayloadJSON,
		&r.TokensIn, &r.TokensOut, &started, &finished, &r.CreatedAt, &r.UpdatedAt)
	if err != nil {
		return WorkflowRun{}, err
	}
	if board.Valid {
		r.BoardID = board.String
	}
	if started.Valid {
		r.StartedAt = started.String
	}
	if finished.Valid {
		r.FinishedAt = finished.String
	}
	return r, nil
}

// UpdateWorkflowRunStatus updates run status, active node, and optional completion timestamp.
func UpdateWorkflowRunStatus(ctx context.Context, runID, status, currentNodeID string, finished bool) error {
	db, err := ensureDB(ctx)
	if err != nil {
		return err
	}
	defer releaseDB(db)
	ts := nowRFC3339()
	if finished {
		_, err = db.ExecContext(ctx, `
			UPDATE canvas_workflow_runs
			SET status = ?, current_node_id = ?, finished_at = ?, updated_at = ?
			WHERE id = ?`,
			strings.TrimSpace(status), strings.TrimSpace(currentNodeID), ts, ts, strings.TrimSpace(runID))
		return err
	}
	_, err = db.ExecContext(ctx, `
		UPDATE canvas_workflow_runs
		SET status = ?, current_node_id = ?, updated_at = ?
		WHERE id = ?`,
		strings.TrimSpace(status), strings.TrimSpace(currentNodeID), ts, strings.TrimSpace(runID))
	return err
}

// ListWorkflowRuns returns recent runs for workflowID (or all runs if workflowID is empty).
func ListWorkflowRuns(ctx context.Context, workflowID string, limit int) ([]WorkflowRun, error) {
	if limit <= 0 {
		limit = 20
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return nil, err
	}
	defer releaseDB(db)
	var rows *sql.Rows
	if strings.TrimSpace(workflowID) == "" {
		rows, err = db.QueryContext(ctx, `
			SELECT id, workflow_id, board_id, repo_path, trigger_kind, trigger_ref, status, current_node_id,
				context_json, inputs_json, trigger_payload_json,
				tokens_in, tokens_out, started_at, finished_at, created_at, updated_at
			FROM canvas_workflow_runs ORDER BY created_at DESC LIMIT ?`, limit)
	} else {
		rows, err = db.QueryContext(ctx, `
			SELECT id, workflow_id, board_id, repo_path, trigger_kind, trigger_ref, status,
				current_node_id, context_json, inputs_json, trigger_payload_json,
				tokens_in, tokens_out, started_at, finished_at, created_at, updated_at
			FROM canvas_workflow_runs WHERE workflow_id = ? ORDER BY created_at DESC LIMIT ?`,
			strings.TrimSpace(workflowID), limit)
	}
	if err != nil {
		return nil, err
	}
	defer closeQuiet(rows)
	var out []WorkflowRun
	for rows.Next() {
		var r WorkflowRun
		var board, started, finished sql.NullString
		if err := rows.Scan(
			&r.ID, &r.WorkflowID, &board, &r.RepoPath, &r.TriggerKind,
			&r.TriggerRef, &r.Status, &r.CurrentNodeID,
			&r.ContextJSON, &r.InputsJSON, &r.TriggerPayloadJSON,
			&r.TokensIn, &r.TokensOut, &started, &finished,
			&r.CreatedAt, &r.UpdatedAt,
		); err != nil {
			return nil, err
		}
		if board.Valid {
			r.BoardID = board.String
		}
		if started.Valid {
			r.StartedAt = started.String
		}
		if finished.Valid {
			r.FinishedAt = finished.String
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ListActiveWorkflowRuns returns every run, across all workflows, that has not reached a terminal status: queued,
// running, or waiting for a human. It is the snapshot a window reads to catch up with flows started elsewhere.
func ListActiveWorkflowRuns(ctx context.Context) ([]WorkflowRun, error) {
	db, err := ensureDB(ctx)
	if err != nil {
		return nil, err
	}
	defer releaseDB(db)
	rows, err := db.QueryContext(ctx, `
		SELECT id, workflow_id, board_id, repo_path, trigger_kind, trigger_ref, status,
			current_node_id, context_json, inputs_json, trigger_payload_json,
			tokens_in, tokens_out, started_at, finished_at, created_at, updated_at
		FROM canvas_workflow_runs WHERE status IN ('queued', 'running', 'waiting_human')
		ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer closeQuiet(rows)
	var out []WorkflowRun
	for rows.Next() {
		var r WorkflowRun
		var board, started, finished sql.NullString
		if err := rows.Scan(
			&r.ID, &r.WorkflowID, &board, &r.RepoPath, &r.TriggerKind,
			&r.TriggerRef, &r.Status, &r.CurrentNodeID,
			&r.ContextJSON, &r.InputsJSON, &r.TriggerPayloadJSON,
			&r.TokensIn, &r.TokensOut, &started, &finished,
			&r.CreatedAt, &r.UpdatedAt,
		); err != nil {
			return nil, err
		}
		if board.Valid {
			r.BoardID = board.String
		}
		if started.Valid {
			r.StartedAt = started.String
		}
		if finished.Valid {
			r.FinishedAt = finished.String
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// UpsertWorkflowStepRun records or updates a step execution row for a workflow run.
func UpsertWorkflowStepRun(ctx context.Context, step WorkflowStepRun) error {
	db, err := ensureDB(ctx)
	if err != nil {
		return err
	}
	defer releaseDB(db)
	ts := nowRFC3339()
	if strings.TrimSpace(step.InputJSON) == "" {
		step.InputJSON = "{}"
	}
	if strings.TrimSpace(step.OutputJSON) == "" {
		step.OutputJSON = "{}"
	}
	if step.Attempt <= 0 {
		step.Attempt = 1
	}
	var existingID string
	err = db.QueryRowContext(ctx, `
		SELECT id FROM canvas_workflow_step_runs
		WHERE run_id = ? AND node_id = ? AND attempt = ?`,
		step.RunID, step.NodeID, step.Attempt).Scan(&existingID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if existingID != "" {
		_, err = db.ExecContext(ctx, `
			UPDATE canvas_workflow_step_runs
			SET status = ?, title = ?, output_json = ?, error_text = ?, finished_at = ?, updated_at = ?
			WHERE id = ?`,
			step.Status, step.Title, step.OutputJSON, step.ErrorText, ts, ts, existingID)
		return err
	}
	id := step.ID
	if strings.TrimSpace(id) == "" {
		id, err = store.NewHashID("wsr-")
		if err != nil {
			return err
		}
	}
	started := step.StartedAt
	if strings.TrimSpace(started) == "" {
		started = ts
	}
	finished := step.FinishedAt
	if strings.TrimSpace(finished) == "" {
		finished = ts
	}
	_, err = db.ExecContext(ctx, `
		INSERT INTO canvas_workflow_step_runs
			(id, run_id, node_id, node_kind, title, status, attempt, input_json,
			output_json, diff_text, error_text, tokens_in, tokens_out,
			started_at, finished_at, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, step.RunID, step.NodeID, step.NodeKind, step.Title, step.Status, step.Attempt,
		step.InputJSON, step.OutputJSON, step.DiffText, step.ErrorText, step.TokensIn, step.TokensOut,
		started, finished, ts, ts)
	return err
}

// ListWorkflowStepRuns returns recorded steps for runID in execution order.
func ListWorkflowStepRuns(ctx context.Context, runID string) ([]WorkflowStepRun, error) {
	db, err := ensureDB(ctx)
	if err != nil {
		return nil, err
	}
	defer releaseDB(db)
	rows, err := db.QueryContext(ctx, `
		SELECT id, run_id, node_id, node_kind, title, status, attempt, input_json, output_json, diff_text, error_text,
			tokens_in, tokens_out, started_at, finished_at, created_at, updated_at
		FROM canvas_workflow_step_runs WHERE run_id = ? ORDER BY created_at ASC, attempt ASC`, strings.TrimSpace(runID))
	if err != nil {
		return nil, err
	}
	defer closeQuiet(rows)
	var out []WorkflowStepRun
	for rows.Next() {
		var s WorkflowStepRun
		var started, finished sql.NullString
		if err := rows.Scan(
			&s.ID, &s.RunID, &s.NodeID, &s.NodeKind, &s.Title, &s.Status, &s.Attempt,
			&s.InputJSON, &s.OutputJSON, &s.DiffText, &s.ErrorText,
			&s.TokensIn, &s.TokensOut, &started, &finished, &s.CreatedAt, &s.UpdatedAt,
		); err != nil {
			return nil, err
		}
		if started.Valid {
			s.StartedAt = started.String
		}
		if finished.Valid {
			s.FinishedAt = finished.String
		}
		out = append(out, s)
	}
	return out, rows.Err()
}
