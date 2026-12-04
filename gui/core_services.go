package main

//go:generate go run ./cmd/gen-remote-pathargs

import (
	"context"
	"log"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
	"github.com/ur-wesley/fabrik/gui/internal/clirunner"
	"github.com/ur-wesley/fabrik/gui/internal/codegraph"
	"github.com/ur-wesley/fabrik/gui/internal/events"
	"github.com/ur-wesley/fabrik/gui/internal/gitdiff"
	"github.com/ur-wesley/fabrik/gui/internal/issues"
	"github.com/ur-wesley/fabrik/gui/internal/memory"
	"github.com/ur-wesley/fabrik/gui/internal/terminal"
	"github.com/ur-wesley/fabrik/gui/internal/workspace"
)

// coreServices holds the domain services that have no desktop-only dependencies.
// Both the Wails desktop App and the headless fabrik-server build them through newCoreServices.
type coreServices struct {
	runner    *clirunner.Runner
	terminals *terminal.Manager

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

	ProjectConfig *ProjectConfigService
	Sync          *SyncService
}

// newChatService builds the chat service. On startup it pauses every session that still has queued messages, so a
// restart never auto-fires them into the window the user just opened (spec R1.5). The pause is best effort: a failure
// is logged and never keeps the GUI from starting.
func newChatService(ctx context.Context, hub *events.Hub) *ChatService {
	if n, err := canvasapi.PauseQueuedSessionsOnStartup(); err != nil {
		log.Printf("debug: chat: queue pause on startup: %v", err)
	} else if n > 0 {
		log.Printf("debug: chat: paused %d session queues on startup", n)
	}
	return &ChatService{ctx: ctx, emit: hub}
}

// newCoreServices initializes the shared Canvas runtime hooks and constructs the remote-capable services.
func newCoreServices(ctx context.Context, hub *events.Hub, appVersion string) *coreServices {
	canvasapi.Init()

	runner := clirunner.New()
	termMgr := terminal.NewManager(hub)
	termMgr.SetExtraEnv(canvasapi.ResolvedRTKEnv)
	//nolint:errcheck // best-effort: bundled RTK staging; failures surface when RTK runs are requested.
	_, _ = canvasapi.StageBundledRTK()

	canvasapi.SetFlowSandboxEmitter(hub.Emit)
	canvasapi.SetWikiProgressEmitter(hub.Emit)

	return &coreServices{
		runner:    runner,
		terminals: termMgr,
		Workspace: &WorkspaceService{
			svc:        workspace.NewService(runner),
			runner:     runner,
			appVersion: appVersion,
		},
		Issues:    &IssueService{client: issues.NewClient(runner)},
		Memory:    &MemoryService{client: memory.NewClient(runner)},
		Graph:     &GraphService{client: codegraph.NewClient(runner)},
		Git:       &GitService{svc: gitdiff.NewService(), ctx: ctx},
		Terminal:  &TerminalService{mgr: termMgr},
		Canvas:    &CanvasService{},
		Chat:      newChatService(ctx, hub),
		Scheduler: &SchedulerService{emit: hub},
		Workflows: &WorkflowService{emit: hub},
		Home:      &HomeService{emit: hub},
		Files:     &FilesService{},

		ProjectConfig: &ProjectConfigService{emit: hub},
		Sync:          &SyncService{},
	}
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
		"ProjectConfigService": c.ProjectConfig,
		"SyncService":          c.Sync,
	}
	if terminalEnabled {
		m["TerminalService"] = c.Terminal
	}
	return m
}

// shutdown closes PTY terminals owned by the core services.
func (c *coreServices) shutdown() {
	if c.terminals != nil {
		c.terminals.Shutdown()
	}
}
