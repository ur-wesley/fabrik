/**
 * TaskBoard: flat tonal status board (`bg-panel/40` lanes, no glass cards).
 * One visual containment level: lane surface + flat issue cards.
 * Actions live in a right-click context menu and a non-overlapping `⋯` menu.
 */

import { createMemo, createSignal, For, Show, type JSX } from 'solid-js';
import { Button } from '../../components/ui/button';
import { runStatusTone, toneBadgeVariant, toneTintClass } from '../../lib/status-tone';
import { cn } from '../../lib/utils';
import { FastTip } from '../../components/ui/action-tooltip';
import { ContextMenuRoot, ContextMenuTrigger } from '../../components/ui/context-menu';
import { Input } from '../../components/ui/input';
import type { CanvasQueueJob } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import type { CanvasThought } from '../../types/canvas';
import type { Issue } from '../../types/issue';
import { getHandoffForStatus, type ColumnHandoffRule } from '../../lib/api';
import { boardCardDomId, IssueCard } from '../../components/issues/issue-card';
import { ColumnHandoffTrigger, laneHandoffStatus } from './column-handoff-popover';
import { isEditable } from '../../lib/shortcuts';
import { TaskActionsButton, TaskContextMenu } from './task-action-menu';
import type { TaskTableActions } from './task-menu-model';
import { TASK_LANES, compareIssues, taskLaneOf, type TaskLane } from './task-model';

export interface TaskBoardProps {
  readonly issues: readonly Issue[];
  readonly readyIds: ReadonlySet<string>;
  readonly queuedIds: ReadonlySet<string>;
  readonly hasBoard: boolean;
  readonly latestJobByIssueId?: ReadonlyMap<string, CanvasQueueJob>;
  readonly thoughtsByIssueId?: ReadonlyMap<string, readonly CanvasThought[]>;
  readonly selectedId: string | null;
  readonly onSelect: (id: string) => void;
  readonly onHighlight: (id: string) => void;
  readonly onOpenJob?: (jobId: string) => void;
  readonly onOpenThought?: (thoughtId: string) => void;
  readonly onQuickCreate?: (lane: 'backlog' | 'ready', title: string) => Promise<void>;
  readonly actions: TaskTableActions;
  readonly handoffs?: readonly ColumnHandoffRule[];
  readonly handoffsSaving?: boolean;
  readonly onSaveHandoff?: (rule: ColumnHandoffRule | null, status: string) => void;
  readonly onTriggerHandoff?: (status: string) => void;
}

function jobAgentName(job: CanvasQueueJob): string {
  const raw = (job.agent_profile_id ?? job.agent ?? '').trim().replace(/^agent:/, '');
  return raw !== '' ? raw : job.kind;
}

function JobPill(props: {
  readonly latestJob?: CanvasQueueJob;
  readonly onOpenJob?: (jobId: string) => void;
}): JSX.Element {
  return (
    <Show when={props.latestJob}>
      {(job) => (
        <Show
          when={job().status === 'running' || job().status === 'failed' || job().status === 'error'}
        >
          <FastTip
            label={`Open ${job().kind} build (${job().status}) in Tracker`}
            triggerClass="shrink-0"
          >
            <Button
              size="sm"
              variant="secondary"
              aria-label={`Open ${job().kind} build (${job().status}) in Tracker`}
              title={`Open ${job().kind} build (${job().status}) in Tracker`}
              draggable
              onPointerDown={(event) => event.stopPropagation()}
              onClick={(event) => {
                event.stopPropagation();
                props.onOpenJob?.(job().id);
              }}
              class={cn(
                'h-5 shrink-0 gap-1 border border-line px-1.5 text-dense capitalize',
                job().status === 'running' && 'animate-pulse',
                toneTintClass(runStatusTone(job().status)),
              )}
              data-toned={toneBadgeVariant(runStatusTone(job().status))}
            >
              <span class="size-1.5 shrink-0 rounded-pill bg-current" aria-hidden="true" />
              <span>
                {job().status === 'running' ? `${jobAgentName(job())} is working` : job().status}
              </span>
            </Button>
          </FastTip>
        </Show>
      )}
    </Show>
  );
}

export function TaskBoard(props: TaskBoardProps): JSX.Element {
  const [quickBacklog, setQuickBacklog] = createSignal('');
  const [quickReady, setQuickReady] = createSignal('');
  const [quickBusy, setQuickBusy] = createSignal<'backlog' | 'ready' | null>(null);

  const issuesByLane = createMemo((): ReadonlyMap<TaskLane, readonly Issue[]> => {
    const buckets = new Map<TaskLane, Issue[]>();
    for (const lane of TASK_LANES) {
      buckets.set(lane.key, []);
    }
    for (const issue of props.issues) {
      const bucket = buckets.get(
        taskLaneOf(
          issue.status,
          issue.assignee,
          props.queuedIds.has(issue.id),
          props.readyIds.has(issue.id),
        ),
      );
      if (bucket !== undefined) {
        bucket.push(issue);
      }
    }
    for (const bucket of buckets.values()) {
      bucket.sort(compareIssues);
    }
    return buckets;
  });

  const laneIssues = (lane: TaskLane): readonly Issue[] => issuesByLane().get(lane) ?? [];

  const submitQuick = async (lane: 'backlog' | 'ready'): Promise<void> => {
    const fn = props.onQuickCreate;
    if (fn === undefined || quickBusy() !== null) return;
    const title = (lane === 'backlog' ? quickBacklog() : quickReady()).trim();
    if (title === '') return;
    setQuickBusy(lane);
    try {
      await fn(lane, title);
      if (lane === 'backlog') {
        setQuickBacklog('');
      } else {
        setQuickReady('');
      }
    } finally {
      setQuickBusy(null);
    }
  };

  const moveHighlight = (delta: number): void => {
    const list = props.issues;
    if (list.length === 0) return;
    const current = list.findIndex((issue) => issue.id === props.selectedId);
    const fallback = delta > 0 ? 0 : list.length - 1;
    const target = current < 0 ? fallback : (current + delta + list.length) % list.length;
    const item = list[target];
    if (item === undefined) return;
    props.onHighlight(item.id);
    const el = document.getElementById(boardCardDomId(item.id));
    if (el !== null) {
      el.scrollIntoView({ block: 'nearest', inline: 'nearest' });
    }
  };

  const handleKeyDown = (event: KeyboardEvent): void => {
    if (event.ctrlKey || event.metaKey || event.altKey || isEditable(event.target)) {
      return;
    }
    const target = event.target;
    if (target instanceof HTMLElement && target.tagName === 'BUTTON') {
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
    if (key === 'Enter' && props.selectedId !== null) {
      event.preventDefault();
      props.onSelect(props.selectedId);
    }
  };

  return (
    <div
      class="min-h-0 flex-1 overflow-x-auto px-2 py-2 outline-none"
      tabIndex={0}
      onKeyDown={handleKeyDown}
      aria-label="Task board — J/K move highlight, Enter opens"
    >
      <div
        class="grid h-full min-h-0 w-full gap-2"
        style={{
          'grid-template-columns': 'repeat(7, minmax(14.5rem, 1fr))',
          'min-width': '104rem',
        }}
      >
        <For each={TASK_LANES}>
          {(lane) => (
            <div class="flex min-h-0 min-w-0 flex-col rounded-floating border border-line-subtle bg-sunken p-2">
              <div class="group flex h-7 shrink-0 items-center gap-1.5 px-1">
                <span class={cn('size-1.5 rounded-pill', lane.dot)} aria-hidden="true" />
                <span class={cn(lane.icon, 'size-4 text-muted')} aria-hidden="true" />
                <h3 class="m-0 min-w-0 flex-1 truncate text-label">{lane.label}</h3>
                <span class="tnum rounded-control bg-raised px-1.5 text-meta tabular-nums">
                  {laneIssues(lane.key).length}
                </span>
                <Show when={props.onSaveHandoff !== undefined}>
                  <ColumnHandoffTrigger
                    lane={lane.key}
                    rule={getHandoffForStatus(props.handoffs, laneHandoffStatus(lane.key))}
                    saving={props.handoffsSaving}
                    onSave={(rule) => props.onSaveHandoff?.(rule, laneHandoffStatus(lane.key))}
                    onTriggerHandoff={props.onTriggerHandoff}
                  />
                </Show>
              </div>
              <Show
                when={
                  props.onQuickCreate !== undefined &&
                  (lane.key === 'backlog' || lane.key === 'ready')
                }
              >
                <form
                  class="mt-1 flex"
                  onSubmit={(e) => {
                    e.preventDefault();
                    if (lane.key === 'backlog' || lane.key === 'ready') {
                      void submitQuick(lane.key);
                    }
                  }}
                >
                  <Input
                    aria-label={`Quick add to ${lane.label}`}
                    placeholder={
                      lane.key === 'backlog'
                        ? '+ Quick feature/idea (Enter)…'
                        : '+ Quick agent task (Enter)…'
                    }
                    value={lane.key === 'backlog' ? quickBacklog() : quickReady()}
                    disabled={quickBusy() === lane.key}
                    onInput={(e) => {
                      if (lane.key === 'backlog') {
                        setQuickBacklog(e.currentTarget.value);
                      } else {
                        setQuickReady(e.currentTarget.value);
                      }
                    }}
                    class="h-7 flex-1 text-body"
                  />
                </form>
              </Show>
              <div class="min-h-0 flex-1 space-y-1.5 overflow-y-auto pt-1.5">
                <For each={laneIssues(lane.key)}>
                  {(issue) => {
                    const latestJob = (): CanvasQueueJob | undefined =>
                      props.latestJobByIssueId?.get(issue.id);
                    const linkedThought = (): CanvasThought | undefined =>
                      props.thoughtsByIssueId?.get(issue.id)?.[0];
                    return (
                      <ContextMenuRoot>
                        <ContextMenuTrigger
                          as="div"
                          class="group relative"
                          onContextMenu={() => props.onHighlight(issue.id)}
                        >
                          <IssueCard
                            issue={issue}
                            isReady={props.readyIds.has(issue.id)}
                            isSelected={props.selectedId === issue.id}
                            onSelect={props.onSelect}
                            trailing={
                              <>
                                <JobPill latestJob={latestJob()} onOpenJob={props.onOpenJob} />
                                <TaskActionsButton
                                  issue={issue}
                                  hasBoard={props.hasBoard}
                                  latestJob={latestJob()}
                                  linkedThought={linkedThought()}
                                  onSelect={props.onSelect}
                                  onHighlight={props.onHighlight}
                                  onOpenJob={props.onOpenJob}
                                  onOpenThought={props.onOpenThought}
                                  actions={props.actions}
                                  buttonClass="opacity-45 group-hover:opacity-100 group-focus-within:opacity-100 data-[expanded]:opacity-100"
                                />
                              </>
                            }
                          />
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
                {laneIssues(lane.key).length === 0 && (
                  <div class="flex h-24 items-center justify-center rounded-card border border-dashed border-line text-meta">
                    empty
                  </div>
                )}
              </div>
            </div>
          )}
        </For>
      </div>
    </div>
  );
}
