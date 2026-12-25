package main

import (
	"context"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
	"github.com/ur-wesley/fabrik/gui/internal/clirunner"
	"github.com/ur-wesley/fabrik/gui/internal/codegraph"
	"github.com/ur-wesley/fabrik/gui/internal/events"
	"github.com/ur-wesley/fabrik/gui/internal/gitdiff"
	"github.com/ur-wesley/fabrik/gui/internal/issues"
	"github.com/ur-wesley/fabrik/gui/internal/memory"
	"github.com/ur-wesley/fabrik/gui/internal/providerauth"
	"github.com/ur-wesley/fabrik/gui/internal/settingsfile"
	"github.com/ur-wesley/fabrik/gui/internal/t3engine"
	"github.com/ur-wesley/fabrik/gui/internal/terminal"
	"github.com/ur-wesley/fabrik/gui/internal/workspace"
)

// coreServices holds the domain services that have no desktop-only dependencies.
// Both the Wails desktop App and the headless fabrik-server build them through newCoreServices.
type coreServices struct {
	runner       *clirunner.Runner
	terminals    *terminal.Manager
	providerAuth *providerauth.Manager

	// Wave 4 host runtime: live change watcher, loopback hostipc server and
	// the chat continuation service. Nil when startup could not provide them
	// (best-effort: the GUI still works, MCP subprocesses fall back to
	// headless CLI mode).
	changes      *changesWatcher
	host         canvasapi.HostServer
	continuation *canvasapi.ChatContinuationService
	emitCtl      canvasapi.EmitFunc
	t3           *t3engine.Backend

	Workspace *WorkspaceService
	Issues    *IssueService
	Memory    *MemoryService
	Graph     *GraphService
	Git       *GitService
	Terminal  *TerminalService
	Canvas    *CanvasService
	Chat      *ChatService
	Scheduler *SchedulerService
	Workflows *WorkflowService
	Home      *HomeService
	Files     *FilesService
	Team      *TeamService

	ProjectConfig *ProjectConfigService
	Sync          *SyncService
}

// newChatService builds the chat service.
func newChatService(ctx context.Context, hub *events.Hub) *ChatService {
	return &ChatService{ctx: ctx, emit: hub}
}

// controlPlaneEmit adapts the host EmitFunc (board/session-addressed) onto
// the GUI event hub. board_id and session_id ride inside the payload so Wails
// listeners and the remote scoper (ResBoard / ResChatSession) attribute every
// control-plane event without extra store lookups.
func controlPlaneEmit(hub *events.Hub) canvasapi.EmitFunc {
	return func(name, boardID, sessionID string, payload map[string]any) {
		if payload == nil {
			payload = map[string]any{}
		}
		if boardID != "" {
			if _, ok := payload["board_id"]; !ok {
				payload["board_id"] = boardID
			}
		}
		if sessionID != "" {
			if _, ok := payload["session_id"]; !ok {
				payload["session_id"] = sessionID
			}
		}
		hub.Emit(name, payload)
	}
}

// coreServicesOptions wires host identity and CLI chat callbacks into the loopback host IPC server.
type coreServicesOptions struct {
	HostKind  string
	ExePath   string
	CLIChat   *canvasapi.CLIChatHostDeps
	DeferHost bool
}

// newCoreServices initializes the shared Canvas runtime hooks and constructs the remote-capable services.
func newCoreServices(ctx context.Context, hub *events.Hub, appVersion string) *coreServices {
	return newCoreServicesWithOptions(ctx, hub, appVersion, coreServicesOptions{HostKind: "server"})
}

// newCoreServicesWithOptions is newCoreServices with host metadata and CLI chat handlers. DeferHost leaves the
// host IPC server unstarted so the desktop App can wire its CLI callbacks once every service exists.
func newCoreServicesWithOptions(
	ctx context.Context, hub *events.Hub, appVersion string, opts coreServicesOptions,
) *coreServices {
	canvasapi.Init()

	runner := clirunner.New()
	termMgr := terminal.NewManager(hub)
	termMgr.SetExtraEnv(canvasapi.ResolvedRTKEnv)
	authMgr := providerauth.NewManager(hub, nil)
	//nolint:errcheck // best-effort: bundled RTK staging; failures surface when RTK runs are requested.
	_, _ = canvasapi.StageBundledRTK()

	canvasapi.SetFlowSandboxEmitter(hub.Emit)
	canvasapi.SetWikiProgressEmitter(hub.Emit)

	// Wave 4 host runtime wiring (best-effort):
	// crash recovery sweeps orphaned running jobs/delegates first so restarts
	// never leave stuck spinners or fire surprise turns.
	if sum, err := canvasapi.ReconcileRuntimeOnStartup(); err != nil {
		log.Printf("debug: host: runtime reconcile on startup: %v", err)
	} else if sum.FailedJobs+sum.FailedDelegates+sum.CascadedJobs > 0 {
		log.Printf("debug: host: reconciled %d failed jobs (%d cascaded) and %d delegates on startup",
			sum.FailedJobs, sum.CascadedJobs, sum.FailedDelegates)
	}

	chat := newChatService(ctx, hub)
	chat.auth = authMgr
	var t3Backend *t3engine.Backend
	if !skipBackgroundHostRuntime() {
		t3Backend = wireT3Engine(ctx, hub, chat, termMgr)
	}

	emitCtl := controlPlaneEmit(hub)
	continuation := canvasapi.NewChatContinuationService(emitCtl, nil)
	canvasapi.SetControlPlaneHooks(emitCtl, continuation)
	canvasapi.SetPromptBridge(canvasapi.NewPromptBridge(emitCtl, 0))

	sched := &SchedulerService{emit: hub, continuation: continuation}

	watcher := newChangesWatcher(emitCtl)
	if !skipBackgroundHostRuntime() {
		watcher.Start(ctx)
		startWakeupTicker(ctx, hub)
		startMCPDaemonBestEffort(ctx, runner)
	}

	// Worktree release hook (E8): closing PTY sessions inside a worktree path
	// before `git worktree remove` releases Windows file locks.
	canvasapi.RegisterWorktreeReleaseHook(func(worktreePath string) {
		termMgr.CloseByDirPrefix(worktreePath)
	})

	// Team seed (best-effort, synchronous): idempotent built-in agents +
	// delivery squad. Synchronous so startup never races later writers on the
	// canvas write lock; failures surface when the Team screen is opened.
	if err := canvasapi.EnsureDefaultTeam(ctx); err != nil {
		log.Printf("debug: team: ensure default team: %v", err)
	}

	core := &coreServices{
		runner:       runner,
		terminals:    termMgr,
		providerAuth: authMgr,
		changes:      watcher,
		continuation: continuation,
		emitCtl:      emitCtl,
		t3:           t3Backend,
		Workspace: &WorkspaceService{
			svc:        workspace.NewService(runner),
			runner:     runner,
			appVersion: appVersion,
		},
		Issues:    &IssueService{client: issues.NewClient(runner), ctx: ctx, emit: hub},
		Memory:    &MemoryService{client: memory.NewClient(runner)},
		Graph:     &GraphService{client: codegraph.NewClient(runner)},
		Git:       &GitService{svc: gitdiff.NewService(), ctx: ctx},
		Terminal:  &TerminalService{mgr: termMgr},
		Canvas:    &CanvasService{},
		Chat:      chat,
		Scheduler: sched,
		Workflows: &WorkflowService{emit: hub},
		Home:      &HomeService{emit: hub},
		Files:     &FilesService{},
		Team:      &TeamService{ctx: ctx, emit: hub},

		ProjectConfig: &ProjectConfigService{emit: hub},
		Sync:          &SyncService{},
	}
	if !opts.DeferHost {
		core.startHostIPC(opts)
	}
	return core
}

// wireT3Engine opens the Fabrik t3 overlay store, builds the supervised t3
// engine backend from settings.toml, and attaches it to ChatService. It is
// skipped when the background host runtime is disabled (unit tests).
func wireT3Engine(
	ctx context.Context, hub *events.Hub, chat *ChatService, termMgr *terminal.Manager,
) *t3engine.Backend {
	settingsStore := settingsfile.NewStore(nil)
	chat.settingsStore = settingsStore
	engineCfg := settingsfile.DefaultUserSettings().ChatEngine
	if cfg, err := settingsStore.LoadOrInit(); err != nil {
		log.Printf("debug: t3: load chat engine settings: %v", err)
	} else {
		engineCfg = cfg.ChatEngine
	}

	var metaStore *t3engine.MetaStore
	if dataDir, err := canvasapi.GlobalDir(); err != nil {
		log.Printf("debug: t3: resolve data dir for meta store: %v", err)
	} else if meta, merr := t3engine.OpenMetaStore(filepath.Join(dataDir, "t3-meta.db")); merr != nil {
		log.Printf("debug: t3: open meta store: %v", merr)
	} else {
		metaStore = meta
	}

	supervisor := t3engine.New(t3engine.Config{
		BinaryPath: engineCfg.BinaryPath,
		BaseDir:    engineCfg.BaseDir,
		Emitter: events.Func(func(name string, data any) {
			if name == t3engine.EventEngineStatus {
				if st, ok := data.(t3engine.EngineStatus); ok {
					hub.Emit(name, chat.t3StatusInfoFromEngine(st, ""))
					return
				}
			}
			hub.Emit(name, data)
		}),
	})
	// One persistent shell subscription feeds t3-shell-changed; it attaches
	// only while T3 is up and never starts T3 itself.
	if ctx != nil {
		t3engine.NewShellWatcher(supervisor, hub).Start(ctx)
	}
	backend := t3engine.NewBackend(t3engine.BackendConfig{
		Supervisor: supervisor,
		Meta:       metaStore,
		Emitter:    chat.t3Emitter(hub),
		OnWorktreeRelease: func(worktreePath string) {
			if termMgr != nil {
				termMgr.CloseByDirPrefix(worktreePath)
			}
		},
		ResolveBoardRepo: func(boardID string) (string, error) {
			board, err := canvasapi.GetBoard(strings.TrimSpace(boardID))
			if err != nil {
				return "", err
			}
			if strings.TrimSpace(board.ProjectID) == "" {
				return "", nil
			}
			proj, err := canvasapi.GetProject(board.ProjectID)
			if err != nil {
				return "", err
			}
			if proj.RepoPath == nil {
				return "", nil
			}
			return strings.TrimSpace(*proj.RepoPath), nil
		},
	})
	chat.SetT3Backend(backend)
	if ctx != nil {
		go func(b *t3engine.Backend) {
			<-ctx.Done()
			_ = b.Close()
		}(backend)
	}
	return backend
}

// startHostIPC starts the loopback host server for core using the stored control-plane emitter.
func (c *coreServices) startHostIPC(opts coreServicesOptions) {
	if c == nil {
		return
	}
	c.host = startHostIPC(c.Scheduler, c.changes, c.emitCtl, c.continuation, opts.HostKind, opts.ExePath, opts.CLIChat)
}

// startHostIPC serves the loopback host control plane (<canvasDir>/host.json)
// with the scheduler's live controls so `fabrik mcp` subprocesses carrying a
// host-minted FABRIK_HOST_TOKEN can dispatch builds, delegates, worktrees and
// ship actions through the GUI's scheduler instead of failing headless. It is
// best-effort: any failure is logged and the host token minter stays unset,
// so agent subprocesses fall back to headless CLI mode.
func skipBackgroundHostRuntime() bool {
	if os.Getenv("FABRIK_CANVAS_FAKE") == "1" {
		return true
	}
	return testing.Testing() && os.Getenv("FABRIK_CANVAS_DIR") == ""
}

func startHostIPC(
	sched *SchedulerService,
	watcher *changesWatcher,
	emitCtl canvasapi.EmitFunc,
	continuation *canvasapi.ChatContinuationService,
	hostKind, exePath string,
	cliChat *canvasapi.CLIChatHostDeps,
) canvasapi.HostServer {
	if skipBackgroundHostRuntime() {
		return nil
	}
	canvasDir, err := canvasapi.CanvasDir()
	if err != nil {
		log.Printf("debug: host: canvas dir: %v", err)
		return nil
	}
	srv, err := canvasapi.StartHostServer(canvasDir, canvasapi.HostDispatchDeps{
		Start: func(boardID string) error {
			sched.StartBoard(boardID)
			return nil
		},
		Pause: func(boardID string, cancelActive bool) (any, error) {
			return sched.PauseBoard(boardID, cancelActive)
		},
		Resume: func(boardID string) (any, error) {
			return sched.ResumeBoard(boardID)
		},
		Cancel: func(_ string, jobID string) error {
			return sched.CancelJob(jobID)
		},
		Retry: func(boardID, runID, jobID string) (any, error) {
			if runID != "" {
				return sched.RetryRun(boardID, runID)
			}
			return sched.RetryFromJob(boardID, jobID, false)
		},
		Status: func(boardID string) (any, error) {
			return sched.GetBoardState(boardID)
		},
		OnCanvasNotify: watcher.Notify,
		Emit:           emitCtl,
		Continuation:   continuation,
		HostKind:       hostKind,
		ExePath:        exePath,
		CLIChat:        cliChat,
	})
	if err != nil {
		log.Printf("debug: host: hostipc server: %v", err)
		return nil
	}
	// Chat turns and dispatched jobs mint scoped per-session tokens through
	// hydrateHandle / the queue executor so every spawned agent process
	// carries FABRIK_HOST_TOKEN + session/turn/board ids.
	canvasapi.SetHostTokenMinter(srv.MintSession)
	return srv
}

// mcpDaemonEnsureTimeout bounds the startup handshake with the shared MCP
// daemon, so a hung or missing binary can never delay the GUI window.
const mcpDaemonEnsureTimeout = 6 * time.Second

// ensureMCPDaemon is the startup daemon handshake, swappable in tests so a unit
// test never spawns a real detached daemon.
//
//nolint:gochecknoglobals // test seam for the startup daemon handshake
var ensureMCPDaemon = canvasapi.EnsureMCPDaemon

// startMCPDaemonBestEffort makes sure the detached shared MCP daemon that
// OpenCode, Cursor, Antigravity, Gemini and mcporter connect to is running and
// current. It is asynchronous and bounded on purpose: startup never waits for
// it, and a failure only logs, because every host still falls back to its own
// stdio server. The daemon outlives the GUI by design (see shutdown).
func startMCPDaemonBestEffort(ctx context.Context, runner *clirunner.Runner) {
	if runner == nil || skipBackgroundHostRuntime() {
		return
	}
	if ctx == nil {
		ctx = context.Background()
	}
	go func() {
		daemonCtx, cancel := context.WithTimeout(ctx, mcpDaemonEnsureTimeout)
		defer cancel()
		if _, err := ensureMCPDaemon(daemonCtx, runner.ResolveBin("")); err != nil {
			log.Printf("debug: mcp: ensure shared daemon: %v", err)
		}
	}()
}

// startWakeupTicker fires due time-based issue wakeups in the background and
// fans out issue-wakeup-fired events (each carrying top-level repo_path).
func startWakeupTicker(ctx context.Context, hub *events.Hub) {
	go func() {
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				evs, err := canvasapi.ProcessDueWakeups(context.Background())
				if err != nil || len(evs) == 0 {
					continue
				}
				for _, ev := range evs {
					hub.Emit("issue-wakeup-fired", map[string]any{
						"repo_path": ev.Wakeup.RepoPath,
						"wakeup_id": ev.Wakeup.ID,
						"issue_id":  ev.Wakeup.IssueID,
						"job_id":    ev.Job.ID,
					})
				}
			}
		}
	}()
}

// remoteServiceMap returns the core services keyed by Go type name, for remote RPC dispatch.
// TerminalService is omitted when terminalEnabled is false.
func (c *coreServices) remoteServiceMap(terminalEnabled bool) map[string]any {
	m := map[string]any{
		"WorkspaceService":     c.Workspace,
		"IssueService":         c.Issues,
		"MemoryService":        c.Memory,
		"GraphService":         c.Graph,
		"GitService":           c.Git,
		"CanvasService":        c.Canvas,
		"ChatService":          c.Chat,
		"SchedulerService":     c.Scheduler,
		"WorkflowService":      c.Workflows,
		"HomeService":          c.Home,
		"FilesService":         c.Files,
		"TeamService":          c.Team,
		"ProjectConfigService": c.ProjectConfig,
		"SyncService":          c.Sync,
	}
	if terminalEnabled {
		m["TerminalService"] = c.Terminal
	}
	return m
}

// shutdown closes the host control plane and change watcher before PTY terminals.
// It deliberately leaves the detached shared MCP daemon running: OpenCode,
// Cursor, Antigravity, Gemini and mcporter keep their MCP connection when the
// GUI closes, and the next GUI start reuses that daemon (upgrading it in place
// when the binary is newer).
func (c *coreServices) shutdown() {
	if c.host != nil {
		_ = c.host.Close()
		c.host = nil
	}
	if c.t3 != nil {
		if err := c.t3.Close(); err != nil {
			log.Printf("debug: t3: close backend: %v", err)
		}
		c.t3 = nil
	}
	if c.changes != nil {
		c.changes.Stop()
		c.changes = nil
	}
	if c.terminals != nil {
		c.terminals.Shutdown()
	}
	if c.providerAuth != nil {
		c.providerAuth.Shutdown()
	}
}
