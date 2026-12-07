import { Show, Suspense, createMemo, lazy, splitProps, type JSX } from 'solid-js';
import { Dynamic } from 'solid-js/web';
import type { AgentStreamEvent } from '../../components/agent-stream/agent-stream-console';
import { FastTip, TruncateTooltip } from '../../components/ui/action-tooltip';
import { IconButton } from '../../components/ui/icon-button';
import { Button } from '../../components/ui/button';
import { SectionLabel } from '../../components/ui/section-label';
import type { SelectFieldOption } from '../../components/ui/select';
import {
  shortOrchestratorLabel,
  type BuildOrchestratorId,
  type BuildSubagentId,
  type SubagentModelMap,
} from '../../lib/build-orchestration';
import { cn } from '../../lib/utils';
import type { CanvasQueueJob } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import {
  formatTokenCount,
  resolveJobFailureReason,
  resolveQueueJobTitle,
  shortModelLabel,
} from './queue-progress';
import { writeClipboardText } from '../../lib/clipboard';
import { getBlockedDownstreamJobs, type JobDependencyState } from './tracker-model';
import { PaneHeader } from '../../components/ui/pane-header';
import { EmptyState } from '../../components/ui/empty-state';

/**
 * Cached lazy component: the module is fetched on the first mount, and every later mount reads the
 * resolved component synchronously, so a warm revisit renders with no Suspense flash.
 */
function createPreloadable<T, P extends object>(
  loader: () => Promise<T>,
  pick: (mod: T) => (props: P) => JSX.Element,
): (props: P) => JSX.Element {
  let resolved: ((props: P) => JSX.Element) | null = null;
  let pending: Promise<{ readonly default: (props: P) => JSX.Element }> | null = null;
  const load = (): Promise<{ readonly default: (props: P) => JSX.Element }> => {
    if (resolved !== null) {
      return Promise.resolve({ default: resolved });
    }
    if (pending === null) {
      pending = loader().then((mod) => {
        const comp = pick(mod);
        resolved = comp;
        return { default: comp };
      });
    }
    return pending;
  };
  const Lazy = lazy(load);
  return (props: P): JSX.Element => <Dynamic component={resolved ?? Lazy} {...props} />;
}

// The stream console and the pre-run preview pull in the Markdown pipeline (~380 KB together),
// so both are fetched on first use instead of with the tracker route chunk.
const AgentStreamConsole = createPreloadable(
  () => import('../../components/agent-stream/agent-stream-console'),
  (m) => m.AgentStreamConsole,
);
const BuildQueuePreview = createPreloadable(
  () => import('./build-queue-preview'),
  (m) => m.BuildQueuePreview,
);

function isDangerBanner(job: CanvasQueueJob): boolean {
  return job.status === 'failed';
}

function isLongFailure(reason: string): boolean {
  return reason.includes('\n') || reason.length > 140;
}

export interface TrackerStreamPaneProps {
  readonly selectedJob: CanvasQueueJob | null;
  readonly selectedDepState: JobDependencyState | null;
  readonly allJobs: readonly CanvasQueueJob[];
  readonly showPreRunPreview: boolean;
  readonly streamEvents: readonly AgentStreamEvent[];
  readonly selectedTokens: number;
  readonly providerOptions: readonly SelectFieldOption[];
  readonly modelsForProvider: (provider: string) => readonly SelectFieldOption[];
  readonly busy: boolean;
  readonly onSelectJob: (id: string) => void;
  readonly onOpenIssue: (id: string) => void;
  readonly onOpenThought: (id: string) => void;
  readonly onOpenGantt: (thoughtId: string) => void;
  readonly onCancelJob: (id: string) => void;
  readonly onCopyLogs: () => void;
  readonly onRetryJob: (job: CanvasQueueJob) => void;
  readonly onContinueAfterJob: (job: CanvasQueueJob) => void;
  readonly onUpdateModel: (jobId: string, provider: string, model: string) => Promise<void>;
  readonly onUpdateOrchestration: (
    jobId: string,
    agent: BuildOrchestratorId,
    allowedSubagents: readonly BuildSubagentId[],
    subagentModels: SubagentModelMap,
  ) => Promise<void>;
  readonly onRunQueue: () => void;
}

export function TrackerStreamPane(props: TrackerStreamPaneProps): JSX.Element {
  const [local] = splitProps(props, [
    'selectedJob',
    'selectedDepState',
    'allJobs',
    'showPreRunPreview',
    'streamEvents',
    'selectedTokens',
    'providerOptions',
    'modelsForProvider',
    'busy',
    'onSelectJob',
    'onOpenIssue',
    'onOpenThought',
    'onOpenGantt',
    'onCancelJob',
    'onCopyLogs',
    'onRetryJob',
    'onContinueAfterJob',
    'onUpdateModel',
    'onUpdateOrchestration',
    'onRunQueue',
  ]);

  const blockedDownstream = createMemo(() => {
    const job = local.selectedJob;
    if (job === null || (job.status !== 'failed' && job.status !== 'cancelled')) {
      return [];
    }
    return getBlockedDownstreamJobs(job.id, local.allJobs);
  });

  const failureReason = createMemo((): string => {
    const job = local.selectedJob;
    return job === null ? '' : resolveJobFailureReason(job);
  });

  const showBanner = (job: CanvasQueueJob): boolean =>
    job.status === 'failed' ||
    (job.status === 'cancelled' && failureReason() !== '') ||
    (local.selectedDepState?.waitingOn.length ?? 0) > 0 ||
    (local.selectedDepState?.isBlockedFailure ?? false) ||
    blockedDownstream().length > 0;

  const bannerMessage = (job: CanvasQueueJob): string => {
    const reason = failureReason();
    if (job.status === 'failed') {
      return reason !== '' ? reason : 'Job failed with no error details recorded.';
    }
    if (job.status === 'cancelled' && reason !== '') {
      return reason;
    }
    const waitingOn = local.selectedDepState?.waitingOn ?? [];
    if (waitingOn.length > 0) {
      return `Waiting on ${waitingOn.map((b) => resolveQueueJobTitle(b)).join(', ')}`;
    }
    if (local.selectedDepState?.isBlockedFailure) {
      return 'Blocked by upstream failure';
    }
    if (job.status === 'cancelled') {
      return 'Job cancelled';
    }
    return '';
  };

  const copyFailure = (): void => {
    const reason = failureReason();
    if (reason === '') {
      return;
    }
    void writeClipboardText(reason).catch(() => undefined);
  };

  return (
    <section
      aria-label="Agent stream"
      class="flex h-full min-h-0 flex-col overflow-hidden surface-workspace"
    >
      <PaneHeader divider="subtle">
        <SectionLabel class="shrink-0">
          {local.showPreRunPreview ? 'Live Preview' : 'Live Terminal'}
        </SectionLabel>
        <Show when={local.selectedJob}>
          {(job) => (
            <>
              <TruncateTooltip
                title={resolveQueueJobTitle(job())}
                triggerClass="min-w-0 flex-1 truncate text-body-strong text-fg"
              >
                {resolveQueueJobTitle(job())}
              </TruncateTooltip>
              <Show when={(job().issue_id ?? '') !== ''}>
                <FastTip label="Open linked issue in Tasks">
                  <Button
                    variant="outline"
                    size="sm"
                    onClick={() => local.onOpenIssue(job().issue_id ?? '')}
                    class="hidden shrink-0 rounded-pill px-1.5 text-code text-accent-text hover:border-accent lg:inline-flex"
                  >
                    <span class="i-mdi-checkbox-marked-outline size-3" aria-hidden="true" />
                    <span>{job().issue_id ?? ''}</span>
                  </Button>
                </FastTip>
              </Show>
              <Show when={(job().thought_id ?? '') !== ''}>
                <FastTip label="Open linked build node on Canvas">
                  <Button
                    variant="outline"
                    size="sm"
                    onClick={() => local.onOpenThought(job().thought_id ?? '')}
                    class="hidden shrink-0 rounded-pill px-1.5 text-code text-muted hover:border-accent hover:text-fg lg:inline-flex"
                  >
                    <span class="i-mdi-graph-outline size-3" aria-hidden="true" />
                    <span>Canvas</span>
                  </Button>
                </FastTip>
                <FastTip label="Open Feature Build Gantt">
                  <Button
                    variant="outline"
                    size="sm"
                    onClick={() => local.onOpenGantt(job().thought_id ?? '')}
                    class="hidden shrink-0 rounded-pill px-1.5 text-code text-muted hover:border-accent hover:text-fg lg:inline-flex"
                  >
                    <span class="i-mdi-chart-gantt size-3" aria-hidden="true" />
                    <span>Gantt</span>
                  </Button>
                </FastTip>
              </Show>
              <Show when={job().kind === 'build'}>
                <span class="hidden shrink-0 rounded-pill border border-line bg-panel px-1.5 py-px text-code text-muted md:inline">
                  {shortOrchestratorLabel(job().agent)}
                  <Show when={(job().allowed_subagents?.length ?? 0) > 0}>
                    {' '}
                    · {job().allowed_subagents?.length}
                  </Show>
                </span>
              </Show>
              <span class="tnum hidden shrink-0 text-code text-muted md:inline">
                {shortModelLabel(job().model)}
              </span>
              <Show when={local.selectedTokens > 0}>
                <span class="tnum shrink-0 rounded-pill border border-line bg-panel px-1.5 py-px text-code tabular-nums text-muted">
                  {formatTokenCount(local.selectedTokens)} tok
                </span>
              </Show>
              <Show when={job().status === 'running'}>
                <IconButton
                  icon="i-mdi-stop-circle-outline"
                  label="Cancel active job"
                  variant="danger"
                  onClick={() => local.onCancelJob(job().id)}
                />
              </Show>
            </>
          )}
        </Show>
        <IconButton
          icon="i-mdi-content-copy"
          label="Copy logs"
          onClick={() => local.onCopyLogs()}
        />
      </PaneHeader>

      <Show when={local.selectedJob}>
        {(job) => (
          <Show when={showBanner(job())}>
            <div
              class={cn(
                'flex shrink-0 flex-wrap items-start gap-2 border-b px-3 py-2 text-body',
                isDangerBanner(job())
                  ? 'border-danger/30 bg-danger-bg/60'
                  : 'border-card-line bg-warning-bg/50',
              )}
            >
              <span
                class={cn(
                  'mt-0.5 size-3.5 shrink-0',
                  isDangerBanner(job())
                    ? 'i-mdi-alert-circle-outline text-danger'
                    : 'i-mdi-clock-outline text-warning',
                )}
                aria-hidden="true"
              />
              <div class="min-w-0 flex-1">
                <Show
                  when={isLongFailure(bannerMessage(job()))}
                  fallback={
                    <p class="whitespace-pre-wrap break-words text-body text-fg">
                      {bannerMessage(job())}
                    </p>
                  }
                >
                  <pre class="max-h-28 overflow-auto whitespace-pre-wrap break-words text-code text-fg">
                    {bannerMessage(job())}
                  </pre>
                </Show>
                <Show when={blockedDownstream().length > 0}>
                  <p class="mt-0.5 text-meta">
                    Blocks {blockedDownstream().length} downstream step
                    {blockedDownstream().length === 1 ? '' : 's'}
                  </p>
                </Show>
              </div>
              <Show when={failureReason() !== ''}>
                <Button variant="secondary" size="sm" onClick={copyFailure}>
                  <span class="i-mdi-content-copy size-3.5" aria-hidden="true" />
                  <span>Copy error</span>
                </Button>
              </Show>
              <Show when={local.selectedDepState?.blockedBy}>
                {(blocker) => (
                  <Button
                    variant="secondary"
                    size="sm"
                    onClick={() => local.onSelectJob(blocker().id)}
                  >
                    View Blocker
                  </Button>
                )}
              </Show>
              <Show when={local.selectedDepState?.isBlockedFailure}>
                <Button
                  variant="primary"
                  size="sm"
                  disabled={local.busy}
                  onClick={() => local.onRetryJob(job())}
                >
                  Continue from here
                </Button>
              </Show>
              <Show when={job().status === 'failed' && !local.selectedDepState?.isBlockedFailure}>
                <Button
                  variant="primary"
                  size="sm"
                  disabled={local.busy}
                  onClick={() => local.onRetryJob(job())}
                >
                  Retry step
                </Button>
              </Show>
              <Show
                when={!local.selectedDepState?.isBlockedFailure && blockedDownstream().length > 0}
              >
                <Button
                  variant="primary"
                  size="sm"
                  disabled={local.busy}
                  onClick={() => local.onContinueAfterJob(job())}
                >
                  Skip &amp; continue
                </Button>
              </Show>
            </div>
          </Show>
        )}
      </Show>

      <Show
        when={local.selectedJob}
        fallback={
          <EmptyState
            icon="i-mdi-playlist-play"
            title="No job selected"
            hint="Enqueue a build, verify, or parallel job to preview and run."
          />
        }
      >
        {(job) => (
          <Show
            when={local.showPreRunPreview}
            fallback={
              <Suspense fallback={<div class="min-h-0 flex-1" />}>
                <AgentStreamConsole
                  scrollKey={job().id}
                  events={local.streamEvents}
                  streaming={job().status === 'running'}
                  modelLabel={job().model}
                  provider={job().provider}
                  variant="terminal"
                  class="min-h-0 flex-1 border-0"
                />
              </Suspense>
            }
          >
            <Suspense fallback={<div class="min-h-0 flex-1" />}>
              <BuildQueuePreview
                job={job()}
                allJobs={local.allJobs}
                providerOptions={local.providerOptions}
                modelsForProvider={local.modelsForProvider}
                busy={local.busy}
                onUpdateModel={local.onUpdateModel}
                onUpdateOrchestration={local.onUpdateOrchestration}
                onRunQueue={local.onRunQueue}
                onCancelJob={local.onCancelJob}
                onSelectJob={local.onSelectJob}
                onOpenIssue={local.onOpenIssue}
                onOpenThought={local.onOpenThought}
              />
            </Suspense>
          </Show>
        )}
      </Show>
    </section>
  );
}
