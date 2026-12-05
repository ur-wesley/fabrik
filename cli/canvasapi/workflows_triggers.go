package canvasapi

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"

	"gopkg.in/yaml.v3"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/connectors"
	"github.com/ur-wesley/fabrik/cli/internal/flowtrigger"
	"github.com/ur-wesley/fabrik/cli/internal/scheduler"
)

//nolint:gochecknoglobals // process-wide trigger manager instance, mutex-guarded.
var (
	flowTriggerMu  sync.Mutex
	flowTriggerMgr *flowtrigger.Manager
)

func resolveConcurrency(def FlowPresetDefinition, repo string, triggerPayload map[string]any) (string, string) {
	if def.Concurrency == nil {
		return "", ""
	}
	mode := strings.ToLower(strings.TrimSpace(def.Concurrency.Mode))
	if mode == "" {
		mode = "cancel"
	}
	rawGroup := strings.TrimSpace(def.Concurrency.Group)
	if rawGroup == "" {
		rawGroup = def.Slug
	}
	vars := map[string]string{
		"trigger.repo": repo,
	}
	if branch, ok := triggerPayload["branch"].(string); ok {
		vars["trigger.branch"] = branch
	}
	return connectors.Interpolate(rawGroup, vars), mode
}

func marshalMapJSON(m map[string]any) string {
	if len(m) == 0 {
		return "{}"
	}
	b, err := json.Marshal(m)
	if err != nil {
		return "{}"
	}
	return string(b)
}

func launchFromTrigger(ctx context.Context, req flowtrigger.TriggerLaunchRequest) (string, error) {
	res, err := canvasStartWorkflowRun(ctx, FlowStartInput{
		WorkflowID:     req.WorkflowID,
		Slug:           req.WorkflowSlug,
		RepoPath:       req.RepoPath,
		IssueID:        req.IssueID,
		BoardID:        req.BoardID,
		TriggerKind:    req.TriggerKind,
		TriggerNodeID:  req.NodeID,
		TriggerRef:     req.TriggerRef,
		Inputs:         req.Inputs,
		TriggerPayload: req.TriggerPayload,
		Depth:          req.Depth,
		Sync:           req.Sync,
	})
	return res.Run.ID, err
}

// CanvasSetWorkflowEnabled arms or pauses automatic triggers on a workflow.
func CanvasSetWorkflowEnabled(id string, enabled bool) (CanvasWorkflow, error) {
	wf, err := canvasstore.SetWorkflowEnabled(background(), id, enabled)
	if err == nil {
		//nolint:errcheck // best-effort: reload triggers after the workflow enable state changes.
		_ = CanvasReloadFlowTriggers()
		emitWorkflowEvent("canvas-workflow-updated", wf)
	}
	return wf, err
}

// CanvasWorkflowToYAML serializes a workflow definition to YAML for Flow Studio's live YAML tab.
func CanvasWorkflowToYAML(def FlowPresetDefinition) (string, error) {
	b, err := yaml.Marshal(def)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// CanvasParseWorkflowYAML parses YAML back into a FlowPresetDefinition.
func CanvasParseWorkflowYAML(raw string) (FlowPresetDefinition, error) {
	var def FlowPresetDefinition
	if err := yaml.Unmarshal([]byte(raw), &def); err != nil {
		return FlowPresetDefinition{}, err
	}
	return def, nil
}

// CanvasPreviewCron computes the next `count` RFC3339 timestamps for a cron expression.
func CanvasPreviewCron(expr, tz string, count int) ([]string, error) {
	return flowtrigger.PreviewCron(expr, tz, count)
}

// CanvasStartFlowTriggerManager starts the background local Actions trigger runtime.
func CanvasStartFlowTriggerManager(ctx context.Context, host string, port int) error {
	flowTriggerMu.Lock()
	if flowTriggerMgr != nil {
		flowTriggerMu.Unlock()
		return nil
	}
	mgr := flowtrigger.NewManager(flowtrigger.ManagerConfig{
		Host:        host,
		Port:        port,
		DefaultRepo: defaultRepoPathCtx(ctx, ""),
		Launcher:    launchFromTrigger,
		OnEmit:      emitWorkflowEvent,
	})
	flowTriggerMgr = mgr
	flowTriggerMu.Unlock()

	if err := mgr.Start(ctx); err != nil {
		flowTriggerMu.Lock()
		if flowTriggerMgr == mgr {
			flowTriggerMgr = nil
		}
		flowTriggerMu.Unlock()
		return err
	}
	return nil
}

// CanvasStopFlowTriggerManager shuts down the active trigger runtime if started.
func CanvasStopFlowTriggerManager() {
	flowTriggerMu.Lock()
	mgr := flowTriggerMgr
	flowTriggerMgr = nil
	flowTriggerMu.Unlock()
	if mgr != nil {
		mgr.Stop()
	}
}

// CanvasReloadFlowTriggers reloads armed trigger rules from SQLite into the active runtime.
func CanvasReloadFlowTriggers() error {
	flowTriggerMu.Lock()
	mgr := flowTriggerMgr
	flowTriggerMu.Unlock()
	if mgr == nil {
		return nil
	}
	return mgr.Reload(background())
}

// CanvasFlowTriggerStatus returns active daemon/webhook/hook status for repoPath.
func CanvasFlowTriggerStatus(repoPath string) (FlowTriggerStatus, error) {
	repo := scheduler.DefaultRepoPath(repoPath)
	flowTriggerMu.Lock()
	mgr := flowTriggerMgr
	flowTriggerMu.Unlock()
	if mgr != nil {
		return mgr.Status(background(), repo), nil
	}
	if info, ok := flowtrigger.ReadDaemonInfo(); ok {
		tmp := flowtrigger.NewManager(flowtrigger.ManagerConfig{DefaultRepo: repo})
		defer tmp.Stop()
		//nolint:errcheck // best-effort: read-only status load for a transient manager.
		_ = tmp.LoadReadOnly(background())
		st := tmp.Status(background(), repo)
		st.Running = true
		st.Host = info.Host
		st.Port = info.Port
		st.WebhookBaseURL = fmt.Sprintf("http://127.0.0.1:%d", info.Port)
		return st, nil
	}
	tmp := flowtrigger.NewManager(flowtrigger.ManagerConfig{DefaultRepo: repo})
	defer tmp.Stop()
	//nolint:errcheck // best-effort: read-only status load for a transient manager.
	_ = tmp.LoadReadOnly(background())
	return tmp.Status(background(), repo), nil
}

// CanvasListTriggerEvents returns trigger audit history rows.
func CanvasListTriggerEvents(workflowID string, limit int) ([]WorkflowTriggerEventRecord, error) {
	return canvasstore.ListTriggerEvents(background(), workflowID, limit)
}

// CanvasTestFireTrigger runs a workflow immediately pretending trigger nodeID fired with payloadJSON.
func CanvasTestFireTrigger(workflowID, nodeID, repoPath, payloadJSON string) (FlowStartResult, error) {
	wf, err := canvasstore.GetWorkflowByID(background(), workflowID)
	if err != nil {
		return FlowStartResult{}, err
	}
	def, err := scheduler.LoadWorkflowDefinition(wf)
	if err != nil {
		return FlowStartResult{}, err
	}
	trigKind := "trigger.manual"
	for _, n := range def.Nodes {
		if n.ID == nodeID {
			trigKind = n.Kind
			break
		}
	}
	var payload map[string]any
	if strings.TrimSpace(payloadJSON) != "" {
		if uerr := json.Unmarshal([]byte(payloadJSON), &payload); uerr != nil {
			return FlowStartResult{}, fmt.Errorf("invalid payload JSON: %w", uerr)
		}
	}
	res, err := CanvasStartWorkflowRun(FlowStartInput{
		WorkflowID:     wf.ID,
		RepoPath:       repoPath,
		TriggerKind:    trigKind,
		TriggerNodeID:  nodeID,
		TriggerRef:     "test-fire",
		TriggerPayload: payload,
	})
	outcome := "fired"
	reason := ""
	if err != nil {
		outcome = "failed"
		reason = err.Error()
	}
	//nolint:errcheck // best-effort: trigger audit write; the fire result is returned regardless.
	_, _ = canvasstore.RecordTriggerEvent(background(), canvasstore.WorkflowTriggerEvent{
		WorkflowID:   wf.ID,
		WorkflowSlug: wf.Slug,
		RepoPath:     scheduler.DefaultRepoPath(repoPath),
		TriggerKind:  trigKind,
		EventName:    "test-fire",
		Outcome:      outcome,
		Reason:       reason,
		RunID:        res.Run.ID,
		PayloadJSON:  marshalMapJSON(payload),
	})
	return res, err
}

// CanvasInstallGitHooks installs managed Fabrik git hooks for enabled workflows in repoPath.
func CanvasInstallGitHooks(repoPath string) (GitHooksStatus, error) {
	repo := scheduler.DefaultRepoPath(repoPath)
	tmp := flowtrigger.NewManager(flowtrigger.ManagerConfig{DefaultRepo: repo})
	defer tmp.Stop()
	//nolint:errcheck // best-effort: read-only load of desired git hook events.
	_ = tmp.LoadReadOnly(background())
	events := tmp.DesiredGitHookEvents(repo)
	if len(events) == 0 {
		events = flowtrigger.SupportedGitHooks
	}
	if _, err := flowtrigger.InstallHooks(background(), repo, events); err != nil {
		return GitHooksStatus{}, err
	}
	return CanvasGitHooksStatus(repo)
}

// CanvasUninstallGitHooks removes managed Fabrik git hooks from repoPath.
func CanvasUninstallGitHooks(repoPath string) (GitHooksStatus, error) {
	repo := scheduler.DefaultRepoPath(repoPath)
	if _, err := flowtrigger.UninstallHooks(background(), repo); err != nil {
		return GitHooksStatus{}, err
	}
	return CanvasGitHooksStatus(repo)
}

// CanvasGitHooksStatus reports managed git hook sync status for repoPath.
func CanvasGitHooksStatus(repoPath string) (GitHooksStatus, error) {
	st, err := CanvasFlowTriggerStatus(repoPath)
	if err != nil {
		return GitHooksStatus{}, err
	}
	return st.GitHooks, nil
}

// CanvasDispatchGitHook handles an incoming git hook invocation, blocking when any matching workflow has blocking=true.
func CanvasDispatchGitHook(
	ctx context.Context,
	repoPath, event string,
	args []string,
) (flowtrigger.GitHookDispatchResult, error) {
	repo := defaultRepoPathCtx(ctx, repoPath)
	mgr := flowtrigger.NewManager(flowtrigger.ManagerConfig{
		Host:        "hook",
		DefaultRepo: repo,
		Launcher:    launchFromTrigger,
	})
	//nolint:contextcheck // Manager.Stop has no ctx overload; it shuts down in-process timers.
	defer mgr.Stop()
	res, err := mgr.DispatchGitHook(ctx, repo, event, args, true)
	// Also notify any running GUI/daemon best-effort so UI refreshes if non-blocking or for run list sync.
	//nolint:contextcheck // ReadDaemonInfo has no ctx overload; it reads a local daemon info file.
	if info, ok := flowtrigger.ReadDaemonInfo(); ok && !res.Blocked {
		//nolint:errcheck // best-effort: notify the running daemon; the blocking dispatch result is returned.
		_, _, _ = flowtrigger.PostDaemonJSON(ctx, info, "/internal/git-hook", map[string]any{
			"repo_path": repo,
			"event":     event,
			"args":      args,
		})
	}
	return res, err
}

// CanvasPublishFabrikEvent publishes a Fabrik domain event in-process and relays to an active daemon if needed.
func CanvasPublishFabrikEvent(ev flowtrigger.FabrikEvent) {
	flowTriggerMu.Lock()
	hasLocal := flowTriggerMgr != nil
	flowTriggerMu.Unlock()
	if hasLocal {
		flowtrigger.DefaultBus().Publish(background(), ev)
		return
	}
	if info, ok := flowtrigger.ReadDaemonInfo(); ok {
		go func() {
			//nolint:errcheck // best-effort: relay the event to an active daemon.
			_, _, _ = flowtrigger.PostDaemonJSON(background(), info, "/internal/event", ev)
		}()
	}
}
