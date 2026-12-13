import { For, Show, createMemo, createSignal, onCleanup, onMount, type JSX } from 'solid-js';
import { FastTip, TruncateTip } from '../../components/ui/action-tooltip';
import { Badge } from '../../components/ui/badge';
import { Button } from '../../components/ui/button';
import { EmptyState } from '../../components/ui/empty-state';
import { IconButton } from '../../components/ui/icon-button';
import {
  PopoverBody,
  PopoverContent,
  PopoverHeader,
  PopoverRoot,
  PopoverTrigger,
} from '../../components/ui/popover';
import { RowButton } from '../../components/ui/row-button';
import {
  SegmentedControl,
  type SegmentedControlOption,
} from '../../components/ui/segmented-control';
import { StatusDot } from '../../components/ui/status-dot';
import { useAppContext } from '../../context/app-context';
import { repoDisplayName } from '../../lib/canvas-project';
import { createAppHotkey } from '../../lib/hotkeys';
import { isLocalEnv } from '../../lib/api/env-runtime';
import { navigateToNotificationTarget } from '../../lib/notification-navigation';
import { onPaletteCommand } from '../../lib/palette-events';
import { toneTintClass } from '../../lib/status-tone';
import { cn } from '../../lib/utils';
import { useHotkeyPrefs } from '../../stores/hotkey-prefs';
import { loadWorkflowBySlug } from '../../stores/flow-store';
import {
  notificationKindTone,
  useNotificationCenter,
  type NotificationItem,
  type NotificationKind,
  type NotificationSource,
} from '../../stores/notification-center-store';
import { useTerminalStore } from '../../stores/terminal-store';
import { formatRelativeChatTime } from '../chats/chats-types';

type NotificationFilter = 'all' | 'unread' | 'input' | 'done';

const SOURCE_LABEL: Readonly<Record<NotificationSource, string>> = {
  chat: 'Chats',
  queue: 'Chats',
  flow: 'Flows',
  terminal: 'Terminal',
};

function formatBadgeCount(count: number): string {
  return count > 99 ? '99+' : String(count);
}

function matchesFilter(item: NotificationItem, filter: NotificationFilter): boolean {
  if (filter === 'unread') {
    return !item.read;
  }
  if (filter === 'input') {
    return item.kind === 'inputRequired' && !item.resolved;
  }
  if (filter === 'done') {
    return item.kind === 'taskDone';
  }
  return true;
}

function severityPillClass(kind: NotificationKind | null): string {
  if (kind === null) {
    return 'bg-panel text-muted';
  }
  return toneTintClass(notificationKindTone(kind));
}

export function NotificationCenter(): JSX.Element {
  const [state, actions] = useAppContext();
  const center = useNotificationCenter();
  const terminalStore = useTerminalStore();
  const hotkeys = useHotkeyPrefs();

  const [open, setOpen] = createSignal(false);
  const [filter, setFilter] = createSignal<NotificationFilter>('all');
  const [nowMs, setNowMs] = createSignal(Date.now());

  onMount(() => {
    const timer = window.setInterval(() => setNowMs(Date.now()), 30_000);
    const offPalette = onPaletteCommand((cmd) => {
      if (cmd.type === 'notifications-toggle') {
        setOpen((prev) => !prev);
      } else if (cmd.type === 'notifications-mark-all-read') {
        center.markAllRead();
      }
    });
    onCleanup(() => {
      window.clearInterval(timer);
      offPalette();
    });
  });

  createAppHotkey('workspace.notifications', () => {
    setOpen((prev) => !prev);
  });

  const unreadCount = (): number => center.unreadCount();
  const highestSeverity = (): NotificationKind | null => center.highestUnreadSeverity();

  const filteredItems = createMemo(() => {
    const activeFilter = filter();
    return center.items().filter((item) => matchesFilter(item, activeFilter));
  });

  const filterOptions = createMemo<readonly SegmentedControlOption[]>(() => {
    const all = center.items();
    const unread = all.filter((i) => !i.read).length;
    const input = all.filter((i) => i.kind === 'inputRequired' && !i.resolved).length;
    const done = all.filter((i) => i.kind === 'taskDone').length;
    return [
      { value: 'all', label: `All (${all.length})` },
      { value: 'unread', label: unread > 0 ? `Unread (${unread})` : 'Unread' },
      { value: 'input', label: input > 0 ? `Input (${input})` : 'Input' },
      { value: 'done', label: done > 0 ? `Done (${done})` : 'Done' },
    ];
  });

  const openNotificationTarget = (item: NotificationItem): void => {
    setOpen(false);
    if (item.kind === 'quota') {
      center.markRead(item.id);
      actions.openSettings('usage');
      return;
    }
    navigateToNotificationTarget(item, {
      getCurrentRepo: () => state.currentRepo,
      setCurrentRepo: (repoPath) => actions.setCurrentRepo(repoPath),
      setScreen: (screen) => actions.setScreen(screen),
      navigateCanvas: (patch) => actions.navigateCanvas(patch),
      openTerminalDock: (repoPath) => terminalStore.openDock(repoPath),
      selectTerminalTabBySession: (repoPath, sessionId) =>
        terminalStore.selectTabBySession(repoPath, sessionId),
      loadWorkflowBySlug: (slug) => loadWorkflowBySlug(slug),
      markReadById: (id) => center.markRead(id),
    });
  };

  const triggerLabel = (): string => {
    const count = unreadCount();
    return count > 0 ? `Notifications (${count} unread)` : 'Notifications';
  };

  return (
    <PopoverRoot open={open()} onOpenChange={setOpen} placement="bottom-end" gutter={8}>
      <FastTip
        label={triggerLabel()}
        kbd={hotkeys.format('workspace.notifications', { emptyAsBlank: true }) || undefined}
        triggerClass="inline-flex shrink-0"
      >
        <PopoverTrigger
          aria-label={triggerLabel()}
          data-testid="notification-center-trigger"
          class={cn(
            'relative inline-flex size-control-md cursor-pointer items-center justify-center rounded-control transition-fast select-none',
            open() ? 'bg-accent/14 text-accent-text' : 'text-muted hover:bg-fg/8 hover:text-fg',
          )}
        >
          <span
            class={cn(
              unreadCount() > 0 ? 'i-mdi-bell-badge-outline' : 'i-mdi-bell-outline',
              'size-4',
            )}
            aria-hidden="true"
          />
          <Show when={unreadCount() > 0}>
            <span
              data-testid="notification-center-badge"
              class={cn(
                'absolute -right-1 -top-1 rounded-pill border border-line px-1 text-dense font-medium leading-tight tabular-nums tnum',
                severityPillClass(highestSeverity()),
              )}
            >
              {formatBadgeCount(unreadCount())}
            </span>
          </Show>
        </PopoverTrigger>
      </FastTip>

      <PopoverContent size="lg" data-testid="notification-center-popover">
        <PopoverHeader
          title={
            <span class="flex items-center gap-2">
              <span>Notifications</span>
              <Show when={!isLocalEnv()}>
                <span class="text-meta text-muted" data-testid="notification-center-scope">
                  This machine
                </span>
              </Show>
              <Show when={unreadCount() > 0}>
                <Badge variant={highestSeverity() === 'inputRequired' ? 'warning' : 'info'}>
                  <span class="tabular-nums tnum">{unreadCount()} unread</span>
                </Badge>
              </Show>
            </span>
          }
          actions={
            <>
              <Button
                variant="ghost"
                size="sm"
                disabled={unreadCount() === 0}
                onClick={() => center.markAllRead()}
              >
                Mark all read
              </Button>
              <IconButton
                icon="i-mdi-broom"
                label="Clear all notifications"
                size="sm"
                disabled={center.items().length === 0}
                onClick={() => center.clearAll()}
              />
              <IconButton
                icon="i-mdi-cog-outline"
                label="Notification settings"
                size="sm"
                onClick={() => {
                  setOpen(false);
                  actions.openSettings('notifications');
                }}
              />
            </>
          }
        />

        <div class="mb-2">
          <SegmentedControl
            size="sm"
            fullWidth
            aria-label="Filter notifications"
            value={filter()}
            onChange={(value) => {
              if (value === 'all' || value === 'unread' || value === 'input' || value === 'done') {
                setFilter(value);
              }
            }}
            options={filterOptions()}
          />
        </div>

        <PopoverBody class="max-h-96 space-y-0.5 pr-0.5">
          <Show
            when={filteredItems().length > 0}
            fallback={
              <EmptyState
                variant="compact"
                icon="i-mdi-bell-check-outline"
                title={
                  center.items().length === 0 ? 'No notifications yet' : 'No matching notifications'
                }
                hint={
                  center.items().length === 0
                    ? 'Done work and prompts appear here.'
                    : 'Switch filters to view earlier activity.'
                }
              />
            }
          >
            <For each={filteredItems()}>
              {(item) => {
                const tone = () => notificationKindTone(item.kind);
                const sourceMeta = () => {
                  const repo = item.repoPath.trim();
                  const src = SOURCE_LABEL[item.source];
                  return repo !== '' ? `${src} · ${repoDisplayName(repo)}` : src;
                };
                return (
                  <div
                    data-testid={`notification-row-${item.id}`}
                    class={cn(
                      'group flex items-start gap-1.5 rounded-card px-2 py-1.5 transition-fast',
                      !item.read ? 'bg-accent/6 hover:bg-accent/10' : 'hover:bg-fg/5',
                    )}
                  >
                    <RowButton
                      onClick={() => openNotificationTarget(item)}
                      class="h-auto min-w-0 flex-1 items-start gap-2 px-0 py-0 text-left hover:bg-transparent"
                    >
                      <span class="mt-1.5 flex shrink-0 items-center">
                        <Show
                          when={item.kind !== 'quota'}
                          fallback={
                            <span
                              class="i-mdi-gauge size-3.5 text-warning"
                              aria-hidden="true"
                              data-testid="notification-quota-icon"
                            />
                          }
                        >
                          <StatusDot
                            tone={tone()}
                            pulse={item.kind === 'inputRequired' && !item.resolved}
                          />
                        </Show>
                      </span>
                      <span class="min-w-0 flex-1">
                        <span class="flex items-center justify-between gap-2">
                          <TruncateTip
                            title={item.title}
                            triggerClass={cn(
                              'min-w-0 flex-1 truncate text-body',
                              !item.read ? 'font-semibold text-fg' : 'text-fg',
                            )}
                          >
                            {item.title}
                          </TruncateTip>
                          <span class="shrink-0 text-dense text-muted tabular-nums tnum">
                            {formatRelativeChatTime(item.createdAt, nowMs())}
                          </span>
                        </span>
                        <Show when={item.body !== ''}>
                          <span class="block truncate text-meta text-muted">{item.body}</span>
                        </Show>
                        <span class="mt-0.5 flex items-center gap-1.5 text-dense text-muted">
                          <span class="truncate">{sourceMeta()}</span>
                          <Show when={!item.read}>
                            <span
                              class="size-1.5 shrink-0 rounded-pill bg-accent"
                              aria-hidden="true"
                            />
                          </Show>
                        </span>
                      </span>
                    </RowButton>

                    <span class="flex shrink-0 items-center gap-0.5 opacity-0 transition-fast group-hover:opacity-100 group-focus-within:opacity-100">
                      <Show when={!item.read}>
                        <IconButton
                          size="sm"
                          icon="i-mdi-check"
                          label="Mark as read"
                          onClick={(e) => {
                            e.stopPropagation();
                            center.markRead(item.id);
                          }}
                        />
                      </Show>
                      <IconButton
                        size="sm"
                        icon="i-mdi-close"
                        label="Dismiss notification"
                        onClick={(e) => {
                          e.stopPropagation();
                          center.dismiss(item.id);
                        }}
                      />
                    </span>
                  </div>
                );
              }}
            </For>
          </Show>
        </PopoverBody>
      </PopoverContent>
    </PopoverRoot>
  );
}
