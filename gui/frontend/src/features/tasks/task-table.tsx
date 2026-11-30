/**
 * TaskTable: dense Fabrik-issue table on `@tanstack/solid-table`
 * with `J`/`K` keyboard navigation, right-click context menu, and `⋯` actions menu.
 */

import { StatusDot } from '../../components/ui/status-dot';
import { issueStatusTone, priorityTone, toneTextClass } from '../../lib/status-tone';
import { For, Show, type JSX } from 'solid-js';
import {
  columnVisibilityFeature,
  coreRowModelsFeature,
  createColumnHelper,
  createCoreRowModel,
  createTable,
  flexRender,
  tableFeatures,
} from '@tanstack/solid-table';
import { cn } from '../../lib/utils';
import { isEditable } from '../../lib/shortcuts';
import { Badge } from '../../components/ui/badge';
import { FastTip, TruncateTooltip } from '../../components/ui/action-tooltip';
import { ContextMenuRoot, ContextMenuTrigger } from '../../components/ui/context-menu';
import type { CanvasQueueJob } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import type { CanvasThought } from '../../types/canvas';
import type { Issue } from '../../types/issue';
import { formatIssueStatusLabel } from '../board/board-model';
import { TaskActionsButton, TaskContextMenu } from './task-action-menu';
import type { TaskTableActions } from './task-menu-model';
import { priorityLabel } from './task-model';

export type { TaskTableActions } from './task-menu-model';

export interface TaskTableProps {
  readonly issues: readonly Issue[];
  readonly readyIds: ReadonlySet<string>;
  readonly hasBoard: boolean;
  readonly latestJobByIssueId?: ReadonlyMap<string, CanvasQueueJob>;
  readonly thoughtsByIssueId?: ReadonlyMap<string, readonly CanvasThought[]>;
  readonly selectedId: string | null;
  readonly onSelect: (id: string) => void;
  readonly onHighlight: (id: string) => void;
  readonly onOpenJob?: (jobId: string) => void;
  readonly onOpenThought?: (thoughtId: string) => void;
  readonly actions: TaskTableActions;
}

const taskFeatures = tableFeatures({
  coreRowModelsFeature,
  columnVisibilityFeature,
  coreRowModel: createCoreRowModel(),
});

const columnHelper = createColumnHelper<typeof taskFeatures, Issue>();

function tableJobPillClass(status: string): string {
  if (status === 'running') {
    return 'border-success/50 bg-success-bg text-success';
  }
  if (status === 'failed' || status === 'error') {
    return 'border-danger/40 bg-danger-bg text-danger';
  }
  return 'border-line bg-panel text-muted hover:text-fg';
}

function ActionCell(props: {
  readonly issue: Issue;
  readonly hasBoard: boolean;
  readonly latestJob?: CanvasQueueJob;
  readonly linkedThought?: CanvasThought;
  readonly onSelect: (id: string) => void;
  readonly onHighlight: (id: string) => void;
  readonly onOpenJob?: (jobId: string) => void;
  readonly onOpenThought?: (thoughtId: string) => void;
  readonly actions: TaskTableActions;
}): JSX.Element {
  return (
    <span class="flex items-center justify-end gap-1.5">
      <Show when={props.latestJob}>
        {(job) => (
          <FastTip label={`Open ${job().kind} build (${job().status}) in Tracker`}>
            {/* guard-allow raw-button: inline icon link in a draggable row; stopPropagation keeps the drag */}
            <button
              type="button"
              aria-label="Open build in Tracker"
              onPointerDown={(event) => event.stopPropagation()}
              onClick={(event) => {
                event.stopPropagation();
                props.onOpenJob?.(job().id);
              }}
              class={cn(
                'inline-flex h-5 cursor-pointer items-center gap-1 rounded-pill border px-1.5 text-dense capitalize transition-colors hover:border-accent',
                tableJobPillClass(job().status),
              )}
            >
              <span class="i-mdi-pulse size-3" aria-hidden="true" />
              <span>{job().status}</span>
            </button>
          </FastTip>
        )}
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
  );
}

export function TaskTable(props: TaskTableProps): JSX.Element {
  const columns = columnHelper.columns([
    columnHelper.accessor('id', {
      header: 'ID',
      cell: (info) => <span class="text-code text-muted">{info.getValue()}</span>,
    }),
    columnHelper.accessor('title', {
      header: 'Title',
      cell: (info) => (
        <span class="flex min-w-0 items-center gap-1.5">
          {props.readyIds.has(info.row.original.id) && (
            <FastTip label="Ready">
              <span class="flex size-1.5 shrink-0 rounded-pill bg-success" aria-label="Ready" />
            </FastTip>
          )}
          <TruncateTooltip
            title={info.getValue()}
            triggerClass="min-w-0 flex-1 truncate text-dense font-normal text-fg"
          >
            {info.getValue()}
          </TruncateTooltip>
        </span>
      ),
    }),
    columnHelper.accessor('kind', {
      header: 'Kind',
      cell: (info) => (
        <Badge variant="purple" class="shrink-0 capitalize">
          {info.getValue()}
        </Badge>
      ),
    }),
    columnHelper.accessor('priority', {
      header: 'Pri',
      cell: (info) => (
        <span class="flex items-center justify-center gap-1">
          <FastTip label={`Priority ${priorityLabel(info.getValue())}`}>
            <StatusDot tone={priorityTone(info.getValue())} class="size-1.5" />
          </FastTip>
          <span class="text-code text-muted">{priorityLabel(info.getValue())}</span>
        </span>
      ),
    }),
    columnHelper.accessor('status', {
      header: 'Status',
      cell: (info) => (
        <span class={cn('text-dense', toneTextClass(issueStatusTone(info.getValue())))}>
          {formatIssueStatusLabel(info.getValue())}
        </span>
      ),
    }),
    columnHelper.display({
      id: 'ready',
      header: 'Ready',
      cell: (info) => (
        <Show
          when={props.readyIds.has(info.row.original.id)}
          fallback={<span class="text-dense text-muted">—</span>}
        >
          <Badge variant="success">Ready</Badge>
        </Show>
      ),
    }),
    columnHelper.display({
      id: 'actions',
      header: 'Actions & Build',
      cell: (info) => {
        const issue = info.row.original;
        return (
          <ActionCell
            issue={issue}
            hasBoard={props.hasBoard}
            latestJob={props.latestJobByIssueId?.get(issue.id)}
            linkedThought={props.thoughtsByIssueId?.get(issue.id)?.[0]}
            onSelect={props.onSelect}
            onHighlight={props.onHighlight}
            onOpenJob={props.onOpenJob}
            onOpenThought={props.onOpenThought}
            actions={props.actions}
          />
        );
      },
    }),
  ]);

  const table = createTable({
    features: taskFeatures,
    columns: [...columns],
    get data() {
      return [...props.issues];
    },
    getRowId: (row) => row.id,
  });

  const moveHighlight = (delta: number): void => {
    const list = props.issues;
    if (list.length === 0) {
      return;
    }
    const current = list.findIndex((issue) => issue.id === props.selectedId);
    const fallback = delta > 0 ? 0 : list.length - 1;
    const wrapped = (current + delta + list.length) % list.length;
    const target = current < 0 ? fallback : wrapped;
    const item = list[target];
    if (item === undefined) {
      return;
    }
    props.onHighlight(item.id);
    const el = document.getElementById('task-row-'.concat(item.id));
    if (el !== null) {
      el.scrollIntoView({ block: 'nearest' });
    }
  };

  const handleKeyDown = (event: KeyboardEvent): void => {
    if (event.ctrlKey || event.metaKey || event.altKey || isEditable(event.target)) {
      return;
    }
    const target = event.target;
    const onButton = target instanceof HTMLElement && target.tagName === 'BUTTON';
    if (onButton) {
      return;
    }
    const key = event.key;
    if (key === 'j' || key === 'J' || key === 'ArrowDown') {
      event.preventDefault();
      moveHighlight(1);
      return;
    }
    if (key === 'k' || key === 'K' || key === 'ArrowUp') {
      event.preventDefault();
      moveHighlight(-1);
      return;
    }
    if (key === 'Enter') {
      const id = props.selectedId;
      if (id !== null) {
        event.preventDefault();
        props.onSelect(id);
      }
    }
  };

  return (
    <div
      class="min-h-0 flex-1 overflow-auto surface-workspace outline-none"
      tabIndex={0}
      onKeyDown={handleKeyDown}
      aria-label="Task table — J/K move highlight, Enter opens"
    >
      <table class="w-full border-collapse text-left">
        <thead class="sticky top-0 z-[1] bg-sunken">
          <For each={table.getHeaderGroups()}>
            {(group) => (
              <tr class="border-b border-line-subtle">
                <For each={group.headers}>
                  {(header) => (
                    <th class="px-2 py-1.5 text-label">
                      {flexRender(header.column.columnDef.header, header.getContext())}
                    </th>
                  )}
                </For>
              </tr>
            )}
          </For>
        </thead>
        <tbody>
          <For each={table.getRowModel().rows}>
            {(row) => {
              const issue = row.original;
              const latestJob = (): CanvasQueueJob | undefined =>
                props.latestJobByIssueId?.get(issue.id);
              const linkedThought = (): CanvasThought | undefined =>
                props.thoughtsByIssueId?.get(issue.id)?.[0];
              return (
                <ContextMenuRoot>
                  <ContextMenuTrigger
                    as="tr"
                    id={'task-row-'.concat(issue.id)}
                    onClick={() => props.onSelect(issue.id)}
                    onContextMenu={() => props.onHighlight(issue.id)}
                    class={cn(
                      'h-9 cursor-pointer border-b border-line-subtle transition-colors',
                      props.selectedId === issue.id
                        ? 'border-l-2 border-l-accent bg-accent/10'
                        : 'border-l-2 border-l-transparent hover:bg-fg/4',
                    )}
                  >
                    <For each={row.getVisibleCells()}>
                      {(cell) => (
                        <td class="max-w-64 px-2 py-1.5">
                          {flexRender(cell.column.columnDef.cell, cell.getContext())}
                        </td>
                      )}
                    </For>
                  </ContextMenuTrigger>
                  <TaskContextMenu
                    issue={issue}
                    hasBoard={props.hasBoard}
                    latestJob={latestJob()}
                    linkedThought={linkedThought()}
                    onSelect={props.onSelect}
                    onOpenJob={props.onOpenJob}
                    onOpenThought={props.onOpenThought}
                    actions={props.actions}
                  />
                </ContextMenuRoot>
              );
            }}
          </For>
        </tbody>
      </table>
      {props.issues.length === 0 && (
        <p class="px-2 py-10 text-center text-dense text-muted">
          No issues — pick a repo or adjust filters.
        </p>
      )}
    </div>
  );
}
