import { Show, Suspense, lazy, splitProps, type JSX } from 'solid-js';
import { Dynamic } from 'solid-js/web';
import type { CanvasQueueJob } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models.js';
import { Button } from '../../components/ui/button';
import { FastTip } from '../../components/ui/action-tooltip';
import { RowButton } from '../../components/ui/row-button';
import { StatusDot } from '../../components/ui/status-dot';
import { runStatusTone, toneDotClass, toneTintClass, type Tone } from '../../lib/status-tone';
import { cn } from '../../lib/utils';
import type { CanvasThought } from '../../types/canvas';
import { formatTokenCount, shortModelLabel } from '../../lib/format-metrics';
import type { DoneCandidate } from './done-candidates';
import type { ThoughtSwarmSummary } from './graph-swarm-links';
import {
  threadDisplayLabel,
  threadDisplayState,
  type SubtreeBuildProgress,
  type ThoughtBuildSummary,
  type ThoughtThreadSummary,
} from './graph-build-links';

/**
 * Cached lazy component: the module is fetched on the first mount, and every later mount reads the
 * resolved component synchronously, so cards re-rendering after the first one do not flash.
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

// The shared Markdown barrel carries the RichMarkdown pipeline (~268 KB), so it is fetched when a
// card first renders a body instead of with the graph route chunk.
const MarkdownPreview = createPreloadable(
  () => import('../../components/markdown'),
  (m) => m.MarkdownPreview,
);

/** Tinted chip for a status tone: the tint and text from status-tone, plus a tone-coloured border. */
function toneChipClass(tone: Tone): string {
  return tone === 'neutral'
    ? 'border-line bg-panel text-muted'
    : cn('border-current/40', toneTintClass(tone));
}

function subtreeTone(prog: SubtreeBuildProgress): Tone {
  if (prog.running > 0) {
    return 'success';
  }
  if (prog.failed > 0) {
    return 'danger';
  }
  if (prog.queued > 0) {
    return 'warning';
  }
  return 'neutral';
}

function jobCardClass(status: string): string {
  const tone = runStatusTone(status);
  return tone === 'neutral'
    ? 'border-line bg-panel/70 text-muted hover:text-fg'
    : cn('border-current/50', toneTintClass(tone));
}

function jobDotClass(status: string): string {
  return toneDotClass(runStatusTone(status));
}

export interface GraphCardStatusProps {
  readonly thought: CanvasThought;
  readonly subtreeProgress?: SubtreeBuildProgress;
  readonly latestJob: CanvasQueueJob | null;
  readonly buildSummary?: ThoughtBuildSummary;
  readonly threadSummary?: ThoughtThreadSummary;
  readonly livePhase?: string;
  readonly doneCandidate?: DoneCandidate;
  readonly swarmSummary?: ThoughtSwarmSummary;
  readonly onOpenSwarm?: (thoughtId: string) => void;
  readonly onOpenJob?: (jobId: string) => void;
  readonly onOpenThread?: (sessionId: string) => void;
  readonly onShipArchive?: (id: string) => void;
  readonly onArchiveTree?: (id: string) => void;
  readonly onDismissDone?: (id: string) => void;
}

export function SubtreeProgressPill(props: {
  readonly progress?: SubtreeBuildProgress;
}): JSX.Element {
  return (
    <Show when={props.progress}>
      {(prog) => (
        <span
          class={cn(
            'tnum inline-flex shrink-0 items-center gap-1 rounded-pill border px-1.5 py-px text-code',
            toneChipClass(subtreeTone(prog())),
          )}
        >
          <Show when={prog().running > 0}>
            <span class="size-1.5 animate-pulse rounded-pill bg-success" aria-hidden="true" />
          </Show>
          <span>
            {prog().done}/{prog().total} tasks
          </span>
          <Show when={prog().running > 0}>
            <span>· {prog().running} run</span>
          </Show>
          <Show when={prog().running === 0 && prog().queued > 0}>
            <span>· {prog().queued} queued</span>
          </Show>
        </span>
      )}
    </Show>
  );
}

/**
 * Latest build job card and "looks done" quick-archive callout for GraphCard.
 */
export function GraphCardStatus(props: GraphCardStatusProps): JSX.Element {
  const [local] = splitProps(props, [
    'thought',
    'latestJob',
    'buildSummary',
    'threadSummary',
    'livePhase',
    'doneCandidate',
    'swarmSummary',
    'onOpenSwarm',
    'onOpenJob',
    'onOpenThread',
    'onShipArchive',
    'onArchiveTree',
    'onDismissDone',
  ]);

  const threadState = (): ReturnType<typeof threadDisplayState> | null => {
    const summary = local.threadSummary;
    if (summary === undefined) {
      return null;
    }
    const state = threadDisplayState(summary);
    return state === 'idle' ? null : state;
  };

  const threadTone = (): Tone => {
    const state = threadState();
    if (state === 'building') {
      return 'accent';
    }
    if (state === 'needs-input') {
      return 'warning';
    }
    if (state === 'failed') {
      return 'danger';
    }
    return 'success';
  };

  const threadLabel = (): string => {
    const summary = local.threadSummary;
    const state = threadState();
    if (summary === undefined || state === null) {
      return '';
    }
    return threadDisplayLabel(state, summary.threadKind);
  };

  const threadDiffLabel = (): string | null => {
    const diff = local.threadSummary?.diff;
    if (diff === undefined || diff === null) {
      return null;
    }
    const total = diff.additions + diff.deletions;
    if (total <= 0 && !diff.dirty) {
      return null;
    }
    return `+${String(diff.additions)} -${String(diff.deletions)}`;
  };

  const showSwarm = (): boolean => {
    const summary = local.swarmSummary;
    if (summary === undefined) {
      return false;
    }
    const hasLead =
      (summary.squadId ?? '').trim() !== '' ||
      (summary.squadSlug ?? '').trim() !== '' ||
      (summary.squadName ?? '').trim() !== '' ||
      (summary.leadName ?? '').trim() !== '';
    return hasLead || summary.activeCount + summary.queuedCount + summary.failedCount > 0;
  };

  const swarmName = (): string => {
    const summary = local.swarmSummary;
    if (summary === undefined) {
      return 'Swarm';
    }
    const squadName = (summary.squadName ?? '').trim();
    if (squadName !== '') {
      return squadName;
    }
    const squadSlug = (summary.squadSlug ?? '').trim();
    if (squadSlug !== '') {
      return squadSlug;
    }
    const leadName = (summary.leadName ?? '').trim();
    if (leadName !== '') {
      return leadName;
    }
    return 'Swarm';
  };

  const swarmCountsLabel = (): string => {
    const summary = local.swarmSummary;
    if (summary === undefined) {
      return '';
    }
    const parts: string[] = [];
    if (summary.activeCount > 0) {
      parts.push(`${String(summary.activeCount)} working`);
    }
    if (summary.queuedCount > 0) {
      parts.push(`${String(summary.queuedCount)} queued`);
    }
    if (summary.failedCount > 0) {
      parts.push(`${String(summary.failedCount)} failed`);
    }
    if (summary.doneCount > 0) {
      parts.push(`${String(summary.doneCount)} done`);
    }
    return parts.join(' · ');
  };

  const swarmTone = (): Tone => {
    const summary = local.swarmSummary;
    if (summary === undefined) {
      return 'neutral';
    }
    if (summary.failedCount > 0) {
      return 'danger';
    }
    if (summary.activeCount > 0) {
      return 'success';
    }
    if (summary.queuedCount > 0) {
      return 'warning';
    }
    return 'purple';
  };

  return (
    <>
      <Show when={showSwarm()}>
        <FastTip
          label={`Open Swarm board focused on ${local.thought.title || local.thought.id}`}
          triggerClass="w-full"
        >
          <RowButton
            data-no-drag="true"
            data-testid="graph-card-swarm-pill"
            aria-label="Open Swarm"
            onClick={(event: MouseEvent) => {
              event.stopPropagation();
              local.onOpenSwarm?.(local.thought.id);
            }}
            class={cn(
              'tnum gap-1.5 border px-2 py-1 text-meta hover:border-purple',
              toneChipClass(swarmTone()),
            )}
          >
            <span class="i-mdi-account-group-outline size-3.5 shrink-0" aria-hidden="true" />
            <span class="min-w-0 truncate font-medium text-fg">{swarmName()}</span>
            <Show when={swarmCountsLabel() !== ''}>
              <span class="min-w-0 flex-1 truncate">{swarmCountsLabel()}</span>
            </Show>
          </RowButton>
        </FastTip>
      </Show>
      <Show when={threadState() !== null && local.threadSummary !== undefined}>
        <FastTip
          label={`Open ${local.threadSummary?.threadKind ?? 'build'} chat`}
          triggerClass="w-full"
        >
          <RowButton
            data-no-drag="true"
            aria-label={`Open build chat: ${threadLabel()}`}
            onClick={(event: MouseEvent) => {
              event.stopPropagation();
              const sid = local.threadSummary?.sessionId;
              if (sid !== undefined && sid !== '') {
                local.onOpenThread?.(sid);
              }
            }}
            class={cn(
              'tnum gap-1.5 border px-2 py-1 text-meta hover:border-accent',
              toneChipClass(threadTone()),
            )}
          >
            <StatusDot
              tone={threadTone()}
              pulse={threadState() === 'building' || threadState() === 'needs-input'}
            />
            <span class="font-medium text-fg">{threadLabel()}</span>
            <Show when={threadDiffLabel() !== null}>
              <span class="shrink-0 font-mono text-muted">{threadDiffLabel()}</span>
            </Show>
            <Show when={(local.threadSummary?.worktreeBranch ?? '') !== ''}>
              <span class="min-w-0 flex-1 truncate font-mono opacity-80">
                · {local.threadSummary?.worktreeBranch}
              </span>
            </Show>
          </RowButton>
        </FastTip>
      </Show>
      <Show when={local.latestJob}>
        {(job) => (
          <FastTip label={`Open ${job().kind} job ${job().id}`} triggerClass="w-full">
            <RowButton
              data-no-drag="true"
              onClick={(event: MouseEvent) => {
                event.stopPropagation();
                local.onOpenJob?.(job().id);
              }}
              class={cn(
                'tnum gap-1.5 border px-2 py-1 text-meta hover:border-accent',
                jobCardClass(job().status),
              )}
            >
              <span
                class={cn(
                  'size-2 shrink-0 rounded-pill',
                  jobDotClass(job().status),
                  job().status === 'running' && 'animate-pulse motion-reduce:animate-none',
                )}
                aria-hidden="true"
              />
              <span class="capitalize font-medium text-fg">{job().kind}</span>
              <span class="capitalize">{job().status}</span>
              <Show when={job().status === 'running' && (local.livePhase ?? '') !== ''}>
                <span class="font-mono text-success">· {local.livePhase}</span>
              </Show>
              <Show when={job().model !== ''}>
                <span class="min-w-0 flex-1 truncate font-mono opacity-80">
                  · {shortModelLabel(job().model)}
                </span>
              </Show>
              <Show when={(local.buildSummary?.totalTokens ?? 0) > 0}>
                <span class="shrink-0 font-mono">
                  {formatTokenCount(local.buildSummary?.totalTokens ?? 0)}t
                </span>
              </Show>
              <Show when={(local.buildSummary?.totalJobs ?? 0) > 1}>
                <span class="shrink-0 font-mono opacity-75">
                  ×{local.buildSummary?.totalJobs ?? 0}
                </span>
              </Show>
            </RowButton>
          </FastTip>
        )}
      </Show>
      <Show when={local.thought.body.trim() !== ''}>
        <Suspense>
          <MarkdownPreview
            source={local.thought.body}
            class="graph-card-prose line-clamp-3 leading-relaxed"
          />
        </Suspense>
      </Show>
      <Show when={local.doneCandidate}>
        {(cand) => (
          <div
            class="flex flex-col gap-1 rounded-control border border-success/30 bg-success-bg/60 px-2 py-1.5"
            aria-label="Looks done suggestion"
          >
            <div class="flex items-center gap-1 text-meta font-medium text-success">
              <span class="i-mdi-check-decagram-outline size-3.5 shrink-0" aria-hidden="true" />
              <span class="truncate">Looks done · {cand().label}</span>
            </div>
            <div class="flex items-center gap-1">
              <Show when={local.onShipArchive !== undefined || local.onArchiveTree !== undefined}>
                <Button
                  size="sm"
                  variant="outline"
                  data-no-drag="true"
                  class="h-6 flex-1 gap-1 border-success/40 px-1.5 text-meta font-medium text-fg hover:border-success"
                  onClick={(event: MouseEvent) => {
                    event.stopPropagation();
                    if (local.onShipArchive !== undefined) {
                      local.onShipArchive(local.thought.id);
                    } else {
                      local.onArchiveTree?.(local.thought.id);
                    }
                  }}
                >
                  <span
                    class="i-mdi-archive-check-outline size-3.5 text-success"
                    aria-hidden="true"
                  />
                  <span>Close &amp; Archive</span>
                </Button>
              </Show>
              <Show when={local.onDismissDone !== undefined}>
                <Button
                  size="sm"
                  variant="ghost"
                  data-no-drag="true"
                  class="h-6 px-1.5 text-meta"
                  onClick={(event: MouseEvent) => {
                    event.stopPropagation();
                    local.onDismissDone?.(local.thought.id);
                  }}
                >
                  Not yet
                </Button>
              </Show>
            </div>
          </div>
        )}
      </Show>
    </>
  );
}
