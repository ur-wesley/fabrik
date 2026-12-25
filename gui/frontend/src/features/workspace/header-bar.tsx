import { For, Show, onCleanup, splitProps } from 'solid-js';
import type { JSX } from 'solid-js';
import { AppIcon } from '../../components/ui/app-icon';
import { FastTip } from '../../components/ui/action-tooltip';
import { IconButton } from '../../components/ui/icon-button';
import { RowButton } from '../../components/ui/row-button';
import { StatusDot } from '../../components/ui/status-dot';
import { useAppContext } from '../../context/app-context';
import { useOptionalMainLayoutProps } from '../../context/main-layout-props';
import { preloadScreenModule } from '../../app-screen-outlet';
import { isChatAvailable } from '../../lib/embed';
import { pauseIdlePrefetch, prefetchScreen } from '../../lib/route-prefetch';
import { createStoreStatus } from '../../lib/store-status';
import { cn } from '../../lib/utils';
import { NAV_ACTION_FOR_SCREEN } from '../../lib/hotkey-format';
import { useHotkeyPrefs } from '../../stores/hotkey-prefs';
import {
  notificationKindTone,
  useNotificationCenter,
  type TabAttention,
} from '../../stores/notification-center-store';
import { useNotificationPrefs } from '../../stores/notification-prefs';
import type { Screen } from '../../types/workspace';
import { NotificationCenter } from './notification-center';
import { WindowChrome } from './window-chrome';

interface PrimaryNavItem {
  readonly id: Screen;
  readonly label: string;
  readonly icon: string;
}

export interface HeaderBarBadges {
  readonly overview?: number;
  readonly next?: number;
  readonly tasks?: number;
  readonly team?: number;
  readonly chats?: number;
  readonly graph?: number;
  readonly flows?: number;
  readonly improve?: number;
  readonly ideas?: number;
  readonly drop?: number;
  readonly memory?: number;
  readonly lookup?: number;
  readonly settings?: number;
}

export interface HeaderBarProps {
  readonly badges?: HeaderBarBadges;
}

/** The one toolbar pill per header zone. Zones are separated by spacing, not extra boxes. */
const headerPillClass =
  'surface-toolbar flex h-8 items-center gap-0.5 rounded-card border border-line-subtle p-0.5';

const headerDividerClass = 'mx-0.5 h-4 w-px shrink-0 bg-line-subtle';

function formatBadge(count: number): string {
  if (count > 99) {
    return '99+';
  }
  return String(count);
}

type NavLabelBreakpoint = 'primary' | 'utility';

const navButtonResponsiveClasses: Record<NavLabelBreakpoint, string> = {
  primary: 'min-[1200px]:w-auto min-[1200px]:gap-1.5 min-[1200px]:px-1.5',
  utility: 'min-[1440px]:w-auto min-[1440px]:gap-1.5 min-[1440px]:px-1.5',
};

const navLabelResponsiveClasses: Record<NavLabelBreakpoint, string> = {
  primary: 'min-[1200px]:inline',
  utility: 'min-[1440px]:inline',
};

const navBadgeResponsiveClasses: Record<NavLabelBreakpoint, string> = {
  primary: 'min-[1200px]:static min-[1200px]:px-1.5 min-[1200px]:leading-tight',
  utility: 'min-[1440px]:static min-[1440px]:px-1.5 min-[1440px]:leading-tight',
};

const navAttentionResponsiveClasses: Record<NavLabelBreakpoint, string> = {
  primary: 'min-[1200px]:static min-[1200px]:ring-0',
  utility: 'min-[1440px]:static min-[1440px]:ring-0',
};

interface NavButtonProps {
  readonly item: PrimaryNavItem;
  readonly labelBreakpoint: NavLabelBreakpoint;
  readonly active: boolean;
  readonly badge?: number;
  readonly attention?: TabAttention;
  readonly onSelect: () => void;
  readonly onWarm?: () => void;
  readonly onPrefetch?: () => void;
}

/** Data prefetch waits this long after hover/focus so a fast sweep across the navbar costs one or two warmups, not thirty. */
const NAV_HOVER_PREFETCH_DELAY_MS = 60;

/** Responsive screen switch: shows icon + label on wide widths and collapses to icon-only on narrow widths; tooltip keeps label + hotkey. */
function NavButton(props: NavButtonProps): JSX.Element {
  const [local] = splitProps(props, [
    'item',
    'labelBreakpoint',
    'active',
    'badge',
    'attention',
    'onSelect',
    'onWarm',
    'onPrefetch',
  ]);
  const hotkeys = useHotkeyPrefs();
  const count = (): number => local.badge ?? 0;
  const attentionKind = () => local.attention?.kind ?? null;
  const tooltipLabel = (): string => {
    const att = local.attention;
    if (att && att.kind !== null && att.label !== '') {
      return `${local.item.label} · ${att.label}`;
    }
    return local.item.label;
  };

  let dataPrefetchTimer: number | undefined;

  const cancelDataPrefetch = (): void => {
    if (dataPrefetchTimer !== undefined) {
      window.clearTimeout(dataPrefetchTimer);
      dataPrefetchTimer = undefined;
    }
  };

  /** Hover/focus warms the chunk now; the data prefetch settles behind a short debounce. */
  const warmOnHover = (): void => {
    cancelDataPrefetch();
    local.onWarm?.();
    dataPrefetchTimer = window.setTimeout(() => {
      dataPrefetchTimer = undefined;
      local.onPrefetch?.();
    }, NAV_HOVER_PREFETCH_DELAY_MS);
  };

  onCleanup(cancelDataPrefetch);

  return (
    <IconButton
      icon={local.item.icon}
      label={tooltipLabel()}
      shortcut={
        hotkeys.format(NAV_ACTION_FOR_SCREEN[local.item.id], { emptyAsBlank: true }) || undefined
      }
      variant="toolbar"
      active={local.active}
      aria-current={local.active ? 'page' : undefined}
      onClick={local.onSelect}
      onPointerEnter={warmOnHover}
      onFocus={warmOnHover}
      onPointerLeave={cancelDataPrefetch}
      onBlur={cancelDataPrefetch}
      class={cn(
        'relative shrink-0 size-control-md',
        navButtonResponsiveClasses[local.labelBreakpoint],
      )}
    >
      <span
        class={cn(
          'hidden whitespace-nowrap text-meta font-medium leading-none text-current',
          navLabelResponsiveClasses[local.labelBreakpoint],
        )}
      >
        {local.item.label}
      </span>
      <Show when={count() > 0}>
        <span
          class={cn(
            'absolute -right-1 -top-1 rounded-pill bg-fg/8 px-1 text-meta font-medium tabular-nums tnum text-muted',
            navBadgeResponsiveClasses[local.labelBreakpoint],
          )}
        >
          {formatBadge(count())}
        </span>
      </Show>
      <Show when={attentionKind()}>
        {(kind) => (
          <StatusDot
            tone={notificationKindTone(kind())}
            pulse={kind() === 'inputRequired'}
            data-testid={`nav-attention-${local.item.id}`}
            class={cn(
              'absolute ring-1 ring-base',
              count() > 0 ? '-bottom-0.5 -right-0.5' : 'right-0.5 top-0.5',
              navAttentionResponsiveClasses[local.labelBreakpoint],
            )}
          />
        )}
      </Show>
    </IconButton>
  );
}

const primaryNav: readonly PrimaryNavItem[] = [
  { id: 'chats', label: 'Chat', icon: 'i-mdi-forum-outline' },
  { id: 'overview', label: 'Overview', icon: 'i-mdi-view-dashboard-outline' },
  { id: 'graph', label: 'Canvas', icon: 'i-mdi-graph-outline' },
  { id: 'tasks', label: 'Tasks', icon: 'i-mdi-checkbox-marked-outline' },
  { id: 'team', label: 'Team', icon: 'i-mdi-account-group-outline' },
  { id: 'flows', label: 'Flows', icon: 'i-mdi-sitemap-outline' },
  { id: 'next', label: 'Next', icon: 'i-mdi-star-four-points' },
  { id: 'improve', label: 'Improve', icon: 'i-mdi-auto-fix' },
  { id: 'ideas', label: 'Ideas', icon: 'i-mdi-lightbulb-outline' },
];

/** Chat stays in slot #1; the lenses after the divider mirror the Visualization & Control order. */
const chatNavItem: PrimaryNavItem = primaryNav[0] ?? {
  id: 'chats',
  label: 'Chat',
  icon: 'i-mdi-forum-outline',
};
const lensNavItems: readonly PrimaryNavItem[] = primaryNav.slice(1);

const utilityNav: readonly PrimaryNavItem[] = [
  { id: 'memory', label: 'Memory', icon: 'i-mdi-brain' },
  { id: 'lookup', label: 'Lookup', icon: 'i-mdi-compass-outline' },
  { id: 'settings', label: 'Settings', icon: 'i-mdi-cog-outline' },
];

function badgeFor(tab: Screen, badges: HeaderBarBadges | undefined, tasksLive: number): number {
  const override = badges?.[tab];
  if (typeof override === 'number') {
    return override;
  }
  if (tab === 'tasks') {
    return tasksLive;
  }
  return 0;
}

/** Chunk warm only: idempotent and cheap, so sweeping the navbar never issues a duplicate fetch. */
function warmScreenModule(targetScreen: Screen): void {
  void preloadScreenModule(targetScreen);
}

export function HeaderBar(props: HeaderBarProps): JSX.Element {
  const [local] = splitProps(props, ['badges']);
  const [state, actions] = useAppContext();
  const layout = useOptionalMainLayoutProps();
  const notificationStore = useNotificationPrefs();
  const notificationCenter = useNotificationCenter();
  const hotkeys = useHotkeyPrefs();
  const status = createStoreStatus(() => state.currentRepo);

  const prefetchNavTarget = (targetScreen: Screen): void => {
    if (state.screen === targetScreen) {
      return;
    }
    prefetchScreen(targetScreen, {
      repo: state.currentRepo,
      boardId: layout?.activeBoardId() ?? state.canvas.boardId ?? null,
      projectId: layout?.activeProjectId() ?? null,
      repoInitialized: state.repoInitialized,
      memFilterProject: state.memFilterProject,
    });
  };

  /** Any tab click pauses background idle prefetch so the transition is not competing with warmup work. */
  const navigateTo = (targetScreen: Screen): void => {
    pauseIdlePrefetch(400);
    actions.setScreen(targetScreen);
  };

  const dropCount = (): number => local.badges?.drop ?? 0;
  const tasksLive = (): number => status.issueCount() ?? 0;
  const soundsEnabled = (): boolean => notificationStore.prefs().soundsEnabled;

  return (
    <header class="chrome-header h-11 shrink-0 overflow-hidden px-2.5 flex items-center gap-3">
      {/* Zone 1: brand + primary navigation */}
      <div class="wails-no-drag flex min-w-0 items-center gap-2">
        <FastTip
          label="Project Overview"
          kbd={hotkeys.format('nav.overview', { emptyAsBlank: true }) || undefined}
        >
          <RowButton
            aria-label="Project Overview"
            onClick={() => actions.setScreen('overview')}
            class="flex h-8 w-auto shrink-0 cursor-pointer items-center gap-2 rounded-control px-1.5 transition-fast hover:bg-panel"
          >
            <AppIcon class="size-7 shrink-0" />
            <span class="font-display tracking-tight text-title leading-none text-fg">Fabrik</span>
          </RowButton>
        </FastTip>
        <nav
          aria-label="Primary"
          class={cn(headerPillClass, 'min-w-0 overflow-x-auto no-scrollbar')}
        >
          <IconButton
            icon="i-mdi-chevron-left"
            label="Navigate back"
            shortcut={hotkeys.format('workspace.navBack', { emptyAsBlank: true }) || undefined}
            disabled={!state.canGoBack}
            onClick={() => actions.goBack()}
          />
          <IconButton
            icon="i-mdi-chevron-right"
            label="Navigate forward"
            shortcut={hotkeys.format('workspace.navForward', { emptyAsBlank: true }) || undefined}
            disabled={!state.canGoForward}
            onClick={() => actions.goForward()}
          />
          <span class={headerDividerClass} aria-hidden="true" />
          <Show when={isChatAvailable()}>
            <NavButton
              item={chatNavItem}
              labelBreakpoint="primary"
              active={state.screen === chatNavItem.id}
              badge={badgeFor(chatNavItem.id, local.badges, tasksLive())}
              attention={
                state.screen === chatNavItem.id
                  ? undefined
                  : notificationCenter.screenAttentionForRepo(chatNavItem.id, state.currentRepo)
              }
              onSelect={() => navigateTo(chatNavItem.id)}
              onWarm={() => warmScreenModule(chatNavItem.id)}
              onPrefetch={() => prefetchNavTarget(chatNavItem.id)}
            />
            <span class={headerDividerClass} aria-hidden="true" />
          </Show>
          <For each={lensNavItems}>
            {(item) => (
              <NavButton
                item={item}
                labelBreakpoint="primary"
                active={state.screen === item.id}
                badge={badgeFor(item.id, local.badges, tasksLive())}
                attention={
                  state.screen === item.id
                    ? undefined
                    : notificationCenter.screenAttentionForRepo(item.id, state.currentRepo)
                }
                onSelect={() => navigateTo(item.id)}
                onWarm={() => warmScreenModule(item.id)}
                onPrefetch={() => prefetchNavTarget(item.id)}
              />
            )}
          </For>
        </nav>
      </div>

      {/* Zone 2: draggable caption (no pill) */}
      <div class="wails-drag wails-nc-caption min-w-4 flex-1 self-stretch" aria-hidden="true" />

      {/* Zone 3: screens + quick actions (one pill), then window controls */}
      <div class="wails-no-drag flex shrink-0 items-center gap-3">
        <div class={headerPillClass} role="group" aria-label="Workspace">
          <nav aria-label="Screens" class="flex items-center gap-0.5">
            <For each={utilityNav}>
              {(item) => (
                <NavButton
                  item={item}
                  labelBreakpoint="utility"
                  active={state.screen === item.id}
                  badge={badgeFor(item.id, local.badges, tasksLive())}
                  onSelect={() => navigateTo(item.id)}
                  onWarm={() => warmScreenModule(item.id)}
                  onPrefetch={() => prefetchNavTarget(item.id)}
                />
              )}
            </For>
          </nav>
          <span class={headerDividerClass} aria-hidden="true" />
          <IconButton
            icon="i-mdi-tray-arrow-down"
            label="Toggle Drop drawer"
            shortcut={hotkeys.format('workspace.dropDrawer', { emptyAsBlank: true }) || undefined}
            variant="toolbar"
            active={state.dropDrawerOpen}
            onClick={() => actions.toggleDropDrawer()}
            class="relative"
          >
            <Show when={dropCount() > 0}>
              <span class="absolute -right-1 -top-1 rounded-pill bg-fg/8 px-1 text-meta font-medium tabular-nums tnum text-muted">
                {formatBadge(dropCount())}
              </span>
            </Show>
          </IconButton>
          <IconButton
            icon="i-mdi-plus"
            label="New Idea or Root"
            shortcut={hotkeys.format('workspace.newRoot', { emptyAsBlank: true }) || undefined}
            onClick={() => actions.requestNewRoot()}
          />
          <IconButton
            icon={soundsEnabled() ? 'i-mdi-volume-high' : 'i-mdi-volume-off'}
            label={soundsEnabled() ? 'Mute calm sounds' : 'Unmute calm sounds'}
            variant="toolbar"
            active={!soundsEnabled()}
            onClick={() => notificationStore.toggleSounds()}
          />
          <NotificationCenter />
        </div>

        <WindowChrome />
      </div>
    </header>
  );
}
