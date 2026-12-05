package flowtrigger

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	iexec "github.com/ur-wesley/fabrik/cli/internal/exec"
	"github.com/ur-wesley/fabrik/cli/internal/flowcatalog"
	"github.com/ur-wesley/fabrik/cli/internal/store"
)

type TriggerLaunchRequest struct {
	Inputs         map[string]any
	TriggerPayload map[string]any
	WorkflowID     string
	WorkflowSlug   string
	NodeID         string
	RepoPath       string
	TriggerKind    string
	TriggerRef     string
	IssueID        string
	BoardID        string
	Depth          int
	Sync           bool
}

type RunLauncher func(ctx context.Context, req TriggerLaunchRequest) (runID string, runErr error)

type ArmedTriggerInfo struct {
	WorkflowID   string `json:"workflow_id"`
	WorkflowSlug string `json:"workflow_slug"`
	WorkflowName string `json:"workflow_name"`
	NodeID       string `json:"node_id"`
	Kind         string `json:"kind"`
	RepoPath     string `json:"repo_path"`
	Summary      string `json:"summary"`
	NextRunAt    string `json:"next_run_at,omitempty"`
}

type TriggerStatus struct {
	Host           string             `json:"host"`
	WebhookBaseURL string             `json:"webhook_base_url,omitempty"`
	ArmedTriggers  []ArmedTriggerInfo `json:"armed_triggers"`
	GitHooks       GitHooksStatus     `json:"git_hooks"`
	Port           int                `json:"port"`
	ArmedCount     int                `json:"armed_count"`
	Running        bool               `json:"running"`
}

type cronArm struct {
	nextFire     time.Time
	loc          *time.Location
	workflowID   string
	workflowSlug string
	workflowName string
	nodeID       string
	repoPath     string
	expr         string
	timezone     string
	spec         CronSpec
	skipIfDirty  bool
}

type gitHookArm struct {
	workflowID     string
	workflowSlug   string
	workflowName   string
	nodeID         string
	repoPath       string
	events         []string
	branches       []string
	branchesIgnore []string
	paths          []string
	pathsIgnore    []string
	blocking       bool
}

type fabrikEventArm struct {
	workflowID   string
	workflowSlug string
	workflowName string
	nodeID       string
	repoPath     string
	issueKind    string
	boardID      string
	events       []string
	maxPriority  int
	hasMaxPrio   bool
}

type ManagerConfig struct {
	Launcher    RunLauncher
	OnEmit      func(event string, data any)
	Host        string
	DefaultRepo string
	DaemonPath  string
	Port        int
}

// Manager runs all armed local workflow triggers (cron, file watch, git hooks, webhooks, Fabrik events).
type Manager struct {
	cfg        ManagerConfig
	watcher    *Watcher
	ws         *webhookServer
	busUnsub   func()
	cancel     context.CancelFunc
	cooldowns  map[string]time.Time
	daemonPath string
	token      string
	crons      []cronArm
	gitHooks   []gitHookArm
	webhooks   []WebhookSpec
	fabEvents  []fabrikEventArm
	armed      []ArmedTriggerInfo
	mu         sync.Mutex
	running    bool
}

func NewManager(cfg ManagerConfig) *Manager {
	if strings.TrimSpace(cfg.Host) == "" {
		cfg.Host = "cli"
	}
	m := &Manager{
		cfg:       cfg,
		cooldowns: map[string]time.Time{},
	}
	m.watcher = NewWatcher(m.handleWatchBatch)
	return m
}

func (m *Manager) Start(ctx context.Context) error {
	m.mu.Lock()
	if m.running {
		m.mu.Unlock()
		return nil
	}
	m.mu.Unlock()

	token, err := randomDaemonToken()
	if err != nil {
		return err
	}
	ws, err := newWebhookServer(ctx, m, m.cfg.Port, token)
	if err != nil {
		return err
	}
	dPath := strings.TrimSpace(m.cfg.DaemonPath)
	if dPath == "" {
		if p, perr := store.FlowDaemonJSONPath(); perr == nil {
			dPath = p
		}
	}
	info := DaemonInfo{
		PID:       os.Getpid(),
		Port:      ws.port,
		Token:     token,
		Host:      m.cfg.Host,
		StartedAt: time.Now().UTC().Format(time.RFC3339),
	}
	_ = writeDaemonInfo(dPath, info) //nolint:errcheck // best-effort discovery file; daemon runs without it.

	runCtx, cancel := context.WithCancel(ctx)
	unsub := DefaultBus().Subscribe(func(eCtx context.Context, ev FabrikEvent) {
		_ = m.DispatchFabrikEvent(eCtx, ev) //nolint:errcheck // bus callback has no error return; dispatch audits failures.
	})

	m.mu.Lock()
	m.ws = ws
	m.token = token
	m.daemonPath = dPath
	m.cancel = cancel
	m.busUnsub = unsub
	m.running = true
	m.mu.Unlock()

	if err := m.Reload(runCtx); err != nil {
		m.Stop() //nolint:contextcheck // Stop bounds its own shutdown with a fresh timeout context.
		return err
	}
	go m.cronLoop(runCtx)
	m.emitStatus(runCtx)
	return nil
}

func (m *Manager) Stop() {
	m.mu.Lock()
	if !m.running {
		m.mu.Unlock()
		return
	}
	cancel := m.cancel
	unsub := m.busUnsub
	ws := m.ws
	dPath := m.daemonPath
	token := m.token
	m.running = false
	m.cancel = nil
	m.busUnsub = nil
	m.ws = nil
	m.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	if unsub != nil {
		unsub()
	}
	m.watcher.Stop()
	if ws != nil {
		ws.close()
	}
	removeOwnDaemonInfo(dPath, token)
}

// Reload inspects all enabled workflows in canvasstore and arms watchers, crons, webhooks, hooks, and event rules.
func (m *Manager) Reload(ctx context.Context) error {
	return m.loadDefinitions(ctx, true)
}

// LoadReadOnly inspects enabled workflows to populate trigger metadata without starting
// file watchers or emitting status.
func (m *Manager) LoadReadOnly(ctx context.Context) error {
	return m.loadDefinitions(ctx, false)
}

type armedTriggers struct {
	crons     []cronArm
	gitHooks  []gitHookArm
	webhooks  []WebhookSpec
	fabEvents []fabrikEventArm
	watches   []FileWatchSpec
	armed     []ArmedTriggerInfo
}

func (m *Manager) loadDefinitions(ctx context.Context, startWatchers bool) error {
	wfs, err := canvasstore.ListEnabledWorkflows(ctx)
	if err != nil {
		return err
	}
	triggers := m.collectTriggers(ctx, wfs, projectRepoPaths(ctx))

	m.mu.Lock()
	m.crons = triggers.crons
	m.gitHooks = triggers.gitHooks
	m.webhooks = triggers.webhooks
	m.fabEvents = triggers.fabEvents
	m.armed = triggers.armed
	ws := m.ws
	m.mu.Unlock()

	if ws != nil {
		ws.setRoutes(triggers.webhooks)
	}
	if startWatchers {
		m.watcher.Configure(ctx, triggers.watches)
		m.emitStatus(ctx)
	}
	return nil
}

// projectRepoPaths maps project IDs to repo paths, tolerating a failed lookup.
func projectRepoPaths(ctx context.Context) map[string]string {
	projects, err := canvasstore.ListProjects(ctx)
	if err != nil {
		return map[string]string{}
	}
	projRepo := make(map[string]string, len(projects))
	for _, p := range projects {
		if p.RepoPath != nil && strings.TrimSpace(*p.RepoPath) != "" {
			projRepo[p.ID] = strings.TrimSpace(*p.RepoPath)
		}
	}
	return projRepo
}

func (m *Manager) collectTriggers(ctx context.Context, wfs []canvasstore.Workflow,
	projRepo map[string]string) armedTriggers {
	var triggers armedTriggers
	now := time.Now()
	for _, wf := range wfs {
		var def flowcatalog.PresetDefinition
		if json.Unmarshal([]byte(wf.DefinitionJSON), &def) != nil {
			continue
		}
		repo := resolveWorkflowRepo(ctx, wf, projRepo, m.cfg.DefaultRepo)
		for _, node := range def.Nodes {
			if !strings.HasPrefix(strings.TrimSpace(node.Kind), "trigger.") {
				continue
			}
			triggers.armNode(wf, node, repo, now)
		}
	}
	return triggers
}

func (a *armedTriggers) armNode(wf canvasstore.Workflow, node flowcatalog.PresetNode,
	repo string, now time.Time) {
	switch node.Kind {
	case "trigger.schedule":
		arm, info, ok := buildCronArm(wf, node, repo, now)
		if ok {
			a.crons = append(a.crons, arm)
			a.armed = append(a.armed, info)
		}
	case "trigger.file_watch":
		sp, info := buildWatchArm(wf, node, repo)
		if sp.RepoPath != "" {
			a.watches = append(a.watches, sp)
			a.armed = append(a.armed, info)
		}
	case "trigger.git_hook", "trigger.git_diff":
		arm, info := buildGitHookArm(wf, node, repo)
		a.gitHooks = append(a.gitHooks, arm)
		a.armed = append(a.armed, info)
	case "trigger.webhook_event":
		sp, info := buildWebhookArm(wf, node, repo)
		a.webhooks = append(a.webhooks, sp)
		a.armed = append(a.armed, info)
	case "trigger.fabrik_event", "trigger.issue_ready", "trigger.canvas_thought":
		arm, info := buildFabrikEventArm(wf, node, repo)
		a.fabEvents = append(a.fabEvents, arm)
		a.armed = append(a.armed, info)
	}
}

func resolveWorkflowRepo(ctx context.Context, wf canvasstore.Workflow,
	projRepo map[string]string, fallback string) string {
	if wf.ProjectID != nil {
		if rp, ok := projRepo[strings.TrimSpace(*wf.ProjectID)]; ok && rp != "" {
			return rp
		}
	}
	if strings.TrimSpace(wf.YAMLPath) != "" {
		clean := filepath.Clean(wf.YAMLPath)
		dir := filepath.Dir(clean)
		if filepath.Base(dir) == "flows" && filepath.Base(filepath.Dir(dir)) == ".fabrik" {
			return filepath.Dir(filepath.Dir(dir))
		}
	}
	if strings.TrimSpace(fallback) != "" {
		return fallback
	}
	if root, ok := store.RepoRootContext(ctx, "."); ok {
		return root
	}
	return ""
}

func buildCronArm(wf canvasstore.Workflow, node flowcatalog.PresetNode, repo string,
	now time.Time) (cronArm, ArmedTriggerInfo, bool) {
	expr := cfgStr(node.Config, "cron")
	spec, err := ParseCron(expr)
	if err != nil {
		return cronArm{}, ArmedTriggerInfo{}, false
	}
	tz := cfgStr(node.Config, "timezone")
	loc := time.Local
	if tz != "" && !strings.EqualFold(tz, "local") {
		if loaded, lerr := time.LoadLocation(tz); lerr == nil {
			loc = loaded
		}
	}
	nxt := spec.Next(now.In(loc))
	nextStr := ""
	if !nxt.IsZero() {
		nextStr = nxt.Format(time.RFC3339)
	}
	return cronArm{
		workflowID:   wf.ID,
		workflowSlug: wf.Slug,
		workflowName: wf.Title,
		nodeID:       node.ID,
		repoPath:     repo,
		expr:         expr,
		timezone:     tz,
		skipIfDirty:  cfgBoolVal(node.Config, "skip_if_dirty"),
		spec:         spec,
		loc:          loc,
		nextFire:     nxt,
	}, ArmedTriggerInfo{
		WorkflowID:   wf.ID,
		WorkflowSlug: wf.Slug,
		WorkflowName: wf.Title,
		NodeID:       node.ID,
		Kind:         node.Kind,
		RepoPath:     repo,
		Summary:      "cron: " + expr,
		NextRunAt:    nextStr,
	}, true
}

func buildWatchArm(wf canvasstore.Workflow, node flowcatalog.PresetNode,
	repo string) (FileWatchSpec, ArmedTriggerInfo) {
	paths := cfgStrSlice(node.Config, "paths")
	ignore := cfgStrSlice(node.Config, "ignore")
	events := cfgStrSlice(node.Config, "events")
	debounce := cfgIntVal(node.Config, "debounce_ms", 1500)
	summary := "watch: **"
	if len(paths) > 0 {
		summary = "watch: " + strings.Join(paths, ", ")
	}
	return FileWatchSpec{
		WorkflowID:   wf.ID,
		WorkflowSlug: wf.Slug,
		NodeID:       node.ID,
		RepoPath:     repo,
		Paths:        paths,
		Ignore:       ignore,
		Events:       events,
		DebounceMs:   debounce,
	}, ArmedTriggerInfo{
		WorkflowID:   wf.ID,
		WorkflowSlug: wf.Slug,
		WorkflowName: wf.Title,
		NodeID:       node.ID,
		Kind:         node.Kind,
		RepoPath:     repo,
		Summary:      summary,
	}
}

func buildGitHookArm(wf canvasstore.Workflow, node flowcatalog.PresetNode, repo string) (gitHookArm, ArmedTriggerInfo) {
	events := cfgStrSlice(node.Config, "events")
	if len(events) == 0 {
		events = []string{"pre-push"}
	}
	blocking := cfgBoolVal(node.Config, "blocking")
	return gitHookArm{
		workflowID:     wf.ID,
		workflowSlug:   wf.Slug,
		workflowName:   wf.Title,
		nodeID:         node.ID,
		repoPath:       repo,
		events:         events,
		branches:       cfgStrSlice(node.Config, "branches"),
		branchesIgnore: cfgStrSlice(node.Config, "branches_ignore"),
		paths:          cfgStrSlice(node.Config, "paths"),
		pathsIgnore:    cfgStrSlice(node.Config, "paths_ignore"),
		blocking:       blocking,
	}, ArmedTriggerInfo{
		WorkflowID:   wf.ID,
		WorkflowSlug: wf.Slug,
		WorkflowName: wf.Title,
		NodeID:       node.ID,
		Kind:         node.Kind,
		RepoPath:     repo,
		Summary:      strings.Join(events, ", "),
	}
}

func buildWebhookArm(wf canvasstore.Workflow, node flowcatalog.PresetNode,
	repo string) (WebhookSpec, ArmedTriggerInfo) {
	p := normalizeWebhookPath(cfgStr(node.Config, "path"), wf.Slug)
	methods := cfgStrSlice(node.Config, "methods")
	return WebhookSpec{
		WorkflowID:   wf.ID,
		WorkflowSlug: wf.Slug,
		NodeID:       node.ID,
		RepoPath:     repo,
		Path:         p,
		Secret:       cfgStr(node.Config, "secret"),
		Methods:      methods,
	}, ArmedTriggerInfo{
		WorkflowID:   wf.ID,
		WorkflowSlug: wf.Slug,
		WorkflowName: wf.Title,
		NodeID:       node.ID,
		Kind:         node.Kind,
		RepoPath:     repo,
		Summary:      p,
	}
}

func buildFabrikEventArm(wf canvasstore.Workflow, node flowcatalog.PresetNode,
	repo string) (fabrikEventArm, ArmedTriggerInfo) {
	events := cfgStrSlice(node.Config, "events")
	if len(events) == 0 {
		switch node.Kind {
		case "trigger.issue_ready":
			events = []string{"issue.ready"}
		case "trigger.canvas_thought":
			events = []string{"canvas.thought_created"}
		default:
			events = []string{"issue.ready"}
		}
	}
	maxPrio := cfgIntVal(node.Config, "max_priority", 4)
	_, hasMaxPrio := node.Config["max_priority"]
	return fabrikEventArm{
		workflowID:   wf.ID,
		workflowSlug: wf.Slug,
		workflowName: wf.Title,
		nodeID:       node.ID,
		repoPath:     repo,
		events:       events,
		issueKind:    cfgStr(node.Config, "issue_kind"),
		maxPriority:  maxPrio,
		hasMaxPrio:   hasMaxPrio,
		boardID:      cfgStr(node.Config, "board_id"),
	}, ArmedTriggerInfo{
		WorkflowID:   wf.ID,
		WorkflowSlug: wf.Slug,
		WorkflowName: wf.Title,
		NodeID:       node.ID,
		Kind:         node.Kind,
		RepoPath:     repo,
		Summary:      strings.Join(events, ", "),
	}
}

func (m *Manager) Status(ctx context.Context, repoPath string) TriggerStatus {
	m.mu.Lock()
	running := m.running
	host := m.cfg.Host
	port := 0
	if m.ws != nil {
		port = m.ws.port
	}
	armed := append([]ArmedTriggerInfo(nil), m.armed...)
	hooks := append([]gitHookArm(nil), m.gitHooks...)
	m.mu.Unlock()

	desired := map[string][]string{}
	blocking := map[string]bool{}
	cleanRepo := cleanRepoKey(repoPath)
	for _, h := range hooks {
		if cleanRepo != "" && h.repoPath != "" && cleanRepoKey(h.repoPath) != cleanRepo {
			continue
		}
		for _, ev := range h.events {
			desired[ev] = append(desired[ev], h.workflowSlug)
			if h.blocking {
				blocking[ev] = true
			}
		}
	}
	var hookStatus GitHooksStatus
	if strings.TrimSpace(repoPath) != "" {
		if hs, err := HooksStatus(ctx, repoPath, desired, blocking); err == nil {
			hookStatus = hs
		}
	}
	baseURL := ""
	if port > 0 {
		baseURL = fmt.Sprintf("http://127.0.0.1:%d", port)
	}
	return TriggerStatus{
		Running:        running,
		Host:           host,
		Port:           port,
		WebhookBaseURL: baseURL,
		ArmedCount:     len(armed),
		ArmedTriggers:  armed,
		GitHooks:       hookStatus,
	}
}

func (m *Manager) DesiredGitHookEvents(repoPath string) []string {
	m.mu.Lock()
	hooks := append([]gitHookArm(nil), m.gitHooks...)
	m.mu.Unlock()
	cleanRepo := cleanRepoKey(repoPath)
	set := map[string]bool{}
	for _, h := range hooks {
		if cleanRepo != "" && h.repoPath != "" && cleanRepoKey(h.repoPath) != cleanRepo {
			continue
		}
		for _, ev := range h.events {
			set[ev] = true
		}
	}
	out := make([]string, 0, len(set))
	for _, ev := range SupportedGitHooks {
		if set[ev] {
			out = append(out, ev)
		}
	}
	return out
}

func (m *Manager) cronLoop(ctx context.Context) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			m.tickCron(ctx, now)
		}
	}
}

func (m *Manager) tickCron(ctx context.Context, now time.Time) {
	m.mu.Lock()
	var due []cronArm
	for i := range m.crons {
		c := &m.crons[i]
		if c.nextFire.IsZero() {
			continue
		}
		localNow := now.In(c.loc)
		if !localNow.Before(c.nextFire) {
			due = append(due, *c)
			c.nextFire = c.spec.Next(localNow)
			for idx := range m.armed {
				if m.armed[idx].WorkflowID == c.workflowID && m.armed[idx].NodeID == c.nodeID {
					if !c.nextFire.IsZero() {
						m.armed[idx].NextRunAt = c.nextFire.Format(time.RFC3339)
					}
				}
			}
		}
	}
	m.mu.Unlock()

	for _, c := range due {
		if c.skipIfDirty && isRepoDirty(ctx, c.repoPath) {
			m.recordAudit(ctx, c.workflowID, c.workflowSlug, c.repoPath,
				"trigger.schedule", c.expr, "skipped", "working tree is dirty (skip_if_dirty=true)", "", nil)
			continue
		}
		_, _ = m.fireSpec(ctx, TriggerLaunchRequest{ //nolint:errcheck // fireSpec audits launch failures internally.
			WorkflowID:   c.workflowID,
			WorkflowSlug: c.workflowSlug,
			NodeID:       c.nodeID,
			RepoPath:     c.repoPath,
			TriggerKind:  "trigger.schedule",
			TriggerRef:   c.expr,
			TriggerPayload: map[string]any{
				"schedule":     c.expr,
				"scheduled_at": now.UTC().Format(time.RFC3339),
			},
		}, c.expr)
	}
}

func (m *Manager) handleWatchBatch(batch FileWatchBatch) {
	ctx := context.Background()
	_, _ = m.fireSpec(ctx, TriggerLaunchRequest{ //nolint:errcheck // fireSpec audits launch failures internally.
		WorkflowID:   batch.Spec.WorkflowID,
		WorkflowSlug: batch.Spec.WorkflowSlug,
		NodeID:       batch.Spec.NodeID,
		RepoPath:     batch.Spec.RepoPath,
		TriggerKind:  "trigger.file_watch",
		TriggerRef:   batch.Event,
		TriggerPayload: map[string]any{
			"event": batch.Event,
			"files": batch.Files,
		},
	}, batch.Event)
}

// DispatchGitHook evaluates armed git_hook workflows (or loads them from store when called standalone).
func (m *Manager) DispatchGitHook(ctx context.Context, repoPath, event string, args []string,
	allowBlockingSync bool) (GitHookDispatchResult, error) {
	m.mu.Lock()
	arms := append([]gitHookArm(nil), m.gitHooks...)
	m.mu.Unlock()
	if len(arms) == 0 {
		if err := m.Reload(ctx); err == nil {
			m.mu.Lock()
			arms = append([]gitHookArm(nil), m.gitHooks...)
			m.mu.Unlock()
		}
	}

	gitCtx := CollectGitContext(ctx, repoPath, event, args)
	branch, ok := gitCtx["branch"].(string)
	if !ok {
		branch = ""
	}
	files, ok := gitCtx["files"].([]string)
	if !ok {
		files = nil
	}
	cleanRepo := cleanRepoKey(repoPath)

	var res GitHookDispatchResult
	for _, arm := range arms {
		if !containsFold(arm.events, event) {
			continue
		}
		if cleanRepo != "" && arm.repoPath != "" && cleanRepoKey(arm.repoPath) != cleanRepo {
			continue
		}
		matched, reason := MatchBranchAndPaths(
			arm.branches, arm.branchesIgnore, arm.paths, arm.pathsIgnore, branch, files)
		if !matched {
			m.recordAudit(ctx, arm.workflowID, arm.workflowSlug, repoPath,
				"trigger.git_hook", event, "skipped", reason, "", gitCtx)
			continue
		}
		res.Matched++
		syncRun := allowBlockingSync && arm.blocking
		runID, runErr := m.fireSpec(ctx, TriggerLaunchRequest{
			WorkflowID:     arm.workflowID,
			WorkflowSlug:   arm.workflowSlug,
			NodeID:         arm.nodeID,
			RepoPath:       repoPath,
			TriggerKind:    "trigger.git_hook",
			TriggerRef:     event,
			TriggerPayload: gitCtx,
			Sync:           syncRun,
		}, event)
		if runID != "" {
			res.RunIDs = append(res.RunIDs, runID)
		}
		if runErr != nil && syncRun {
			res.Failed++
			res.Blocked = true
			if res.Message == "" {
				res.Message = fmt.Sprintf("workflow %s failed: %v", arm.workflowSlug, runErr)
			}
		}
	}
	return res, nil
}

// DispatchFabrikEvent matches armed trigger.fabrik_event / issue_ready / canvas_thought workflows.
func (m *Manager) DispatchFabrikEvent(ctx context.Context, ev FabrikEvent) error {
	m.mu.Lock()
	arms := append([]fabrikEventArm(nil), m.fabEvents...)
	m.mu.Unlock()

	cleanRepo := cleanRepoKey(ev.RepoPath)
	payload := map[string]any{
		"event":      ev.Name,
		"issue_id":   ev.IssueID,
		"issue_kind": ev.IssueKind,
		"board_id":   ev.BoardID,
		"thought_id": ev.ThoughtID,
		"payload":    ev.Payload,
	}
	for _, arm := range arms {
		if !containsFold(arm.events, ev.Name) {
			continue
		}
		if cleanRepo != "" && arm.repoPath != "" && cleanRepoKey(arm.repoPath) != cleanRepo {
			continue
		}
		if arm.issueKind != "" && ev.IssueKind != "" && !strings.EqualFold(arm.issueKind, ev.IssueKind) {
			continue
		}
		if arm.hasMaxPrio && ev.Priority > arm.maxPriority {
			continue
		}
		if arm.boardID != "" && ev.BoardID != "" && arm.boardID != ev.BoardID {
			continue
		}
		_, _ = m.fireSpec(ctx, TriggerLaunchRequest{ //nolint:errcheck // fireSpec audits launch failures internally.
			WorkflowID:     arm.workflowID,
			WorkflowSlug:   arm.workflowSlug,
			NodeID:         arm.nodeID,
			RepoPath:       ev.RepoPath,
			TriggerKind:    "trigger.fabrik_event",
			TriggerRef:     ev.Name,
			IssueID:        ev.IssueID,
			BoardID:        ev.BoardID,
			TriggerPayload: payload,
		}, ev.Name)
	}
	return nil
}

func (m *Manager) fireSpec(ctx context.Context, req TriggerLaunchRequest, eventName string) (string, error) {
	if depth, err := strconv.Atoi(strings.TrimSpace(os.Getenv("FABRIK_FLOW_DEPTH"))); err == nil && depth >= 3 {
		m.recordAudit(ctx, req.WorkflowID, req.WorkflowSlug, req.RepoPath,
			req.TriggerKind, eventName, "rejected", "max_recursion_depth", "", req.TriggerPayload)
		return "", fmt.Errorf("max recursion depth exceeded")
	}
	req.Depth = 0
	if depth, err := strconv.Atoi(strings.TrimSpace(os.Getenv("FABRIK_FLOW_DEPTH"))); err == nil {
		req.Depth = depth
	}

	cooldownKey := req.WorkflowID + ":" + req.NodeID + ":" + eventName
	if !req.Sync {
		m.mu.Lock()
		last, seen := m.cooldowns[cooldownKey]
		now := time.Now()
		if seen && now.Sub(last) < 2*time.Second {
			m.mu.Unlock()
			m.recordAudit(ctx, req.WorkflowID, req.WorkflowSlug, req.RepoPath,
				req.TriggerKind, eventName, "debounced", "cooldown active (2s)", "", req.TriggerPayload)
			return "", nil
		}
		m.cooldowns[cooldownKey] = now
		m.mu.Unlock()
	}

	if m.cfg.Launcher == nil {
		return "", fmt.Errorf("fabrik flowtrigger: no RunLauncher configured")
	}
	runID, runErr := m.cfg.Launcher(ctx, req)
	outcome := "fired"
	reason := ""
	if runErr != nil {
		outcome = "failed"
		reason = runErr.Error()
	}
	m.recordAudit(ctx, req.WorkflowID, req.WorkflowSlug, req.RepoPath,
		req.TriggerKind, eventName, outcome, reason, runID, req.TriggerPayload)
	if m.cfg.OnEmit != nil && runID != "" {
		m.cfg.OnEmit("canvas-workflow-trigger-fired", map[string]any{
			"workflow_id":   req.WorkflowID,
			"workflow_slug": req.WorkflowSlug,
			"trigger_kind":  req.TriggerKind,
			"event_name":    eventName,
			"run_id":        runID,
			"repo_path":     req.RepoPath,
		})
	}
	return runID, runErr
}

func (m *Manager) recordAudit(ctx context.Context, wfID, wfSlug, repoPath, kind, eventName,
	outcome, reason, runID string, payload map[string]any) {
	payloadJSON := "{}"
	if len(payload) > 0 {
		if b, err := json.Marshal(payload); err == nil {
			payloadJSON = string(b)
		}
	}
	//nolint:errcheck // audit writes are best-effort.
	_, _ = canvasstore.RecordTriggerEvent(ctx, canvasstore.WorkflowTriggerEvent{
		WorkflowID:   wfID,
		WorkflowSlug: wfSlug,
		RepoPath:     repoPath,
		TriggerKind:  kind,
		EventName:    eventName,
		Outcome:      outcome,
		Reason:       reason,
		RunID:        runID,
		PayloadJSON:  payloadJSON,
	})
}

func (m *Manager) emitStatus(ctx context.Context) {
	if m.cfg.OnEmit == nil {
		return
	}
	m.cfg.OnEmit("canvas-workflow-trigger-status", m.Status(ctx, m.cfg.DefaultRepo))
}

func isRepoDirty(ctx context.Context, repo string) bool {
	if strings.TrimSpace(repo) == "" {
		return false
	}
	// #nosec G204 -- fixed git binary with constant read-only flags.
	cmd := exec.CommandContext(ctx, "git", "-C", repo, "status", "--porcelain")
	iexec.HideWindow(cmd)
	out, err := cmd.Output()
	return err == nil && strings.TrimSpace(string(out)) != ""
}

func cleanRepoKey(p string) string {
	s := strings.TrimSpace(p)
	if s == "" {
		return ""
	}
	return strings.ToLower(filepath.ToSlash(filepath.Clean(s)))
}

func containsFold(list []string, target string) bool {
	for _, item := range list {
		if strings.EqualFold(strings.TrimSpace(item), strings.TrimSpace(target)) {
			return true
		}
	}
	return false
}

func cfgStr(cfg map[string]any, key string) string {
	if cfg == nil {
		return ""
	}
	s, ok := cfg[key].(string)
	if !ok {
		return ""
	}
	return strings.TrimSpace(s)
}

func cfgBoolVal(cfg map[string]any, key string) bool {
	if cfg == nil {
		return false
	}
	b, ok := cfg[key].(bool)
	if !ok {
		return false
	}
	return b
}

func cfgIntVal(cfg map[string]any, key string, fallback int) int {
	if cfg == nil {
		return fallback
	}
	switch v := cfg[key].(type) {
	case int:
		return v
	case int64:
		return int(v)
	case float64:
		return int(v)
	default:
		return fallback
	}
}

func cfgStrSlice(cfg map[string]any, key string) []string {
	if cfg == nil {
		return nil
	}
	switch v := cfg[key].(type) {
	case []string:
		return v
	case []any:
		out := make([]string, 0, len(v))
		for _, item := range v {
			if s, ok := item.(string); ok && strings.TrimSpace(s) != "" {
				out = append(out, strings.TrimSpace(s))
			}
		}
		return out
	default:
		return nil
	}
}
