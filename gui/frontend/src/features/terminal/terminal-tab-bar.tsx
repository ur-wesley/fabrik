import { For, Show, createEffect, createSignal, onCleanup, splitProps, type JSX } from 'solid-js';
import { toast } from 'solid-sonner';
import { ActionTipButton, FastTip } from '../../components/ui/action-tooltip';
import {
  DropdownMenuCheckboxItem,
  DropdownMenuContent,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuRoot,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '../../components/ui/dropdown-menu';
import { Input } from '../../components/ui/input';
import { IconButton } from '../../components/ui/icon-button';
import { StatusDot } from '../../components/ui/status-dot';
import { DOC_TAB_CLASS, docTabClass } from '../../components/ui/tabs/doc-tab-classes';
import { cn } from '../../lib/utils';
import { formatTaskElapsed } from '../../stores/terminal-prefs';
import { useHotkeyPrefs } from '../../stores/hotkey-prefs';
import { useNotificationCenter } from '../../stores/notification-center-store';
import { useTerminalStore } from '../../stores/terminal-store';
import type { TerminalTab } from '../../types/terminal';
import { TerminalShellMenu } from './terminal-shell-menu';

const TERMINAL_CURSOR_STYLES = ['bar', 'block', 'underline'] as const;

export interface TerminalTabBarProps {
  readonly repoPath: string;
  readonly tabs: readonly TerminalTab[];
  readonly activeTabId: string | null;
  readonly onSelectTab: (tabId: string) => void;
  readonly onNewTab: (opts?: { shellId?: string; command?: string; title?: string }) => void;
  readonly onCloseTab: (tabId: string) => void;
  readonly onRenameTab: (tabId: string, title: string) => void;
  readonly onSplitRight: () => void;
  readonly onSplitDown: () => void;
  readonly onSendInterrupt: () => void;
  readonly onRestartFocused: () => void;
  readonly compact?: boolean;
  readonly placement?: 'bottom' | 'right';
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
    'onRenameTab',
    'onSplitRight',
    'onSplitDown',
    'onSendInterrupt',
    'onRestartFocused',
    'compact',
    'placement',
    'onTogglePlacement',
  ]);
  const store = useTerminalStore();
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

  const commitRename = (tabId: string): void => {
    local.onRenameTab(tabId, editDraft());
    setEditingTabId(null);
  };

  return (
    <div class="flex h-8 shrink-0 items-center gap-1.5 border-b border-line bg-panel/60 px-2">
      <div class="flex min-w-0 flex-1 items-center gap-1 overflow-x-auto" role="tablist">
        <For each={local.tabs}>
          {(tab) => {
            const isSelected = (): boolean => tab.id === local.activeTabId;
            const running = (): boolean => store.isTabRunningTask(tab);
            const activeCmd = (): string => store.activeTabCommand(tab);
            const elapsed = (): string => formatTaskElapsed(store.tabTaskStartedAt(tab), nowMs());
            const hasError = (): boolean => store.tabHasExitedError(tab);
            const shellLabel = (): string => tabShellLabel(tab);
            const termAttention = () =>
              isSelected() ? null : notificationCenter.terminalTabAttention(tab.panes);

            return (
              <FastTip
                label={shellLabel() !== '' ? `${tab.title} (${shellLabel()})` : tab.title}
                triggerClass="inline-flex max-w-60 shrink-0"
              >
                <div
                  role="tab"
                  aria-selected={isSelected()}
                  onClick={() => local.onSelectTab(tab.id)}
                  onDblClick={() => {
                    setEditingTabId(tab.id);
                    setEditDraft(tab.title);
                  }}
                  onAuxClick={(e) => {
                    if (e.button === 1) {
                      e.preventDefault();
                      local.onCloseTab(tab.id);
                    }
                  }}
                  class={docTabClass(isSelected(), 'group max-w-60')}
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
                        if (e.key === 'Enter') {
                          commitRename(tab.id);
                        } else if (e.key === 'Escape') {
                          setEditingTabId(null);
                        }
                      }}
                      autofocus
                      onClick={(e) => e.stopPropagation()}
                      class="h-5 w-28 px-1 py-0 text-body"
                    />
                  </Show>

                  <Show when={running() && elapsed() !== ''}>
                    <span class="shrink-0 text-code tabular-nums tnum text-muted">{elapsed()}</span>
                  </Show>

                  <Show when={tab.panes.length > 1}>
                    <FastTip label="Split pane" triggerClass="inline-flex shrink-0">
                      <span
                        class="i-mdi-view-split-vertical size-3 shrink-0 text-muted"
                        aria-hidden="true"
                      />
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
                      class={cn(
                        DOC_TAB_CLASS.closeButton,
                        'opacity-0 group-hover:opacity-100 group-focus-within:opacity-100',
                      )}
                      data-selected={isSelected() ? '' : undefined}
                    />
                  </FastTip>
                </div>
              </FastTip>
            );
          }}
        </For>

        <TerminalShellMenu onNewTab={local.onNewTab} />
      </div>

      <div class="flex shrink-0 items-center gap-0.5">
        <Show when={focusedSession()?.running_task === true}>
          <ActionTipButton
            label="Interrupt running task"
            // guard-allow no-raw-kbd: literal Ctrl+C interrupt key, not a shortcut label
            kbd="Ctrl+C"
            ariaLabel="Interrupt running task"
            onClick={local.onSendInterrupt}
            class="flex size-6 cursor-pointer items-center justify-center rounded-control text-warning transition-colors hover:bg-panel hover:text-danger"
          >
            <span class="i-mdi-stop-circle-outline size-3.5" aria-hidden="true" />
          </ActionTipButton>
        </Show>

        <ActionTipButton
          label="Split right"
          ariaLabel="Split terminal right"
          disabled={
            activeTab() === null || (activeTab()?.panes.length ?? 0) >= 2 || local.repoPath === ''
          }
          onClick={local.onSplitRight}
          class="flex size-6 cursor-pointer items-center justify-center rounded-control text-muted transition-colors hover:bg-panel hover:text-fg disabled:cursor-not-allowed disabled:opacity-50"
        >
          <span class="i-mdi-view-split-vertical size-3.5" aria-hidden="true" />
        </ActionTipButton>

        <ActionTipButton
          label="Split down"
          ariaLabel="Split terminal down"
          disabled={
            activeTab() === null || (activeTab()?.panes.length ?? 0) >= 2 || local.repoPath === ''
          }
          onClick={local.onSplitDown}
          class="flex size-6 cursor-pointer items-center justify-center rounded-control text-muted transition-colors hover:bg-panel hover:text-fg disabled:cursor-not-allowed disabled:opacity-50"
        >
          <span class="i-mdi-view-split-horizontal size-3.5" aria-hidden="true" />
        </ActionTipButton>

        <ActionTipButton
          label="Restart active shell"
          ariaLabel="Restart active shell"
          disabled={activeTab() === null}
          onClick={local.onRestartFocused}
          class="flex size-6 cursor-pointer items-center justify-center rounded-control text-muted transition-colors hover:bg-panel hover:text-fg disabled:cursor-not-allowed disabled:opacity-50"
        >
          <span class="i-mdi-refresh size-3.5" aria-hidden="true" />
        </ActionTipButton>

        <DropdownMenuRoot placement="top-end">
          <FastTip label="Terminal settings" triggerClass="inline-flex shrink-0">
            <DropdownMenuTrigger
              aria-label="Terminal settings"
              class="flex size-6 cursor-pointer items-center justify-center rounded-control text-muted hover:bg-panel hover:text-fg focus:outline-none"
            >
              <span class="i-mdi-tune-variant size-3.5" aria-hidden="true" />
            </DropdownMenuTrigger>
          </FastTip>
          <DropdownMenuContent class="min-w-52">
            <div class="flex items-center justify-between px-2 py-1">
              <span class="text-muted">Font size</span>
              <div class="flex items-center gap-1">
                <ActionTipButton
                  label="Decrease font size"
                  ariaLabel="Decrease font size"
                  onClick={() => store.zoomFont(-1)}
                  class="flex size-5 cursor-pointer items-center justify-center rounded-control text-muted transition-colors hover:bg-panel hover:text-fg"
                >
                  <span class="i-mdi-minus size-3" aria-hidden="true" />
                </ActionTipButton>
                <span class="w-8 text-center font-mono tabular-nums tnum">
                  {store.prefs().fontSize}
                </span>
                <ActionTipButton
                  label="Increase font size"
                  ariaLabel="Increase font size"
                  onClick={() => store.zoomFont(1)}
                  class="flex size-5 cursor-pointer items-center justify-center rounded-control text-muted transition-colors hover:bg-panel hover:text-fg"
                >
                  <span class="i-mdi-plus size-3" aria-hidden="true" />
                </ActionTipButton>
              </div>
            </div>
            <DropdownMenuSeparator />
            <div class="px-2 py-1 text-label">Default shell</div>
            <DropdownMenuRadioGroup
              value={store.effectiveDefaultShell()?.id ?? ''}
              onChange={(shellId) => {
                const sh = store.shells().find((s) => s.id === shellId);
                if (sh === undefined) {
                  return;
                }
                store.setDefaultShellId(sh.id);
                toast.success(`Default shell: ${sh.label}`);
              }}
            >
              <For each={store.shells()}>
                {(sh) => (
                  <DropdownMenuRadioItem value={sh.id} iconClass={sh.icon}>
                    {sh.label}
                  </DropdownMenuRadioItem>
                )}
              </For>
            </DropdownMenuRadioGroup>
            <DropdownMenuSeparator />
            <DropdownMenuRadioGroup
              value={store.prefs().cursorStyle}
              onChange={(value) => {
                const style = TERMINAL_CURSOR_STYLES.find((s) => s === value);
                if (style !== undefined) {
                  store.setCursorStyle(style);
                }
              }}
            >
              <For each={TERMINAL_CURSOR_STYLES}>
                {(style) => (
                  <DropdownMenuRadioItem value={style}>
                    <span class="capitalize">Cursor: {style}</span>
                  </DropdownMenuRadioItem>
                )}
              </For>
            </DropdownMenuRadioGroup>
            <DropdownMenuSeparator />
            <DropdownMenuCheckboxItem
              checked={store.prefs().cursorBlink}
              onChange={(next) => {
                if (next !== store.prefs().cursorBlink) {
                  store.toggleCursorBlink();
                }
              }}
            >
              Cursor blink
            </DropdownMenuCheckboxItem>
            <DropdownMenuCheckboxItem
              checked={store.prefs().copyOnSelect}
              onChange={(next) => {
                if (next !== store.prefs().copyOnSelect) {
                  store.toggleCopyOnSelect();
                }
              }}
            >
              Copy on selection
            </DropdownMenuCheckboxItem>
          </DropdownMenuContent>
        </DropdownMenuRoot>

        <Show when={local.onTogglePlacement !== undefined}>
          <ActionTipButton
            label={
              (local.placement ?? 'bottom') === 'right'
                ? 'Dock Terminal to Bottom'
                : 'Dock Terminal to Right Sidebar'
            }
            ariaLabel={
              (local.placement ?? 'bottom') === 'right'
                ? 'Dock Terminal to Bottom'
                : 'Dock Terminal to Right Sidebar'
            }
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
          </ActionTipButton>
        </Show>

        <Show when={local.compact !== true}>
          <ActionTipButton
            label={store.dock().maximized ? 'Restore terminal height' : 'Maximize terminal height'}
            ariaLabel={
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
          </ActionTipButton>

          <ActionTipButton
            label="Hide terminal"
            kbd={
              useHotkeyPrefs().format('workspace.toggleTerminal', { emptyAsBlank: true }) ||
              undefined
            }
            ariaLabel="Hide terminal"
            onClick={() => store.closeDock()}
            class="flex size-6 cursor-pointer items-center justify-center rounded-control text-muted transition-colors hover:bg-panel hover:text-fg"
          >
            <span class="i-mdi-chevron-down size-4" aria-hidden="true" />
          </ActionTipButton>
        </Show>
      </div>
    </div>
  );
}
