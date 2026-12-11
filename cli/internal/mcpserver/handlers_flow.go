package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"gopkg.in/yaml.v3"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/flowcatalog"
	"github.com/ur-wesley/fabrik/cli/internal/scheduler"
	"github.com/ur-wesley/fabrik/cli/internal/store"
)

type flowCatalogIn struct {
	ProjectPath *string `json:"project_path,omitempty"`
}

type flowListIn struct {
	ProjectPath *string `json:"project_path,omitempty"`
	ProjectID   *string `json:"project_id,omitempty"`
	Sync        *bool   `json:"sync,omitempty"`
}

type flowListOut struct {
	Workflows []canvasstore.Workflow `json:"workflows"`
	Count     int                    `json:"count"`
}

type flowGetIn struct {
	ProjectID *string `json:"project_id,omitempty"`
	Slug      string  `json:"slug"`
}

type flowGetOut struct {
	Workflow   canvasstore.Workflow         `json:"workflow"`
	Definition flowcatalog.PresetDefinition `json:"definition"`
}

type flowValidateIn struct {
	Definition     map[string]any `json:"definition,omitempty"`
	DefinitionJSON *string        `json:"definition_json,omitempty"`
	DefinitionYAML *string        `json:"definition_yaml,omitempty"`
}

type flowSaveIn struct {
	ProjectPath    *string        `json:"project_path,omitempty"`
	ProjectID      *string        `json:"project_id,omitempty"`
	Scope          *string        `json:"scope,omitempty"`
	Definition     map[string]any `json:"definition,omitempty"`
	DefinitionJSON *string        `json:"definition_json,omitempty"`
	DefinitionYAML *string        `json:"definition_yaml,omitempty"`
}

type flowSaveOut struct {
	Workflow canvasstore.Workflow         `json:"workflow"`
	Report   flowcatalog.ValidationReport `json:"validation"`
}

type flowDeleteIn struct {
	ProjectID *string `json:"project_id,omitempty"`
	SlugOrID  string  `json:"slug_or_id"`
}

type flowDeleteOut struct {
	ID      string `json:"id"`
	Slug    string `json:"slug"`
	Deleted bool   `json:"deleted"`
}

type flowSyncIn struct {
	ProjectPath *string `json:"project_path,omitempty"`
	ProjectID   *string `json:"project_id,omitempty"`
}

type flowRunIn struct {
	ProjectPath *string `json:"project_path,omitempty"`
	ProjectID   *string `json:"project_id,omitempty"`
	IssueID     *string `json:"issue_id,omitempty"`
	DryRun      *bool   `json:"dry_run,omitempty"`
	Slug        string  `json:"slug"`
}

type flowRunOut struct {
	Error string                        `json:"error,omitempty"`
	Steps []canvasstore.WorkflowStepRun `json:"steps"`
	Run   canvasstore.WorkflowRun       `json:"run"`
	OK    bool                          `json:"ok"`
}

type flowRunsIn struct {
	Slug      *string `json:"slug,omitempty"`
	RunID     *string `json:"run_id,omitempty"`
	ProjectID *string `json:"project_id,omitempty"`
	Limit     *int    `json:"limit,omitempty"`
}

type flowRunsOut struct {
	Runs  []canvasstore.WorkflowRun     `json:"runs"`
	Steps []canvasstore.WorkflowStepRun `json:"steps,omitempty"`
}

func resolveFlowRepo(ctx context.Context, projectPath *string) string {
	start := strings.TrimSpace(strVal(projectPath))
	if start == "" {
		if wd, err := sessionCwd(ctx); err == nil {
			start = wd
		}
	}
	if root, ok := store.RepoRootContext(ctx, start); ok {
		return root
	}
	return start
}

func decodeFlowDefinitionInput(def map[string]any, rawJSON, rawYAML *string) (flowcatalog.PresetDefinition, error) {
	if def != nil {
		b, err := json.Marshal(def)
		if err != nil {
			return flowcatalog.PresetDefinition{}, fmt.Errorf("invalid definition: %w", err)
		}
		var out flowcatalog.PresetDefinition
		if err := json.Unmarshal(b, &out); err != nil {
			return flowcatalog.PresetDefinition{}, fmt.Errorf("invalid definition: %w", err)
		}
		return out, nil
	}
	if s := strings.TrimSpace(strVal(rawJSON)); s != "" {
		var out flowcatalog.PresetDefinition
		if err := json.Unmarshal([]byte(s), &out); err != nil {
			return flowcatalog.PresetDefinition{}, fmt.Errorf("invalid definition_json: %w", err)
		}
		return out, nil
	}
	if s := strings.TrimSpace(strVal(rawYAML)); s != "" {
		var out flowcatalog.PresetDefinition
		if err := yaml.Unmarshal([]byte(s), &out); err != nil {
			return flowcatalog.PresetDefinition{}, fmt.Errorf("invalid definition_yaml: %w", err)
		}
		return out, nil
	}
	return flowcatalog.PresetDefinition{}, errors.New("definition, definition_json, or definition_yaml is required")
}

func handleFlowCatalog(ctx context.Context,
	_ *mcp.CallToolRequest, in flowCatalogIn) (*mcp.CallToolResult, flowcatalog.CatalogResponse, error) {
	//nolint:contextcheck // resolveFlowRepo shells out to git via store.RepoRoot; no context API exists upstream.
	cat, err := flowcatalog.Discover(resolveFlowRepo(ctx, in.ProjectPath))
	if err != nil {
		return nil, flowcatalog.CatalogResponse{}, err
	}
	return nil, cat, nil
}

func handleFlowList(ctx context.Context,
	_ *mcp.CallToolRequest, in flowListIn) (*mcp.CallToolResult, flowListOut, error) {
	if serr := canvasstore.SeedPresetWorkflows(ctx); serr != nil {
		_ = serr // Best-effort preset seeding; continue with stored workflows.
	}
	if in.Sync != nil && *in.Sync {
		//nolint:contextcheck // resolveFlowRepo shells out to git via store.RepoRoot; no context API exists upstream.
		repo := resolveFlowRepo(ctx, in.ProjectPath)
		if repo != "" {
			if _, err := canvasstore.SyncRepoWorkflows(ctx, repo, strVal(in.ProjectID)); err != nil {
				return nil, flowListOut{}, err
			}
		}
	}
	list, err := canvasstore.ListWorkflows(ctx, strVal(in.ProjectID))
	if err != nil {
		return nil, flowListOut{}, err
	}
	if list == nil {
		list = []canvasstore.Workflow{}
	}
	return nil, flowListOut{Workflows: list, Count: len(list)}, nil
}

func handleFlowGet(ctx context.Context, _ *mcp.CallToolRequest, in flowGetIn) (*mcp.CallToolResult, flowGetOut, error) {
	if serr := canvasstore.SeedPresetWorkflows(ctx); serr != nil {
		_ = serr // Best-effort preset seeding; continue with stored workflows.
	}
	w, err := canvasstore.GetWorkflowBySlug(ctx, strVal(in.ProjectID), strings.TrimSpace(in.Slug))
	if err != nil {
		return nil, flowGetOut{}, err
	}
	def, err := scheduler.LoadWorkflowDefinition(w)
	if err != nil {
		return nil, flowGetOut{}, err
	}
	return nil, flowGetOut{Workflow: w, Definition: def}, nil
}

func handleFlowValidate(_ context.Context,
	_ *mcp.CallToolRequest, in flowValidateIn) (*mcp.CallToolResult, flowcatalog.ValidationReport, error) {
	def, err := decodeFlowDefinitionInput(in.Definition, in.DefinitionJSON, in.DefinitionYAML)
	if err != nil {
		return nil, flowcatalog.ValidationReport{}, err
	}
	return nil, flowcatalog.ValidateDefinition(def), nil
}

func handleFlowSave(ctx context.Context,
	_ *mcp.CallToolRequest, in flowSaveIn) (*mcp.CallToolResult, flowSaveOut, error) {
	def, err := decodeFlowDefinitionInput(in.Definition, in.DefinitionJSON, in.DefinitionYAML)
	if err != nil {
		return nil, flowSaveOut{}, err
	}
	if strings.TrimSpace(def.ID) == "" && strings.TrimSpace(def.Slug) != "" {
		def.ID = "flow-" + strings.TrimSpace(def.Slug)
	}
	rep := flowcatalog.ValidateDefinition(def)
	if !rep.Valid {
		return nil, flowSaveOut{Report: rep}, fmt.Errorf("workflow validation failed: %s", rep.Errors[0].Message)
	}
	scope := strings.TrimSpace(strVal(in.Scope))
	if scope == "" || scope == canvasstore.WorkflowScopePreset {
		scope = canvasstore.WorkflowScopeRepo
	}
	//nolint:contextcheck // resolveFlowRepo shells out to git via store.RepoRoot; no context API exists upstream.
	repo := resolveFlowRepo(ctx, in.ProjectPath)
	saved, err := canvasstore.SaveWorkflow(ctx, canvasstore.WorkflowSaveInput{
		ProjectID:   strVal(in.ProjectID),
		Slug:        def.Slug,
		Title:       def.Title,
		Description: def.Description,
		Scope:       scope,
		RepoRoot:    repo,
		Definition:  def,
		WriteYAML:   scope == canvasstore.WorkflowScopeRepo,
	})
	if err != nil {
		return nil, flowSaveOut{}, err
	}
	return nil, flowSaveOut{Workflow: saved, Report: rep}, nil
}

func handleFlowDelete(ctx context.Context,
	_ *mcp.CallToolRequest, in flowDeleteIn) (*mcp.CallToolResult, flowDeleteOut, error) {
	target := strings.TrimSpace(in.SlugOrID)
	w, err := canvasstore.GetWorkflowBySlug(ctx, strVal(in.ProjectID), target)
	if err != nil {
		w, err = canvasstore.GetWorkflowByID(ctx, target)
		if err != nil {
			return nil, flowDeleteOut{}, err
		}
	}
	if w.Scope == canvasstore.WorkflowScopePreset {
		return nil, flowDeleteOut{}, fmt.Errorf("cannot delete built-in preset %q", w.Slug)
	}
	if err := canvasstore.DeleteWorkflow(ctx, w.ID); err != nil {
		return nil, flowDeleteOut{}, err
	}
	return nil, flowDeleteOut{Deleted: true, ID: w.ID, Slug: w.Slug}, nil
}

func handleFlowSync(ctx context.Context,
	_ *mcp.CallToolRequest, in flowSyncIn) (*mcp.CallToolResult, flowListOut, error) {
	if serr := canvasstore.SeedPresetWorkflows(ctx); serr != nil {
		_ = serr // Best-effort preset seeding; continue with stored workflows.
	}
	//nolint:contextcheck // resolveFlowRepo shells out to git via store.RepoRoot; no context API exists upstream.
	repo := resolveFlowRepo(ctx, in.ProjectPath)
	if repo == "" {
		return nil, flowListOut{}, errors.New("repo path required to sync .fabrik/flows/*.yaml")
	}
	synced, err := canvasstore.SyncRepoWorkflows(ctx, repo, strVal(in.ProjectID))
	if err != nil {
		return nil, flowListOut{}, err
	}
	if synced == nil {
		synced = []canvasstore.Workflow{}
	}
	return nil, flowListOut{Workflows: synced, Count: len(synced)}, nil
}

func handleFlowRun(ctx context.Context, _ *mcp.CallToolRequest, in flowRunIn) (*mcp.CallToolResult, flowRunOut, error) {
	if serr := canvasstore.SeedPresetWorkflows(ctx); serr != nil {
		_ = serr // Best-effort preset seeding; continue with stored workflows.
	}
	w, err := canvasstore.GetWorkflowBySlug(ctx, strVal(in.ProjectID), strings.TrimSpace(in.Slug))
	if err != nil {
		return nil, flowRunOut{}, err
	}
	def, err := scheduler.LoadWorkflowDefinition(w)
	if err != nil {
		return nil, flowRunOut{}, err
	}
	if rep := flowcatalog.ValidateDefinition(def); !rep.Valid {
		return nil, flowRunOut{}, fmt.Errorf("invalid workflow %q: %s", w.Slug, rep.Errors[0].Message)
	}
	//nolint:contextcheck // resolveFlowRepo shells out to git via store.RepoRoot; no context API exists upstream.
	repo := resolveFlowRepo(ctx, in.ProjectPath)
	issueID := strings.TrimSpace(strVal(in.IssueID))
	dryRun := in.DryRun != nil && *in.DryRun

	run, err := canvasstore.CreateWorkflowRun(ctx, w.ID, repo, "mcp", issueID, "")
	if err != nil {
		return nil, flowRunOut{}, err
	}
	var runner scheduler.SubagentRunner
	if !dryRun {
		runner = canvasapi.RunWorkflowSubagent
	}
	engine := &scheduler.WorkflowEngine{
		Pool:           scheduler.NewParallelPool(4),
		Fallback:       true,
		SubagentRunner: runner,
		//nolint:contextcheck // Emit signature is fixed by scheduler.WorkflowEngine; the request ctx is captured.
		Emit: func(ev scheduler.WorkflowEvent) {
			if ev.Status != scheduler.StepStatusRunning {
				outJSON, merr := json.Marshal(ev.Output)
				if merr != nil {
					return
				}
				if uerr := canvasstore.UpsertWorkflowStepRun(ctx, canvasstore.WorkflowStepRun{
					RunID:      run.ID,
					NodeID:     ev.NodeID,
					NodeKind:   ev.NodeKind,
					Title:      ev.Title,
					Status:     ev.Status,
					Attempt:    ev.Attempt,
					OutputJSON: string(outJSON),
					ErrorText:  ev.Message,
					StartedAt:  ev.Output.StartedAt,
					FinishedAt: ev.Output.FinishedAt,
				}); uerr != nil {
					return
				}
			}
		},
	}
	if uerr := canvasstore.UpdateWorkflowRunStatus(ctx, run.ID, "running", "", false); uerr != nil {
		_ = uerr // Best-effort run tracking; the workflow still executes below.
	}
	// Forward the calling session's host callback context into workflow
	// subagent runs so their parent-chat questions use the in-process bridge
	// instead of stranding on an empty daemon env.
	if cfg, ok := SessionConfigFromContext(ctx); ok {
		ctx = canvasapi.WithSubagentEnv(ctx, canvasapi.SubagentEnvOverride{
			HostToken: cfg.HostToken, SessionID: cfg.SessionID,
			TurnID: cfg.TurnID, BoardID: cfg.BoardID,
		})
	}
	runErr := engine.Run(ctx, def, scheduler.WorkflowRunOptions{
		RunID:    run.ID,
		RepoPath: repo,
		IssueID:  issueID,
		DryRun:   dryRun,
	})
	status := "passed"
	errMsg := ""
	if runErr != nil {
		errMsg = runErr.Error()
		if strings.Contains(errMsg, "paused at human CTA") {
			status = "waiting_human"
		} else {
			status = "failed"
		}
	}
	if uerr := canvasstore.UpdateWorkflowRunStatus(ctx, run.ID, status, "", status != "waiting_human"); uerr != nil {
		_ = uerr // Best-effort run tracking; the result below carries the outcome regardless.
	}
	finalRun, ferr := canvasstore.GetWorkflowRun(ctx, run.ID)
	if ferr != nil {
		finalRun = canvasstore.WorkflowRun{}
	}
	steps, serr := canvasstore.ListWorkflowStepRuns(ctx, run.ID)
	if serr != nil {
		steps = nil
	}
	return nil, flowRunOut{
		Run:   finalRun,
		Steps: steps,
		OK:    runErr == nil,
		Error: errMsg,
	}, nil
}

func handleFlowRuns(ctx context.Context,
	_ *mcp.CallToolRequest, in flowRunsIn) (*mcp.CallToolResult, flowRunsOut, error) {
	limit := 15
	if in.Limit != nil && *in.Limit > 0 {
		limit = *in.Limit
	}
	var wfID string
	if slug := strings.TrimSpace(strVal(in.Slug)); slug != "" {
		w, err := canvasstore.GetWorkflowBySlug(ctx, strVal(in.ProjectID), slug)
		if err != nil {
			return nil, flowRunsOut{}, err
		}
		wfID = w.ID
	}
	runs, err := canvasstore.ListWorkflowRuns(ctx, wfID, limit)
	if err != nil {
		return nil, flowRunsOut{}, err
	}
	var steps []canvasstore.WorkflowStepRun
	runID := strings.TrimSpace(strVal(in.RunID))
	if runID == "" && len(runs) > 0 {
		runID = runs[0].ID
	}
	if runID != "" {
		if s, serr := canvasstore.ListWorkflowStepRuns(ctx, runID); serr == nil {
			steps = s
		}
	}
	return nil, flowRunsOut{Runs: runs, Steps: steps}, nil
}
