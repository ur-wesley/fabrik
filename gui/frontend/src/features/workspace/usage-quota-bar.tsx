import { Show, type JSX } from 'solid-js';
import { FastTip, TruncateTooltip } from '../../components/ui/action-tooltip';
import { Progress, type ProgressTone } from '../../components/ui/progress';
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

function quotaTone(percentLeft: number): ProgressTone {
  const used = 100 - percentLeft;
  if (used >= 90 || percentLeft <= 0) {
    return 'danger';
  }
  if (used >= 70) {
    return 'warning';
  }
  return 'success';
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
  const resetsLabel = () => (resetsAt() !== '' ? `Resets in ${timeUntil(resetsAt())}` : '');
  return (
    <div class="flex items-center gap-2">
      <TruncateTooltip
        title={props.window.label}
        triggerClass="block w-24 shrink-0 truncate text-body text-muted"
      >
        <span>{props.window.label}</span>
      </TruncateTooltip>
      <Show
        when={!valueOnly()}
        fallback={
          <span class="ml-auto font-mono tabular-nums text-body text-fg">
            {props.window.value_label}
          </span>
        }
      >
        <Progress
          value={left() === 0 ? 100 : Math.max(pctFill(), 4)}
          tone={quotaTone(left())}
          size="sm"
          aria-label={props.window.label}
          class="min-w-0 flex-1"
        />
        <span class="w-10 shrink-0 text-right font-mono tabular-nums text-body">
          <Show when={left() > 0} fallback={<span class="font-semibold text-danger">100%</span>}>
            <span class="text-fg">{pctFill()}%</span>
          </Show>
        </span>
        <FastTip label={resetsLabel()}>
          <span class="w-12 shrink-0 text-right font-mono tabular-nums text-meta text-muted">
            {resetsAt() !== '' ? timeUntil(resetsAt()) : ''}
          </span>
        </FastTip>
      </Show>
    </div>
  );
}
