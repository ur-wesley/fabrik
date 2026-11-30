import { Show, type JSX } from 'solid-js';
import { TruncateTooltip } from '../../../components/ui/action-tooltip';
import type { FeatureGanttSnapshot } from '../../../types/canvas';
import { formatTokenCount } from '../../tracker/queue-progress';
import { formatDurationHuman, type GanttStats } from './gantt-model';

export type { GanttStats };

export interface GanttSummaryStripProps {
  readonly snapshot: FeatureGanttSnapshot;
  readonly stats: GanttStats;
  readonly projectedFinishLabel: string;
}

export function GanttSummaryStrip(props: GanttSummaryStripProps): JSX.Element {
  return (
    <div class="tnum flex shrink-0 flex-wrap items-center gap-x-4 gap-y-1 border-b border-card-line bg-panel/30 px-3 py-1.5 text-body">
      <span class="text-muted">
        Runs: <strong class="font-mono text-fg">{props.stats.runs}</strong>
      </span>
      <span class="text-success">
        Done:{' '}
        <strong class="font-mono">
          {props.stats.total > 0 ? `${props.stats.done}/${props.stats.total}` : props.stats.done}
        </strong>
      </span>
      <Show when={props.stats.running > 0}>
        <span class="text-accent-text">
          Running: <strong class="font-mono">{props.stats.running}</strong>
        </span>
      </Show>
      <Show when={props.stats.queued > 0}>
        <span class="text-warning">
          Queued: <strong class="font-mono">{props.stats.queued}</strong>
        </span>
      </Show>
      <Show when={props.stats.failed > 0}>
        <span class="text-danger">
          Failed: <strong class="font-mono">{props.stats.failed}</strong>
        </span>
      </Show>
      <Show when={props.stats.planned > 0}>
        <span class="text-muted">
          Planned: <strong class="font-mono text-fg">{props.stats.planned}</strong>
        </span>
      </Show>
      <Show when={props.stats.lastDoneLabel !== ''}>
        <TruncateTooltip
          title={`Last done: ${props.stats.lastDoneLabel}`}
          triggerClass="max-w-xs truncate text-success"
        >
          <span>
            Last done: <strong class="font-mono">{props.stats.lastDoneLabel}</strong>
          </span>
        </TruncateTooltip>
      </Show>
      <Show when={props.stats.startedAtLabel !== ''}>
        <span class="text-muted">
          Started: <strong class="font-mono text-fg">{props.stats.startedAtLabel}</strong>
        </span>
      </Show>
      <Show when={props.snapshot.critical_path_sec > 0}>
        <span class="text-purple">
          Critical Path:{' '}
          <strong class="font-mono">{formatDurationHuman(props.snapshot.critical_path_sec)}</strong>
        </span>
      </Show>
      <Show when={props.stats.tokens > 0}>
        <span class="text-muted">
          Tokens: <strong class="font-mono text-fg">{formatTokenCount(props.stats.tokens)}</strong>
        </span>
      </Show>
      <Show when={props.snapshot.ahead_in_queue_count > 0}>
        <span class="text-warning">
          Queue ahead: {props.snapshot.ahead_in_queue_count} job(s) (~
          {formatDurationHuman(props.snapshot.ahead_estimated_sec)})
        </span>
      </Show>
      <span class="ml-auto text-muted">
        Est. finish: <strong class="font-mono text-fg">{props.projectedFinishLabel}</strong>
      </span>
    </div>
  );
}
