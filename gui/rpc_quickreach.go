package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/ur-wesley/fabrik/cli/quickreach"
	"github.com/ur-wesley/fabrik/gui/internal/events"
	"github.com/ur-wesley/fabrik/gui/internal/launcher"
)

// QuickReachService exposes SQLite-backed Quick Reach shortcuts, groups, WorkspaceLauncher stacks,
// variables, tools, and reusable launcher operations over Wails RPC.
type QuickReachService struct {
	ctx         context.Context
	store       *quickreach.Store
	launcher    *launcher.Manager
	emit        *events.Hub
	pickPaths   func(kind, initialDir string) ([]string, error)
	browserOpen func(string) error
}

func (s *QuickReachService) requireStore() (*quickreach.Store, error) {
	if s.store == nil {
		return nil, errors.New("quick reach database is not initialized")
	}
	return s.store, nil
}

func (s *QuickReachService) bgCtx() context.Context {
	if s.ctx != nil {
		return s.ctx
	}
	return context.Background()
}

// GetState returns the full Quick Reach + WorkspaceLauncher state from SQLite alongside running PIDs.
func (s *QuickReachService) GetState() (*QuickReachBootstrap, error) {
	st, err := s.requireStore()
	if err != nil {
		return nil, err
	}
	state, err := st.GetState(s.bgCtx())
	if err != nil {
		return nil, err
	}
	running := []launcher.RunningProcess{}
	if s.launcher != nil {
		running = s.launcher.ListRunning()
	}
	return &QuickReachBootstrap{
		Groups:    nonNilSlice(state.Groups),
		Items:     nonNilSlice(state.Items),
		Stacks:    nonNilSlice(state.Stacks),
		Actions:   nonNilSlice(state.Actions),
		Variables: nonNilSlice(state.Variables),
		Tools:     nonNilSlice(state.Tools),
		Prefs:     state.Prefs,
		Runs:      nonNilSlice(state.Runs),
		Running:   nonNilSlice(running),
	}, nil
}

// SetPrefs persists Quick Reach UI & launcher settings to SQLite.
func (s *QuickReachService) SetPrefs(prefs QuickReachPrefs) (QuickReachPrefs, error) {
	st, err := s.requireStore()
	if err != nil {
		return prefs, err
	}
	return st.SetPrefs(s.bgCtx(), prefs)
}

// PickPaths opens a native OS multi-selection dialog for files or directories.
func (s *QuickReachService) PickPaths(kind, initialDir string) ([]string, error) {
	if s.pickPaths == nil {
		return []string{}, nil
	}
	paths, err := s.pickPaths(kind, initialDir)
	if err != nil {
		return nil, err
	}
	return nonNilSlice(paths), nil
}

// ProbePath inspects a filesystem path and classifies it for Quick Reach.
func (s *QuickReachService) ProbePath(rawPath string) (*launcher.ProbeResult, error) {
	return launcher.ProbePath(rawPath)
}

// globalLauncherVariables converts store variables without a stack scope to launcher entries.
func globalLauncherVariables(allVars []quickreach.Variable) []launcher.VariableEntry {
	globalVars := make([]launcher.VariableEntry, 0, len(allVars))
	for _, v := range allVars {
		if v.StackID != "" {
			continue
		}
		globalVars = append(globalVars, launcher.VariableEntry{
			Key:      v.Key,
			Value:    v.Value,
			IsSecret: v.IsSecret,
			Enabled:  v.Enabled,
		})
	}
	return globalVars
}

// DiscoverExecutable tests whether a binary or CLI command resolves on disk/PATH.
func (s *QuickReachService) DiscoverExecutable(req launcher.DiscoverRequest) (launcher.DiscoverResult, error) {
	if s.store != nil {
		ctx := s.bgCtx()
		if len(req.ExtraPaths) == 0 {
			if prefs, err := s.store.GetPrefs(ctx); err == nil {
				req.ExtraPaths = prefs.ExtraPathDirs
			}
		}
		if allVars, err := s.store.ListVariables(ctx); err == nil && len(allVars) > 0 {
			vars, _ := launcher.ResolveVariables(globalLauncherVariables(allVars), nil, nil, "")
			req.Command = launcher.SubstituteVariables(req.Command, vars)
			req.WorkingDir = launcher.SubstituteVariables(req.WorkingDir, vars)
		}
	}
	return launcher.DiscoverExecutable(req), nil
}

// QuickReachResolveIconsInput batches native OS icon lookups for Quick Reach shortcuts and actions.
type QuickReachResolveIconsInput struct {
	RepoPath string                       `json:"repo_path"`
	Entries  []launcher.IconLookupRequest `json:"entries"`
}

// ResolveIcons extracts and SQLite-caches native OS/executable/file PNG icons for the requested targets.
func (s *QuickReachService) ResolveIcons(req QuickReachResolveIconsInput) (map[string]string, error) {
	out := make(map[string]string)
	if len(req.Entries) == 0 {
		return out, nil
	}
	ctx := s.bgCtx()
	var extraPaths []string
	var vars map[string]string
	if s.store != nil {
		if prefs, err := s.store.GetPrefs(ctx); err == nil {
			extraPaths = prefs.ExtraPathDirs
		}
		if allVars, err := s.store.ListVariables(ctx); err == nil {
			vars, _ = launcher.ResolveVariables(globalLauncherVariables(allVars), nil, nil, req.RepoPath)
		}
	}

	pendingCache := make([]quickreach.IconCacheEntry, 0)
	seenPaths := make(map[string]string)
	for _, entry := range req.Entries {
		key := strings.TrimSpace(entry.Key)
		if key == "" {
			continue
		}
		if len(vars) > 0 {
			entry.Target = launcher.SubstituteVariables(entry.Target, vars)
			entry.WorkingDir = launcher.SubstituteVariables(entry.WorkingDir, vars)
		}
		if len(entry.ExtraPaths) == 0 {
			entry.ExtraPaths = extraPaths
		}
		resolved := launcher.ResolveIconTarget(entry)
		if !resolved.Exists || resolved.Path == "" {
			continue
		}
		normPath := strings.ToLower(resolved.Path)
		if cachedInBatch, ok := seenPaths[normPath]; ok {
			if cachedInBatch != "" {
				out[key] = cachedInBatch
			}
			continue
		}
		if s.store != nil {
			if dataURL, ok := s.store.GetCachedIcon(ctx, resolved.Path, resolved.ModKey); ok {
				seenPaths[normPath] = dataURL
				out[key] = dataURL
				continue
			}
		}
		dataURL := launcher.ResolveIconDataURL(entry)
		seenPaths[normPath] = dataURL
		if dataURL == "" {
			continue
		}
		out[key] = dataURL
		if s.store != nil {
			pendingCache = append(pendingCache, quickreach.IconCacheEntry{
				CacheKey: resolved.Path,
				ModKey:   resolved.ModKey,
				DataURL:  dataURL,
			})
		}
	}
	if s.store != nil && len(pendingCache) > 0 {
		//nolint:errcheck // best-effort: icon cache write; misses re-resolve on next call.
		_ = s.store.PutCachedIcons(ctx, pendingCache)
	}
	return out, nil
}

// UpsertGroup creates or updates a Quick Reach group.
func (s *QuickReachService) UpsertGroup(group QuickReachGroup) (QuickReachGroup, error) {
	st, err := s.requireStore()
	if err != nil {
		return group, err
	}
	return st.UpsertGroup(s.bgCtx(), group)
}

// DeleteGroup removes a Quick Reach group and moves its items to ungrouped.
func (s *QuickReachService) DeleteGroup(groupID string) error {
	st, err := s.requireStore()
	if err != nil {
		return err
	}
	return st.DeleteGroup(s.bgCtx(), groupID)
}

// ReorderGroups updates group sort order.
func (s *QuickReachService) ReorderGroups(orderedIDs []string) error {
	st, err := s.requireStore()
	if err != nil {
		return err
	}
	return st.ReorderGroups(s.bgCtx(), orderedIDs)
}

// UpsertItem creates or updates a Quick Reach item.
func (s *QuickReachService) UpsertItem(item QuickReachItem) (QuickReachItem, error) {
	st, err := s.requireStore()
	if err != nil {
		return item, err
	}
	return st.UpsertItem(s.bgCtx(), item)
}

// DeleteItem deletes a Quick Reach item.
func (s *QuickReachService) DeleteItem(itemID string) error {
	st, err := s.requireStore()
	if err != nil {
		return err
	}
	return st.DeleteItem(s.bgCtx(), itemID)
}

// ReorderItems updates group membership and sort order for items.
func (s *QuickReachService) ReorderItems(moves []quickreach.ReorderItemMove) error {
	st, err := s.requireStore()
	if err != nil {
		return err
	}
	return st.ReorderItems(s.bgCtx(), moves)
}

// LaunchItem launches or opens a Quick Reach item (or its linked Workspace Stack).
func (s *QuickReachService) LaunchItem(req QuickReachLaunchItemInput) (launcher.LaunchResult, error) {
	st, err := s.requireStore()
	if err != nil {
		return launcher.LaunchResult{Success: false, Message: err.Error()}, err
	}
	ctx := s.bgCtx()
	it, err := st.GetItem(ctx, req.ItemID)
	if err != nil {
		return launcher.LaunchResult{Success: false, Message: err.Error()}, err
	}

	if it.Kind == string(launcher.KindStack) || strings.TrimSpace(it.StackID) != "" {
		stackID := strings.TrimSpace(it.StackID)
		if stackID == "" {
			stackID = strings.TrimSpace(it.Target)
		}
		results, stackErr := s.LaunchStack(stackID, req.RepoPath)
		if stackErr != nil {
			return launcher.LaunchResult{Success: false, Message: stackErr.Error()}, stackErr
		}
		//nolint:errcheck // best-effort: usage telemetry; launch result carries success.
		_ = st.RecordItemUsed(ctx, it.ID)
		return launcher.LaunchResult{
			Success: true,
			Message: fmt.Sprintf("Launched stack %s (%d steps)", it.Label, len(results)),
		}, nil
	}

	allVars, varsErr := st.ListVariables(ctx)
	if varsErr != nil {
		allVars = nil
	}
	vars, secrets := launcher.ResolveVariables(globalLauncherVariables(allVars), nil, nil, req.RepoPath)
	//nolint:errcheck // GetPrefs returns usable defaults on error; safe to proceed.
	prefs, _ := st.GetPrefs(ctx)

	action := launcher.OpenAction(strings.TrimSpace(req.ActionOverride))
	if action == "" {
		switch it.OpenWith {
		case "editor":
			action = launcher.ActionEditor
		case "reveal":
			action = launcher.ActionReveal
		default:
			action = launcher.ActionDefault
		}
	}

	launchReq := launcher.LaunchRequest{
		Kind:         launcher.TargetKind(it.Kind),
		Action:       action,
		Target:       it.Target,
		RawArgs:      it.Args,
		WorkingDir:   it.WorkingDir,
		Detached:     true,
		EditorPreset: req.EditorPreset,
		CustomEditor: req.CustomEditor,
		RepoPath:     req.RepoPath,
		ExtraPaths:   prefs.ExtraPathDirs,
		Variables:    vars,
		Secrets:      secrets,
		ActionName:   it.Label,
	}

	res, err := s.launcher.LaunchSingle(ctx, launchReq, launcher.LaunchHooks{
		BrowserOpen: s.browserOpen,
	})
	if err == nil {
		//nolint:errcheck // best-effort: usage telemetry; launch result carries success.
		_ = st.RecordItemUsed(ctx, it.ID)
	}
	return res, err
}

// CopyToItemDir copies one or more filesystem paths into a Quick Reach directory shortcut.
func (s *QuickReachService) CopyToItemDir(req QuickReachCopyToDirInput) (launcher.CopyToDirResult, error) {
	st, err := s.requireStore()
	if err != nil {
		return launcher.CopyToDirResult{}, err
	}
	ctx := s.bgCtx()
	it, err := st.GetItem(ctx, req.ItemID)
	if err != nil {
		return launcher.CopyToDirResult{}, err
	}
	if it.Kind != string(launcher.KindDir) {
		return launcher.CopyToDirResult{}, fmt.Errorf("quick reach item %q is not a directory", it.Label)
	}

	allVars, varsErr := st.ListVariables(ctx)
	if varsErr != nil {
		allVars = nil
	}
	vars, _ := launcher.ResolveVariables(globalLauncherVariables(allVars), nil, nil, req.RepoPath)
	targetDir := launcher.SubstituteVariables(it.Target, vars)

	res, err := launcher.CopyToDirectory(launcher.CopyToDirRequest{
		TargetDir: targetDir,
		Sources:   req.Sources,
		RepoPath:  req.RepoPath,
		Conflict:  launcher.CopyConflictPolicy(req.Conflict),
	})
	if err == nil && res.Copied > 0 {
		//nolint:errcheck // best-effort: usage telemetry; launch result carries success.
		_ = st.RecordItemUsed(ctx, it.ID)
	}
	return res, err
}

// UpsertStack creates or updates a WorkspaceLauncher stack.
func (s *QuickReachService) UpsertStack(stack QuickReachStack) (QuickReachStack, error) {
	st, err := s.requireStore()
	if err != nil {
		return stack, err
	}
	return st.UpsertStack(s.bgCtx(), stack)
}

// DuplicateStack clones a stack, its actions, and its scoped variables.
func (s *QuickReachService) DuplicateStack(stackID string) (QuickReachStack, error) {
	st, err := s.requireStore()
	if err != nil {
		return QuickReachStack{}, err
	}
	return st.DuplicateStack(s.bgCtx(), stackID)
}

// DeleteStack removes a stack and its actions/variables.
func (s *QuickReachService) DeleteStack(stackID string) error {
	if s.launcher != nil {
		//nolint:errcheck // best-effort: stop untracked processes; stack deletion proceeds regardless.
		_ = s.launcher.StopStack(stackID)
	}
	st, err := s.requireStore()
	if err != nil {
		return err
	}
	return st.DeleteStack(s.bgCtx(), stackID)
}

// UpsertStackAction creates or updates a stack action.
func (s *QuickReachService) UpsertStackAction(action QuickReachStackAction) (QuickReachStackAction, error) {
	st, err := s.requireStore()
	if err != nil {
		return action, err
	}
	return st.UpsertStackAction(s.bgCtx(), action)
}

// DeleteStackAction removes an action from a stack.
func (s *QuickReachService) DeleteStackAction(actionID string) error {
	st, err := s.requireStore()
	if err != nil {
		return err
	}
	return st.DeleteStackAction(s.bgCtx(), actionID)
}

// ReorderStackActions persists the order of actions inside stackID.
func (s *QuickReachService) ReorderStackActions(stackID string, orderedIDs []string) error {
	st, err := s.requireStore()
	if err != nil {
		return err
	}
	return st.ReorderStackActions(s.bgCtx(), stackID, orderedIDs)
}

// UpsertVariable creates or updates a global or stack-scoped ${VAR}.
func (s *QuickReachService) UpsertVariable(v QuickReachVariable) (QuickReachVariable, error) {
	st, err := s.requireStore()
	if err != nil {
		return v, err
	}
	return st.UpsertVariable(s.bgCtx(), v)
}

// DeleteVariable removes a variable by ID.
func (s *QuickReachService) DeleteVariable(id string) error {
	st, err := s.requireStore()
	if err != nil {
		return err
	}
	return st.DeleteVariable(s.bgCtx(), id)
}

// UpsertTool creates or updates a reusable tool preset.
func (s *QuickReachService) UpsertTool(t QuickReachTool) (QuickReachTool, error) {
	st, err := s.requireStore()
	if err != nil {
		return t, err
	}
	return st.UpsertTool(s.bgCtx(), t)
}

// DeleteTool removes a reusable tool preset.
func (s *QuickReachService) DeleteTool(id string) error {
	st, err := s.requireStore()
	if err != nil {
		return err
	}
	return st.DeleteTool(s.bgCtx(), id)
}

// LaunchStack executes all auto-launch actions in stackID sequentially.
func (s *QuickReachService) LaunchStack(stackID, repoPath string) ([]launcher.LaunchResult, error) {
	results, err := s.executeStackFiltered(stackID, "", repoPath)
	if len(results) > 0 {
		return results, nil
	}
	return results, err
}

// LaunchStackAction executes a single action inside stackID.
func (s *QuickReachService) LaunchStackAction(stackID, actionID, repoPath string) (launcher.LaunchResult, error) {
	results, err := s.executeStackFiltered(stackID, actionID, repoPath)
	if len(results) > 0 {
		return results[0], nil
	}
	return launcher.LaunchResult{Success: err == nil, Message: errString(err)}, err
}

func errString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func (s *QuickReachService) executeStackFiltered(
	stackID, onlyActionID, repoPath string,
) ([]launcher.LaunchResult, error) {
	st, err := s.requireStore()
	if err != nil {
		return nil, err
	}
	ctx := s.bgCtx()
	stack, err := st.GetStack(ctx, stackID)
	if err != nil {
		return nil, err
	}
	actions, err := st.ListStackActions(ctx, stackID)
	if err != nil {
		return nil, err
	}
	allVars, varsErr := st.ListVariables(ctx)
	if varsErr != nil {
		allVars = nil
	}
	tools, toolsErr := st.ListTools(ctx)
	if toolsErr != nil {
		tools = nil
	}
	//nolint:errcheck // GetPrefs returns usable defaults on error; safe to proceed.
	prefs, _ := st.GetPrefs(ctx)

	toolMap := make(map[string]quickreach.Tool, len(tools))
	for _, t := range tools {
		toolMap[t.ID] = t
	}

	var globalVars, stackVars []launcher.VariableEntry
	for _, v := range allVars {
		entry := launcher.VariableEntry{
			Key:      v.Key,
			Value:    v.Value,
			IsSecret: v.IsSecret,
			Enabled:  v.Enabled,
		}
		switch v.StackID {
		case "":
			globalVars = append(globalVars, entry)
		case stackID:
			stackVars = append(stackVars, entry)
		}
	}
	vars, secrets := launcher.ResolveVariables(globalVars, stackVars, nil, repoPath)

	steps := collectStackSteps(actions, onlyActionID, toolMap)
	if len(steps) == 0 {
		return []launcher.LaunchResult{}, errors.New("no runnable actions in stack")
	}

	runID := "run-" + uuid.NewString()[:8]
	plan := launcher.StackExecutionPlan{
		StackID:     stack.ID,
		StackName:   stack.Name,
		RunID:       runID,
		RepoPath:    repoPath,
		ExtraPaths:  prefs.ExtraPathDirs,
		Variables:   vars,
		Secrets:     secrets,
		Steps:       steps,
		BrowserOpen: s.browserOpen,
		OnStepStart: func(step launcher.StackStep, rID string, pid int) {
			//nolint:errcheck // best-effort: run tracking; step execution proceeds regardless.
			_, _ = st.CreateRun(ctx, quickreach.RunRecord{
				ID:       rID + "-" + step.ID,
				StackID:  stack.ID,
				ActionID: step.ID,
				Status:   "running",
				PID:      pid,
			})
			if s.emit != nil {
				s.emit.Emit("quickreach:runs-changed", map[string]string{"stack_id": stack.ID})
			}
		},
		OnStepDone: func(step launcher.StackStep, rID string, exitCode *int, errMsg string) {
			status := "completed"
			if errMsg != "" || (exitCode != nil && *exitCode != 0) {
				status = "failed"
			}
			//nolint:errcheck // best-effort: run completion tracking; status already emitted.
			_ = st.CompleteRun(ctx, rID+"-"+step.ID, step.ID, status, exitCode, errMsg)
			if s.emit != nil {
				s.emit.Emit("quickreach:runs-changed", map[string]string{"stack_id": stack.ID})
			}
		},
		OnLog: func(ev launcher.LogEvent) {
			//nolint:errcheck // best-effort: log persistence; step output already streamed.
			_ = st.AppendLog(ctx, quickreach.LogRecord{
				RunID:     ev.RunID,
				StackID:   ev.StackID,
				ActionID:  ev.ActionID,
				Level:     ev.Level,
				Message:   ev.Message,
				Timestamp: ev.Timestamp,
			})
		},
	}

	results, runErr := s.launcher.ExecuteStack(ctx, plan)
	//nolint:errcheck // best-effort: retention pruning; results already collected.
	_ = st.PruneOldRuns(ctx, prefs.LogRetentionDays)
	return results, runErr
}

// collectStackSteps filters actions to the runnable steps for this launch.
func collectStackSteps(
	actions []quickreach.StackAction,
	onlyActionID string,
	toolMap map[string]quickreach.Tool,
) []launcher.StackStep {
	var steps []launcher.StackStep
	for _, ac := range actions {
		if onlyActionID != "" && ac.ID != onlyActionID {
			continue
		}
		if onlyActionID == "" && !ac.AutoLaunch {
			continue
		}
		steps = append(steps, buildStackStep(ac, toolMap))
	}
	return steps
}

type rawActionConfig struct {
	PlaceholderValues map[string]string `json:"placeholder_values"`
	Target            string            `json:"target"`
	Command           string            `json:"command"`
	BinaryPath        string            `json:"binary_path"`
	WorkspacePath     string            `json:"workspace_path"`
	URL               string            `json:"url"`
	RawArgs           string            `json:"raw_args"`
	WorkingDirectory  string            `json:"working_directory"`
	ToolID            string            `json:"tool_id"`
	OpenAction        string            `json:"open_action"`
	Args              []string          `json:"args"`
	DurationMs        int               `json:"duration_ms"`
}

func buildStackStep(ac quickreach.StackAction, tools map[string]quickreach.Tool) launcher.StackStep {
	var cfg rawActionConfig
	if cfgErr := json.Unmarshal([]byte(ac.ConfigJSON), &cfg); cfgErr != nil {
		cfg = rawActionConfig{}
	}

	target := firstNonEmpty(cfg.Target, cfg.Command, cfg.BinaryPath, cfg.WorkspacePath, cfg.URL)
	args := cfg.Args
	rawArgs := cfg.RawArgs

	target, args, rawArgs = applyToolTemplate(ac, tools, cfg, target, args, rawArgs)

	req := launcher.LaunchRequest{
		Kind:         launcher.TargetKind(ac.ActionType),
		Action:       launcher.OpenAction(cfg.OpenAction),
		Target:       target,
		Args:         args,
		RawArgs:      rawArgs,
		WorkingDir:   cfg.WorkingDirectory,
		Detached:     ac.Detached,
		TrackProcess: ac.TrackProcess,
		TimeoutSecs:  ac.TimeoutSeconds,
		DurationMs:   cfg.DurationMs,
	}

	var rawOverrides map[string]rawActionConfig
	var osOverrides map[string]launcher.LaunchRequest
	if ac.OSOverridesJSON != "" && ac.OSOverridesJSON != "{}" {
		if err := json.Unmarshal([]byte(ac.OSOverridesJSON), &rawOverrides); err == nil {
			osOverrides = make(map[string]launcher.LaunchRequest, len(rawOverrides))
			for osName, ov := range rawOverrides {
				osOverrides[osName] = launcher.LaunchRequest{
					Target:     firstNonEmpty(ov.Target, ov.Command, ov.BinaryPath, ov.URL),
					Args:       ov.Args,
					RawArgs:    ov.RawArgs,
					WorkingDir: ov.WorkingDirectory,
				}
			}
		}
	}

	return launcher.StackStep{
		ID:          ac.ID,
		Name:        ac.Name,
		Request:     req,
		OSOverrides: osOverrides,
	}
}

// applyToolTemplate rewrites target/args from the referenced tool template.
func applyToolTemplate(
	ac quickreach.StackAction,
	tools map[string]quickreach.Tool,
	cfg rawActionConfig,
	target string,
	args []string,
	rawArgs string,
) (string, []string, string) {
	if ac.ActionType != "tool" || cfg.ToolID == "" {
		return target, args, rawArgs
	}
	tool, ok := tools[cfg.ToolID]
	if !ok || strings.TrimSpace(tool.Template) == "" {
		return target, args, rawArgs
	}
	toolCmd := strings.TrimSpace(tool.Template)
	argTarget := firstNonEmpty(cfg.PlaceholderValues["target"], target)
	target = toolCmd
	if argTarget != "" && argTarget != toolCmd {
		args = append([]string{argTarget}, args...)
	}
	if extraArgs := strings.TrimSpace(cfg.PlaceholderValues["args"]); extraArgs != "" && rawArgs == "" {
		rawArgs = extraArgs
	}
	return target, args, rawArgs
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if trimmed := strings.TrimSpace(v); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

// StopStack terminates tracked processes for stackID.
func (s *QuickReachService) StopStack(stackID string) error {
	if s.launcher == nil {
		return nil
	}
	return s.launcher.StopStack(stackID)
}

// StopProcess terminates one tracked launcher PID.
func (s *QuickReachService) StopProcess(pid int) error {
	if s.launcher == nil {
		return nil
	}
	return s.launcher.StopProcess(pid)
}

// ListRunning lists currently active launcher processes.
func (s *QuickReachService) ListRunning() []launcher.RunningProcess {
	if s.launcher == nil {
		return []launcher.RunningProcess{}
	}
	return nonNilSlice(s.launcher.ListRunning())
}

// ListRuns returns persisted run history rows.
func (s *QuickReachService) ListRuns(stackID string, limit int) ([]QuickReachRun, error) {
	st, err := s.requireStore()
	if err != nil {
		return nil, err
	}
	runs, err := st.ListRuns(s.bgCtx(), stackID, limit)
	if err != nil {
		return nil, err
	}
	return nonNilSlice(runs), nil
}

// ListLogs returns persisted log lines for a run or stack.
func (s *QuickReachService) ListLogs(runID, stackID string, limit int) ([]QuickReachLog, error) {
	st, err := s.requireStore()
	if err != nil {
		return nil, err
	}
	logs, err := st.ListLogs(s.bgCtx(), runID, stackID, limit)
	if err != nil {
		return nil, err
	}
	return nonNilSlice(logs), nil
}

// ClearRunHistory removes persisted run and log records.
func (s *QuickReachService) ClearRunHistory(stackID string) error {
	st, err := s.requireStore()
	if err != nil {
		return err
	}
	return st.ClearRunHistory(s.bgCtx(), stackID)
}

// ExportBundle returns a JSON export of Quick Reach + WorkspaceLauncher entities.
func (s *QuickReachService) ExportBundle(stackID string) (string, error) {
	st, err := s.requireStore()
	if err != nil {
		return "", err
	}
	bundle, err := st.ExportBundle(s.bgCtx(), stackID)
	if err != nil {
		return "", err
	}
	raw, err := json.MarshalIndent(bundle, "", "  ")
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

// ImportBundle imports a JSON export bundle into SQLite.
func (s *QuickReachService) ImportBundle(rawJSON, targetProjectKey string) error {
	st, err := s.requireStore()
	if err != nil {
		return err
	}
	return st.ImportBundle(s.bgCtx(), rawJSON, targetProjectKey)
}
