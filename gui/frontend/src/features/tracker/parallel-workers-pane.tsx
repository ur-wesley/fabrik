import { RowButton } from '../../components/ui/row-button';
import { StatusDot } from '../../components/ui/status-dot';
import { runStatusTone, toneBadgeVariant } from '../../lib/status-tone';
import { For, Show, createSignal, splitProps, type JSX } from 'solid-js';
import type { CanvasQueueJob } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import { ActionBar, ActionBarButton, ActionBarGroup } from '../../components/ui/action-bar';
import { FastTip, TruncateTooltip } from '../../components/ui/action-tooltip';
import { Badge } from '../../components/ui/badge';
import { ContextMenuRoot, ContextMenuTrigger } from '../../components/ui/context-menu';
import { IconButton } from '../../components/ui/icon-button';
import { SectionLabel } from '../../components/ui/section-label';
import { SelectField, type SelectFieldOption } from '../../components/ui/select';
import { cn } from '../../lib/utils';
import {
  formatElapsedFromStart,
  formatTokenCount,
  resolveJobFailureReason,
  resolveQueueJobTitle,
  shortModelLabel,
} from './queue-progress';
import { TrackerJobContextMenu } from './tracker-context-menu';
import { useRemotePermissions } from '../environments/use-remote-permissions';
import { Capability } from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';

export type ParallelJobKind = 'discuss' | 'thread' | 'improve' | 'drop-triage';

const PARALLEL_KIND_OPTIONS: readonly SelectFieldOption[] = [
  { value: 'discuss', label: 'Discuss' },
  { value: 'thread', label: 'Thread' },
  { value: 'improve', label: 'Improve' },
  { value: 'drop-triage', label: 'Drop Triage' },
];

export interface ParallelWorkersPaneProps {
  readonly jobs: readonly CanvasQueueJob[];
  readonly selectedJobId: string | null;
  readonly livePhases: Readonly<Record<string, string>>;
  readonly liveTokens: Readonly<Record<string, { readonly in: number; readonly out: number }>>;
  readonly nowMs: number;
  readonly busy: boolean;
  readonly onSelect: (jobId: string) => void;
  readonly onEnqueueParallel: (kind: ParallelJobKind) => void;
  readonly onRunParallel: () => void;
  readonly onCancel: (jobId: string) => void;
  readonly onRetry: (job: CanvasQueueJob) => void;
  readonly onDelete: (jobId: string) => void;
}

export function ParallelWorkersPane(props: ParallelWorkersPaneProps): JSX.Element {
  const perms = useRemotePermissions();
  const [local] = splitProps(props, [
    'jobs',
    'selectedJobId',
    'livePhases',
    'liveTokens',
    'nowMs',
    'busy',
    'onSelect',
    'onEnqueueParallel',
    'onRunParallel',
    'onCancel',
    'onRetry',
    'onDelete',
  ]);
  const [kind, setKind] = createSignal<ParallelJobKind>('discuss');

  const liveTotalTokens = (job: CanvasQueueJob): number => {
    const live = local.liveTokens[job.id];
    const inTok = Math.max(job.tokens_in, live?.in ?? 0);
    const outTok = Math.max(job.tokens_out, live?.out ?? 0);
    return inTok + outTok;
  };

  const queuedCount = (): number => local.jobs.filter((j) => j.status === 'queued').length;
  const runningCount = (): number => local.jobs.filter((j) => j.status === 'running').length;

  return (
    <div class="flex min-h-0 flex-1 flex-col overflow-hidden">
      <ActionBar
        variant="bar"
        density="md"
        compactBelow={320}
        aria-label="Parallel workers controls"
        class="border-card-line bg-transparent px-2 py-1.5"
      >
        <SectionLabel class="min-w-0 flex-1 truncate">Parallel Workers</SectionLabel>
        <FastTip label={`${runningCount()} running · ${queuedCount()} queued`}>
          <Badge variant={runningCount() > 0 ? 'success' : 'neutral'} class="tnum shrink-0">
            {runningCount() > 0 ? `${runningCount()} active` : local.jobs.length}
          </Badge>
        </FastTip>
        <ActionBarGroup variant="attached" label="Parallel worker actions">
          <SelectField
            size="sm"
            aria-label="Parallel job kind"
            title="Parallel job kind"
            value={kind()}
            onChange={(next) => {
              if (
                next === 'discuss' ||
                next === 'thread' ||
                next === 'improve' ||
                next === 'drop-triage'
              ) {
                setKind(next);
              }
            }}
            options={[...PARALLEL_KIND_OPTIONS]}
            disabled={local.busy}
            class="w-auto gap-1"
          />
          <IconButton
            size="md"
            icon="i-mdi-plus"
            label={`Enqueue parallel ${kind()}`}
            aria-label="Enqueue parallel worker"
            disabled={local.busy}
            onClick={() => local.onEnqueueParallel(kind())}
          />
          <Show when={queuedCount() > 0}>
            <ActionBarButton
              label="Run"
              tooltip={perms.deniedTitle(Capability.CapRun) ?? 'Start parallel workers'}
              icon="i-mdi-play"
              variant="secondary"
              collapseLabel="auto"
              disabled={local.busy || !perms.can(Capability.CapRun)}
              onClick={() => local.onRunParallel()}
            />
          </Show>
        </ActionBarGroup>
      </ActionBar>
      <div class="min-h-0 flex-1 overflow-y-auto">
        <Show
          when={local.jobs.length > 0}
          fallback={
            <p class="px-2 py-3 text-center text-meta">
              No parallel workers — enqueue discuss, thread, improve, or drop triage.
            </p>
          }
        >
          <ul class="flex flex-col divide-y divide-card-line/60">
            <For each={local.jobs}>
              {(job) => {
                const title = (): string => resolveQueueJobTitle(job);
                const phase = (): string =>
                  job.status === 'running' ? (local.livePhases[job.id] ?? 'running') : '';
                const elapsed = (): string =>
                  job.status === 'running'
                    ? formatElapsedFromStart(job.started_at, local.nowMs)
                    : '';
                const failureReason = (): string =>
                  job.status === 'failed' ? resolveJobFailureReason(job) : '';
                return (
                  <ContextMenuRoot>
                    <ContextMenuTrigger
                      as="li"
                      class={cn(
                        'flex items-center gap-2 border-l-2 px-2.5 py-1.5 transition-colors',
                        job.id === local.selectedJobId
                          ? 'border-l-accent bg-accent/10'
                          : 'border-l-transparent hover:bg-panel/45',
                      )}
                    >
                      <RowButton
                        onClick={() => local.onSelect(job.id)}
                        aria-label={title()}
                        class="flex min-w-0 flex-1 cursor-pointer items-center gap-2 text-left"
                      >
                        <StatusDot
                          tone={runStatusTone(job.status)}
                          pulse={job.status === 'running'}
                        />
                        <span class="min-w-0 flex-1">
                          <span class="flex items-center gap-1.5">
                            <TruncateTooltip
                              title={title()}
                              triggerClass="min-w-0 flex-1 truncate text-body-strong text-fg"
                            >
                              {title()}
                            </TruncateTooltip>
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
                            {job.kind} · {job.provider || 'opencode'} · {shortModelLabel(job.model)}{' '}
                            · {formatTokenCount(liveTotalTokens(job))} tok
                            <Show when={elapsed() !== ''}>
                              <span> · {elapsed()}</span>
                            </Show>
                          </TruncateTooltip>
                          <Show when={failureReason() !== ''}>
                            <TruncateTooltip
                              title={failureReason()}
                              triggerClass="block truncate text-body text-danger"
                            >
                              ↳ {failureReason()}
                            </TruncateTooltip>
                          </Show>
                        </span>
                        <FastTip label={job.status}>
                          <Badge
                            variant={toneBadgeVariant(runStatusTone(job.status))}
                            class="shrink-0"
                          >
                            {job.status}
                          </Badge>
                        </FastTip>
                      </RowButton>
                      <Show when={job.status === 'running' || job.status === 'queued'}>
                        <IconButton
                          icon="i-mdi-close"
                          label="Cancel job"
                          variant="danger"
                          onClick={(event) => {
                            event.stopPropagation();
                            local.onCancel(job.id);
                          }}
                        />
                      </Show>
                      <Show
                        when={
                          job.status === 'failed' ||
                          job.status === 'cancelled' ||
                          job.status === 'done'
                        }
                      >
                        <IconButton
                          icon="i-mdi-refresh"
                          label="Retry job"
                          onClick={(event) => {
                            event.stopPropagation();
                            local.onRetry(job);
                          }}
                        />
                      </Show>
                      <Show when={job.status !== 'running' && job.status !== 'queued'}>
                        <IconButton
                          icon="i-mdi-trash-can-outline"
                          label="Remove job"
                          variant="danger"
                          onClick={(event) => {
                            event.stopPropagation();
                            local.onDelete(job.id);
                          }}
                        />
                      </Show>
                    </ContextMenuTrigger>
                    <TrackerJobContextMenu
                      status={job.status}
                      busy={local.busy}
                      onOpen={() => local.onSelect(job.id)}
                      onCancel={() => local.onCancel(job.id)}
                      onRetry={() => local.onRetry(job)}
                      onRemove={() => local.onDelete(job.id)}
                    />
                  </ContextMenuRoot>
                );
              }}
            </For>
          </ul>
        </Show>
      </div>
    </div>
  );
}
