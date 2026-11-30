package main

import (
	"context"
	"os"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
	"github.com/ur-wesley/fabrik/cli/quickreach"
	"github.com/ur-wesley/fabrik/gui/internal/clirunner"
	"github.com/ur-wesley/fabrik/gui/internal/codegraph"
	"github.com/ur-wesley/fabrik/gui/internal/desktop"
	"github.com/ur-wesley/fabrik/gui/internal/events"
	"github.com/ur-wesley/fabrik/gui/internal/gitdiff"
	"github.com/ur-wesley/fabrik/gui/internal/issues"
	"github.com/ur-wesley/fabrik/gui/internal/launcher"
	"github.com/ur-wesley/fabrik/gui/internal/memory"
	"github.com/ur-wesley/fabrik/gui/internal/repopath"
	"github.com/ur-wesley/fabrik/gui/internal/terminal"
	"github.com/ur-wesley/fabrik/gui/internal/workspace"
	"github.com/wailsapp/wails/v3/pkg/application"
	wailsevents "github.com/wailsapp/wails/v3/pkg/events"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"
)

// App owns the backend lifecycle, shared runtime dependencies, and domain Wails services.
type App struct {
	ctx             context.Context
	cancel          context.CancelFunc
	emit            *events.Hub
	runner          *clirunner.Runner
	terminals       *terminal.Manager
	notifier        *desktop.Notifier
	launcher        *launcher.Manager
	quickReachStore *quickreach.Store

	Workspace  *WorkspaceService
	Issues     *IssueService
	Memory     *MemoryService
	Graph      *GraphService
	Git        *GitService
	Terminal   *TerminalService
	Desktop    *DesktopService
	Canvas     *CanvasService
	Chat       *ChatService
	Scheduler  *SchedulerService
	Workflows  *WorkflowService
	QuickReach *QuickReachService
	Home       *HomeService
	GuiState   *GuiStateService
}

// NewApp initializes the shared Canvas DB pool and constructs all domain Wails services.
func NewApp(emitter events.Emitter) *App {
	canvasapi.Init()

	ctx, cancel := context.WithCancel(context.Background())
	hub := events.NewHub(emitter)
	runner := clirunner.New()
	termMgr := terminal.NewManager(hub)
	termMgr.SetExtraEnv(canvasapi.ResolvedRTKEnv)
	//nolint:errcheck // best-effort: bundled RTK staging; failures surface when RTK runs are requested.
	_, _ = canvasapi.StageBundledRTK()
	notifier := desktop.NewNotifier(hub)
	launchMgr := launcher.NewManager(hub)
	//nolint:errcheck // best-effort: a nil store disables Quick Reach; requireStore reports it per call.
	qrStore, _ := quickreach.Open(ctx)

	canvasapi.SetFlowSandboxEmitter(hub.Emit)
	canvasapi.SetWikiProgressEmitter(hub.Emit)
	canvasapi.SetFlowNotifyHandler(func(ev canvasapi.WorkflowNotifyEvent) {
		//nolint:errcheck // best-effort: OS notification failures must not fail flow runs.
		_, _ = notifier.NotifyOS(desktop.NotificationRequest{
			ID:     "flow-" + ev.RunID + "-" + ev.NodeID,
			Title:  ev.Title,
			Body:   ev.Message,
			Silent: ev.Level != "error",
		})
	})

	a := &App{
		ctx:             ctx,
		cancel:          cancel,
		emit:            hub,
		runner:          runner,
		terminals:       termMgr,
		notifier:        notifier,
		launcher:        launchMgr,
		quickReachStore: qrStore,
		Workspace: &WorkspaceService{
			svc:        workspace.NewService(runner),
			runner:     runner,
			appVersion: GetAppVersion(),
		},
		Issues:     &IssueService{client: issues.NewClient(runner)},
		Memory:     &MemoryService{client: memory.NewClient(runner)},
		Graph:      &GraphService{client: codegraph.NewClient(runner)},
		Git:        &GitService{svc: gitdiff.NewService(), ctx: ctx},
		Terminal:   &TerminalService{mgr: termMgr},
		Desktop:    &DesktopService{notifier: notifier},
		Canvas:     &CanvasService{},
		Chat:       &ChatService{ctx: ctx, emit: hub},
		Scheduler:  &SchedulerService{emit: hub},
		Workflows:  &WorkflowService{emit: hub},
		QuickReach: &QuickReachService{ctx: ctx, store: qrStore, launcher: launchMgr, emit: hub},
		Home:       &HomeService{emit: hub},
		GuiState:   newGuiStateService(hub),
	}
	a.GuiState.StartWatcher(ctx)
	return a
}

// Services returns the domain RPC services registered with Wails v3.
func (a *App) Services() []application.Service {
	return []application.Service{
		application.NewService(a.Workspace),
		application.NewService(a.Issues),
		application.NewService(a.Memory),
		application.NewService(a.Graph),
		application.NewService(a.Git),
		application.NewService(a.Terminal),
		application.NewService(a.Desktop),
		application.NewService(a.Canvas),
		application.NewService(a.Chat),
		application.NewService(a.Scheduler),
		application.NewService(a.Workflows),
		application.NewService(a.QuickReach),
		application.NewService(a.Home),
		application.NewService(a.GuiState),
	}
}

// BindRuntime wires Wails runtime hooks (event emitter, browser opener, window/notifications) after application.New.
func (a *App) BindRuntime(
	wailsApp *application.App,
	win *application.WebviewWindow,
	ns *notifications.NotificationService,
) {
	a.bindWailsServices(wailsApp, win)
	var focusWin func()
	if win != nil {
		focusWin = func() {
			win.UnMinimise()
			win.Show()
			win.Focus()
		}
		win.OnWindowEvent(wailsevents.Common.WindowFilesDropped, func(ev *application.WindowEvent) {
			payload := buildFilesDroppedPayload(ev.Context().DroppedFiles(), ev.Context().DropTargetDetails())
			if len(payload.Files) > 0 && a.emit != nil {
				a.emit.Emit("desktop:files-dropped", payload)
			}
		})
	}
	a.notifier.AttachRuntime(ns, focusWin)
	if ns != nil {
		ns.OnNotificationResponse(a.notifier.HandleResponse)
	}
	a.ensureRTKInBackground()
}

// bindWailsServices wires dialogs, browser opener, and event emission when wailsApp exists.
func (a *App) bindWailsServices(wailsApp *application.App, win *application.WebviewWindow) {
	if wailsApp == nil {
		return
	}
	a.emit.Set(events.Func(func(name string, data any) {
		wailsApp.Event.Emit(name, data)
	}))
	a.Desktop.browserOpen = func(rawURL string) error {
		return wailsApp.Browser.OpenURL(rawURL)
	}
	a.QuickReach.browserOpen = a.Desktop.browserOpen
	a.QuickReach.pickPaths = func(kind, initialDir string) ([]string, error) {
		return promptQuickReachPaths(wailsApp, win, kind, initialDir)
	}
	a.Workspace.pickDir = func(initialDir string) (string, error) {
		return promptSinglePath(wailsApp, win, "Open Project Folder", true, initialDir)
	}
	a.Workspace.pickCLIFile = func(initialDir string) (string, error) {
		return promptSinglePath(wailsApp, win, "Locate Fabrik CLI Binary", false, initialDir)
	}
}

// promptQuickReachPaths opens a native OS multi-selection dialog for files or directories.
func promptQuickReachPaths(
	wailsApp *application.App,
	win *application.WebviewWindow,
	kind, initialDir string,
) ([]string, error) {
	dlg := wailsApp.Dialog.OpenFile()
	if kind == "dir" {
		dlg.SetTitle("Select Folder(s) for Quick Reach").
			CanChooseDirectories(true).
			CanChooseFiles(false).
			CanCreateDirectories(true)
	} else {
		dlg.SetTitle("Select File(s) or Binary for Quick Reach").
			CanChooseDirectories(false).
			CanChooseFiles(true)
	}
	if win != nil {
		dlg.AttachToWindow(win)
	}
	if initialDir != "" {
		dlg.SetDirectory(workspace.ResolveInitialDialogDir(initialDir))
	}
	selected, err := dlg.PromptForMultipleSelection()
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(selected))
	for _, p := range selected {
		if cleaned := repopath.CleanAbs(p); cleaned != "" {
			out = append(out, cleaned)
		}
	}
	return out, nil
}

// promptSinglePath opens a native OS single-selection dialog, returning "" when cancelled.
func promptSinglePath(
	wailsApp *application.App,
	win *application.WebviewWindow,
	title string,
	chooseDir bool,
	initialDir string,
) (string, error) {
	dlg := wailsApp.Dialog.OpenFile().
		SetTitle(title).
		CanChooseDirectories(chooseDir).
		CanChooseFiles(!chooseDir)
	if chooseDir {
		dlg.CanCreateDirectories(true)
	}
	if win != nil {
		dlg.AttachToWindow(win)
	}
	if initialDir != "" {
		dlg.SetDirectory(initialDir)
	}
	selected, err := dlg.PromptForSingleSelection()
	if err != nil {
		return "", err
	}
	if selected == "" {
		return "", nil
	}
	return repopath.CleanAbs(selected), nil
}

func (a *App) ensureRTKInBackground() {
	if os.Getenv("FABRIK_CANVAS_FAKE") == "1" {
		return
	}
	go func() {
		st := canvasapi.CheckRTK()
		if !st.Enabled || st.Installed {
			return
		}
		if next, err := canvasapi.InstallOrUpdateRTK(); err == nil && next.Installed && a.emit != nil {
			a.emit.Emit("rtk-status-changed", next)
		}
	}()
}

// Shutdown cleanly closes PTY terminals and stops active scheduler jobs on exit.
func (a *App) Shutdown() {
	if a.cancel != nil {
		a.cancel()
	}
	a.terminals.Shutdown()
	a.launcher.Shutdown()
	if a.quickReachStore != nil {
		//nolint:errcheck // best-effort: shutdown-time close; nothing to report to a caller.
		_ = a.quickReachStore.Close()
	}
	_ = canvasapi.SchedulerShutdown()
}

type desktopFilesDroppedPayload struct {
	Zone      string   `json:"zone"`
	GroupID   string   `json:"group_id"`
	ItemID    string   `json:"item_id"`
	Files     []string `json:"files"`
	PinToRail bool     `json:"pin_to_rail"`
}

func buildFilesDroppedPayload(rawFiles []string, details *application.DropTargetDetails) desktopFilesDroppedPayload {
	clean := make([]string, 0, len(rawFiles))
	seen := make(map[string]struct{}, len(rawFiles))
	for _, f := range rawFiles {
		trimmed := repopath.CleanAbs(f)
		if trimmed == "" {
			continue
		}
		if _, dup := seen[trimmed]; dup {
			continue
		}
		seen[trimmed] = struct{}{}
		clean = append(clean, trimmed)
	}
	out := desktopFilesDroppedPayload{Files: clean}
	if details != nil && details.Attributes != nil {
		out.Zone = details.Attributes["data-drop-zone"]
		out.GroupID = details.Attributes["data-group-id"]
		out.ItemID = details.Attributes["data-item-id"]
		out.PinToRail = details.Attributes["data-pin-to-rail"] == "true"
	}
	return out
}
