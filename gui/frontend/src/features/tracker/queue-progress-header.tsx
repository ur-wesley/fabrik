import { Show, type JSX } from 'solid-js';
import { TruncateTooltip } from '../../components/ui/action-tooltip';
import { cn } from '../../lib/utils';
import { formatTokenCount, type QueueProgressSummary } from './queue-progress';

export interface QueueProgressHeaderProps {
  readonly summary: QueueProgressSummary;
  readonly activePhaseLabel?: string;
  readonly activeElapsed?: string;
  readonly totalTokens?: number;
  readonly paused?: boolean;
  readonly runningParallel?: number;
}

export function QueueProgressHeader(props: QueueProgressHeaderProps): JSX.Element {
  const statusText = (): string => {
    const s = props.summary;
    const parRunning = props.runningParallel ?? 0;
    const parSuffix = parRunning > 0 ? ` · ${parRunning} parallel` : '';
    if (props.paused === true) {
      if (s.running > 0 || parRunning > 0) {
        return `Pausing · ${s.running + parRunning} finishing${parSuffix}`;
      }
      return `Paused · ${s.completed}/${s.total} done · ${s.queued} queued`;
    }
    if (s.total === 0) {
      return parRunning > 0 ? `${parRunning} parallel active` : 'Empty queue';
    }
    if (s.running > 0) {
      const idx = s.activeIndex > 0 ? s.activeIndex : s.completed + 1;
      return `Running ${idx}/${s.total}${parSuffix}`;
    }
    if (parRunning > 0) {
      return `${parRunning} parallel running · ${s.queued} build queued`;
    }
    if (s.queued > 0) {
      return `${s.completed}/${s.total} done · ${s.queued} queued`;
    }
    if (s.failed > 0) {
      return `${s.done}/${s.total} done · ${s.failed} failed`;
    }
    return `${s.done}/${s.total} completed`;
  };

  const headerDotClass = (): string => {
    if (props.paused === true) {
      return 'bg-warning';
    }
    if (props.summary.running > 0 || (props.runningParallel ?? 0) > 0) {
      return 'animate-pulse bg-success';
    }
    if (props.summary.failed > 0) {
      return 'bg-danger';
    }
    if (props.summary.queued > 0) {
      return 'bg-warning';
    }
    return 'bg-success';
  };

  return (
    <Show when={props.summary.total > 0 || (props.runningParallel ?? 0) > 0}>
      <div
        role="status"
        aria-live="polite"
        class="flex shrink-0 flex-col gap-1.5 border-b border-card-line bg-panel/30 px-2.5 py-2"
      >
        <div class="flex items-center gap-2 text-body">
          <span class={cn('size-2 shrink-0 rounded-pill', headerDotClass())} aria-hidden="true" />
          <TruncateTooltip
            title={statusText()}
            triggerClass="tnum min-w-0 flex-1 truncate font-medium tabular-nums text-fg"
          >
            {statusText()}
          </TruncateTooltip>
          <Show when={(props.activePhaseLabel ?? '') !== ''}>
            <span class="shrink-0 rounded-pill border border-accent/30 bg-accent-bg px-1.5 py-px text-dense font-medium text-accent-text">
              {props.activePhaseLabel}
            </span>
          </Show>
          <Show when={(props.totalTokens ?? 0) > 0}>
            <span class="tnum shrink-0 text-code tabular-nums text-muted">
              {formatTokenCount(props.totalTokens ?? 0)} tok
            </span>
          </Show>
          <Show when={(props.activeElapsed ?? '') !== ''}>
            <span class="tnum shrink-0 text-code tabular-nums text-muted">
              {props.activeElapsed}
            </span>
          </Show>
        </div>
        <div
          class="h-1 w-full overflow-hidden rounded-pill bg-panel"
          aria-label="Queue progress"
          aria-valuemin={0}
          aria-valuemax={100}
          aria-valuenow={props.summary.pct}
          role="progressbar"
        >
          <div
            class={cn(
              'h-full rounded-pill transition-[width] duration-300',
              props.summary.failed > 0 ? 'bg-warning' : 'bg-accent',
            )}
            style={{
              width: `${props.summary.running > 0 ? Math.max(8, props.summary.pct) : props.summary.pct}%`,
            }}
          />
        </div>
      </div>
    </Show>
  );
}
