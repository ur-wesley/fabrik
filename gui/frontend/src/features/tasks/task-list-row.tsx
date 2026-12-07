/**
 * TaskListRow: one dense Linear-style task row with a status icon and priority
 * bars that open in-place menus, lane status, build pill, kind/label chips,
 * assignee avatar and the `⋯` actions button. Owns its right-click context menu.
 */

import { For, onCleanup, Show, type JSX } from 'solid-js';
import type { CanvasQueueJob } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import { Button } from '../../components/ui/button';
import { FastTip, TruncateTooltip } from '../../components/ui/action-tooltip';
import { ContextMenuRoot, ContextMenuTrigger } from '../../components/ui/context-menu';
import {
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuRoot,
  DropdownMenuTrigger,
} from '../../components/ui/dropdown-menu';
import { runStatusTone, toneTintClass } from '../../lib/status-tone';
import { cn } from '../../lib/utils';
import type { CanvasThought } from '../../types/canvas';
import type { Issue, IssuePriority } from '../../types/issue';
import { TaskActionsButton, TaskContextMenu } from './task-action-menu';
import { assigneeInitials, PRIORITY_OPTIONS, priorityBarLevel } from './task-list-model';
import {
  isCurrentIssueStatus,
  STATUS_MOVE_OPTIONS,
  type TaskTableActions,
} from './task-menu-model';
import { isClosedIssueStatus, priorityLabel, type TaskLaneConfig } from './task-model';

export type TaskMenuKind = 'status' | 'priority';

export interface TaskListRowProps {
  readonly issue: Issue;
  readonly lane: TaskLaneConfig;
  readonly selected: boolean;
  readonly hasBoard: boolean;
  readonly latestJob?: CanvasQueueJob;
  readonly linkedThought?: CanvasThought;
  readonly statusMenuOpen: boolean;
  readonly priorityMenuOpen: boolean;
  readonly onMenuOpenChange: (kind: TaskMenuKind, open: boolean) => void;
  readonly onSelect: (id: string) => void;
  readonly onHighlight: (id: string) => void;
  readonly onOpenJob?: (jobId: string) => void;
  readonly onOpenThought?: (thoughtId: string) => void;
  readonly onSetPriority: (id: string, priority: IssuePriority) => void;
  readonly actions: TaskTableActions;
}

const BAR_HEIGHTS: readonly number[] = [4, 7, 10];

const DONE_OPTION = { status: 'done', label: 'Done', iconClass: 'i-mdi-check-all' } as const;

const ROW_STATUS_OPTIONS: readonly (typeof DONE_OPTION | (typeof STATUS_MOVE_OPTIONS)[number])[] = [
  ...STATUS_MOVE_OPTIONS,
  DONE_OPTION,
];

const TRIGGER_CLASS =
  'flex shrink-0 cursor-pointer items-center justify-center rounded-control text-muted transition-colors hover:bg-raised hover:text-fg focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent data-[expanded]:bg-raised data-[expanded]:text-fg';

function PriorityBars(props: { readonly priority: IssuePriority }): JSX.Element {
  const level = (): number => priorityBarLevel(props.priority);
  return (
    <span data-priority-bars class="flex h-4 w-4 shrink-0 items-center justify-center">
      <Show
        when={props.priority !== 0}
        fallback={<span class="i-mdi-alert-box size-3.5 text-danger" aria-hidden="true" />}
      >
        <span class="flex items-end gap-px" aria-hidden="true">
          <For each={BAR_HEIGHTS}>
            {(height, index) => (
              <span
                class={cn('w-0.75 rounded-pill', index() < level() ? 'bg-fg/70' : 'bg-fg/15')}
                style={{ height: `${height}px` }}
              />
            )}
          </For>
        </span>
      </Show>
    </span>
  );
}

export function TaskListRow(props: TaskListRowProps): JSX.Element {
  const initials = (): string => assigneeInitials(props.issue.assignee);
  const showJobPill = (): boolean => {
    const status = props.latestJob?.status;
    return status === 'running' || status === 'failed' || status === 'error';
  };
  const jobAgentName = (): string => {
    const job = props.latestJob;
    if (!job) return '';
    const raw = (job.agent_profile_id ?? job.agent ?? '').trim().replace(/^agent:/, '');
    return raw !== '' ? raw : job.kind;
  };

  const isCurrentStatus = (status: string): boolean =>
    status === DONE_OPTION.status
      ? isClosedIssueStatus(props.issue.status)
      : isCurrentIssueStatus(props.issue.status, status);

  // A row unmounted while its menu is open (filter, collapse, refetch) must not leave
  // the parent's open-menu state set, or the menu reopens when the row remounts.
  onCleanup(() => {
    props.onMenuOpenChange('status', false);
    props.onMenuOpenChange('priority', false);
  });

  const selectStatus = (status: string): void => {
    if (status === DONE_OPTION.status) {
      props.actions.onClose(props.issue.id);
    } else {
      props.actions.onTransition(props.issue.id, status);
    }
  };

  return (
    <ContextMenuRoot>
      <ContextMenuTrigger
        as="div"
        id={'task-row-'.concat(props.issue.id)}
        data-task-row
        onClick={() => props.onSelect(props.issue.id)}
        onContextMenu={() => props.onHighlight(props.issue.id)}
        class={cn(
          'flex h-9 cursor-pointer items-center gap-2.5 border-b border-line-subtle px-3 transition-colors',
          props.selected
            ? 'border-l-2 border-l-accent bg-accent/10'
            : 'border-l-2 border-l-transparent hover:bg-fg/4',
        )}
      >
        <DropdownMenuRoot
          open={props.priorityMenuOpen}
          onOpenChange={(open: boolean) => props.onMenuOpenChange('priority', open)}
          placement="bottom-start"
        >
          <FastTip
            label={`Priority ${priorityLabel(props.issue.priority)}`}
            triggerClass="shrink-0"
          >
            <DropdownMenuTrigger
              type="button"
              aria-label="Change priority"
              onPointerDown={(event: PointerEvent) => event.stopPropagation()}
              onClick={(event: MouseEvent) => event.stopPropagation()}
              class={cn(TRIGGER_CLASS, 'h-4 w-4 items-center justify-center')}
            >
              <PriorityBars priority={props.issue.priority} />
            </DropdownMenuTrigger>
          </FastTip>
          <DropdownMenuContent class="min-w-44">
            <For each={PRIORITY_OPTIONS}>
              {(option) => (
                <DropdownMenuItem
                  onSelect={() => props.onSetPriority(props.issue.id, option.value)}
                >
                  {option.label}
                  <Show when={option.value === props.issue.priority}>
                    <span class="i-mdi-check ml-1.5 size-3.5 shrink-0" aria-hidden="true" />
                  </Show>
                </DropdownMenuItem>
              )}
            </For>
          </DropdownMenuContent>
        </DropdownMenuRoot>
        <span class="w-20 shrink-0 truncate text-code text-muted">{props.issue.id}</span>
        <DropdownMenuRoot
          open={props.statusMenuOpen}
          onOpenChange={(open: boolean) => props.onMenuOpenChange('status', open)}
          placement="bottom-start"
        >
          <FastTip label={props.lane.label} triggerClass="shrink-0">
            <DropdownMenuTrigger
              type="button"
              aria-label="Change status"
              onPointerDown={(event: PointerEvent) => event.stopPropagation()}
              onClick={(event: MouseEvent) => event.stopPropagation()}
              class={cn(TRIGGER_CLASS, 'size-5 items-center justify-center')}
            >
              <span class={cn(props.lane.icon, 'size-3.5')} aria-hidden="true" />
            </DropdownMenuTrigger>
          </FastTip>
          <DropdownMenuContent class="min-w-44">
            <For each={ROW_STATUS_OPTIONS}>
              {(option) => (
                <DropdownMenuItem
                  iconClass={option.iconClass}
                  onSelect={() => selectStatus(option.status)}
                >
                  {option.label}
                  <Show when={isCurrentStatus(option.status)}>
                    <span class="i-mdi-check ml-1.5 size-3.5 shrink-0" aria-hidden="true" />
                  </Show>
                </DropdownMenuItem>
              )}
            </For>
          </DropdownMenuContent>
        </DropdownMenuRoot>
        <TruncateTooltip
          title={props.issue.title}
          triggerClass="min-w-0 flex-1 truncate text-dense text-fg"
        >
          {props.issue.title}
        </TruncateTooltip>
        <span class="flex shrink-0 items-center gap-1.5">
          <Show when={showJobPill() ? props.latestJob : undefined}>
            {(job) => (
              <FastTip label={`Open ${job().kind} build (${job().status}) in Tracker`}>
                <Button
                  size="sm"
                  variant="secondary"
                  type="button"
                  aria-label="Open build in Tracker"
                  onPointerDown={(event) => event.stopPropagation()}
                  onClick={(event) => {
                    event.stopPropagation();
                    props.onOpenJob?.(job().id);
                  }}
                  class={cn(
                    'h-5 gap-1 border border-line px-1.5 text-dense capitalize',
                    job().status === 'running' && 'animate-pulse',
                    toneTintClass(runStatusTone(job().status)),
                  )}
                >
                  <span class="size-1.5 shrink-0 rounded-pill bg-current" aria-hidden="true" />
                  <span>
                    {job().status === 'running' ? `${jobAgentName()} is working` : job().status}
                  </span>
                </Button>
              </FastTip>
            )}
          </Show>
          <span class="flex h-5 shrink-0 items-center gap-1 rounded-pill border border-line px-1.5 text-dense capitalize text-muted">
            <span class="size-1.5 shrink-0 rounded-pill bg-purple" aria-hidden="true" />
            {props.issue.kind}
          </span>
          <For each={props.issue.labels ?? []}>
            {(label) => (
              <span class="flex h-5 shrink-0 items-center gap-1 rounded-pill border border-line px-1.5 text-dense text-muted">
                <span class="size-1.5 shrink-0 rounded-pill bg-accent" aria-hidden="true" />
                {label}
              </span>
            )}
          </For>
          <Show when={initials() !== ''}>
            <FastTip label={props.issue.assignee ?? ''}>
              <span
                data-avatar
                class="flex size-5 items-center justify-center rounded-pill bg-raised text-dense"
              >
                {initials()}
              </span>
            </FastTip>
          </Show>
          <TaskActionsButton
            issue={props.issue}
            hasBoard={props.hasBoard}
            latestJob={props.latestJob}
            linkedThought={props.linkedThought}
            onSelect={props.onSelect}
            onHighlight={props.onHighlight}
            onOpenJob={props.onOpenJob}
            onOpenThought={props.onOpenThought}
            actions={props.actions}
            buttonClass="size-6"
          />
        </span>
      </ContextMenuTrigger>
      <TaskContextMenu
        issue={props.issue}
        hasBoard={props.hasBoard}
        latestJob={props.latestJob}
        linkedThought={props.linkedThought}
        onSelect={props.onSelect}
        onOpenJob={props.onOpenJob}
        onOpenThought={props.onOpenThought}
        actions={props.actions}
      />
    </ContextMenuRoot>
  );
}
