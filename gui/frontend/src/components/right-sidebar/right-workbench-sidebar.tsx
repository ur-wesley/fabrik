import { Button } from '../ui/button';
import {
  For,
  Show,
  createEffect,
  createMemo,
  createSignal,
  onMount,
  splitProps,
  type JSX,
} from 'solid-js';
import { api } from '../../lib/api';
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
import { DiffInspector } from '../diff-inspector/diff-inspector';
import { Sidebar } from '../layout/sidebar';
import { FastTip } from '../ui/action-tooltip';
import { IconButton } from '../ui/icon-button';
import { ScopedErrorBoundary } from '../scoped-error-boundary';
import { TerminalSurfaceArea } from '../../features/terminal/terminal-surface-area';
import { WorkbenchChecksPanel } from './workbench-checks-panel';
import { WorkbenchFilesPanel } from './workbench-files-panel';
import { useHotkeyPrefs } from '../../stores/hotkey-prefs';
import { PaneHeader } from '../ui/pane-header';
import { Tabs, TabsList, TabsTrigger } from '../ui/tabs';

export interface RightWorkbenchSidebarProps {
  readonly screen: Screen;
  readonly repoPath: string | null;
  readonly onOpenFile?: (fileRef: string) => void;
  readonly onRevealInExplorer?: (fileRef: string) => void;
  readonly onOpenInEditor?: (fileRef: string) => void;
  readonly onToggleFullscreenDiff: () => void;
  readonly class?: string;
}

const TAB_META: Readonly<Record<WorkbenchTab, { readonly label: string; readonly icon: string }>> =
  {
    diff: { label: 'Diff', icon: 'i-mdi-file-compare' },
    terminal: { label: 'Terminal', icon: 'i-mdi-console' },
    files: { label: 'Files', icon: 'i-mdi-file-tree-outline' },
    checks: { label: 'Checks', icon: 'i-mdi-check-circle-outline' },
  };

function formatCompactCount(count: number): string {
  return count > 99 ? '99+' : String(count);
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

  let diffStatToken = 0;

  const repo = (): string => (local.repoPath ?? '').trim();
  const policy = createMemo(() => getWorkbenchScreenPolicy(local.screen));
  const screenPrefs = createMemo(() => workbench.prefsForScreen(local.screen));
  const allowedTabs = createMemo(() => policy().allowedTabs.map((id) => ({ id, ...TAB_META[id] })));

  // Keep working-tree changed file badge fresh on eligible screens.
  createEffect(() => {
    const r = repo();
    const isEnabled = policy().enabled;
    const isDiffActive = isEnabled && screenPrefs().open && screenPrefs().activeTab === 'diff';
    if (!isEnabled || isDiffActive) {
      return;
    }
    if (r === '') {
      workbench.setChangedFileCount(0);
      return;
    }
    const token = ++diffStatToken;
    void api.gitGetDiff(r, 'working', false).then((res) => {
      if (token !== diffStatToken) {
        return;
      }
      if (res.isOk()) {
        workbench.setChangedFileCount(res.value.files?.length ?? 0);
      }
    });
  });

  // Move live terminal surface into the right sidebar when its Terminal tab becomes active on an eligible screen.
  createEffect(() => {
    const isEnabled = policy().enabled;
    const sp = screenPrefs();
    if (isEnabled && sp.open && sp.activeTab === 'terminal') {
      if ((terminal.dock().placement ?? 'bottom') !== 'right') {
        terminal.setPlacement('right');
      } else {
        terminal.requestFocus();
      }
    }
  });

  onMount(() => {
    void terminal.ensureInitialized();
  });

  const runningTerminalCount = (): number => {
    const r = repo();
    return r !== '' ? terminal.runningCountForRepo(r) : terminal.totalRunningTasks();
  };

  const handleRunInTerminal = (title: string, command: string): void => {
    const r = repo();
    if (r === '') {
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
  const [hasMounted, setHasMounted] = createSignal(isRailVisible());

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

  const renderRail = (): JSX.Element => (
    <div
      data-testid="right-workbench-rail"
      aria-label="Right Workbench Rail"
      class={cn(
        'flex h-full w-9 shrink-0 flex-col items-center gap-1 bg-panel/60 py-1.5',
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

      <For each={allowedTabs()}>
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
                size="sm"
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
                <span class={cn(tab.icon, 'size-4')} aria-hidden="true" />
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

      <div class="flex-1" />

      <IconButton
        label="Hide sidebar rail completely"
        aria-label="Hide sidebar rail"
        onClick={() => workbench.hideRailForScreen(local.screen)}
        class="flex size-7 cursor-pointer items-center justify-center rounded-control text-muted transition-colors hover:bg-panel/60 hover:text-fg"
      >
        <span class="i-mdi-close size-3.5" aria-hidden="true" />
      </IconButton>
    </div>
  );

  return (
    <Show when={hasMounted()}>
      <Sidebar
        side="right"
        mode="docked"
        open={isRailVisible() && screenPrefs().open}
        resizable
        widthPx={workbench.prefs().widthPx}
        defaultSize={WORKBENCH_DEFAULT_WIDTH}
        minSize={WORKBENCH_MIN_WIDTH}
        maxSize={WORKBENCH_MAX_WIDTH}
        onWidthChange={(next) => workbench.setWidthPx(next)}
        railWidth={isRailVisible() ? 36 : 0}
        rail={isRailVisible() ? renderRail() : undefined}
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
                value={screenPrefs().activeTab}
                onChange={(next) => {
                  const target = allowedTabs().find((tab) => tab.id === next);
                  if (target !== undefined) {
                    workbench.openTabForScreen(local.screen, target.id);
                  }
                }}
              >
                <TabsList class="h-full min-w-0 flex-nowrap items-end overflow-x-auto border-b-0 no-scrollbar">
                  <For each={allowedTabs()}>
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
              <Show when={screenPrefs().activeTab === 'diff'}>
                <ScopedErrorBoundary
                  scope="sidebar:diff"
                  title="Diff inspector failed"
                  variant="panel"
                >
                  <DiffInspector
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
                </ScopedErrorBoundary>
              </Show>

              <Show
                when={
                  ctx.mounted &&
                  screenPrefs().activeTab === 'terminal' &&
                  (terminal.dock().placement ?? 'bottom') === 'right'
                }
              >
                <ScopedErrorBoundary
                  scope="sidebar:terminal"
                  title="Sidebar terminal failed"
                  variant="panel"
                >
                  <TerminalSurfaceArea
                    repoPath={local.repoPath}
                    compact
                    placement="right"
                    onTogglePlacement={handleDockTerminalBottom}
                    onOpenFile={local.onOpenFile}
                  />
                </ScopedErrorBoundary>
              </Show>

              <Show when={screenPrefs().activeTab === 'files'}>
                <ScopedErrorBoundary
                  scope="sidebar:files"
                  title="Files panel failed"
                  variant="panel"
                >
                  <WorkbenchFilesPanel
                    repoPath={local.repoPath}
                    onOpenFile={local.onOpenFile}
                    onRevealInExplorer={local.onRevealInExplorer}
                    onOpenInEditor={local.onOpenInEditor}
                  />
                </ScopedErrorBoundary>
              </Show>

              <Show when={screenPrefs().activeTab === 'checks'}>
                <ScopedErrorBoundary
                  scope="sidebar:checks"
                  title="Checks panel failed"
                  variant="panel"
                >
                  <WorkbenchChecksPanel
                    repoPath={local.repoPath}
                    onRunInTerminal={handleRunInTerminal}
                    onOpenDiffReview={local.onToggleFullscreenDiff}
                    onOpenTab={(tab) => workbench.openTabForScreen(local.screen, tab)}
                  />
                </ScopedErrorBoundary>
              </Show>
            </div>
          </div>
        )}
      </Sidebar>
    </Show>
  );
}
