import { clamp01 } from './usage-breakdown-math';

/** Display formatting for usage numbers, costs, ratios and times. */

// ---------------------------------------------------------------------------
// Formatting
// ---------------------------------------------------------------------------
/** Day label for axis and tooltips, e.g. "Dec 6". The input is a UTC day key. */
export function formatDayLabel(dayKey: string): string {
  const ms = Date.parse(`${dayKey}T00:00:00Z`);
  if (!Number.isFinite(ms)) {
    return dayKey;
  }
  return new Intl.DateTimeFormat('en-US', {
    month: 'short',
    day: 'numeric',
    timeZone: 'UTC',
  }).format(ms);
}

function groupThousands(value: number): string {
  return Math.round(value)
    .toString()
    .replace(/\B(?=(\d{3})+(?!\d))/gu, ',');
}

function trimTrailingZero(text: string): string {
  return text.replace(/\.0$/u, '');
}

/**
 * Auto-compact count: full grouping under 10,000 (1,284), then K / M / B with one
 * decimal under 100 of the unit (12.9K, 123K, 4.2M).
 */
export function formatCompactNumber(value: number): string {
  if (!Number.isFinite(value)) {
    return '—';
  }
  const abs = Math.abs(value);
  const sign = value < 0 ? '-' : '';
  if (abs < 10_000) {
    return `${sign}${groupThousands(abs)}`;
  }
  const units: readonly { readonly size: number; readonly suffix: string }[] = [
    { size: 1_000_000_000, suffix: 'B' },
    { size: 1_000_000, suffix: 'M' },
    { size: 1_000, suffix: 'K' },
  ];
  const unit = units.find((candidate) => abs >= candidate.size) ?? units[2];
  const scaled = abs / (unit?.size ?? 1_000);
  const digits = scaled < 100 ? 1 : 0;
  return `${sign}${trimTrailingZero(scaled.toFixed(digits))}${unit?.suffix ?? ''}`;
}

/** Estimated cost in USD. Small amounts keep cents; large amounts go compact. */
export function formatUsd(value: number): string {
  if (!Number.isFinite(value) || value === 0) {
    return '$0.00';
  }
  if (Math.abs(value) < 0.01) {
    return '<$0.01';
  }
  if (Math.abs(value) < 10_000) {
    return `$${value.toFixed(2).replace(/\B(?=(\d{3})+(?!\d))/gu, ',')}`;
  }
  return `$${formatCompactNumber(value)}`;
}

/** Ratio 0..1 as a whole percent, or an em dash when unknown. */
export function formatRatioPercent(ratio: number | null): string {
  if (ratio === null || !Number.isFinite(ratio)) {
    return '—';
  }
  return `${Math.round(clamp01(ratio) * 100)}%`;
}

/** Percent already on a 0..100 scale, rounded for tooltips. */
export function formatUsedPercent(value: number): string {
  if (!Number.isFinite(value)) {
    return '—';
  }
  return `${Math.round(value)}%`;
}

/** Axis or tooltip time: HH:MM for windows up to 24h, otherwise "Dec 6". */
export function formatTimeLabel(ms: number, rangeHours: number): string {
  if (!Number.isFinite(ms)) {
    return '';
  }
  const date = new Date(ms);
  if (rangeHours <= 24) {
    return new Intl.DateTimeFormat('en-US', {
      hour: '2-digit',
      minute: '2-digit',
      hourCycle: 'h23',
    }).format(date);
  }
  return new Intl.DateTimeFormat('en-US', { month: 'short', day: 'numeric' }).format(date);
}
