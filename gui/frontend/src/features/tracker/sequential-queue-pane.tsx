import { RowButton } from '../../components/ui/row-button';
import { For, Show, createSignal, splitProps, type JSX } from 'solid-js';
import type { CanvasQueueJob } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import { FastTip, TruncateTooltip } from '../../components/ui/action-tooltip';
import { Badge } from '../../components/ui/badge';
import { ContextMenuRoot, ContextMenuTrigger } from '../../components/ui/context-menu';
import { IconButton } from '../../components/ui/icon-button';
import { Button } from '../../components/ui/button';
import { runStatusTone, toneDotClass } from '../../lib/status-tone';
import { cn } from '../../lib/utils';
import {
  formatElapsedFromStart,
  formatTokenCount,
  resolveJobFailureReason,
  resolveQueueJobTitle,
  shortModelLabel,
} from './queue-progress';
import { TrackerBatchContextMenu, TrackerJobContextMenu } from './tracker-context-menu';
import { resolveJobDependencyState, type TrackerRunGroup } from './tracker-model';
import { EmptyState } from '../../components/ui/empty-state';

export interface SequentialQueuePaneProps {
  readonly runs: readonly TrackerRunGroup[];
  readonly standalone: readonly CanvasQueueJob[];
  readonly jobsById: ReadonlyMap<string, CanvasQueueJob>;
  readonly selectedJobId: string | null;
  readonly livePhases: Readonly<Record<string, string>>;
  readonly liveTokens: Readonly<Record<string, { readonly in: number; readonly out: number }>>;
  readonly nowMs: number;
  readonly busy: boolean;
  readonly onSelect: (jobId: string) => void;
  readonly onMoveStandalone: (jobId: string, delta: -1 | 1) => void;
  readonly onDropStandalone: (sourceId: string, targetId: string) => void;
  readonly onCancel: (jobId: string) => void;
  readonly onRetryJob: (job: CanvasQueueJob) => void;
  readonly onRetryRun: (runId: string) => void;
  readonly onDelete: (jobId: string) => void;
  readonly onOpenChat?: (job: CanvasQueueJob) => void;
}

function statusDot(status: string): string {
  return toneDotClass(runStatusTone(status)) + (status === 'running' ? ' animate-pulse' : '');
}

function runStatusVariant(
  status: TrackerRunGroup['status'],
): 'success' | 'warning' | 'danger' | 'neutral' {
  if (status === 'running' || status === 'done') {
    return 'success';
  }
  if (status === 'failed') {
    return 'danger';
  }
  if (status === 'queued') {
    return 'warning';
  }
  return 'neutral';
}

export function SequentialQueuePane(props: SequentialQueuePaneProps): JSX.Element {
  const [local] = splitProps(props, [
    'runs',
    'standalone',
    'jobsById',
    'selectedJobId',
    'livePhases',
    'liveTokens',
    'nowMs',
    'busy',
    'onSelect',
    'onMoveStandalone',
    'onDropStandalone',
    'onCancel',
    'onRetryJob',
    'onRetryRun',
    'onDelete',
    'onOpenChat',
  ]);
  const [dragId, setDragId] = createSignal<string | null>(null);
  const [collapsedRuns, setCollapsedRuns] = createSignal<ReadonlySet<string>>(new Set());

  const liveTotalTokens = (job: CanvasQueueJob): number => {
    const live = local.liveTokens[job.id];
    const inTok = Math.max(job.tokens_in, live?.in ?? 0);
    const outTok = Math.max(job.tokens_out, live?.out ?? 0);
    return inTok + outTok;
  };

  const toggleRun = (runId: string): void => {
    setCollapsedRuns((prev) => {
      const next = new Set(prev);
      if (next.has(runId)) {
        next.delete(runId);
      } else {
        next.add(runId);
      }
      return next;
    });
  };

  const rowStateClass = (job: CanvasQueueJob): string => {
    if (job.id === local.selectedJobId) {
      return 'border-l-accent bg-accent/10';
    }
    if (job.status === 'running') {
      return 'border-l-success/70 bg-panel/25 hover:bg-panel/45';
    }
    return 'border-l-transparent hover:bg-panel/45';
  };

  const renderJobRow = (job: CanvasQueueJob, allowReorder: boolean): JSX.Element => {
    const depState = () => resolveJobDependencyState(job, local.jobsById);
    const elapsed = (): string =>
      job.status === 'running' ? formatElapsedFromStart(job.started_at, local.nowMs) : '';
    const phase = (): string =>
      job.status === 'running' ? (local.livePhases[job.id] ?? 'running') : '';
    const title = (): string => resolveQueueJobTitle(job);
    const blockerSummary = (): string => {
      const ds = depState();
      if (ds.blockedBy !== null) {
        return `Blocked by ${resolveQueueJobTitle(ds.blockedBy)}`;
      }
      if (ds.waitingOn.length > 0) {
        return `Waits on ${ds.waitingOn.map((b) => resolveQueueJobTitle(b)).join(', ')}`;
      }
      if (ds.isBlockedFailure) {
        return 'Blocked by upstream failure';
      }
      return '';
    };
    const failureSummary = (): string =>
      job.status === 'failed' ? resolveJobFailureReason(job) : '';

    return (
      <ContextMenuRoot>
        <ContextMenuTrigger as="li">
          <div
            role="button"
            tabindex={0}
            aria-label={`Select ${title()}`}
            draggable={allowReorder && job.status === 'queued'}
            onClick={() => local.onSelect(job.id)}
            onKeyDown={(event) => {
              if (event.key === 'Enter' || event.key === ' ') {
                event.preventDefault();
                local.onSelect(job.id);
              }
            }}
            onDragStart={(event) => {
              if (!allowReorder || job.status !== 'queued') {
                return;
              }
              setDragId(job.id);
              event.dataTransfer?.setData('text/plain', job.id);
            }}
            onDragOver={(event) => {
              if (allowReorder && dragId() !== null && job.status === 'queued') {
                event.preventDefault();
              }
            }}
            onDrop={() => {
              const source = dragId();
              setDragId(null);
              if (allowReorder && source !== null && source !== job.id) {
                local.onDropStandalone(source, job.id);
              }
            }}
            class={cn(
              'flex cursor-pointer items-center gap-2 border-l-2 px-2.5 py-1.5 outline-none transition-colors focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-accent',
              rowStateClass(job),
            )}
          >
            <span
              class={cn('size-2 shrink-0 rounded-pill', statusDot(job.status))}
              aria-hidden="true"
            />
            <span class="min-w-0 flex-1">
              <span class="flex items-center gap-1.5">
                <TruncateTooltip
                  title={title()}
                  triggerClass="min-w-0 flex-1 truncate text-body-strong text-fg"
                >
                  {title()}
                </TruncateTooltip>
                <Show when={(job.isolation ?? '') === 'worktree'}>
                  <span class="shrink-0 rounded-pill border border-line bg-panel px-1.5 py-px text-code text-muted">
                    wt
                  </span>
                </Show>
                <Show when={(job.run_id ?? '') !== ''}>
                  <span class="tnum shrink-0 rounded-pill border border-line bg-panel px-1.5 py-px text-code text-muted">
                    W{job.wave ?? 0}
                  </span>
                </Show>
                <Show when={phase() !== ''}>
                  <span class="shrink-0 rounded-pill border border-accent/30 bg-accent-bg px-1.5 py-px text-dense text-accent-text">
                    {phase()}
                  </span>
                </Show>
              </span>
              <TruncateTooltip
                title={`${job.kind} · ${job.provider || 'opencode'} · ${shortModelLabel(job.model)} · ${formatTokenCount(liveTotalTokens(job))} tok${elapsed() !== '' ? ` · ${elapsed()}` : ''}`}
                triggerClass="tnum block truncate text-code text-muted"
              >
                {job.kind} · {job.provider || 'opencode'} · {shortModelLabel(job.model)} ·{' '}
                {formatTokenCount(liveTotalTokens(job))} tok
                <Show when={elapsed() !== ''}>
                  <span> · {elapsed()}</span>
                </Show>
              </TruncateTooltip>
              <Show when={blockerSummary() !== ''}>
                <TruncateTooltip
                  title={blockerSummary()}
                  triggerClass={cn(
                    'block truncate text-body',
                    depState().isBlockedFailure ? 'text-danger' : 'text-warning',
                  )}
                >
                  ↳ {blockerSummary()}
                </TruncateTooltip>
              </Show>
              <Show when={blockerSummary() === '' && failureSummary() !== ''}>
                <TruncateTooltip
                  title={failureSummary()}
                  triggerClass="block truncate text-body text-danger"
                >
                  ↳ {failureSummary()}
                </TruncateTooltip>
              </Show>
            </span>
            <span class="flex shrink-0 items-center">
              <Show when={allowReorder}>
                <IconButton
                  icon="i-mdi-chevron-up"
                  label={`Move ${job.id} up`}
                  disabled={job.status !== 'queued' || local.busy}
                  onClick={(event) => {
                    event.stopPropagation();
                    local.onMoveStandalone(job.id, -1);
                  }}
                />
                <IconButton
                  icon="i-mdi-chevron-down"
                  label={`Move ${job.id} down`}
                  disabled={job.status !== 'queued' || local.busy}
                  onClick={(event) => {
                    event.stopPropagation();
                    local.onMoveStandalone(job.id, 1);
                  }}
                />
              </Show>
              <Show when={(job.thought_id ?? '') !== ''}>
                <IconButton
                  icon="i-mdi-chat-outline"
                  label={`Open chat for ${job.id}`}
                  onClick={(event) => {
                    event.stopPropagation();
                    local.onOpenChat?.(job);
                  }}
                />
              </Show>
              <Show when={job.status === 'running' || job.status === 'queued'}>
                <IconButton
                  icon="i-mdi-close"
                  label={`Cancel ${job.id}`}
                  variant="danger"
                  onClick={(event) => {
                    event.stopPropagation();
                    local.onCancel(job.id);
                  }}
                />
              </Show>
              <Show
                when={
                  job.status === 'failed' || job.status === 'cancelled' || job.status === 'done'
                }
              >
                <IconButton
                  icon="i-mdi-refresh"
                  label={job.status === 'done' ? 'Re-run job' : 'Retry from this step'}
                  onClick={(event) => {
                    event.stopPropagation();
                    local.onRetryJob(job);
                  }}
                />
              </Show>
              <Show when={job.status !== 'running' && job.status !== 'queued'}>
                <IconButton
                  icon="i-mdi-trash-can-outline"
                  label={`Remove ${job.id}`}
                  variant="danger"
                  onClick={(event) => {
                    event.stopPropagation();
                    local.onDelete(job.id);
                  }}
                />
              </Show>
            </span>
          </div>
        </ContextMenuTrigger>
        <TrackerJobContextMenu
          status={job.status}
          allowReorder={allowReorder}
          busy={local.busy}
          hasThoughtChat={(job.thought_id ?? '') !== '' && local.onOpenChat !== undefined}
          onOpen={() => local.onSelect(job.id)}
          onOpenChat={() => local.onOpenChat?.(job)}
          onMoveUp={() => local.onMoveStandalone(job.id, -1)}
          onMoveDown={() => local.onMoveStandalone(job.id, 1)}
          onCancel={() => local.onCancel(job.id)}
          onRetry={() => local.onRetryJob(job)}
          onRemove={() => local.onDelete(job.id)}
        />
      </ContextMenuRoot>
    );
  };

  return (
    <div class="min-h-0 flex-1 overflow-y-auto">
      <Show
        when={local.runs.length > 0 || local.standalone.length > 0}
        fallback={<EmptyState icon="i-mdi-tray" title="Queue is empty" />}
      >
        <div class="flex flex-col divide-y divide-card-line">
          <For each={local.runs}>
            {(batch) => {
              const collapsed = () => collapsedRuns().has(batch.runId);
              return (
                <section aria-label={`Batch ${batch.runId}`} class="flex flex-col">
                  <ContextMenuRoot>
                    <ContextMenuTrigger
                      as="div"
                      class="flex items-center gap-1.5 bg-panel/30 px-2.5 py-1.5"
                    >
                      <RowButton
                        onClick={() => toggleRun(batch.runId)}
                        aria-label={`Toggle batch ${batch.runId}`}
                        class="flex min-w-0 flex-1 cursor-pointer items-center gap-1.5 text-left"
                      >
                        <span
                          class={cn(
                            'size-3.5 shrink-0 text-muted',
                            collapsed() ? 'i-mdi-chevron-right' : 'i-mdi-chevron-down',
                          )}
                          aria-hidden="true"
                        />
                        <span class="truncate text-code font-medium text-fg">{batch.runId}</span>
                        <span class="tnum shrink-0 text-code text-muted">
                          {batch.doneCount}/{batch.jobs.length}
                        </span>
                      </RowButton>
                      <FastTip label={batch.superseded ? 'Batch retried' : `Batch ${batch.status}`}>
                        <Badge
                          variant={batch.superseded ? 'neutral' : runStatusVariant(batch.status)}
                          class="shrink-0"
                        >
                          {batch.superseded ? 'retried' : batch.status}
                        </Badge>
                      </FastTip>
                      <Show when={batch.hasRetryable}>
                        <FastTip label="Retry failed steps in batch" disabled={local.busy}>
                          <Button
                            size="sm"
                            variant="ghost"
                            disabled={local.busy}
                            onClick={() => local.onRetryRun(batch.runId)}
                            class="h-6 px-1.5 text-body"
                          >
                            <span class="i-mdi-refresh size-3.5" aria-hidden="true" />
                            <span>Retry</span>
                          </Button>
                        </FastTip>
                      </Show>
                    </ContextMenuTrigger>
                    <TrackerBatchContextMenu
                      collapsed={collapsed()}
                      hasRetryable={batch.hasRetryable}
                      busy={local.busy}
                      onToggleCollapse={() => toggleRun(batch.runId)}
                      onRetryFailed={() => local.onRetryRun(batch.runId)}
                    />
                  </ContextMenuRoot>
                  <Show when={!collapsed()}>
                    <ul class="flex flex-col divide-y divide-card-line/60 border-t border-card-line/60">
                      <For each={batch.jobs}>
                        {(job) => renderJobRow(job, batch.queuedCount > 1)}
                      </For>
                    </ul>
                  </Show>
                </section>
              );
            }}
          </For>

          <Show when={local.standalone.length > 0}>
            <ul class="flex flex-col divide-y divide-card-line/60">
              <For each={local.standalone}>{(job) => renderJobRow(job, true)}</For>
            </ul>
          </Show>
        </div>
      </Show>
    </div>
  );
}
