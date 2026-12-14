/* oxlint-disable eslint/max-lines -- Project tabs own the sortable tab strip, context menu and live connection in one component. */
import { RestrictToHorizontalAxis } from '@dnd-kit/abstract/modifiers';
import {
  AutoScroller,
  type Draggable,
  type Droppable,
  KeyboardSensor,
  PointerActivationConstraints,
  PointerSensor,
} from '@dnd-kit/dom';
import { RestrictToElement } from '@dnd-kit/dom/modifiers';
import { SortableKeyboardPlugin } from '@dnd-kit/dom/sortable';
import { DragDropProvider, type DragDropProviderProps, DragOverlay } from '@dnd-kit/solid';
import { isSortable, useSortable } from '@dnd-kit/solid/sortable';
import { type JSX, createSignal, For, Show, onCleanup, splitProps } from 'solid-js';
import { useAppContext } from '../../context/app-context';
import { FastTip, TruncateTooltip } from '../../components/ui/action-tooltip';
import { Badge } from '../../components/ui/badge';
import { Button } from '../../components/ui/button';
import { ContextMenuRoot, ContextMenuTrigger } from '../../components/ui/context-menu';
import { IconButton } from '../../components/ui/icon-button';
import { DocTab, DocTabList } from '../../components/ui/tabs';
import { toneBadgeVariant } from '../../lib/status-tone';
import { cn } from '../../lib/utils';
import { type PathDisplayStyle, repoPathKey, tabLabel } from '../../lib/repo';
import {
  formatCurrentDisplayPath,
  getPathDisplayPrefsStore,
} from '../../stores/path-display-prefs';
import { useHotkeyPrefs } from '../../stores/hotkey-prefs';
import { Capability } from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';
import { useRemotePermissions } from '../environments/use-remote-permissions';
import { requestProjectPickerIntent } from './project-picker-intent';
import {
  notificationKindTone,
  useNotificationCenter,
  type NotificationKind,
  type TabAttention,
} from '../../stores/notification-center-store';
import { normalizeTerminalRepoKey, useTerminalStore } from '../../stores/terminal-store';
import { ProjectTabContextMenu } from './project-tab-context-menu';

export interface ProjectTabsProps {
  readonly activeQueueByRepo?: Readonly<Record<string, number>>;
  readonly activeFlowsByRepo?: Readonly<Record<string, number>>;
  readonly activeChatsByRepo?: Readonly<Record<string, number>>;
}

const tabDragPlugins: DragDropProviderProps['plugins'] = (defaults) => [
  ...defaults.filter((plugin) => plugin !== AutoScroller),
  AutoScroller.configure({
    threshold: { x: 0.2, y: 0 },
    acceleration: 20,
  }),
];

interface ActiveTaskSummary {
  readonly count: number;
  readonly label: string;
}

const EMPTY_ATTENTION: TabAttention = { kind: null, count: 0, label: '' };

function attentionIconClass(kind: NotificationKind): string {
  if (kind === 'inputRequired') {
    return 'i-mdi-message-question-outline';
  }
  if (kind === 'error') {
    return 'i-mdi-alert-circle-outline';
  }
  if (kind === 'quota') {
    return 'i-mdi-gauge';
  }
  return 'i-mdi-check-circle-outline';
}

interface SortableProjectTabProps {
  readonly tab: string;
  readonly index: number;
  readonly openTabs: readonly string[];
  readonly active: boolean;
  readonly canReopenTab?: boolean;
  readonly pathDisplayStyle: PathDisplayStyle;
  readonly running: ActiveTaskSummary;
  readonly attention: TabAttention;
  readonly onSelect: (tab: string) => void;
  readonly onClose: (tab: string) => void;
  readonly onCloseOthers: (tab: string) => void;
  readonly onCloseToRight: (tab: string) => void;
  readonly onCloseAll: () => void;
  readonly onReopenTab: () => void;
  readonly onOpenTerminal: (tab: string) => void;
  readonly onRemoveFromRecents: (tab: string) => void;
}

function SortableProjectTab(props: SortableProjectTabProps): JSX.Element {
  const [local] = splitProps(props, [
    'tab',
    'index',
    'openTabs',
    'active',
    'canReopenTab',
    'pathDisplayStyle',
    'running',
    'attention',
    'onSelect',
    'onClose',
    'onCloseOthers',
    'onCloseToRight',
    'onCloseAll',
    'onReopenTab',
    'onOpenTerminal',
    'onRemoveFromRecents',
  ]);

  const sortable = useSortable({
    get id() {
      return local.tab;
    },
    get index() {
      return local.index;
    },
    group: 'project-tabs',
    // Let Solid <For> own DOM reordering via onDragOver while DragOverlay renders the floating preview.
    plugins: [SortableKeyboardPlugin],
    transition: { duration: 180, easing: 'cubic-bezier(0.25, 1, 0.5, 1)' },
    get data() {
      return { kind: 'project-tab', path: local.tab, index: local.index };
    },
  });

  const isGhost = (): boolean => sortable.isDragging() || sortable.isDropping();

  const ghostClass = (): string | undefined =>
    isGhost()
      ? 'border border-dashed border-accent/60 bg-accent/10 text-muted/60 opacity-50'
      : undefined;

  return (
    <ContextMenuRoot>
      <ContextMenuTrigger
        as={DocTab}
        ref={sortable.ref}
        active={local.active}
        data-project-tab={local.tab}
        data-dragging={sortable.isDragging() ? 'true' : undefined}
        data-ghost={isGhost() ? 'true' : undefined}
        class={cn(ghostClass(), 'group max-w-60 select-none')}
        onClick={() => local.onSelect(local.tab)}
      >
        <span class="i-mdi-source-branch size-3.5 shrink-0" aria-hidden="true" />
        <TruncateTooltip
          title={formatCurrentDisplayPath(local.tab)}
          triggerClass="min-w-0 flex-1 truncate font-medium"
        >
          <span>{tabLabel(local.openTabs, local.tab, local.pathDisplayStyle)}</span>
        </TruncateTooltip>
        <Show when={local.running.count > 0}>
          <FastTip label={local.running.label}>
            <Badge
              data-testid={`project-active-tasks-${local.tab}`}
              aria-label={local.running.label}
              variant="success"
              class="shrink-0"
            >
              <span class="relative flex size-1.5 shrink-0">
                <span class="absolute inline-flex size-full animate-ping rounded-pill bg-success opacity-75" />
                <span class="relative inline-flex size-1.5 rounded-pill bg-success" />
              </span>
              <span class="tabular-nums tnum">{local.running.count}</span>
            </Badge>
          </FastTip>
        </Show>
        <Show when={local.attention.kind}>
          {(kind) => (
            <FastTip label={local.attention.label}>
              <Badge
                data-testid={`project-tab-attention-${local.tab}`}
                aria-label={local.attention.label}
                variant={toneBadgeVariant(notificationKindTone(kind()))}
                class="shrink-0"
              >
                <span
                  class={cn(
                    attentionIconClass(kind()),
                    'size-3 shrink-0',
                    kind() === 'inputRequired' && 'animate-pulse motion-reduce:animate-none',
                  )}
                  aria-hidden="true"
                />
                <Show when={local.attention.count > 1}>
                  <span class="tabular-nums tnum">{local.attention.count}</span>
                </Show>
              </Badge>
            </FastTip>
          )}
        </Show>
        <IconButton
          icon="i-mdi-close"
          label={`Close ${local.tab}`}
          size="sm"
          onPointerDown={(e) => e.stopPropagation()}
          onClick={(e) => {
            e.stopPropagation();
            local.onClose(local.tab);
          }}
          data-active={local.active ? '' : undefined}
          class={cn(
            'transition-opacity',
            local.active
              ? 'opacity-80 hover:opacity-100'
              : 'opacity-35 group-hover:opacity-100 group-focus-within:opacity-100 focus-visible:opacity-100',
          )}
        />
      </ContextMenuTrigger>
      <ProjectTabContextMenu
        tab={local.tab}
        index={local.index}
        openTabs={local.openTabs}
        active={local.active}
        canReopenTab={local.canReopenTab}
        onClose={local.onClose}
        onCloseOthers={local.onCloseOthers}
        onCloseToRight={local.onCloseToRight}
        onCloseAll={local.onCloseAll}
        onReopenTab={local.onReopenTab}
        onOpenTerminal={local.onOpenTerminal}
        onRemoveFromRecents={local.onRemoveFromRecents}
      />
    </ContextMenuRoot>
  );
}

function RepoProjectTabs(props: ProjectTabsProps): JSX.Element {
  const [local] = splitProps(props, [
    'activeQueueByRepo',
    'activeFlowsByRepo',
    'activeChatsByRepo',
  ]);
  const [state, actions] = useAppContext();
  const terminalStore = useTerminalStore();
  const notificationCenter = useNotificationCenter();
  const pathDisplayStore = getPathDisplayPrefsStore();
  const hotkeys = useHotkeyPrefs();
  const perms = useRemotePermissions();

  const [tablistEl, setTablistEl] = createSignal<HTMLDivElement | undefined>(undefined);
  let dragStartOrder: { readonly path: string; readonly index: number } | null = null;
  let suppressClick = false;
  let resetSuppressTimer: ReturnType<typeof setTimeout> | undefined;

  onCleanup(() => {
    if (resetSuppressTimer !== undefined) {
      clearTimeout(resetSuppressTimer);
    }
  });

  const sensors = [
    PointerSensor.configure({
      activationConstraints: [new PointerActivationConstraints.Distance({ value: 5 })],
    }),
    KeyboardSensor,
  ];

  const modifiers = [
    RestrictToHorizontalAxis,
    RestrictToElement.configure({ element: () => tablistEl() ?? null }),
  ];

  const handleTablistWheel = (e: WheelEvent): void => {
    const el = tablistEl();
    if (el === undefined || el.scrollWidth <= el.clientWidth) {
      return;
    }
    if (Math.abs(e.deltaY) > Math.abs(e.deltaX) && e.deltaY !== 0) {
      el.scrollLeft += e.deltaY;
      e.preventDefault();
    }
  };

  const runningSummaryFor = (tab: string): ActiveTaskSummary => {
    const termTasks = terminalStore.runningTasksForRepo(tab);
    const key = normalizeTerminalRepoKey(tab);
    const queueCount = local.activeQueueByRepo?.[key] ?? 0;
    const flowCount = local.activeFlowsByRepo?.[key] ?? 0;
    const chatCount = local.activeChatsByRepo?.[key] ?? 0;
    const total = termTasks.length + queueCount + flowCount + chatCount;
    if (total === 0) {
      return { count: 0, label: '' };
    }
    const parts = termTasks
      .map((t) =>
        t.active_command !== undefined && t.active_command !== '' ? t.active_command : t.title,
      )
      .filter((s) => s !== '');
    if (queueCount > 0) {
      parts.push(`${queueCount} build${queueCount > 1 ? 's' : ''}`);
    }
    if (flowCount > 0) {
      parts.push(`${flowCount} flow${flowCount > 1 ? 's' : ''}`);
    }
    if (chatCount > 0) {
      parts.push(`${chatCount} chat${chatCount > 1 ? 's' : ''}`);
    }
    const detail = parts.length > 0 ? `: ${parts.join(', ')}` : '';
    return {
      count: total,
      label: `${total} active task${total > 1 ? 's' : ''}${detail}`,
    };
  };

  const attentionFor = (tab: string): TabAttention =>
    state.currentRepo === tab ? EMPTY_ATTENTION : notificationCenter.tabAttentionForRepo(tab);

  const handleSelectTab = (tab: string): void => {
    if (suppressClick) {
      return;
    }
    actions.setCurrentRepo(tab);
  };

  const handleOpenTerminal = (tab: string): void => {
    if (repoPathKey(state.currentRepo ?? '') !== repoPathKey(tab)) {
      actions.setCurrentRepo(tab);
    }
    void terminalStore.openDock(tab);
  };

  const resolveSortableMove = (operation: {
    readonly source: Draggable | null;
    readonly target: Droppable | null;
  }): {
    readonly sourceId: string;
    readonly fromIndex: number;
    readonly toIndex: number;
  } | null => {
    const { source, target } = operation;
    if (source === null || target === null || !isSortable(source) || !isSortable(target)) {
      return null;
    }
    if (source.id === target.id) {
      return null;
    }
    const sourceId = String(source.id);
    const fromIndex = state.openTabs.indexOf(sourceId);
    const toIndex = state.openTabs.indexOf(String(target.id));
    if (fromIndex < 0 || toIndex < 0 || fromIndex === toIndex) {
      return null;
    }
    return { sourceId, fromIndex, toIndex };
  };

  return (
    <>
      <FastTip
        label="Add or open project"
        kbd={hotkeys.format('workspace.projectPicker', { emptyAsBlank: true }) || undefined}
      >
        <Button
          variant="ghost"
          size="icon"
          aria-label="Add or open project"
          onClick={() => {
            requestProjectPickerIntent({ mode: 'browse' });
            actions.setPicker(true);
          }}
          class="size-7 shrink-0 hover:text-accent-fg"
        >
          <span class="i-mdi-plus size-4" aria-hidden="true" />
        </Button>
      </FastTip>
      <FastTip
        label={
          perms.can(Capability.CapAddProjects)
            ? 'New project'
            : (perms.deniedTitle(Capability.CapAddProjects) ?? 'New project')
        }
      >
        <Button
          variant="ghost"
          size="icon"
          aria-label="New project"
          disabled={!perms.can(Capability.CapAddProjects)}
          title={perms.deniedTitle(Capability.CapAddProjects)}
          onClick={() => {
            requestProjectPickerIntent({ mode: 'create' });
            actions.setPicker(true);
          }}
          class="size-7 shrink-0 hover:text-accent-fg"
        >
          <span class="i-mdi-folder-plus-outline size-4" aria-hidden="true" />
        </Button>
      </FastTip>
      <Show when={state.openTabs.length === 0}>
        <span class="text-meta px-1 whitespace-nowrap">no open projects</span>
      </Show>
      <DragDropProvider
        sensors={sensors}
        modifiers={modifiers}
        plugins={tabDragPlugins}
        onDragStart={(event) => {
          if (resetSuppressTimer !== undefined) {
            clearTimeout(resetSuppressTimer);
            resetSuppressTimer = undefined;
          }
          suppressClick = true;
          const source = event.operation.source;
          if (!isSortable(source)) {
            dragStartOrder = null;
            return;
          }
          const path = String(source.id);
          const index = state.openTabs.indexOf(path);
          dragStartOrder = index >= 0 ? { path, index } : null;
        }}
        onDragOver={(event, manager) => {
          const { status, controller, canceled } = manager.dragOperation;
          if (
            !status.dragging ||
            canceled ||
            controller === undefined ||
            controller.signal.aborted
          ) {
            return;
          }
          const move = resolveSortableMove(event.operation);
          if (move === null) {
            return;
          }
          manager.collisionObserver.disable();
          actions.reorderTab?.(move.fromIndex, move.toIndex);
          void manager.actions.setDropTarget(move.sourceId).then(() => {
            manager.collisionObserver.enable();
          });
        }}
        onDragEnd={(event) => {
          if (event.canceled && dragStartOrder !== null) {
            const currentIndex = state.openTabs.indexOf(dragStartOrder.path);
            if (currentIndex >= 0 && currentIndex !== dragStartOrder.index) {
              actions.reorderTab?.(currentIndex, dragStartOrder.index);
            }
          } else if (!event.canceled) {
            const move = resolveSortableMove(event.operation);
            if (move !== null) {
              actions.reorderTab?.(move.fromIndex, move.toIndex);
            }
          }
          dragStartOrder = null;
          resetSuppressTimer = setTimeout(() => {
            suppressClick = false;
            resetSuppressTimer = undefined;
          }, 0);
        }}
      >
        <DocTabList
          ref={setTablistEl}
          aria-label="Open projects"
          onWheel={handleTablistWheel}
          class="h-full flex-1 gap-0.5 overflow-y-hidden"
        >
          <For each={state.openTabs}>
            {(tab, index) => (
              <SortableProjectTab
                tab={tab}
                index={index()}
                openTabs={state.openTabs}
                active={state.currentRepo === tab}
                canReopenTab={state.canReopenTab}
                pathDisplayStyle={pathDisplayStore.prefs().style}
                running={runningSummaryFor(tab)}
                attention={attentionFor(tab)}
                onSelect={handleSelectTab}
                onClose={actions.closeTab}
                onCloseOthers={(t) => actions.closeOtherTabs?.(t)}
                onCloseToRight={(t) => actions.closeTabsToRight?.(t)}
                onCloseAll={() => actions.closeAllTabs?.()}
                onReopenTab={() => actions.reopenTab()}
                onOpenTerminal={handleOpenTerminal}
                onRemoveFromRecents={(t) => actions.removeRecentRepo(t)}
              />
            )}
          </For>
        </DocTabList>
        <DragOverlay dropAnimation={{ duration: 150, easing: 'cubic-bezier(0.25, 1, 0.5, 1)' }}>
          {(source) => {
            const tab = String(source.id);
            const active = () => state.currentRepo === tab;
            const running = () => runningSummaryFor(tab);
            const attention = () => attentionFor(tab);
            return (
              <div
                data-project-tab-overlay={tab}
                class={cn(
                  'pointer-events-none flex h-7 max-w-60 items-center gap-1.5 rounded-control border px-2 text-body shadow-sm select-none cursor-grabbing',
                  active()
                    ? 'border-accent/50 bg-accent-bg text-accent-fg'
                    : 'border-line bg-card text-fg',
                )}
              >
                <span class="i-mdi-source-branch size-3.5 shrink-0" aria-hidden="true" />
                <span class="min-w-0 flex-1 truncate font-medium">
                  {tabLabel(state.openTabs, tab, pathDisplayStore.prefs().style)}
                </span>
                <Show when={running().count > 0}>
                  <Badge variant="success" dot class="shrink-0">
                    <span class="tabular-nums tnum">{running().count}</span>
                  </Badge>
                </Show>
                <Show when={attention().kind}>
                  {(kind) => (
                    <Badge
                      variant={toneBadgeVariant(notificationKindTone(kind()))}
                      class="shrink-0"
                    >
                      <span
                        class={cn(attentionIconClass(kind()), 'size-3 shrink-0')}
                        aria-hidden="true"
                      />
                      <Show when={attention().count > 1}>
                        <span class="tabular-nums tnum">{attention().count}</span>
                      </Show>
                    </Badge>
                  )}
                </Show>
                <span
                  class="inline-flex size-4 shrink-0 items-center justify-center"
                  aria-hidden="true"
                >
                  <span class="i-mdi-close size-3.5" />
                </span>
              </div>
            );
          }}
        </DragOverlay>
      </DragDropProvider>
    </>
  );
}

export function ProjectTabs(props: ProjectTabsProps): JSX.Element {
  return (
    <div
      class={cn(
        'flex h-8 shrink-0 items-center gap-0.5 overflow-hidden border-b border-line-subtle bg-base px-2',
      )}
    >
      <RepoProjectTabs
        activeQueueByRepo={props.activeQueueByRepo}
        activeFlowsByRepo={props.activeFlowsByRepo}
        activeChatsByRepo={props.activeChatsByRepo}
      />
    </div>
  );
}
