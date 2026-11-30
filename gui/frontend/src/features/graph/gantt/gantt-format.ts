import type { FeatureGanttBar, FeatureGanttMilestone } from '../../../types/canvas';

export type LaneStatusTone =
  | 'done'
  | 'running'
  | 'failed'
  | 'queued'
  | 'planned'
  | 'milestone'
  | 'idle';

export interface LaneStatusSummary {
  readonly tone: LaneStatusTone;
  readonly badge: string;
  readonly whenLabel: string;
  readonly progressLabel: string;
}

export interface LaneSummaryInput {
  readonly bars: readonly FeatureGanttBar[];
  readonly milestones: readonly FeatureGanttMilestone[];
}

export function parseIsoMs(iso: string | undefined | null): number | null {
  if (iso === undefined || iso === null) {
    return null;
  }
  const s = iso.trim();
  if (s === '') {
    return null;
  }
  const ms = Date.parse(s);
  return Number.isFinite(ms) ? ms : null;
}

export function projectBarTimeBounds(
  bar: Pick<FeatureGanttBar, 'start_at' | 'end_at' | 'is_live' | 'is_milestone' | 'duration_sec'>,
  nowMs: number,
): { readonly startMs: number; readonly endMs: number } {
  const parsedStart = parseIsoMs(bar.start_at) ?? nowMs;
  const parsedEnd = parseIsoMs(bar.end_at) ?? parsedStart + Math.max(1, bar.duration_sec) * 1000;
  if (bar.is_milestone) {
    return { startMs: parsedStart, endMs: parsedStart };
  }
  if (bar.is_live) {
    const liveEnd = Math.max(parsedEnd, nowMs, parsedStart + 1000);
    return { startMs: parsedStart, endMs: liveEnd };
  }
  const clampedEnd = Math.max(parsedEnd, parsedStart + 1000);
  return { startMs: parsedStart, endMs: clampedEnd };
}

export function formatDurationHuman(totalSec: number): string {
  const clean = Math.max(0, Math.round(totalSec));
  if (clean < 60) {
    return `${clean}s`;
  }
  const mins = Math.floor(clean / 60);
  const secs = clean % 60;
  if (mins < 60) {
    return secs === 0 ? `${mins}m` : `${mins}m ${String(secs).padStart(2, '0')}s`;
  }
  const hours = Math.floor(mins / 60);
  const remMins = mins % 60;
  return `${hours}h ${String(remMins).padStart(2, '0')}m`;
}

export function formatTimeShort(ms: number, includeDate = false): string {
  const d = new Date(ms);
  const hh = String(d.getHours()).padStart(2, '0');
  const mm = String(d.getMinutes()).padStart(2, '0');
  const ss = String(d.getSeconds()).padStart(2, '0');
  if (includeDate) {
    const mo = String(d.getMonth() + 1).padStart(2, '0');
    const day = String(d.getDate()).padStart(2, '0');
    return `${mo}-${day} ${hh}:${mm}`;
  }
  return `${hh}:${mm}:${ss}`;
}

export function formatWhenStamp(ms: number, nowMs: number, withSeconds = false): string {
  const d = new Date(ms);
  const now = new Date(nowMs);
  const sameDay =
    d.getFullYear() === now.getFullYear() &&
    d.getMonth() === now.getMonth() &&
    d.getDate() === now.getDate();
  if (!sameDay) {
    return formatTimeShort(ms, true);
  }
  const hh = String(d.getHours()).padStart(2, '0');
  const mm = String(d.getMinutes()).padStart(2, '0');
  if (!withSeconds) {
    return `${hh}:${mm}`;
  }
  const ss = String(d.getSeconds()).padStart(2, '0');
  return `${hh}:${mm}:${ss}`;
}

export function formatBarWhen(bar: FeatureGanttBar, nowMs: number): string {
  const bounds = projectBarTimeBounds(bar, nowMs);
  const durSec = Math.max(0, Math.round((bounds.endMs - bounds.startMs) / 1000));
  const useSec = durSec < 120;
  const startStr = formatWhenStamp(bounds.startMs, nowMs, useSec);
  const endStr = formatWhenStamp(bounds.endMs, nowMs, useSec);
  const durStr = formatDurationHuman(durSec);
  if (bar.is_milestone) {
    return `${bar.status} @ ${endStr}`;
  }
  if (bar.is_live) {
    return `since ${startStr} (${durStr})`;
  }
  if (bar.status === 'queued' || bar.status === 'planned') {
    return `~${startStr}–${endStr} (~${durStr})`;
  }
  if (bar.status === 'done') {
    return `${startStr}–${endStr} (${durStr})`;
  }
  return `${startStr}–${endStr} (${durStr})`;
}

export interface GanttStats {
  readonly runs: number;
  readonly done: number;
  readonly total: number;
  readonly failed: number;
  readonly running: number;
  readonly queued: number;
  readonly planned: number;
  readonly tokens: number;
  readonly startedAtLabel: string;
  readonly lastDoneLabel: string;
}

export function computeGanttStats(input: {
  readonly bars: readonly FeatureGanttBar[];
  readonly runCount: number;
  readonly nowMs: number;
  readonly liveTokens?: Readonly<Record<string, { readonly in: number; readonly out: number }>>;
}): GanttStats {
  const { bars, runCount, nowMs, liveTokens } = input;
  let done = 0;
  let failed = 0;
  let running = 0;
  let queued = 0;
  let planned = 0;
  let tokens = 0;
  let earliestStartMs = Number.POSITIVE_INFINITY;
  let latestDoneMs = Number.NEGATIVE_INFINITY;
  let latestDoneTitle = '';
  for (const b of bars) {
    const bounds = projectBarTimeBounds(b, nowMs);
    if (bounds.startMs < earliestStartMs) {
      earliestStartMs = bounds.startMs;
    }
    if (b.status === 'done') {
      done += 1;
      if (bounds.endMs >= latestDoneMs) {
        latestDoneMs = bounds.endMs;
        latestDoneTitle = b.title;
      }
    } else if (
      b.status === 'failed' ||
      b.status === 'cancelled' ||
      b.status === 'blocked_instant'
    ) {
      failed += 1;
    } else if (b.status === 'running') {
      running += 1;
    } else if (b.status === 'queued') {
      queued += 1;
    } else if (b.status === 'planned') {
      planned += 1;
    }
    const live = b.job_id ? liveTokens?.[b.job_id] : undefined;
    tokens += Math.max(b.tokens_in, live?.in ?? 0) + Math.max(b.tokens_out, live?.out ?? 0);
  }
  const lastDoneLabel =
    Number.isFinite(latestDoneMs) && latestDoneTitle !== ''
      ? `${latestDoneTitle} @ ${formatWhenStamp(latestDoneMs, nowMs)}`
      : '';
  const startedAtLabel = Number.isFinite(earliestStartMs)
    ? formatWhenStamp(earliestStartMs, nowMs)
    : '';
  return {
    runs: runCount,
    done,
    total: bars.length,
    failed,
    running,
    queued,
    planned,
    tokens,
    startedAtLabel,
    lastDoneLabel,
  };
}

export function summarizeLaneStatus(lane: LaneSummaryInput, nowMs: number): LaneStatusSummary {
  const bars = lane.bars;
  if (bars.length > 0) {
    let doneCount = 0;
    let runningBar: FeatureGanttBar | undefined;
    let failedBar: FeatureGanttBar | undefined;
    let queuedBar: FeatureGanttBar | undefined;
    let latestDone: FeatureGanttBar | undefined;
    let firstPlanned: FeatureGanttBar | undefined;
    for (const bar of bars) {
      if (bar.status === 'done') {
        doneCount += 1;
        latestDone = bar;
      } else if (bar.status === 'running') {
        runningBar = bar;
      } else if (
        bar.status === 'failed' ||
        bar.status === 'cancelled' ||
        bar.status === 'blocked_instant'
      ) {
        failedBar = bar;
      } else if (bar.status === 'queued' && queuedBar === undefined) {
        queuedBar = bar;
      } else if (bar.status === 'planned' && firstPlanned === undefined) {
        firstPlanned = bar;
      }
    }
    const progressLabel = bars.length > 1 ? `${doneCount}/${bars.length}` : '';
    const pickBar = runningBar ?? failedBar ?? queuedBar ?? latestDone ?? firstPlanned ?? bars[0];
    if (pickBar !== undefined) {
      let tone: LaneStatusTone = 'planned';
      let badge = pickBar.status;
      if (pickBar.status === 'running') {
        tone = 'running';
        badge = 'Running';
      } else if (
        pickBar.status === 'failed' ||
        pickBar.status === 'cancelled' ||
        pickBar.status === 'blocked_instant'
      ) {
        tone = 'failed';
        badge = pickBar.status === 'blocked_instant' ? 'Blocked' : 'Failed';
      } else if (pickBar.status === 'queued') {
        tone = 'queued';
        badge = 'Queued';
      } else if (pickBar.status === 'done') {
        tone = 'done';
        badge = 'Done';
      } else {
        badge = 'Planned';
      }
      return {
        tone,
        badge,
        whenLabel: formatBarWhen(pickBar, nowMs),
        progressLabel,
      };
    }
  }
  const latestM = lane.milestones[lane.milestones.length - 1];
  if (latestM !== undefined) {
    const ms = parseIsoMs(latestM.start_at) ?? nowMs;
    return {
      tone: 'milestone',
      badge: latestM.kind === 'issue_closed' ? 'Closed' : 'Event',
      whenLabel: `${latestM.title} @ ${formatWhenStamp(ms, nowMs)}`,
      progressLabel: '',
    };
  }
  return { tone: 'idle', badge: 'Idle', whenLabel: 'No runs', progressLabel: '' };
}
