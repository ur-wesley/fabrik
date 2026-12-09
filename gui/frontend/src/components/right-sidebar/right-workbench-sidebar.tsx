import { Button } from '../ui/button';
import {
  For,
  Show,
  Suspense,
  createComputed,
  createEffect,
  createMemo,
  createSignal,
  lazy,
  onCleanup,
  splitProps,
  untrack,
  type JSX,
} from 'solid-js';
import { createTabHotkeys, isDeepestTabScope, slotToIndex, stepIndex } from '../../lib/tab-hotkeys';
import { cn } from '../../lib/utils';
import { useTerminalStore } from '../../stores/terminal-store';
import {
  WORKBENCH_DEFAULT_WIDTH,
  WORKBENCH_MAX_WIDTH,
  WORKBENCH_MIN_WIDTH,
  getWorkbenchScreenPolicy,
  useWorkbenchStore,
  type WorkbenchTab,
} from '../../stores/workbench-prefs';
import type { Screen } from '../../types/workspace';
import { Sidebar } from '../layout/sidebar';
import { FastTip } from '../ui/action-tooltip';
import { IconButton } from '../ui/icon-button';
import { ScopedErrorBoundary } from '../scoped-error-boundary';
import { useHotkeyPrefs } from '../../stores/hotkey-prefs';
import { Capability } from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';
import { useRemotePermissions } from '../../features/environments/use-remote-permissions';
import { PaneHeader } from '../ui/pane-header';
import { Tabs, TabsList, TabsTrigger } from '../ui/tabs';
import {
  TAB_ITEM_BY_ID,
  fetchWorkingDiffStat,
  formatCompactCount,
  scheduleAfterRouteShellPaint,
  type WorkbenchTabItem,
} from './right-workbench-helpers';

// Each tab body is fetched only when the sidebar is open and that tab is active,
// which keeps `@pierre/diffs` and `ghostty-web` out of the initial shell chunk.
const LazyDiffInspector = lazy(() =>
  import('../diff-inspector/diff-inspector').then((m) => ({ default: m.DiffInspector })),
);
const LazyTerminalSurfaceArea = lazy(() =>
  import('../../features/terminal/terminal-surface-area').then((m) => ({
    default: m.TerminalSurfaceArea,
  })),
);
const LazyWorkbenchFilesPanel = lazy(() =>
  import('./workbench-files-panel').then((m) => ({ default: m.WorkbenchFilesPanel })),
);
const LazyWorkbenchChecksPanel = lazy(() =>
  import('./workbench-checks-panel').then((m) => ({ default: m.WorkbenchChecksPanel })),
);

const PANEL_FALLBACK = 'flex flex-1 items-center justify-center text-meta';

export interface RightWorkbenchSidebarProps {
  readonly screen: Screen;
  readonly repoPath: string | null;
  readonly onOpenFile?: (fileRef: string) => void;
  readonly onRevealInExplorer?: (fileRef: string) => void;
  readonly onOpenInEditor?: (fileRef: string) => void;
  readonly onToggleFullscreenDiff: () => void;
  readonly class?: string;
}

export function RightWorkbenchSidebar(props: RightWorkbenchSidebarProps): JSX.Element {
  const hotkeys = useHotkeyPrefs();
  const [local] = splitProps(props, [
    'screen',
    'repoPath',
    'onOpenFile',
    'onRevealInExplorer',
    'onOpenInEditor',
    'onToggleFullscreenDiff',
    'class',
  ]);
  const workbench = useWorkbenchStore();
  const terminal = useTerminalStore();
  const perms = useRemotePermissions();

  let diffStatToken = 0;

  const repo = (): string => (local.repoPath ?? '').trim();
  const policy = createMemo(() => getWorkbenchScreenPolicy(local.screen));
  const screenPrefs = createMemo(() => workbench.prefsForScreen(local.screen));
  const allowedTabs = createMemo<readonly WorkbenchTabItem[]>(
    () =>
      policy()
        .allowedTabs.filter((id) => id !== 'terminal' || perms.can(Capability.CapTerminal))
        .map((id) => TAB_ITEM_BY_ID[id]),
    [],
    {
      equals: (a, b) => a.length === b.length && a.every((item, i) => item === b[i]),
    },
  );

  // Keep the working-tree changed-file badge fresh on eligible screens. Only the
  // repo and the screen policy are tracked: tab or screen switches reuse the
  // cached stat while it is fresh, so navigation never fires a redundant IPC.
  createEffect(() => {
    const r = repo();
    const isEnabled = policy().enabled;
    const isDiffActive = untrack(
      () => isEnabled && screenPrefs().open && screenPrefs().activeTab === 'diff',
    );
    if (!isEnabled || isDiffActive) {
      return;
    }
    if (r === '') {
      workbench.setChangedFileCount(0);
      return;
    }
    const token = ++diffStatToken;
    void fetchWorkingDiffStat(r).then((count) => {
      if (token !== diffStatToken || count === null) {
        return;
      }
      workbench.setChangedFileCount(count);
    });
  });

  // Move live terminal surface into the right sidebar when its Terminal tab becomes active on an eligible screen.
  createEffect(() => {
    const isEnabled = policy().enabled;
    const sp = screenPrefs();
    if (isEnabled && perms.can(Capability.CapTerminal) && sp.open && sp.activeTab === 'terminal') {
      if ((terminal.dock().placement ?? 'bottom') !== 'right') {
        terminal.setPlacement('right');
      } else {
        terminal.requestFocus();
      }
    }
  });

  // The shells detection is an engine call, so it waits until this machine may use the terminal.
  createEffect(() => {
    if (perms.can(Capability.CapTerminal)) {
      void terminal.ensureInitialized();
    }
  });

  const runningTerminalCount = (): number => {
    const r = repo();
    return r !== '' ? terminal.runningCountForRepo(r) : terminal.totalRunningTasks();
  };

  const handleRunInTerminal = (title: string, command: string): void => {
    const r = repo();
    if (r === '' || !perms.can(Capability.CapTerminal)) {
      return;
    }
    terminal.setPlacement('right');
    workbench.openTabForScreen(local.screen, 'terminal');
    void terminal.createTab(r, { title, command });
  };

  const handleDockTerminalBottom = (): void => {
    terminal.setPlacement('bottom');
    void terminal.openDock(repo());
    const fallback = policy().allowedTabs.find((t) => t !== 'terminal') ?? policy().defaultTab;
    workbench.setActiveTabForScreen(local.screen, fallback);
  };

  const isRailVisible = (): boolean => policy().enabled && screenPrefs().railVisible;
  const isSidebarOpen = (): boolean => isRailVisible() && screenPrefs().open;
  const railAllowedTabs = createMemo<readonly WorkbenchTabItem[]>(
    (prev) => (isRailVisible() ? allowedTabs() : (prev ?? allowedTabs())),
    [],
    { equals: (a, b) => a.length === b.length && a.every((item, i) => item === b[i]) },
  );
  const renderedAllowedTabs = createMemo<readonly WorkbenchTabItem[]>(
    (prev) => (isSidebarOpen() ? allowedTabs() : (prev ?? allowedTabs())),
    [],
    { equals: (a, b) => a.length === b.length && a.every((item, i) => item === b[i]) },
  );
  const renderedTab = createMemo<WorkbenchTab | null>((prev) =>
    isSidebarOpen() ? screenPrefs().activeTab : (prev ?? null),
  );
  const [hasMounted, setHasMounted] = createSignal(isRailVisible());
  const [diffMountReady, setDiffMountReady] = createSignal(
    typeof navigator !== 'undefined' && /happy-dom|jsdom/iu.test(navigator.userAgent),
  );

  createEffect(() => {
    if (diffMountReady() || !isSidebarOpen() || screenPrefs().activeTab !== 'diff') {
      return;
    }
    onCleanup(scheduleAfterRouteShellPaint(local.screen, () => setDiffMountReady(true)));
  });

  createTabHotkeys({
    mode: 'browser',
    isEnabled: (e) =>
      isRailVisible() && screenPrefs().open && isDeepestTabScope('right-workbench', e?.target),
    onCloseTab: () => workbench.minimizeForScreen(local.screen),
    onStepTab: (delta) => {
      const list = allowedTabs();
      const currentIdx = list.findIndex((t) => t.id === screenPrefs().activeTab);
      const nextIdx = stepIndex(currentIdx, list.length, delta);
      const target = nextIdx >= 0 ? list[nextIdx] : undefined;
      if (target !== undefined) {
        workbench.openTabForScreen(local.screen, target.id);
      }
    },
    onSelectSlot: (slot) => {
      const list = allowedTabs();
      const idx = slotToIndex(slot, list.length);
      const target = idx >= 0 ? list[idx] : undefined;
      if (target !== undefined) {
        workbench.openTabForScreen(local.screen, target.id);
      }
    },
  });

  createEffect(() => {
    if (isRailVisible() && !hasMounted()) {
      setHasMounted(true);
    }
  });

  // A screen switch already repaints the whole route, so `<Sidebar>` opens without a
  // transition: `createSidebarPresence` would otherwise read `getComputedStyle` to resolve
  // the duration, forcing a style recalc inside the new route's paint frame. Manual
  // toggles on the same screen keep animating.
  let prevScreen: Screen = untrack(() => local.screen);
  const [animateSidebar, setAnimateSidebar] = createSignal(true);

  // `createComputed` (pure phase) settles before any effect in the same flush, so
  // `createSidebarPresence` already reads `false` on the screen-switch run.
  createComputed(() => {
    const current = local.screen;
    if (current === prevScreen) {
      return;
    }
    prevScreen = current;
    setAnimateSidebar(false);
    queueMicrotask(() => setAnimateSidebar(true));
  });

  const renderRail = (): JSX.Element => (
    <div
      data-testid="right-workbench-rail"
      aria-label="Right Workbench Rail"
      aria-hidden={!isRailVisible()}
      class={cn(
        'flex h-full w-9 shrink-0 flex-col items-center gap-1 bg-panel/60 py-1.5',
        !isRailVisible() && 'hidden',
        local.class,
      )}
    >
      <IconButton
        label="Expand Right Workbench"
        shortcut={hotkeys.format('workspace.toggleWorkbench', { emptyAsBlank: true }) || undefined}
        aria-label="Expand Right Workbench"
        onClick={() => workbench.toggleForScreen(local.screen)}
        class="flex size-7 cursor-pointer items-center justify-center rounded-control text-muted transition-colors hover:bg-panel/60 hover:text-fg"
      >
        <span class="i-mdi-chevron-left size-4" aria-hidden="true" />
      </IconButton>

      <div class="my-0.5 h-px w-5 bg-line" />

      <For each={railAllowedTabs()}>
        {(tab) => {
          const isLastActive = (): boolean => screenPrefs().activeTab === tab.id;
          const badgeCount = (): number => {
            if (tab.id === 'diff') {
              return workbench.changedFileCount();
            }
            if (tab.id === 'terminal') {
              return runningTerminalCount();
            }
            return 0;
          };
          return (
            <FastTip label={`${tab.label} panel`} triggerClass="inline-flex shrink-0">
              <Button
                variant="ghost"
                size="icon"
                type="button"
                aria-label={`Open ${tab.label} panel`}
                onClick={() => workbench.openTabForScreen(local.screen, tab.id)}
                class={cn(
                  'relative flex size-7 cursor-pointer items-center justify-center rounded-control transition-colors',
                  isLastActive()
                    ? 'bg-panel text-fg'
                    : 'text-muted hover:bg-panel/80 hover:text-fg',
                )}
              >
                <span class={cn(tab.icon, 'size-4 shrink-0')} aria-hidden="true" />
                <Show when={badgeCount() > 0}>
                  <span
                    class={cn(
                      'tnum absolute -right-1 -top-1 rounded-pill border border-line px-1 text-code leading-tight tabular-nums',
                      tab.id === 'terminal' ? 'bg-success-bg text-success' : 'bg-panel text-fg',
                    )}
                  >
                    {formatCompactCount(badgeCount())}
                  </span>
                </Show>
              </Button>
            </FastTip>
          );
        }}
      </For>
    </div>
  );

  // Built once: re-creating the rail on every `isRailVisible()` toggle rebuilt its Kobalte
  // tooltips and icon buttons. Visibility rides on `railWidth` and the `hidden` class instead.
  const railElement = renderRail();

  return (
    <Show when={hasMounted()}>
      <Sidebar
        side="right"
        mode="docked"
        open={isSidebarOpen()}
        keepMounted
        resizable
        widthPx={workbench.prefs().widthPx}
        defaultSize={WORKBENCH_DEFAULT_WIDTH}
        minSize={WORKBENCH_MIN_WIDTH}
        maxSize={WORKBENCH_MAX_WIDTH}
        onWidthChange={(next) => workbench.setWidthPx(next)}
        railWidth={isRailVisible() ? 36 : 0}
        rail={railElement}
        animate={animateSidebar()}
        ariaLabel="Right Workbench Sidebar"
        tabScope="right-workbench"
        data-testid="right-workbench-sidebar"
        class={cn('h-full min-h-0 bg-sunken', local.class)}
      >
        {(ctx) => (
          <div class="flex h-full min-h-0 w-full flex-col bg-sunken">
            <PaneHeader divider="subtle" class="gap-1 bg-transparent px-1.5">
              <Tabs
                class="flex min-w-0 flex-1 items-stretch"
                value={renderedTab() ?? screenPrefs().activeTab}
                onChange={(next) => {
                  const target = allowedTabs().find((tab) => tab.id === next);
                  if (target !== undefined) {
                    workbench.openTabForScreen(local.screen, target.id);
                  }
                }}
              >
                <TabsList class="h-full min-w-0 flex-nowrap items-end overflow-x-auto border-b-0 no-scrollbar">
                  <For each={renderedAllowedTabs()}>
                    {(tab) => {
                      const count = (): number => {
                        if (tab.id === 'diff') {
                          return workbench.changedFileCount();
                        }
                        if (tab.id === 'terminal') {
                          return runningTerminalCount();
                        }
                        return 0;
                      };
                      return (
                        <FastTip label={`${tab.label} panel`}>
                          <TabsTrigger value={tab.id}>
                            <span class={cn(tab.icon, 'size-3.5 shrink-0')} aria-hidden="true" />
                            <span>{tab.label}</span>
                            <Show when={count() > 0}>
                              <span
                                class={cn(
                                  'tnum rounded-pill px-1 text-code leading-tight tabular-nums',
                                  tab.id === 'terminal'
                                    ? 'bg-success-bg text-success'
                                    : 'bg-base text-muted',
                                )}
                              >
                                {formatCompactCount(count())}
                              </span>
                            </Show>
                          </TabsTrigger>
                        </FastTip>
                      );
                    }}
                  </For>
                </TabsList>
              </Tabs>

              <Show when={screenPrefs().activeTab === 'diff'}>
                <IconButton
                  label="Fullscreen Diff Review"
                  aria-label="Fullscreen Diff Review"
                  onClick={local.onToggleFullscreenDiff}
                  class="flex size-6 shrink-0 cursor-pointer items-center justify-center rounded-control text-muted transition-colors hover:bg-panel/60 hover:text-fg"
                >
                  <span class="i-mdi-fullscreen size-3.5" aria-hidden="true" />
                </IconButton>
              </Show>

              <IconButton
                label="Minimize Right Sidebar"
                shortcut={
                  hotkeys.format('workspace.toggleWorkbench', { emptyAsBlank: true }) || undefined
                }
                aria-label="Minimize Right Sidebar"
                onClick={() => workbench.minimizeForScreen(local.screen)}
                class="flex size-6 shrink-0 cursor-pointer items-center justify-center rounded-control text-muted transition-colors hover:bg-panel/60 hover:text-fg"
              >
                <span class="i-mdi-chevron-right size-4" aria-hidden="true" />
              </IconButton>
            </PaneHeader>

            <div class="flex min-h-0 flex-1 flex-col overflow-hidden">
              <Show when={renderedTab() === 'diff'}>
                <ScopedErrorBoundary
                  scope="sidebar:diff"
                  title="Diff inspector failed"
                  variant="panel"
                >
                  <Show
                    when={diffMountReady()}
                    fallback={<div class={PANEL_FALLBACK}>Loading diff…</div>}
                  >
                    <Suspense fallback={<div class={PANEL_FALLBACK}>Loading diff…</div>}>
                      <LazyDiffInspector
                        diff={workbench.liveJob().jobDiff}
                        repoPath={repo()}
                        hasJob={workbench.liveJob().jobId !== null}
                        defaultScope={workbench.liveJob().jobId !== null ? 'job' : 'working'}
                        onFileCountChange={(n) => workbench.setChangedFileCount(n)}
                        onOpenFile={local.onOpenFile}
                        onRevealInExplorer={local.onRevealInExplorer}
                        onOpenInEditor={local.onOpenInEditor}
                        onToggleFullscreen={local.onToggleFullscreenDiff}
                        class="min-h-0 flex-1"
                      />
                    </Suspense>
                  </Show>
                </ScopedErrorBoundary>
              </Show>

              <Show
                when={
                  ctx.mounted &&
                  perms.can(Capability.CapTerminal) &&
                  renderedTab() === 'terminal' &&
                  (terminal.dock().placement ?? 'bottom') === 'right'
                }
              >
                <ScopedErrorBoundary
                  scope="sidebar:terminal"
                  title="Sidebar terminal failed"
                  variant="panel"
                >
                  <Suspense fallback={<div class={PANEL_FALLBACK}>Loading terminal…</div>}>
                    <LazyTerminalSurfaceArea
                      repoPath={local.repoPath}
                      compact
                      placement="right"
                      onTogglePlacement={handleDockTerminalBottom}
                      onOpenFile={local.onOpenFile}
                    />
                  </Suspense>
                </ScopedErrorBoundary>
              </Show>

              <Show when={renderedTab() === 'files'}>
                <ScopedErrorBoundary
                  scope="sidebar:files"
                  title="Files panel failed"
                  variant="panel"
                >
                  <Suspense fallback={<div class={PANEL_FALLBACK}>Loading files…</div>}>
                    <LazyWorkbenchFilesPanel
                      repoPath={local.repoPath}
                      onOpenFile={local.onOpenFile}
                      onRevealInExplorer={local.onRevealInExplorer}
                      onOpenInEditor={local.onOpenInEditor}
                    />
                  </Suspense>
                </ScopedErrorBoundary>
              </Show>

              <Show when={renderedTab() === 'checks'}>
                <ScopedErrorBoundary
                  scope="sidebar:checks"
                  title="Checks panel failed"
                  variant="panel"
                >
                  <Suspense fallback={<div class={PANEL_FALLBACK}>Loading checks…</div>}>
                    <LazyWorkbenchChecksPanel
                      repoPath={local.repoPath}
                      onRunInTerminal={handleRunInTerminal}
                      onOpenDiffReview={local.onToggleFullscreenDiff}
                      onOpenTab={(tab) => workbench.openTabForScreen(local.screen, tab)}
                    />
                  </Suspense>
                </ScopedErrorBoundary>
              </Show>
            </div>
          </div>
        )}
      </Sidebar>
    </Show>
  );
}
