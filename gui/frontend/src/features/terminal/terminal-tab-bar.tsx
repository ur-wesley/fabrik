import { useTerminalStrip } from './use-terminal-strip';
import { For, Show, createEffect, createSignal, onCleanup, splitProps, type JSX } from 'solid-js';
import {
  DropdownMenuRoot,
  DropdownMenuTrigger,
  DropdownMenuContent,
  DropdownMenuItem,
} from '../../components/ui/dropdown-menu';
import { FastTip } from '../../components/ui/action-tooltip';
import { ContextMenuRoot, ContextMenuTrigger } from '../../components/ui/context-menu';
import { IconButton } from '../../components/ui/icon-button';
import { Input } from '../../components/ui/input';
import { StatusDot } from '../../components/ui/status-dot';
import { DOC_TAB_CLASS } from '../../components/ui/tabs/doc-tab-classes';
import { DocTab, DocTabList } from '../../components/ui/tabs';
import { cn } from '../../lib/utils';
import { formatTaskElapsed } from '../../stores/terminal-prefs';
import { useHotkeyPrefs } from '../../stores/hotkey-prefs';
import { useNotificationCenter } from '../../stores/notification-center-store';
import { useTerminalStore } from '../../stores/terminal-store';
import {
  MAX_TERMINAL_PANES,
  type TerminalDockPlacement,
  type TerminalTab,
} from '../../types/terminal';
import { TerminalSettingsMenu } from './terminal-settings-menu';
import { TerminalShellMenu } from './terminal-shell-menu';
import { TerminalTabContextMenu } from './terminal-tab-context-menu';
import { useRemotePermissions } from '../environments/use-remote-permissions';
import { Capability } from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';

export interface TerminalTabBarProps {
  readonly repoPath: string;
  readonly tabs: readonly TerminalTab[];
  readonly activeTabId: string | null;
  readonly onSelectTab: (tabId: string) => void;
  readonly onNewTab: (opts?: { shellId?: string; command?: string; title?: string }) => void;
  readonly onCloseTab: (tabId: string) => void;
  readonly onCloseSession?: (tabId: string) => void;
  readonly onRenameTab: (tabId: string, title: string) => void;
  readonly onSplitRight: () => void;
  readonly onSplitDown: () => void;
  readonly onToggleSplitDirection?: () => void;
  readonly onCloseFocusedPane?: () => void;
  readonly onSendInterrupt: () => void;
  readonly onRestartFocused: () => void;
  readonly compact?: boolean;
  readonly placement?: TerminalDockPlacement;
  readonly onTogglePlacement?: () => void;
}

export function TerminalTabBar(props: TerminalTabBarProps): JSX.Element {
  const [local] = splitProps(props, [
    'repoPath',
    'tabs',
    'activeTabId',
    'onSelectTab',
    'onNewTab',
    'onCloseTab',
    'onCloseSession',
    'onRenameTab',
    'onSplitRight',
    'onSplitDown',
    'onToggleSplitDirection',
    'onCloseFocusedPane',
    'onSendInterrupt',
    'onRestartFocused',
    'compact',
    'placement',
    'onTogglePlacement',
  ]);
  const store = useTerminalStore();
  const perms = useRemotePermissions();
  const notificationCenter = useNotificationCenter();

  const [editingTabId, setEditingTabId] = createSignal<string | null>(null);
  const [editDraft, setEditDraft] = createSignal('');
  const [nowMs, setNowMs] = createSignal(Date.now());

  const anyRunning = (): boolean => local.tabs.some((tab) => store.isTabRunningTask(tab));

  createEffect(() => {
    if (!anyRunning()) {
      return;
    }
    setNowMs(Date.now());
    const timer = window.setInterval(() => setNowMs(Date.now()), 1000);
    onCleanup(() => window.clearInterval(timer));
  });

  const activeTab = (): TerminalTab | null =>
    local.tabs.find((t) => t.id === local.activeTabId) ?? local.tabs[0] ?? null;

  const focusedSession = () => {
    const active = activeTab();
    if (active === null) {
      return null;
    }
    return store.sessionById(active.focusedSessionId);
  };

  const tabShellLabel = (tab: TerminalTab): string => {
    const sess = store.sessionById(tab.focusedSessionId);
    return sess?.shell_label ?? '';
  };

  const tabShellIcon = (tab: TerminalTab): string => {
    const sess = store.sessionById(tab.focusedSessionId);
    if (sess === null) {
      return 'i-mdi-console';
    }
    const profile = store.shells().find((sh) => sh.id === sess.shell_id);
    return profile?.icon ?? 'i-mdi-console';
  };

  const startRename = (tab: TerminalTab): void => {
    setEditDraft(tab.title);
    setEditingTabId(tab.id);
  };

  const { narrow, observeStrip } = useTerminalStrip(
    () => local.activeTabId,
    () => local.tabs.length,
  );
  const splitDisabled = (): boolean =>
    activeTab() === null ||
    (activeTab()?.panes.length ?? 0) >= MAX_TERMINAL_PANES ||
    local.repoPath === '';
  const orientationLabel = (): string =>
    activeTab()?.splitDirection === 'vertical'
      ? 'Switch to side-by-side split'
      : 'Switch to stacked split';
  const placementLabel = (): string =>
    local.placement === 'right' ? 'Dock Terminal to Bottom' : 'Dock Terminal to Right Sidebar';

  const commitRename = (tabId: string): void => {
    if (editingTabId() !== tabId) return;
    setEditingTabId(null);
    local.onRenameTab(tabId, editDraft());
  };

  return (
    <div class="flex h-8 shrink-0 items-center gap-1.5 border-b border-line bg-panel/60 px-2">
      <DocTabList ref={observeStrip} class="@container flex-1">
        <For each={local.tabs}>
          {(tab) => {
            const isSelected = (): boolean => tab.id === local.activeTabId;
            let selectedOnFirstClick = false;
            const running = (): boolean => store.isTabRunningTask(tab);
            const activeCmd = (): string => store.activeTabCommand(tab);
            const elapsed = (): string => formatTaskElapsed(store.tabTaskStartedAt(tab), nowMs());
            const hasError = (): boolean => store.tabHasExitedError(tab);
            const shellLabel = (): string => tabShellLabel(tab);
            const termAttention = () =>
              isSelected() ? null : notificationCenter.terminalTabAttention(tab.panes);

            return (
              <ContextMenuRoot>
                <FastTip
                  label={shellLabel() !== '' ? `${tab.title} (${shellLabel()})` : tab.title}
                  triggerClass="inline-flex max-w-[min(15rem,100cqw)] shrink-0"
                >
                  <ContextMenuTrigger
                    as={DocTab}
                    active={isSelected()}
                    onClick={(event: MouseEvent) => {
                      // Rename only when the gesture started on the active shell.
                      if (event.detail === 2 && selectedOnFirstClick && isSelected()) {
                        startRename(tab);
                        return;
                      }
                      selectedOnFirstClick = event.detail === 1 && isSelected();
                      local.onSelectTab(tab.id);
                    }}
                    aria-keyshortcuts="F2"
                    onKeyDown={(event: KeyboardEvent) => {
                      if (event.target !== event.currentTarget || event.key !== 'F2') return;
                      event.preventDefault();
                      event.stopPropagation();
                      startRename(tab);
                    }}
                    onAuxClick={(e: MouseEvent) => {
                      if (e.button === 1) {
                        e.preventDefault();
                        local.onCloseTab(tab.id);
                      }
                    }}
                    class="group max-w-full"
                  >
                    <Show
                      when={running()}
                      fallback={
                        <Show
                          when={termAttention() !== null}
                          fallback={
                            <Show
                              when={tab.unread}
                              fallback={
                                <span
                                  class={cn(
                                    'size-3.5 shrink-0',
                                    tabShellIcon(tab),
                                    hasError() ? 'text-danger' : 'text-muted',
                                  )}
                                  aria-hidden="true"
                                />
                              }
                            >
                              <FastTip label="Unread output" triggerClass="inline-flex shrink-0">
                                <span
                                  class="size-2 shrink-0 rounded-pill bg-accent"
                                  aria-hidden="true"
                                />
                              </FastTip>
                            </Show>
                          }
                        >
                          <FastTip
                            label={
                              termAttention() === 'error' ? 'Command failed' : 'Command finished'
                            }
                            triggerClass="inline-flex shrink-0"
                          >
                            <StatusDot
                              tone={termAttention() === 'error' ? 'danger' : 'success'}
                              data-testid={`terminal-tab-attention-${tab.id}`}
                            />
                          </FastTip>
                        </Show>
                      }
                    >
                      <FastTip
                        label={activeCmd() !== '' ? `Running: ${activeCmd()}` : 'Running'}
                        triggerClass="relative flex size-2.5 shrink-0 items-center justify-center"
                      >
                        <span class="relative flex size-2.5 shrink-0 items-center justify-center">
                          <span class="absolute inline-flex size-full animate-ping rounded-pill bg-success opacity-75" />
                          <span class="relative inline-flex size-2 rounded-pill bg-success" />
                        </span>
                      </FastTip>
                    </Show>

                    <Show
                      when={editingTabId() === tab.id}
                      fallback={
                        <span class="truncate font-medium">
                          {tab.title}
                          <Show when={running() && activeCmd() !== '' && activeCmd() !== tab.title}>
                            <span class="ml-1 font-mono text-success">· {activeCmd()}</span>
                          </Show>
                        </span>
                      }
                    >
                      <Input
                        value={editDraft()}
                        onInput={(e) => setEditDraft(e.currentTarget.value)}
                        onBlur={() => commitRename(tab.id)}
                        onKeyDown={(e) => {
                          e.stopPropagation();
                          if (e.isComposing) return;
                          if (e.key === 'Enter' || e.key === 'Escape') e.preventDefault();
                          if (e.key === 'Enter') {
                            commitRename(tab.id);
                          } else if (e.key === 'Escape') {
                            setEditingTabId(null);
                          }
                        }}
                        aria-label="Rename terminal"
                        ref={(input) =>
                          requestAnimationFrame(() => {
                            if (input.isConnected) {
                              input.focus();
                              input.select();
                            }
                          })
                        }
                        onClick={(e) => e.stopPropagation()}
                        class="h-5 w-28 px-1 py-0 text-body"
                      />
                    </Show>

                    <Show when={running() && elapsed() !== ''}>
                      <span class="shrink-0 text-code tabular-nums tnum text-muted">
                        {elapsed()}
                      </span>
                    </Show>

                    <Show when={tab.panes.length > 1}>
                      <FastTip
                        label={`${tab.panes.length} split panes`}
                        triggerClass="inline-flex shrink-0 items-center gap-0.5"
                      >
                        <span
                          class={cn(
                            'size-3 shrink-0 text-muted',
                            tab.splitDirection === 'vertical'
                              ? 'i-mdi-view-split-horizontal'
                              : 'i-mdi-view-split-vertical',
                          )}
                          aria-hidden="true"
                        />
                        <Show when={tab.panes.length > 2}>
                          <span class="text-code tnum text-muted">{tab.panes.length}</span>
                        </Show>
                      </FastTip>
                    </Show>

                    <FastTip label={`Close ${tab.title}`} triggerClass="inline-flex shrink-0">
                      <IconButton
                        label={`Close ${tab.title}`}
                        tooltip={false}
                        icon="i-mdi-close size-3"
                        onClick={(e) => {
                          e.stopPropagation();
                          local.onCloseTab(tab.id);
                        }}
                        class={DOC_TAB_CLASS.closeButton}
                        data-selected={isSelected() ? '' : undefined}
                      />
                    </FastTip>
                  </ContextMenuTrigger>
                </FastTip>
                <TerminalTabContextMenu
                  isActive={isSelected()}
                  canSplit={tab.panes.length < MAX_TERMINAL_PANES && local.repoPath !== ''}
                  runningTask={running() || focusedSession()?.running_task === true}
                  onOpen={() => local.onSelectTab(tab.id)}
                  onRename={() => startRename(tab)}
                  onSplitRight={() => local.onSplitRight()}
                  onSplitDown={() => local.onSplitDown()}
                  onRestart={() => local.onRestartFocused()}
                  onInterrupt={() => local.onSendInterrupt()}
                  onClose={() => local.onCloseTab(tab.id)}
                  showCloseSession={tab.adopted === true && perms.can(Capability.CapTerminal)}
                  onCloseSession={() => local.onCloseSession?.(tab.id)}
                />
              </ContextMenuRoot>
            );
          }}
        </For>

        <TerminalShellMenu onNewTab={local.onNewTab} />
      </DocTabList>

      <div class="flex shrink-0 items-center gap-0.5">
        <Show when={focusedSession()?.running_task === true}>
          <IconButton
            label="Interrupt running task"
            // guard-allow no-raw-kbd: literal Ctrl+C interrupt key, not a shortcut label
            shortcut="Ctrl+C"
            aria-label="Interrupt running task"
            onClick={local.onSendInterrupt}
            class="flex size-6 cursor-pointer items-center justify-center rounded-control text-warning transition-colors hover:bg-panel hover:text-danger"
          >
            <span class="i-mdi-stop-circle-outline size-3.5" aria-hidden="true" />
          </IconButton>
        </Show>

        <Show
          when={!narrow()}
          fallback={
            <DropdownMenuRoot placement="bottom-end">
              <DropdownMenuTrigger
                aria-label="Terminal actions"
                class="inline-flex size-control-md items-center justify-center rounded-control text-muted hover:bg-panel hover:text-fg"
              >
                <span class="i-mdi-dots-horizontal size-4" aria-hidden="true" />
              </DropdownMenuTrigger>
              <DropdownMenuContent>
                <DropdownMenuItem disabled={splitDisabled()} onSelect={local.onSplitRight}>
                  Split right
                </DropdownMenuItem>
                <DropdownMenuItem disabled={splitDisabled()} onSelect={local.onSplitDown}>
                  Split down
                </DropdownMenuItem>
                <Show when={(activeTab()?.panes.length ?? 0) > 1}>
                  <DropdownMenuItem onSelect={() => local.onToggleSplitDirection?.()}>
                    {orientationLabel()}
                  </DropdownMenuItem>
                  <DropdownMenuItem
                    shortcut="Mod+Shift+W"
                    onSelect={() => local.onCloseFocusedPane?.()}
                  >
                    Close focused pane
                  </DropdownMenuItem>
                </Show>
                <DropdownMenuItem disabled={activeTab() === null} onSelect={local.onRestartFocused}>
                  Restart active shell
                </DropdownMenuItem>
                <Show when={local.onTogglePlacement !== undefined}>
                  <DropdownMenuItem onSelect={() => local.onTogglePlacement?.()}>
                    {placementLabel()}
                  </DropdownMenuItem>
                </Show>
              </DropdownMenuContent>
            </DropdownMenuRoot>
          }
        >
          <IconButton
            label="Split right"
            aria-label="Split terminal right"
            disabled={splitDisabled()}
            onClick={local.onSplitRight}
            class="flex size-6 cursor-pointer items-center justify-center rounded-control text-muted transition-colors hover:bg-panel hover:text-fg disabled:cursor-not-allowed disabled:opacity-50"
          >
            <span class="i-mdi-view-split-vertical size-3.5" aria-hidden="true" />
          </IconButton>

          <IconButton
            label="Split down"
            aria-label="Split terminal down"
            disabled={splitDisabled()}
            onClick={local.onSplitDown}
            class="flex size-6 cursor-pointer items-center justify-center rounded-control text-muted transition-colors hover:bg-panel hover:text-fg disabled:cursor-not-allowed disabled:opacity-50"
          >
            <span class="i-mdi-view-split-horizontal size-3.5" aria-hidden="true" />
          </IconButton>

          <Show when={(activeTab()?.panes.length ?? 0) > 1}>
            <IconButton
              label={orientationLabel()}
              aria-label="Toggle split orientation"
              onClick={() => local.onToggleSplitDirection?.()}
              class="flex size-6 cursor-pointer items-center justify-center rounded-control text-muted transition-colors hover:bg-panel hover:text-fg"
            >
              <span class="i-mdi-rotate-right size-3.5" aria-hidden="true" />
            </IconButton>

            <IconButton
              label="Close focused pane"
              aria-label="Close focused terminal pane"
              shortcut="Mod+Shift+W"
              onClick={() => local.onCloseFocusedPane?.()}
              class="flex size-6 cursor-pointer items-center justify-center rounded-control text-muted transition-colors hover:bg-danger/12 hover:text-danger"
            >
              <span class="i-mdi-close-box-outline size-3.5" aria-hidden="true" />
            </IconButton>
          </Show>

          <IconButton
            label="Restart active shell"
            aria-label="Restart active shell"
            disabled={activeTab() === null}
            onClick={local.onRestartFocused}
            class="flex size-6 cursor-pointer items-center justify-center rounded-control text-muted transition-colors hover:bg-panel hover:text-fg disabled:cursor-not-allowed disabled:opacity-50"
          >
            <span class="i-mdi-refresh size-3.5" aria-hidden="true" />
          </IconButton>

          <Show when={local.onTogglePlacement !== undefined}>
            <IconButton
              label={placementLabel()}
              aria-label={placementLabel()}
              onClick={() => local.onTogglePlacement?.()}
              class="flex size-6 cursor-pointer items-center justify-center rounded-control text-muted transition-colors hover:bg-panel hover:text-fg"
            >
              <span
                class={cn(
                  'size-3.5',
                  (local.placement ?? 'bottom') === 'right'
                    ? 'i-mdi-dock-bottom'
                    : 'i-mdi-dock-right',
                )}
                aria-hidden="true"
              />
            </IconButton>
          </Show>
        </Show>
        <TerminalSettingsMenu />
        <Show when={local.compact !== true}>
          <IconButton
            label={store.dock().maximized ? 'Restore terminal height' : 'Maximize terminal height'}
            aria-label={
              store.dock().maximized ? 'Restore terminal height' : 'Maximize terminal height'
            }
            onClick={() => store.toggleMaximize()}
            class="flex size-6 cursor-pointer items-center justify-center rounded-control text-muted transition-colors hover:bg-panel hover:text-fg"
          >
            <span
              class={cn(
                'size-3.5',
                store.dock().maximized
                  ? 'i-mdi-arrow-collapse-vertical'
                  : 'i-mdi-arrow-expand-vertical',
              )}
              aria-hidden="true"
            />
          </IconButton>

          <IconButton
            label="Hide terminal"
            shortcut={
              useHotkeyPrefs().format('workspace.toggleTerminal', { emptyAsBlank: true }) ||
              undefined
            }
            aria-label="Hide terminal"
            onClick={() => store.closeDock()}
            class="flex size-6 cursor-pointer items-center justify-center rounded-control text-muted transition-colors hover:bg-panel hover:text-fg"
          >
            <span class="i-mdi-chevron-down size-4" aria-hidden="true" />
          </IconButton>
        </Show>
      </div>
    </div>
  );
}
