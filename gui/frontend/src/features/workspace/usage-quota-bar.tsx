import { Show, type JSX } from 'solid-js';
import { FastTip, TruncateTooltip } from '../../components/ui/action-tooltip';
import { Progress, type ProgressTone } from '../../components/ui/progress';
import { cn } from '../../lib/utils';
import {
  burnRatePerHour,
  formatCountdown,
  formatDuration,
  paceDelta,
  paceStatus,
  previousCycleEnd,
  projectExhaustion,
  snapshotsForWindowLabel,
  windowElapsedFraction,
  type ExhaustionProjection,
  type PaceStatus,
} from '../../stores/quota-pacing';
import { useQuotaNow } from '../../stores/quota-clock';
import type { CanvasQuotaSnapshot, CanvasQuotaWindow } from '../../types/canvas';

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

/** Colour of the "% left" number. Ok stays in the body ink; only warn and danger shout. */
const NUMBER_TONE_CLASS: Record<ProgressTone, string> = {
  accent: 'text-fg',
  neutral: 'text-fg',
  success: 'text-fg',
  warning: 'text-warning',
  danger: 'text-danger',
};

function formatExactDate(at: Date): string {
  return at.toLocaleString(undefined, {
    weekday: 'short',
    month: 'short',
    day: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
  });
}

function paceText(status: PaceStatus, delta: number): string {
  if (status === 'under') {
    return 'Under pace';
  }
  if (status === 'on-track') {
    return 'On track';
  }
  return `${Math.round(delta)}% ahead of pace`;
}

/** Single-row layout for windows without a time span (request counters, value-only). */
function PlainQuotaBar(props: UsageQuotaBarProps): JSX.Element {
  const valueOnly = () => (props.window.value_label ?? '') !== '';
  const left = () => Math.max(0, Math.min(100, props.window.percent_left));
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
          value={left()}
          tone={quotaTone(left())}
          size="sm"
          aria-label={props.window.label}
          aria-valuetext={`${left()}% left`}
          class="min-w-0 flex-1"
        />
        <span
          class={cn(
            'w-18 shrink-0 whitespace-nowrap text-right tabular-nums text-body-strong',
            NUMBER_TONE_CLASS[quotaTone(left())],
          )}
        >
          {left()}% left
        </span>
        <FastTip label={resetsLabel()}>
          <span class="w-12 shrink-0 text-right tabular-nums text-meta text-muted">
            {resetsAt() !== '' ? timeUntil(resetsAt()) : ''}
          </span>
        </FastTip>
      </Show>
    </div>
  );
}

/**
 * Time-window layout. Label and "% left" on top, a full-width bar (fill = remaining, tick
 * = where remaining would be on pace), then one meta line: the live countdown on the left
 * and a status note on the right only when it matters. Details live in the row tooltip.
 */
function PacedQuotaBar(props: UsageQuotaBarProps): JSX.Element {
  const now = useQuotaNow();
  const quota = (): CanvasQuotaWindow => props.window;
  const left = () => Math.max(0, Math.min(100, quota().percent_left));
  // Stale or expired-session windows are not fresh: skip anything that projects forward.
  const trusted = () => props.stale !== true && props.authExpired !== true;
  const cycle = (): readonly CanvasQuotaSnapshot[] =>
    snapshotsForWindowLabel(props.history ?? [], quota().label);

  const elapsed = () => windowElapsedFraction(quota(), now());
  const delta = (): number | null => (trusted() ? paceDelta(quota(), now()) : null);
  const status = (): PaceStatus | null => paceStatus(delta());
  const countdown = () => formatCountdown(quota().resets_at, now());
  const projection = (): ExhaustionProjection | null =>
    trusted() ? projectExhaustion(quota(), burnRatePerHour(cycle(), now()), now()) : null;
  const runsOut = (): ExhaustionProjection | null =>
    projection()?.beforeReset === true ? projection() : null;
  const lastCycle = () => previousCycleEnd(cycle());

  const notice = (): { readonly text: string; readonly warn: boolean } | null => {
    if (!trusted()) {
      return { text: 'Last known', warn: false };
    }
    const proj = runsOut();
    if (proj !== null) {
      return { text: `Runs out in ~${formatDuration(proj.at.getTime() - now())}`, warn: true };
    }
    const s = status();
    if (s === 'ahead' || s === 'way-ahead') {
      return { text: 'Fast pace', warn: true };
    }
    return null;
  };

  const tooltip = (): string => {
    const lines: string[] = [];
    const resetsAt = Date.parse(quota().resets_at ?? '');
    if (Number.isFinite(resetsAt)) {
      lines.push(`Resets ${formatExactDate(new Date(resetsAt))}`);
    }
    const d = delta();
    const s = status();
    if (d !== null && s !== null) {
      lines.push(paceText(s, d));
    }
    const proj = runsOut();
    if (proj !== null) {
      lines.push(`Runs out ~${formatExactDate(proj.at)}`);
    }
    const last = lastCycle();
    if (last !== null) {
      lines.push(`Last cycle: ${Math.round(last)}% used`);
    }
    return lines.join('\n');
  };

  const metaLeft = (): string => {
    const c = countdown();
    return c === null ? '' : `Resets in ${c}`;
  };

  return (
    <div class="flex flex-col gap-1" title={tooltip() || undefined}>
      <div class="flex min-w-0 items-baseline justify-between gap-2">
        <TruncateTooltip
          title={quota().label}
          triggerClass="block min-w-0 truncate text-body text-muted"
        >
          <span>{quota().label}</span>
        </TruncateTooltip>
        <span
          class={cn(
            'shrink-0 whitespace-nowrap tabular-nums text-body-strong',
            NUMBER_TONE_CLASS[quotaTone(left())],
          )}
        >
          {left()}% left
        </span>
      </div>

      <div class="relative">
        <Progress
          value={left()}
          tone={quotaTone(left())}
          size="sm"
          aria-label={quota().label}
          aria-valuetext={`${left()}% left`}
          class="w-full"
        />
        <Show when={elapsed() !== null}>
          <span
            aria-hidden="true"
            class="pointer-events-none absolute -inset-y-0.5 w-px bg-muted"
            style={{ left: `${(1 - (elapsed() ?? 0)) * 100}%` }}
          />
        </Show>
      </div>

      <Show when={metaLeft() !== '' || notice() !== null}>
        <div class="flex min-w-0 items-center justify-between gap-2 whitespace-nowrap text-meta text-muted">
          <span class="min-w-0 truncate tabular-nums">{metaLeft()}</span>
          <Show when={notice()}>
            {(n) => (
              <span class={cn('shrink-0', n().warn ? 'text-warning' : 'text-muted')}>
                {n().text}
              </span>
            )}
          </Show>
        </div>
      </Show>
    </div>
  );
}

export interface UsageQuotaBarProps {
  readonly window: CanvasQuotaWindow;
  /** Snapshots for the whole provider. Filtered to this window by label. */
  readonly history?: readonly CanvasQuotaSnapshot[];
  /** Windows are the last successful snapshot. Pace and projection are skipped. */
  readonly stale?: boolean;
  /** Provider session expired. Pace and projection are skipped. */
  readonly authExpired?: boolean;
}

export function UsageQuotaBar(props: UsageQuotaBarProps): JSX.Element {
  const isPaced = () =>
    (props.window.value_label ?? '') === '' && (props.window.window_seconds ?? 0) > 0;
  return (
    <Show when={isPaced()} fallback={<PlainQuotaBar window={props.window} />}>
      <PacedQuotaBar {...props} />
    </Show>
  );
}
