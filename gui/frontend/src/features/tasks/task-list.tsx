/**
 * TaskList: Linear-style grouped task list. One collapsible header per lane,
 * dense rows beneath, and inline quick-create for the Backlog and Ready lanes.
 */

import { createMemo, createSignal, For, Show, type JSX } from 'solid-js';
import type { CanvasQueueJob } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import { Button } from '../../components/ui/button';
import { IconButton } from '../../components/ui/icon-button';
import { Input } from '../../components/ui/input';
import { isEditable } from '../../lib/shortcuts';
import { cn } from '../../lib/utils';
import type { CanvasThought } from '../../types/canvas';
import type { Issue, IssuePriority } from '../../types/issue';
import { TaskListRow, type TaskMenuKind } from './task-list-row';
import {
  groupIssuesByLane,
  loadCollapsedLanes,
  saveCollapsedLanes,
  toggleInSet,
} from './task-list-model';
import type { TaskTableActions } from './task-menu-model';
import type { TaskLane, TaskLaneConfig } from './task-model';

export interface TaskListProps {
  readonly issues: readonly Issue[];
  readonly laneOf: (issue: Issue) => TaskLane;
  readonly hasBoard: boolean;
  readonly latestJobByIssueId?: ReadonlyMap<string, CanvasQueueJob>;
  readonly thoughtsByIssueId?: ReadonlyMap<string, readonly CanvasThought[]>;
  readonly selectedId: string | null;
  readonly onSelect: (id: string) => void;
  readonly onHighlight: (id: string) => void;
  readonly onOpenJob?: (jobId: string) => void;
  readonly onOpenThought?: (thoughtId: string) => void;
  readonly onQuickCreate?: (lane: 'backlog' | 'ready', title: string) => Promise<void>;
  readonly onSetPriority: (id: string, priority: IssuePriority) => void;
  readonly actions: TaskTableActions;
}

type QuickLane = 'backlog' | 'ready';

function canQuickCreate(lane: TaskLane): lane is QuickLane {
  return lane === 'backlog' || lane === 'ready';
}

export function TaskList(props: TaskListProps): JSX.Element {
  const groups = createMemo(() => groupIssuesByLane(props.issues, props.laneOf));
  const [collapsed, setCollapsed] = createSignal<ReadonlySet<TaskLane>>(loadCollapsedLanes());
  const [quickLane, setQuickLane] = createSignal<QuickLane | null>(null);
  const [quickTitle, setQuickTitle] = createSignal('');
  const [quickBusy, setQuickBusy] = createSignal(false);
  let container: HTMLDivElement | undefined;
  const [openMenu, setOpenMenu] = createSignal<{
    readonly id: string;
    readonly kind: TaskMenuKind;
  } | null>(null);

  /** Issues in non-collapsed groups, in rendered order. */
  const visibleIssues = (): readonly Issue[] =>
    groups()
      .filter((group) => !collapsed().has(group.lane.key))
      .flatMap((group) => group.issues);

  const moveHighlight = (delta: number): void => {
    const list = visibleIssues();
    if (list.length === 0) return;
    const current = list.findIndex((issue) => issue.id === props.selectedId);
    const fallback = delta > 0 ? 0 : list.length - 1;
    const wrapped = (current + delta + list.length) % list.length;
    const target = current < 0 ? fallback : wrapped;
    const item = list[target];
    if (item === undefined) return;
    props.onHighlight(item.id);
    document.getElementById('task-row-'.concat(item.id))?.scrollIntoView?.({ block: 'nearest' });
  };

  const openMenuForSelected = (kind: TaskMenuKind): void => {
    const id = props.selectedId;
    if (id === null || !visibleIssues().some((issue) => issue.id === id)) return;
    setOpenMenu({ id, kind });
  };

  const setRowMenuOpen = (id: string, kind: TaskMenuKind, open: boolean): void => {
    const current = openMenu();
    if (open) {
      setOpenMenu({ id, kind });
    } else if (current !== null && current.id === id && current.kind === kind) {
      setOpenMenu(null);
    }
  };

  const handleKeyDown = (event: KeyboardEvent): void => {
    if (event.ctrlKey || event.metaKey || event.altKey) return;
    if (isEditable(event.target)) return;
    if (!(event.target instanceof Node) || container?.contains(event.target) !== true) return;
    const onButton = event.target instanceof HTMLButtonElement;
    switch (event.key) {
      case 'j':
      case 'J':
        event.preventDefault();
        moveHighlight(1);
        return;
      case 'ArrowDown':
        // Row menu triggers own ArrowDown (opens the menu); do not also move the highlight.
        if (onButton) return;
        event.preventDefault();
        moveHighlight(1);
        return;
      case 'k':
      case 'K':
        event.preventDefault();
        moveHighlight(-1);
        return;
      case 'ArrowUp':
        if (onButton) return;
        event.preventDefault();
        moveHighlight(-1);
        return;
      case 'Enter':
        if (event.target instanceof HTMLButtonElement) return;
        if (props.selectedId !== null && visibleIssues().some((i) => i.id === props.selectedId)) {
          event.preventDefault();
          props.onSelect(props.selectedId);
        }
        return;
      case 's':
      case 'S':
        if (props.selectedId !== null && visibleIssues().some((i) => i.id === props.selectedId)) {
          event.preventDefault();
          openMenuForSelected('status');
        }
        return;
      case 'p':
      case 'P':
        if (props.selectedId !== null && visibleIssues().some((i) => i.id === props.selectedId)) {
          event.preventDefault();
          openMenuForSelected('priority');
        }
        return;
      default:
        return;
    }
  };

  const toggleCollapsed = (lane: TaskLane): void => {
    // The quick-create draft lives inside an expanded lane; collapsing drops it.
    if (canQuickCreate(lane) && quickLane() === lane) closeQuick();
    const next = toggleInSet(collapsed(), lane);
    setCollapsed(next);
    saveCollapsedLanes(next);
  };

  const openQuick = (lane: QuickLane): void => {
    setQuickTitle('');
    setQuickLane(lane);
  };

  const closeQuick = (): void => {
    setQuickLane(null);
    setQuickTitle('');
  };

  const submitQuick = async (lane: QuickLane): Promise<void> => {
    const fn = props.onQuickCreate;
    const title = quickTitle().trim();
    if (fn === undefined || quickBusy() || title === '') return;
    setQuickBusy(true);
    try {
      await fn(lane, title);
      closeQuick();
    } catch {
      // Keep the draft open so the user can retry; the controller already reports the error.
    } finally {
      setQuickBusy(false);
    }
  };

  const renderHeader = (group: {
    readonly lane: TaskLaneConfig;
    readonly issues: readonly Issue[];
  }): JSX.Element => {
    const isCollapsed = (): boolean => collapsed().has(group.lane.key);
    const canAdd = (): boolean =>
      canQuickCreate(group.lane.key) && props.onQuickCreate !== undefined;
    return (
      <div
        data-lane={group.lane.key}
        class="sticky top-0 z-1 flex h-8 items-center gap-2 border-b border-line-subtle bg-panel px-3"
      >
        <Button
          type="button"
          variant="ghost"
          size="sm"
          aria-expanded={!isCollapsed()}
          onClick={() => toggleCollapsed(group.lane.key)}
          class="min-w-0 flex-1 justify-start gap-2 px-0"
        >
          <span
            class={cn(
              'size-3.5 shrink-0 text-muted',
              isCollapsed() ? 'i-mdi-chevron-right' : 'i-mdi-chevron-down',
            )}
            aria-hidden="true"
          />
          <span class={cn(group.lane.icon, 'size-3.5 shrink-0 text-muted')} aria-hidden="true" />
          <span class="truncate text-dense font-semibold text-fg">{group.lane.label}</span>
          <span class="text-dense text-muted">{group.issues.length}</span>
        </Button>
        <Show when={canAdd()}>
          <IconButton
            icon="i-mdi-plus"
            label={'Add to '.concat(group.lane.label)}
            size="sm"
            onClick={() => {
              const key = group.lane.key;
              if (canQuickCreate(key)) openQuick(key);
            }}
          />
        </Show>
      </div>
    );
  };

  return (
    <div
      class="min-h-0 flex-1 overflow-auto outline-none"
      tabIndex={0}
      aria-label="Task list — J/K move, Enter opens, S status, P priority"
      ref={(el) => {
        container = el;
      }}
      onKeyDown={handleKeyDown}
    >
      <For each={groups()}>
        {(group) => (
          <section>
            {renderHeader(group)}
            <Show when={!collapsed().has(group.lane.key)}>
              <Show
                when={
                  quickLane() === group.lane.key && canQuickCreate(group.lane.key)
                    ? group.lane.key
                    : undefined
                }
              >
                <form
                  class="border-b border-line-subtle px-3 py-1.5"
                  onSubmit={(event) => {
                    event.preventDefault();
                    if (canQuickCreate(group.lane.key)) void submitQuick(group.lane.key);
                  }}
                >
                  <Input
                    aria-label={`Quick add to ${group.lane.label}`}
                    placeholder="Task title — Enter to add, Esc to cancel"
                    value={quickTitle()}
                    disabled={quickBusy()}
                    ref={(el) => {
                      // `autofocus` is ignored for elements inserted after load.
                      queueMicrotask(() => el.focus());
                    }}
                    onInput={(event) => setQuickTitle(event.currentTarget.value)}
                    onKeyDown={(event) => {
                      if (event.key === 'Escape') {
                        event.preventDefault();
                        closeQuick();
                      }
                    }}
                    class="h-7 w-full text-body"
                  />
                </form>
              </Show>
              <For each={group.issues}>
                {(issue) => (
                  <TaskListRow
                    issue={issue}
                    lane={group.lane}
                    selected={props.selectedId === issue.id}
                    hasBoard={props.hasBoard}
                    latestJob={props.latestJobByIssueId?.get(issue.id)}
                    linkedThought={props.thoughtsByIssueId?.get(issue.id)?.[0]}
                    statusMenuOpen={openMenu()?.id === issue.id && openMenu()?.kind === 'status'}
                    priorityMenuOpen={
                      openMenu()?.id === issue.id && openMenu()?.kind === 'priority'
                    }
                    onMenuOpenChange={(kind, open) => setRowMenuOpen(issue.id, kind, open)}
                    onSelect={props.onSelect}
                    onHighlight={props.onHighlight}
                    onOpenJob={props.onOpenJob}
                    onOpenThought={props.onOpenThought}
                    onSetPriority={props.onSetPriority}
                    actions={props.actions}
                  />
                )}
              </For>
            </Show>
          </section>
        )}
      </For>
      <Show when={props.issues.length === 0}>
        <p class="px-2 py-10 text-center text-dense text-muted">
          No tasks match — adjust filters or create one.
        </p>
      </Show>
    </div>
  );
}
