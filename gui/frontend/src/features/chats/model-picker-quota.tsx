import { Show, createMemo, onMount, splitProps, type JSX } from 'solid-js';
import { FastTip } from '../../components/ui/action-tooltip';
import { Button } from '../../components/ui/button';
import { Progress, type ProgressTone } from '../../components/ui/progress';
import { useOptionalAppContext } from '../../context/app-context';
import { cn } from '../../lib/utils';
import { quotaProviderIdsFor } from '../../stores/quota-provider-map';
import { useProviderUsageStore } from '../../stores/provider-usage-store';
import type { CanvasQuotaWindow } from '../../types/canvas';
import {
  isTimedQuotaWindow,
  selectComposerQuota,
  type ComposerQuotaChipModel,
  type ComposerQuotaLevel,
} from './composer-quota-model';

export interface ModelPickerQuotaProps {
  readonly provider: string;
  readonly model: string;
  /** Called before jumping to Settings, so the picker closes instead of lingering behind it. */
  readonly onClosePopover?: () => void;
}

/** Status dot per level; the same mapping the composer chip uses. */
export const QUOTA_DOT_CLASS: Record<ComposerQuotaLevel, string> = {
  ok: 'bg-success',
  warn: 'bg-warning',
  over: 'bg-danger',
  expired: 'bg-warning',
};

/** Ink per level for the summary text. */
export const QUOTA_TEXT_CLASS: Record<ComposerQuotaLevel, string> = {
  ok: 'text-muted',
  warn: 'text-warning',
  over: 'text-danger',
  expired: 'text-warning',
};

/** Gauge tone per level. */
const QUOTA_PROGRESS_TONE: Record<ComposerQuotaLevel, ProgressTone> = {
  ok: 'success',
  warn: 'warning',
  over: 'danger',
  expired: 'warning',
};

function quotaProgressTone(level: ComposerQuotaLevel): ProgressTone {
  return QUOTA_PROGRESS_TONE[level];
}

interface TimedQuotaWindow {
  readonly providerId: string;
  readonly providerName: string;
  readonly window: CanvasQuotaWindow;
}

/** Every timed window of the supported providers that bill this model. */
function timedQuotaWindows(model: ComposerQuotaChipModel): readonly TimedQuotaWindow[] {
  return model.providers
    .filter((qp) => qp.supported)
    .flatMap((qp) =>
      (qp.windows ?? [])
        .filter((window) => isTimedQuotaWindow(window))
        .map((window) => ({ providerId: qp.id, providerName: qp.name, window })),
    );
}

function providerLabel(entry: TimedQuotaWindow, multipleProviders: boolean): string {
  return multipleProviders ? `${entry.providerName} ` : '';
}

function clampPercentLeft(value: number): number {
  return Math.round(Math.max(0, Math.min(100, value)));
}

/** Tiny relative reset clock: `now`, `42s`, `7m`, `2h`, `3d`. */
function formatRelativeReset(resetsAt: string, nowMs: number): string | null {
  const at = Date.parse(resetsAt);
  if (Number.isNaN(at)) {
    return null;
  }
  const seconds = Math.round((at - nowMs) / 1000);
  if (seconds <= 0) {
    return 'now';
  }
  if (seconds < 60) {
    return `${seconds}s`;
  }
  if (seconds < 3600) {
    return `${Math.round(seconds / 60)}m`;
  }
  if (seconds < 86400) {
    return `${Math.round(seconds / 3600)}h`;
  }
  return `${Math.round(seconds / 86400)}d`;
}

/** Compact one-line quota state: `Monthly 51%`, or `expired` with no window to name. */
export function formatQuotaSummary(model: ComposerQuotaChipModel): string {
  if (model.percentLeft === null) {
    return model.authExpired ? 'expired' : 'no data';
  }
  const left = `${model.percentLeft}%`;
  return model.windowLabel === null ? left : `${model.windowLabel} ${left}`;
}

/** Suffix for the trigger tooltip, including the separator; empty when quota is unknown. */
export function quotaTriggerSuffix(model: ComposerQuotaChipModel | null): string {
  if (model === null) {
    return '';
  }
  if (model.percentLeft === null) {
    return ' · Quota expired';
  }
  return ` · ${formatQuotaSummary(model)} left`;
}

/** One-line footer summary: `5h 82% · Weekly 51%`, or `Session expired` / `No data`. */
export function formatQuotaShortLine(model: ComposerQuotaChipModel): string {
  const windows = timedQuotaWindows(model);
  if (windows.length === 0) {
    return model.authExpired ? 'Session expired' : 'No data';
  }
  const multipleProviders = new Set(windows.map((entry) => entry.providerId)).size > 1;
  return windows
    .map(
      (entry) =>
        `${providerLabel(entry, multipleProviders)}${entry.window.label} ${clampPercentLeft(entry.window.percent_left)}%`,
    )
    .join(' · ');
}

/** Hover tooltip: each timed window with `% left` and its reset clock. */
export function formatQuotaTooltip(model: ComposerQuotaChipModel, nowMs?: number): string {
  const now = nowMs ?? Date.now();
  const windows = timedQuotaWindows(model);
  if (windows.length === 0) {
    if (model.authExpired) {
      return 'Session expired';
    }
    const note = model.providers.find((qp) => (qp.note ?? '') !== '')?.note;
    return note ?? 'No data';
  }
  const multipleProviders = new Set(windows.map((entry) => entry.providerId)).size > 1;
  return windows
    .map((entry) => {
      const left = `${providerLabel(entry, multipleProviders)}${entry.window.label}: ${clampPercentLeft(entry.window.percent_left)}% left`;
      const resetsAt = entry.window.resets_at;
      const reset = resetsAt === undefined ? null : formatRelativeReset(resetsAt, now);
      if (reset === null) {
        return left;
      }
      return reset === 'now' ? `${left} (resets now)` : `${left} (resets in ${reset})`;
    })
    .join(' · ');
}

/**
 * Minimal quota footer of the model picker: one line with the status dot, a slim gauge
 * and the short summary of every timed window that bills the current provider and model.
 * Reads the cached usage report only and fetches it once per app session when empty.
 */
export function ModelPickerQuota(props: ModelPickerQuotaProps): JSX.Element {
  const [local] = splitProps(props, ['provider', 'model', 'onClosePopover']);
  const usage = useProviderUsageStore();
  const appCtx = useOptionalAppContext();
  const appActions = appCtx === null ? null : appCtx[1];

  onMount(() => {
    if (!usage.quotaLoaded() && !usage.loading()) {
      void usage.refresh(false, true);
    }
  });

  const quota = createMemo(() =>
    selectComposerQuota(
      usage.report()?.quota_providers ?? [],
      quotaProviderIdsFor(local.provider, local.model),
    ),
  );

  return (
    <Show when={quota()}>
      {(current) => (
        <section
          data-testid="model-picker-quota"
          data-level={current().level}
          class="flex min-w-0 items-center gap-2 border-t border-line-subtle px-3 py-1.5"
        >
          <span
            class={cn('size-1.5 shrink-0 rounded-pill', QUOTA_DOT_CLASS[current().level])}
            aria-hidden="true"
          />
          <Show when={current().percentLeft !== null}>
            <Progress
              value={current().percentLeft ?? 0}
              tone={quotaProgressTone(current().level)}
              size="sm"
              aria-label={current().windowLabel ?? 'Quota'}
              aria-valuetext={`${current().percentLeft ?? 0}% left`}
              class="w-10 shrink-0"
            />
          </Show>
          <FastTip label={formatQuotaTooltip(current())} triggerClass="min-w-0 flex-1">
            <span
              class={cn('block truncate text-meta tabular-nums', QUOTA_TEXT_CLASS[current().level])}
            >
              {formatQuotaShortLine(current())}
            </span>
          </FastTip>
          <Show when={appActions}>
            {(actions) => (
              <Button
                variant="ghost"
                size="sm"
                aria-label="Usage insights"
                class="ml-auto h-control-sm shrink-0 px-1.5 text-meta text-muted hover:text-fg"
                onClick={() => {
                  local.onClosePopover?.();
                  actions().openSettings('usage');
                }}
              >
                Usage
              </Button>
            )}
          </Show>
        </section>
      )}
    </Show>
  );
}
