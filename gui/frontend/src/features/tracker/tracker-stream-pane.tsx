import { Show, createMemo, splitProps, type JSX } from 'solid-js';
import {
  AgentStreamConsole,
  type AgentStreamEvent,
} from '../../components/agent-stream/agent-stream-console';
import { ActionTipButton, FastTip, TruncateTooltip } from '../../components/ui/action-tooltip';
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
import { BuildQueuePreview } from './build-queue-preview';
import { formatTokenCount, resolveQueueJobTitle, shortModelLabel } from './queue-progress';
import { getBlockedDownstreamJobs, type JobDependencyState } from './tracker-model';
import { PaneHeader } from '../../components/ui/pane-header';
import { EmptyState } from '../../components/ui/empty-state';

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

  const bannerMessage = (job: CanvasQueueJob): string => {
    if (local.selectedDepState?.isBlockedFailure) {
      return job.error_text || 'Blocked by upstream failure';
    }
    const waitingOn = local.selectedDepState?.waitingOn ?? [];
    if (waitingOn.length > 0) {
      return `Waiting on ${waitingOn.map((b) => resolveQueueJobTitle(b)).join(', ')}`;
    }
    const count = blockedDownstream().length;
    return `Blocks ${count} downstream step${count === 1 ? '' : 's'}`;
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
                <ActionTipButton
                  label="Cancel active job"
                  ariaLabel="Cancel active job"
                  onClick={() => local.onCancelJob(job().id)}
                  class="flex size-7 shrink-0 cursor-pointer items-center justify-center rounded-control text-muted transition-colors hover:bg-danger-bg hover:text-danger"
                >
                  <span class="i-mdi-stop-circle-outline size-4" aria-hidden="true" />
                </ActionTipButton>
              </Show>
            </>
          )}
        </Show>
        <ActionTipButton
          label="Copy logs"
          ariaLabel="Copy job logs"
          onClick={() => local.onCopyLogs()}
          class="flex size-7 shrink-0 cursor-pointer items-center justify-center rounded-control text-muted transition-colors hover:bg-panel hover:text-fg"
        >
          <span class="i-mdi-content-copy size-4" aria-hidden="true" />
        </ActionTipButton>
      </PaneHeader>

      <Show when={local.selectedJob}>
        {(job) => (
          <Show
            when={
              (local.selectedDepState !== null &&
                (local.selectedDepState.waitingOn.length > 0 ||
                  local.selectedDepState.isBlockedFailure)) ||
              blockedDownstream().length > 0
            }
          >
            <div class="flex shrink-0 flex-wrap items-center gap-2 border-b border-card-line bg-warning-bg/50 px-3 py-1.5 text-body">
              <span
                class={cn(
                  'size-3.5 shrink-0',
                  local.selectedDepState?.isBlockedFailure || blockedDownstream().length > 0
                    ? 'i-mdi-alert-circle-outline text-danger'
                    : 'i-mdi-clock-outline text-warning',
                )}
                aria-hidden="true"
              />
              <span class="min-w-0 flex-1 truncate text-fg">{bannerMessage(job())}</span>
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
              <AgentStreamConsole
                scrollKey={job().id}
                events={local.streamEvents}
                streaming={job().status === 'running'}
                modelLabel={job().model}
                provider={job().provider}
                variant="terminal"
                class="min-h-0 flex-1 border-0"
              />
            }
          >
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
          </Show>
        )}
      </Show>
    </section>
  );
}
