import { Show, type JSX } from 'solid-js';
import { TruncateTooltip } from '../../components/ui/action-tooltip';
import { cn } from '../../lib/utils';
import type { CanvasQuotaWindow } from '../../types/canvas';

function timeUntil(iso: string, nowMs: number = Date.now()): string {
  const t = Date.parse(iso);
  if (!Number.isFinite(t)) {
    return '';
  }
  const diffSec = Math.round((t - nowMs) / 1000);
  if (diffSec <= 0) {
    return 'now';
  }
  if (diffSec < 60) {
    return `${diffSec}s`;
  }
  if (diffSec < 3600) {
    return `${Math.round(diffSec / 60)}m`;
  }
  if (diffSec < 86400) {
    return `${Math.round(diffSec / 3600)}h`;
  }
  return `${Math.round(diffSec / 86400)}d`;
}

function barClass(percentLeft: number): string {
  const used = 100 - percentLeft;
  if (used >= 90 || percentLeft <= 0) {
    return 'bg-danger';
  }
  if (used >= 70) {
    return 'bg-warning';
  }
  return 'bg-success';
}

export interface UsageQuotaBarProps {
  readonly window: CanvasQuotaWindow;
}

export function UsageQuotaBar(props: UsageQuotaBarProps): JSX.Element {
  const valueOnly = () => (props.window.value_label ?? '') !== '';
  const left = () => Math.max(0, Math.min(100, props.window.percent_left));
  const used = () => 100 - left();
  const pctFill = () => Math.min(100, Math.round(used()));
  const resetsAt = () => props.window.resets_at ?? '';
  return (
    <div class="flex items-center gap-2.5">
      <TruncateTooltip
        title={props.window.label}
        triggerClass="block w-28 min-w-0 shrink truncate text-body text-fg"
      >
        <span>{props.window.label}</span>
      </TruncateTooltip>
      <Show
        when={!valueOnly()}
        fallback={
          <span class="ml-auto shrink-0 font-mono tabular-nums text-body text-fg">
            {props.window.value_label}
          </span>
        }
      >
        <div class="h-2 min-w-0 flex-1 overflow-hidden rounded-pill bg-panel">
          <div
            class={cn('h-full rounded-pill transition-[width,background-color]', barClass(left()))}
            style={{ width: `${Math.max(pctFill(), left() === 0 ? 0 : 4)}%` }}
          />
        </div>
        <span class="flex shrink-0 items-baseline gap-1.5 font-mono tabular-nums text-body">
          <Show when={left() > 0} fallback={<span class="text-danger">exhausted</span>}>
            <span class="text-fg">{pctFill()}%</span>
          </Show>
          <Show when={resetsAt() !== ''}>
            <span class="text-meta text-muted">resets in {timeUntil(resetsAt())}</span>
          </Show>
        </span>
      </Show>
    </div>
  );
}
