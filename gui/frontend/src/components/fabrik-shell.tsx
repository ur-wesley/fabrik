import { Outlet } from '@tanstack/solid-router';
import { localOnly } from '../lib/local-only';
import {
  Suspense,
  Show,
  createSignal,
  lazy,
  onCleanup,
  onMount,
  splitProps,
  type JSX,
  type ParentProps,
} from 'solid-js';
import { useDropActions } from '../app/use-drop-actions';
import { useEmbedBridge } from '../app/use-embed-bridge';
import { useT3ChatHost, PersistentT3ChatHost } from '../app/use-t3-chat-host';
import { useShellActions } from '../app/use-shell-actions';
import { useShellBoardSync } from '../app/use-shell-board-sync';
import { useShellPaletteData } from '../app/use-shell-palette-data';
import { useAppContext } from '../context/app-context';
import { MainLayoutPropsProvider } from '../context/main-layout-props';
import { EnvironmentOverlays } from '../features/environments/environment-overlays';
import { ideasWriting } from '../stores/ideas-focus';
import {
  ActiveEnvUncertainBanner,
  EnvStatusBanner,
} from '../features/environments/env-status-banner';
import { AppUpdateBanner } from '../features/app-update/app-update-banner';
import { AppUpdateInstallDialog } from '../features/app-update/app-update-install-dialog';
import { CliStatusBanner } from '../features/workspace/cli-status-banner';
import { FooterBar } from '../features/workspace/footer-bar';
import { HeaderBar } from '../features/workspace/header-bar';
import { ProjectPicker } from '../features/workspace/project-picker';
import { ProjectSetupBanner } from '../features/workspace/project-setup-banner';
import { ProjectTabs } from '../features/workspace/project-tabs';
import { isWailsRuntime } from '../lib/api';
import { repoDisplayName } from '../lib/canvas-project';
import { PointerFileDragOverlay } from '../lib/launcher';
import { cn } from '../lib/utils';
import { useCliStatusStore } from '../stores/cli-status-store';
import { useAppUpdatesStore } from '../stores/app-updates-store';
import { createDropStore } from '../stores/drop-store';
import { createGraphStore } from '../stores/graph-store';
import { useNotificationPrefs } from '../stores/notification-prefs';
import { createQueueStore } from '../stores/queue-store';
import { useRuntimeErrorStore } from '../stores/runtime-error-store';
import { useTerminalStore } from '../stores/terminal-store';
import { useWorkbenchStore } from '../stores/workbench-prefs';
import { DropScratchpadDrawer } from './drop-scratchpad/drop-scratchpad-drawer';
import { FabrikShellOverlays } from './fabrik-shell-palette';
import { RightWorkbenchSidebar } from './right-sidebar/right-workbench-sidebar';
import { RuntimeErrorsDialog } from './runtime-errors-dialog';
import { T3ChatWorkspace } from '../features/t3-chat/t3-chat-workspace';
import { T3ChatDefaultHint } from '../features/t3-chat/t3-chat-default-hint';
import { isT3ChatActive } from '../lib/t3-chat/settings';
import { ScopedErrorBoundary } from './scoped-error-boundary';

// Heavy overlays/docks are fetched only when they are actually opened, keeping
// `@pierre/diffs`, `shiki`, `unpdf`/`pdfjs`, and `ghostty-web` out of the initial chunk.
const LazyFileViewerPanel = lazy(() =>
  import('./file-viewer/file-viewer-dialog').then((m) => ({ default: m.FileViewerPanel })),
);
const LazyDiffReviewPanel = lazy(() =>
  import('./diff-inspector/diff-fullscreen-dialog').then((m) => ({ default: m.DiffReviewPanel })),
);
const LazyTerminalDock = lazy(() =>
  import('../features/terminal/terminal-dock').then((m) => ({ default: m.TerminalDock })),
);
const LazyCreateIssuePanel = lazy(() =>
  import('./issues/create-issue-modal').then((m) => ({ default: m.CreateIssuePanel })),
);

interface ChromeGateProps extends ParentProps {
  readonly hidden: boolean;
}

/**
 * Keeps chrome mounted (terminals, chats) while writing mode takes it out of sight and tab order.
 * `contents` keeps the wrapper out of the normal layout.
 */
function ChromeGate(props: ChromeGateProps): JSX.Element {
  const [local] = splitProps(props, ['hidden']);
  return (
    <div
      class={local.hidden ? 'hidden' : 'contents'}
      hidden={local.hidden}
      aria-hidden={local.hidden ? 'true' : undefined}
      inert={local.hidden ? true : undefined}
    >
      {props.children}
    </div>
  );
}

function t3ChatActive(): boolean {
  return isT3ChatActive();
}

export function FabrikShell(): JSX.Element {
  const [state, actions] = useAppContext();
  const notificationStore = useNotificationPrefs();
  const terminalStore = useTerminalStore();
  const cliStatusStore = useCliStatusStore();
  const appUpdatesStore = useAppUpdatesStore();
  const embedBridge = useEmbedBridge();
  useT3ChatHost();
  const t3ChatVisible = (): boolean => t3ChatActive() && state.screen === 'chats';

  onMount(() => {
    // App-update checks run on the store's own single schedule (10 s after start, then every 6 h).
    onCleanup(appUpdatesStore.startAutoCheck());
    const createIssueController = new AbortController();
    window.addEventListener('fabrik:create-issue', () => setCreateIssueOpen(true), {
      signal: createIssueController.signal,
    });
    onCleanup(() => createIssueController.abort());
    if (isWailsRuntime()) {
      void cliStatusStore.loadAppVersion();
    }
  });
  const [createIssueOpen, setCreateIssueOpen] = createSignal(false);
  const [createMemoryOpen, setCreateMemoryOpen] = createSignal(false);

  const openWorkbenchDiff = (): void => {
    const job = workbenchStore.liveJob();
    const hasJob = job.jobId !== null;
    actions.openDiffReview?.({
      title:
        hasJob && job.jobTitle !== ''
          ? `Diff Review · ${job.jobTitle}`
          : 'Working Tree Diff Review',
      diff: job.jobDiff,
      repoPath: state.currentRepo ?? undefined,
      defaultScope: hasJob ? 'job' : 'working',
      hasJob,
    });
  };

  const dropStore = createDropStore(false);
  const queueStore = createQueueStore();
  const graphStore = createGraphStore();
  const workbenchStore = useWorkbenchStore();
  const runtimeErrorStore = useRuntimeErrorStore();

  const boardSync = useShellBoardSync({
    state,
    actions,
    dropStore,
    queueStore,
    graphStore,
    workbenchStore,
  });

  const dropActions = useDropActions({
    actions,
    dropStore,
    graphStore,
    activeBoardId: boardSync.activeBoardId,
    setActiveBoardId: boardSync.setActiveBoardId,
    activeProjectId: boardSync.activeProjectId,
  });

  const paletteData = useShellPaletteData({
    state,
    activeBoardId: boardSync.activeBoardId,
    activeProjectId: boardSync.activeProjectId,
    activeProvider: boardSync.activeProvider,
    issues: boardSync.issues,
    scopedDropItems: dropActions.scopedDropItems,
    graphStore,
    queueStore,
  });

  const shellActions = useShellActions({
    state,
    actions,
    activeBoardId: boardSync.activeBoardId,
    graphStore,
    queueStore,
    setActiveProvider: boardSync.setActiveProvider,
    refreshProviders: boardSync.refreshProviders,
  });

  return (
    <MainLayoutPropsProvider
      activeBoardId={boardSync.activeBoardId}
      activeProjectId={boardSync.activeProjectId}
      createMemoryOpen={createMemoryOpen}
      setCreateMemoryOpen={setCreateMemoryOpen}
      currentRepo={() => state.currentRepo}
      canvas={() => state.canvas}
      fallbackScreen={() => state.screen}
    >
      <div class="h-dvh w-screen flex flex-col overflow-hidden bg-base text-fg text-body">
        <ChromeGate hidden={ideasWriting()}>
          <Show when={boardSync.showMock()}>
            <div
              role="status"
              class="flex items-center justify-center gap-2 px-4 py-1.5 text-body font-medium bg-warning-bg text-warning border-b border-line shrink-0"
            >
              <span class="i-mdi-flask-outline size-3.5" aria-hidden="true" />
              <span>Mock data — run under Wails for live data</span>
            </div>
          </Show>
          <Show when={embedBridge.notice()}>
            {(message) => (
              <div
                role="status"
                class="flex shrink-0 items-center gap-2 border-b border-line bg-panel px-4 py-1 text-meta text-fg"
              >
                <span
                  class="i-mdi-link-variant-off size-3.5 shrink-0 text-muted"
                  aria-hidden="true"
                />
                <span class="min-w-0 flex-1 truncate">{message()}</span>
                {/* guard-allow raw-button: compact dismiss affordance inside the thin embed notice bar */}
                <button
                  type="button"
                  class="inline-flex size-5 shrink-0 items-center justify-center rounded-control text-muted hover:bg-base hover:text-fg"
                  aria-label="Dismiss notice"
                  onClick={embedBridge.dismissNotice}
                >
                  <span class="i-mdi-close size-3.5" aria-hidden="true" />
                </button>
              </div>
            )}
          </Show>
          <T3ChatDefaultHint />
        </ChromeGate>
        <ChromeGate hidden={ideasWriting()}>
          <ScopedErrorBoundary scope="chrome:header" title="Header error" variant="compact">
            <HeaderBar badges={paletteData.badges()} />
          </ScopedErrorBoundary>
        </ChromeGate>
        <ChromeGate hidden={ideasWriting()}>
          <ScopedErrorBoundary
            scope="chrome:project-tabs"
            title="Project tabs error"
            variant="compact"
          >
            <ProjectTabs
              activeQueueByRepo={paletteData.activeQueueByRepo()}
              activeFlowsByRepo={paletteData.activeFlowsByRepo()}
              activeChatsByRepo={paletteData.activeChatsByRepo()}
            />
          </ScopedErrorBoundary>
        </ChromeGate>
        <ChromeGate hidden={ideasWriting()}>
          <ScopedErrorBoundary scope="chrome:banners" title="Banner error" variant="compact">
            <ActiveEnvUncertainBanner />
            <EnvStatusBanner />
            <EnvironmentOverlays />
            <AppUpdateBanner />
            <CliStatusBanner />
            <ProjectSetupBanner />
            <AppUpdateInstallDialog />
          </ScopedErrorBoundary>
        </ChromeGate>

        <main
          class={cn(
            'flex min-h-0 overflow-hidden',
            paletteData.terminalMaximized() && !ideasWriting() ? 'hidden' : 'flex-1',
          )}
        >
          <ChromeGate hidden={ideasWriting()}>
            <ScopedErrorBoundary
              scope="panel:drop-drawer"
              title="Drop scratchpad failed to render"
              variant="panel"
              onDismiss={() => actions.setDropDrawerOpen(false)}
            >
              <DropScratchpadDrawer
                items={dropActions.drawerItems()}
                open={state.dropDrawerOpen}
                onOpenChange={actions.setDropDrawerOpen}
                isSorting={dropActions.sorting()}
                activeProjectId={boardSync.activeProjectId()}
                activeProjectLabel={repoDisplayName(state.currentRepo)}
                repoPath={state.currentRepo}
                onOpenInTerminal={(opts) => {
                  const targetDir = opts.cwd || state.currentRepo || '';
                  void terminalStore.openDock(targetDir || null).then(() =>
                    terminalStore.createTab(targetDir, {
                      title: opts.title,
                      command: opts.command,
                    }),
                  );
                }}
                onOpenInViewer={(fileRef) => void actions.openEntity({ kind: 'file', id: fileRef })}
                onCreate={dropActions.handleCreateDrop}
                onUpdate={dropActions.handleUpdateDrop}
                onDelete={dropActions.handleDeleteDrop}
                onRestore={dropActions.handleRestoreDrop}
                onDropItems={dropActions.handleDropItems}
                onSelectDrop={dropActions.handleSelectDrop}
                onAutoSort={dropActions.handleAutoSort}
                onPromoteToRoot={dropActions.handlePromoteToRoot}
                onClearAll={dropActions.handleClearAllDrops}
              />
            </ScopedErrorBoundary>
          </ChromeGate>
          <div class="relative flex min-h-0 flex-1 overflow-hidden">
            <div
              class={cn('flex min-h-0 flex-1 overflow-hidden', t3ChatVisible() && 'hidden')}
              aria-hidden={t3ChatVisible() ? 'true' : undefined}
              inert={t3ChatVisible() ? true : undefined}
              data-testid="classic-screen-region"
            >
              <Outlet />
            </div>
            <PersistentT3ChatHost active={t3ChatActive()} visible={t3ChatVisible()}>
              <T3ChatWorkspace active={t3ChatVisible() && !ideasWriting()} />
            </PersistentT3ChatHost>
          </div>
          <ChromeGate hidden={ideasWriting()}>
            <ScopedErrorBoundary
              scope="panel:create-issue"
              title="Create issue panel failed"
              variant="panel"
              onDismiss={() => setCreateIssueOpen(false)}
            >
              <Show when={createIssueOpen()}>
                <Suspense>
                  <LazyCreateIssuePanel
                    open={createIssueOpen()}
                    onOpenChange={setCreateIssueOpen}
                    onSubmit={shellActions.handleCreateIssue}
                    issues={boardSync.issues()}
                  />
                </Suspense>
              </Show>
            </ScopedErrorBoundary>
            <ScopedErrorBoundary
              scope="panel:file-viewer"
              title="File viewer failed"
              variant="panel"
              onDismiss={actions.closeFileViewer}
            >
              <Show
                when={
                  (state.fileViewerRef ?? null) !== null ||
                  (state.artifactViewerTarget ?? null) !== null
                }
              >
                <Suspense>
                  <LazyFileViewerPanel
                    fileRef={state.fileViewerRef}
                    artifactTarget={state.artifactViewerTarget}
                    repoPath={state.currentRepo}
                    onClose={actions.closeFileViewer}
                    onRevealInExplorer={localOnly((ref: string) =>
                      actions.revealFileInExplorer(ref),
                    )}
                    onOpenInEditor={localOnly((ref: string) =>
                      actions.openFileInExternalEditor(ref),
                    )}
                  />
                </Suspense>
              </Show>
            </ScopedErrorBoundary>
            <ScopedErrorBoundary
              scope="panel:diff-review"
              title="Diff review failed"
              variant="panel"
              onDismiss={() => actions.closeDiffReview?.()}
            >
              <Show when={(state.diffReview ?? null) !== null}>
                <Suspense>
                  <LazyDiffReviewPanel
                    open={(state.diffReview ?? null) !== null}
                    onOpenChange={(open) => {
                      if (!open) {
                        actions.closeDiffReview?.();
                      }
                    }}
                    title={state.diffReview?.title}
                    diff={state.diffReview?.diff ?? ''}
                    repoPath={state.diffReview?.repoPath ?? state.currentRepo ?? undefined}
                    defaultScope={state.diffReview?.defaultScope}
                    hasJob={state.diffReview?.hasJob}
                    onOpenFile={(ref) => void actions.openEntity({ kind: 'file', id: ref })}
                    onRevealInExplorer={localOnly(
                      (ref: string) => void actions.revealFileInExplorer(ref),
                    )}
                    onOpenInEditor={localOnly(
                      (ref: string) => void actions.openFileInExternalEditor(ref),
                    )}
                  />
                </Suspense>
              </Show>
            </ScopedErrorBoundary>
          </ChromeGate>
          <ChromeGate hidden={ideasWriting()}>
            <ScopedErrorBoundary
              scope="panel:right-sidebar"
              title="Right workbench sidebar failed"
              variant="panel"
              onDismiss={() => workbenchStore.minimizeForScreen(state.screen)}
            >
              <RightWorkbenchSidebar
                screen={state.screen}
                repoPath={state.currentRepo}
                onOpenFile={(ref) => void actions.openEntity({ kind: 'file', id: ref })}
                onRevealInExplorer={localOnly(
                  (ref: string) => void actions.revealFileInExplorer(ref),
                )}
                onOpenInEditor={localOnly(
                  (ref: string) => void actions.openFileInExternalEditor(ref),
                )}
                onToggleFullscreenDiff={openWorkbenchDiff}
              />
            </ScopedErrorBoundary>
          </ChromeGate>
        </main>

        <ChromeGate hidden={ideasWriting()}>
          <ScopedErrorBoundary
            scope="panel:terminal-dock"
            title="Terminal dock failed"
            variant="compact"
            onDismiss={() => terminalStore.closeDock()}
          >
            <Show
              when={
                terminalStore.dock().open &&
                (terminalStore.dock().placement ?? 'bottom') === 'bottom'
              }
            >
              <Suspense>
                <LazyTerminalDock
                  repoPath={state.currentRepo}
                  screen={state.screen}
                  onOpenFile={(ref) => void actions.openEntity({ kind: 'file', id: ref })}
                />
              </Suspense>
            </Show>
          </ScopedErrorBoundary>

          <ScopedErrorBoundary scope="chrome:footer" title="Footer bar error" variant="compact">
            <FooterBar
              activeJobLabel={paletteData.activeJobLabel()}
              activeJobElapsed={paletteData.activeJobElapsed()}
              parallelCount={paletteData.parallelCount()}
              onCancelJob={
                paletteData.activeJob() === null ? undefined : shellActions.handleCancelJob
              }
              issueCount={paletteData.tasksCount()}
              repoPath={state.currentRepo ?? ''}
            />
          </ScopedErrorBoundary>
        </ChromeGate>
        <ScopedErrorBoundary
          scope="overlay:project-picker"
          title="Project picker failed"
          variant="compact"
          onDismiss={() => actions.setPicker(false)}
        >
          <ProjectPicker />
        </ScopedErrorBoundary>
        <ScopedErrorBoundary
          scope="overlay:runtime-errors"
          title="Runtime errors dialog failed"
          variant="compact"
          onDismiss={() => runtimeErrorStore.setInspectorOpen(false)}
        >
          <RuntimeErrorsDialog />
        </ScopedErrorBoundary>

        <FabrikShellOverlays
          state={state}
          actions={actions}
          activeBoardId={boardSync.activeBoardId}
          setActiveBoardId={boardSync.setActiveBoardId}
          providers={boardSync.providers}
          activeProvider={boardSync.activeProvider}
          queuePaused={boardSync.queuePausedForBoard(boardSync.activeBoardId())}
          onOpenReviewDiff={openWorkbenchDiff}
          nodes={paletteData.paletteNodes()}
          issues={paletteData.paletteIssues()}
          threads={paletteData.paletteThreads()}
          models={paletteData.paletteModels()}
          branches={paletteData.paletteBranches()}
          boards={paletteData.paletteBoards()}
          graphStore={graphStore}
          notificationStore={notificationStore}
          terminalStore={terminalStore}
          onQuickCapture={dropActions.handleQuickCapture}
          onNavigate={shellActions.handleNavigate}
          onSelectNode={shellActions.handleSelectNode}
          onSelectIssue={shellActions.handleSelectIssue}
          onSpinDiscuss={shellActions.handleSpinDiscuss}
          onToggleQueue={shellActions.handleToggleQueue}
          onSwitchProvider={shellActions.handleSwitchProvider}
        />
        <PointerFileDragOverlay getRepoPath={() => state.currentRepo} />
      </div>
    </MainLayoutPropsProvider>
  );
}
