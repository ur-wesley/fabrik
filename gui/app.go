//go:build !headless

package main

import (
	"context"
	"errors"
	"log"
	"os"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
	"github.com/ur-wesley/fabrik/cli/quickreach"
	"github.com/ur-wesley/fabrik/gui/internal/appupdate"
	"github.com/ur-wesley/fabrik/gui/internal/desktop"
	"github.com/ur-wesley/fabrik/gui/internal/events"
	"github.com/ur-wesley/fabrik/gui/internal/launcher"
	"github.com/ur-wesley/fabrik/gui/internal/remoteserver"
	"github.com/ur-wesley/fabrik/gui/internal/repopath"
	"github.com/ur-wesley/fabrik/gui/internal/workspace"
	"github.com/wailsapp/wails/v3/pkg/application"
	wailsevents "github.com/wailsapp/wails/v3/pkg/events"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"
)

// App owns the backend lifecycle, shared runtime dependencies, and domain Wails services.
type App struct {
	ctx             context.Context
	cancel          context.CancelFunc
	emit            *events.Hub // engine events; fans out through fan
	ui              *events.Hub // frontend (Wails event bus)
	fan             *events.Multi
	core            *coreServices
	notifier        *desktop.Notifier
	launcher        *launcher.Manager
	quickReachStore *quickreach.Store
	runtimeAttached atomic.Bool
	// engineRelease releases the engine lock taken by acquireEngine. Nil when
	// the lock was not taken (conflict, or fail-open on a lock file error).
	engineRelease func()
	// engineConflict is the engine holder when acquireEngine was refused.
	engineConflict *remoteserver.LockInfo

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
	Ideas      *IdeasService
	// ideasRunner owns the background Ideas AI loop while this GUI owns the engine.
	ideasRunner   *canvasapi.IdeasRunner
	Home          *HomeService
	GuiState      *GuiStateService
	Environments  *EnvironmentService
	Share         *ShareService
	Files         *FilesService
	ProjectConfig *ProjectConfigService
	Sync          *SyncService
	Team          *TeamService
	// PortForward owns remote port forwards; it is local-only and never part of the remote service map.
	PortForward *PortForwardService
	// deepLinks holds fabrik:// links until the frontend is ready and shows the main window for each.
	deepLinks *deepLinkQueue
	// openChats holds CLI open-chat requests until the frontend is ready and shows the main window for focus requests.
	openChats *openChatQueue
	// backgroundMode keeps the app silent in the tray after a --background/--hidden launch until the window is shown.
	backgroundMode atomic.Bool
	// eventSink, when set, receives frontend events instead of the Wails event
	// bus (the embed server routes them to its own gate hub).
	eventSink events.Emitter
	// pendingFocus remembers a show request that arrived before BindRuntime wired the window.
	pendingFocus atomic.Bool
	// windowHide and windowVisible are wired by BindRuntime for CLI window control.
	windowHide    func()
	windowVisible func() bool
	// cliChatWG tracks CLI-started chat turns and title jobs so tests can wait for them before teardown.
	cliChatWG sync.WaitGroup
}

// NewApp initializes the shared Canvas DB pool and constructs all domain Wails services.
func NewApp(emitter events.Emitter) *App {
	ctx, cancel := context.WithCancel(context.Background())
	ui := events.NewHub(emitter)
	// Engine events fan out to the router (which decides what the frontend sees).
	fan := events.NewMulti()
	hub := events.NewHub(fan)
	exePath := guiExePath()
	core := newCoreServicesWithOptions(ctx, hub, GetAppVersion(), coreServicesOptions{
		HostKind:  "gui",
		ExePath:   exePath,
		DeferHost: true,
	})
	notifier := desktop.NewNotifier(hub)
	launchMgr := launcher.NewManager(hub)
	//nolint:errcheck // best-effort: a nil store disables Quick Reach; requireStore reports it per call.
	qrStore, _ := quickreach.Open(ctx)

	notifyOS := func(req desktop.NotificationRequest) {
		//nolint:errcheck // best-effort: OS notification failures must not fail flow runs.
		_, _ = notifier.NotifyOS(req)
	}
	envs := newAppEnvironmentService(ui, notifyOS, GetAppVersion())
	links := newDeepLinkQueue()
	openChats := newOpenChatQueue()
	envs.deepLinks = links
	fan.Add(&envRouter{active: envs.Active, ui: ui, notify: notifyOS})

	a := &App{
		ctx:             ctx,
		cancel:          cancel,
		emit:            hub,
		ui:              ui,
		fan:             fan,
		Environments:    envs,
		deepLinks:       links,
		openChats:       openChats,
		core:            core,
		notifier:        notifier,
		launcher:        launchMgr,
		quickReachStore: qrStore,
		Workspace:       core.Workspace,
		Issues:          core.Issues,
		Memory:          core.Memory,
		Graph:           core.Graph,
		Git:             core.Git,
		Terminal:        core.Terminal,
		Desktop:         newDesktopService(notifier, GetAppVersion(), ui),
		Canvas:          core.Canvas,
		Chat:            core.Chat,
		Scheduler:       core.Scheduler,
		Workflows:       core.Workflows,
		QuickReach:      &QuickReachService{ctx: ctx, store: qrStore, launcher: launchMgr, emit: hub},
		Ideas:           &IdeasService{ctx: ctx, emit: ui},
		Home:            core.Home,
		Files:           core.Files,
		ProjectConfig:   core.ProjectConfig,
		Sync:            core.Sync,
		Team:            core.Team,
		GuiState:        newGuiStateService(hub),
	}
	a.Desktop.openChats = openChats
	a.PortForward = newPortForwardService(envs, a.Desktop, ui)
	envs.setOnEnvTeardown(a.PortForward.stopEnv)
	a.Desktop.updateCLI = a.Workspace.updateManagedCLI
	a.Share = newShareService(shareDeps{
		ctx:            ctx,
		core:           core,
		fan:            fan,
		appVersion:     GetAppVersion(),
		dir:            appServerDir(),
		ui:             ui,
		engineConflict: func() *remoteserver.LockInfo { return a.engineConflict },
	})
	canvasapi.SetFlowNotifyHandler(func(ev canvasapi.WorkflowNotifyEvent) {
		if a.runtimeAttached.Load() {
			hub.Emit(CanvasEventFlowNotify, ev)
			return
		}
		// Headless fallback when no frontend runtime is mounted.
		//nolint:errcheck // best-effort: OS notification failures must not fail flow runs.
		_, _ = notifier.NotifyOS(desktop.NotificationRequest{
			ID:       "flow-" + ev.RunID + "-" + ev.NodeID,
			Title:    ev.Title,
			Subtitle: "Flows",
			Body:     ev.Message,
			ThreadID: ev.RunID,
			Screen:   "flows",
			Source:   "flow",
			RepoPath: ev.RepoPath,
			RunID:    ev.RunID,
			Silent:   ev.Level != "error",
		})
	})
	a.GuiState.StartWatcher(ctx)
	if os.Getenv("FABRIK_CANVAS_FAKE") != "1" {
		envs.start()
	}
	core.startHostIPC(coreServicesOptions{
		HostKind: "gui",
		ExePath:  exePath,
		CLIChat:  a.cliChatHostDeps(),
	})
	return a
}

// guiExePath resolves the desktop GUI executable recorded in the host descriptor.
func guiExePath() string {
	if appImage := strings.TrimSpace(os.Getenv("APPIMAGE")); appImage != "" {
		return appImage
	}
	if exe, err := os.Executable(); err == nil {
		return exe
	}
	return ""
}

// appServerDir is the remote server state directory. It logs and returns ""
// when the global data dir cannot be resolved; share actions then report an error.
func appServerDir() string {
	dir, err := serverDir()
	if err != nil {
		log.Printf("share: %v", err)
		return ""
	}
	return dir
}

// startEngine runs the side effects that only the engine owner may perform:
// orphan recovery and flow triggers. main calls it only after acquireEngine succeeds.
func (a *App) startEngine() {
	//nolint:errcheck // best-effort: orphan recovery at startup; failures surface when jobs are listed.
	_, _ = a.Scheduler.RecoverOrphans()
	if os.Getenv("FABRIK_CANVAS_FAKE") != "1" {
		//nolint:errcheck // best-effort: flow trigger runtime failure must not block desktop startup.
		_ = canvasapi.CanvasStartFlowTriggerManager(a.ctx, "gui", 0)
	}
	a.startIdeasRunner()
}

// startIdeasRunner starts the background ideas AI loop next to the other engine-owned work.
func (a *App) startIdeasRunner() {
	if skipBackgroundHostRuntime() || a.ideasRunner != nil {
		return
	}
	r := canvasapi.NewIdeasRunner(canvasapi.IdeasRunnerDeps{OnChanged: a.emitIdeasChanged})
	a.ideasRunner = r
	canvasapi.SetIdeasRunner(r)
	r.Start(a.ctx)
}

// stopIdeasRunner cancels a running ideas call and waits for the loop to end.
func (a *App) stopIdeasRunner() {
	r := a.ideasRunner
	a.ideasRunner = nil
	canvasapi.SetIdeasRunner(nil)
	if r != nil {
		r.Stop()
	}
}

// emitIdeasChanged sends ideas:changed through the UI hub only, never the shared hub.
func (a *App) emitIdeasChanged() {
	if a.Ideas != nil {
		a.Ideas.emitChanged()
	}
}

// acquireEngine takes the engine lock for this GUI. It returns false when another
// Fabrik engine holds the lock, and stores the holder in engineConflict.
func (a *App) acquireEngine(dir string) bool {
	release, conflict := acquireGUIEngine(dir)
	if conflict != nil {
		a.engineConflict = conflict
		return false
	}
	a.engineRelease = release
	return true
}

// acquireGUIEngine takes the engine lock in dir as "gui". It returns the holder
// when the lock is busy. Any other lock error is logged and treated as acquired
// (release nil), so a broken lock file never blocks the GUI.
func acquireGUIEngine(dir string) (release func(), conflict *remoteserver.LockInfo) {
	rel, holder, err := remoteserver.AcquireEngineLock(dir, "gui")
	if err == nil {
		return rel, nil
	}
	if errors.Is(err, remoteserver.ErrEngineLocked) {
		return nil, &holder
	}
	log.Printf("engine lock: %v (continuing without the lock)", err)
	return nil, nil
}

// Services returns the domain RPC services registered with Wails v3.
func (a *App) Services() []application.Service {
	return append([]application.Service{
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
		application.NewService(a.Ideas),
		application.NewService(a.Home),
		application.NewService(a.GuiState),
		application.NewService(a.Environments),
		application.NewService(a.PortForward),
		application.NewService(a.Share),
		application.NewService(a.Files),
		application.NewService(a.ProjectConfig),
		application.NewService(a.Sync),
		application.NewService(a.Team),
	}, a.chatGateServices()...)
}

// BindRuntime wires Wails runtime hooks (event emitter, browser opener, window/notifications/dock badge) after application.New.
func (a *App) BindRuntime(
	wailsApp *application.App,
	win *application.WebviewWindow,
	ns *notifications.NotificationService,
	dockSvc desktop.DockBadgeService,
	appIconPNG []byte,
) {
	a.bindWailsServices(wailsApp, win)
	if wailsApp != nil {
		a.Desktop.quit = wailsApp.Quit
		a.confirmAppUpdateStartup()
	}
	var focusWin func()
	if win != nil {
		a.Desktop.setWindowFocused(win.IsFocused())
		win.OnWindowEvent(wailsevents.Common.WindowFocus, func(_ *application.WindowEvent) {
			a.applyWindowFocus(true)
		})
		// Wails maps WM_KILLFOCUS to WindowLostFocus. On Windows that fires whenever
		// focus moves to the WebView2 child HWND while the window stays foreground.
		win.OnWindowEvent(wailsevents.Common.WindowLostFocus, func(_ *application.WindowEvent) {
			a.handleWindowLostFocus(win.IsFocused)
		})
		win.OnWindowEvent(wailsevents.Common.WindowMinimise, func(_ *application.WindowEvent) {
			a.applyWindowFocus(false)
		})
		win.OnWindowEvent(wailsevents.Common.WindowHide, func(_ *application.WindowEvent) {
			a.applyWindowFocus(false)
		})
		win.OnWindowEvent(wailsevents.Common.WindowRestore, func(_ *application.WindowEvent) {
			a.applyWindowFocus(win.IsFocused())
		})
		win.OnWindowEvent(wailsevents.Common.WindowUnMinimise, func(_ *application.WindowEvent) {
			a.applyWindowFocus(win.IsFocused())
		})
		win.OnWindowEvent(wailsevents.Common.WindowShow, func(_ *application.WindowEvent) {
			a.applyWindowFocus(win.IsFocused())
		})

		focusWin = func() {
			win.UnMinimise()
			win.Show()
			win.Focus()
		}
		a.windowHide = func() { win.Hide() }
		a.windowVisible = win.IsVisible
		// Pair requests bring this window forward, even when it is hidden in the tray.
		a.Share.setFocusWindow(focusWin)
		if a.deepLinks != nil {
			a.deepLinks.setFocus(focusWin)
		}
		if a.openChats != nil {
			a.openChats.setFocus(focusWin)
		}
		a.applyPendingFocus(focusWin)
		win.OnWindowEvent(wailsevents.Common.WindowFilesDropped, func(ev *application.WindowEvent) {
			payload := buildFilesDroppedPayload(ev.Context().DroppedFiles(), ev.Context().DropTargetDetails())
			if len(payload.Files) > 0 && a.emit != nil {
				a.emit.Emit("desktop:files-dropped", payload)
			}
		})
	}
	a.notifier.AttachRuntime(ns, dockSvc, focusWin, desktop.DefaultAppName, appIconPNG)
	a.runtimeAttached.Store(wailsApp != nil)
	if ns != nil {
		ns.OnNotificationResponse(a.notifier.HandleResponse)
	}
	a.syncNotificationBadgeInBackground()
	a.ensureRTKInBackground()
}

// applyWindowFocus updates DesktopService focus state, emits on transitions, and
// reconciles the OS notification badge when the window regains focus.
func (a *App) applyWindowFocus(focused bool) {
	if a == nil || a.Desktop == nil {
		return
	}
	if !a.Desktop.setWindowFocused(focused) {
		return
	}
	if a.emit != nil {
		a.emit.Emit(EventNameWindowFocusChanged, map[string]bool{"focused": focused})
	}
	if focused {
		a.syncNotificationBadgeInBackground()
	}
}

// handleWindowLostFocus resolves lost-focus against the window's real foreground
// state so a WM_KILLFOCUS into the WebView2 child HWND does not blur the app.
func (a *App) handleWindowLostFocus(isFocused func() bool) {
	if isFocused == nil {
		a.applyWindowFocus(false)
		return
	}
	a.applyWindowFocus(isFocused())
}

// syncNotificationBadgeInBackground mirrors the persisted unread count onto the OS badge at startup
// without blocking the first window paint.
func (a *App) syncNotificationBadgeInBackground() {
	notifier := a.notifier
	if notifier == nil {
		return
	}
	go func() {
		count, err := canvasapi.CountUnreadNotifications()
		if err != nil {
			return
		}
		notifier.SyncBadgeCount(count)
	}()
}

// confirmAppUpdateStartup promotes a just-applied GUI update and cleans staging.
// It is best-effort: failures are logged and never block startup.
func (a *App) confirmAppUpdateStartup() {
	if err := appupdate.ConfirmStartup(GetAppVersion(), appupdate.Options{}); err != nil {
		log.Printf("app update: startup confirmation: %v", err)
	}
}

// uiEventSink returns the emitter frontend events go to: the embed gate sink
// when set, otherwise the Wails event bus.
func (a *App) uiEventSink(wailsApp *application.App) events.Emitter {
	if a != nil && a.eventSink != nil {
		return a.eventSink
	}
	return events.Func(func(name string, data any) {
		if wailsApp != nil {
			wailsApp.Event.Emit(name, data)
		}
	})
}

// bindWailsServices wires dialogs, browser opener, and event emission when wailsApp exists.
func (a *App) bindWailsServices(wailsApp *application.App, win *application.WebviewWindow) {
	if wailsApp == nil {
		return
	}
	a.ui.Set(a.uiEventSink(wailsApp))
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
	a.Ideas.pickDir = func() (string, error) {
		return promptSinglePath(wailsApp, win, "Export Ideas", true, "")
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

// Shutdown cleanly closes PTY terminals, notification workers, and active scheduler jobs on exit.
func (a *App) Shutdown() {
	if a.cancel != nil {
		a.cancel()
	}
	a.stopIdeasRunner()
	a.notifier.Shutdown()
	if a.PortForward != nil {
		a.PortForward.shutdown()
	}
	a.Environments.shutdown()
	if a.Share != nil {
		a.Share.shutdown()
	}
	a.core.shutdown()
	a.launcher.Shutdown()
	if a.quickReachStore != nil {
		//nolint:errcheck // best-effort: shutdown-time close; nothing to report to a caller.
		_ = a.quickReachStore.Close()
	}
	canvasapi.CanvasStopFlowTriggerManager()
	_ = canvasapi.Shutdown()
	if a.engineRelease != nil {
		a.engineRelease()
	}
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
		trimmedSpace := strings.TrimSpace(f)
		if trimmedSpace == "" {
			continue
		}
		lower := strings.ToLower(trimmedSpace)
		var key, out string
		if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") || strings.HasPrefix(lower, "mailto:") {
			out = trimmedSpace
			key = out
		} else {
			cleaned := repopath.CleanAbs(f)
			if cleaned == "" {
				continue
			}
			out = cleaned
			key = cleaned
		}
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		clean = append(clean, out)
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
