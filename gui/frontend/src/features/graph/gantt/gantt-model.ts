import type {
  FeatureGanttBar,
  FeatureGanttDep,
  FeatureGanttMilestone,
  FeatureGanttSnapshot,
} from '../../../types/canvas';
import {
  computeGanttStats,
  formatBarWhen,
  formatDurationHuman,
  formatTimeShort,
  formatWhenStamp,
  parseIsoMs,
  projectBarTimeBounds,
  summarizeLaneStatus,
  type GanttStats,
  type LaneStatusSummary,
  type LaneStatusTone,
} from './gantt-format';

export {
  computeGanttStats,
  formatBarWhen,
  formatDurationHuman,
  formatTimeShort,
  formatWhenStamp,
  parseIsoMs,
  projectBarTimeBounds,
  summarizeLaneStatus,
  type GanttStats,
  type LaneStatusSummary,
  type LaneStatusTone,
};

export type GanttGroupMode = 'task' | 'run';
export type GanttZoomPreset = 'fit' | 'live' | '15m' | '1h' | '6h';

export interface GanttFilterOptions {
  readonly showMilestones: boolean;
  readonly showPlanned: boolean;
  readonly showArchived: boolean;
}

export interface GanttLane {
  readonly id: string;
  readonly label: string;
  readonly kind: string;
  readonly depth: number;
  readonly archived: boolean;
  readonly issueId: string;
  readonly thoughtId: string;
  readonly bars: readonly FeatureGanttBar[];
  readonly milestones: readonly FeatureGanttMilestone[];
}

export interface GanttTimeWindow {
  readonly startMs: number;
  readonly endMs: number;
  readonly spanMs: number;
}

export interface GanttTick {
  readonly ms: number;
  readonly x: number;
  readonly label: string;
  readonly major: boolean;
}

export interface GanttDependencyPath {
  readonly id: string;
  readonly fromBarId: string;
  readonly toBarId: string;
  readonly kind: string;
  readonly isCritical: boolean;
  readonly path: string;
}

export interface ComputeTimeWindowInput {
  readonly bars: readonly FeatureGanttBar[] | null | undefined;
  readonly milestones: readonly FeatureGanttMilestone[] | null | undefined;
  readonly nowMs: number;
  readonly preset: GanttZoomPreset;
  readonly zoomFactor?: number;
}

export interface BuildDependencyPathsInput {
  readonly lanes: readonly GanttLane[];
  readonly deps: readonly FeatureGanttDep[] | null | undefined;
  readonly window: GanttTimeWindow;
  readonly nowMs: number;
  readonly widthPx: number;
  readonly rowHeightPx: number;
}

const MIN_WINDOW_MS = 15_000;
const NEAR_MILESTONE_MIN_PAD_MS = 120_000;

export interface ParsedQueueEvent {
  readonly boardId: string;
  readonly jobId: string;
  readonly tokensIn: number;
  readonly tokensOut: number;
  readonly phase: string;
}

export function parseQueueEventPayload(raw: unknown): ParsedQueueEvent | null {
  if (typeof raw !== 'object' || raw === null) {
    return null;
  }
  const fields = new Map<string, unknown>(Object.entries(raw));
  const rawJobId = fields.get('job_id');
  const rawBoardId = fields.get('board_id');
  const rawTokensIn = fields.get('tokens_in');
  const rawTokensOut = fields.get('tokens_out');
  const rawPhase = fields.get('phase');
  return {
    boardId: typeof rawBoardId === 'string' ? rawBoardId : '',
    jobId: typeof rawJobId === 'string' ? rawJobId : '',
    tokensIn: typeof rawTokensIn === 'number' ? rawTokensIn : 0,
    tokensOut: typeof rawTokensOut === 'number' ? rawTokensOut : 0,
    phase: typeof rawPhase === 'string' ? rawPhase : '',
  };
}

function presetDurationMs(preset: Exclude<GanttZoomPreset, 'fit'>): number {
  switch (preset) {
    case 'live':
      return 1_200_000;
    case '15m':
      return 900_000;
    case '1h':
      return 3_600_000;
    case '6h':
    default:
      return 21_600_000;
  }
}

export function computeTimeWindow(input: ComputeTimeWindowInput): GanttTimeWindow {
  const bars = input.bars ?? [];
  const milestones = input.milestones ?? [];
  const { nowMs, preset } = input;
  const factor = Math.max(0.25, Math.min(8, input.zoomFactor ?? 1));
  let barMinMs = Number.POSITIVE_INFINITY;
  let barMaxMs = Number.NEGATIVE_INFINITY;
  let hasLiveOrProjected = false;

  for (const bar of bars) {
    const b = projectBarTimeBounds(bar, nowMs);
    if (b.startMs < barMinMs) {
      barMinMs = b.startMs;
    }
    if (b.endMs > barMaxMs) {
      barMaxMs = b.endMs;
    }
    if (bar.is_live || bar.is_projected) {
      hasLiveOrProjected = true;
    }
  }

  let minMs = barMinMs;
  let maxMs = barMaxMs;
  if (hasLiveOrProjected) {
    minMs = Math.min(minMs, nowMs);
    maxMs = Math.max(maxMs, nowMs);
  }

  // Only let milestones stretch the axis when there are no execution bars or
  // when a milestone sits near the active build window (avoid multi-day creation bloat).
  const hasBars = Number.isFinite(barMinMs) && Number.isFinite(barMaxMs);
  const barSpan = hasBars ? Math.max(MIN_WINDOW_MS, maxMs - minMs) : 0;
  const nearSlack = Math.max(NEAR_MILESTONE_MIN_PAD_MS, barSpan * 0.5);
  for (const m of milestones) {
    const ms = parseIsoMs(m.start_at);
    const me = parseIsoMs(m.end_at) ?? ms;
    if (ms === null || me === null) {
      continue;
    }
    if (hasBars && (me < minMs - nearSlack || ms > maxMs + nearSlack * 0.5)) {
      continue;
    }
    if (ms < minMs) {
      minMs = ms;
    }
    if (me > maxMs) {
      maxMs = me;
    }
  }
  if (!Number.isFinite(minMs) || !Number.isFinite(maxMs)) {
    minMs = nowMs - 60_000;
    maxMs = nowMs + 60_000;
  }

  if (preset !== 'fit') {
    const span = Math.max(MIN_WINDOW_MS, presetDurationMs(preset) / factor);
    const anchor = preset === 'live' || hasLiveOrProjected ? nowMs : (minMs + maxMs) / 2;
    const startMs = anchor - span * 0.45;
    const endMs = startMs + span;
    return { startMs, endMs, spanMs: span };
  }

  const rawSpan = Math.max(MIN_WINDOW_MS, maxMs - minMs);
  const pad = Math.max(4_000, rawSpan * 0.04);
  const paddedStart = minMs - pad;
  const paddedEnd = maxMs + pad;
  const center = (paddedStart + paddedEnd) / 2;
  const span = Math.max(MIN_WINDOW_MS, (paddedEnd - paddedStart) / factor);
  return {
    startMs: center - span / 2,
    endMs: center + span / 2,
    spanMs: span,
  };
}

export function buildGanttLanes(
  snap: FeatureGanttSnapshot,
  mode: GanttGroupMode,
  filters: GanttFilterOptions,
): readonly GanttLane[] {
  const visibleBars = (snap.bars ?? []).filter((bar) => {
    if (!filters.showPlanned && bar.status === 'planned') {
      return false;
    }
    if (!filters.showArchived && bar.archived) {
      return false;
    }
    return true;
  });
  const visibleMilestones = filters.showMilestones ? (snap.milestones ?? []) : [];

  if (mode === 'run') {
    const lanes: GanttLane[] = [];
    if (visibleMilestones.length > 0) {
      lanes.push({
        id: '__milestones__',
        label: 'Lifecycle & Planning',
        kind: 'milestone',
        depth: 0,
        archived: false,
        issueId: '',
        thoughtId: snap.root_thought.id,
        bars: [],
        milestones: visibleMilestones,
      });
    }
    const barsByRun = new Map<string, FeatureGanttBar[]>();
    for (const bar of visibleBars) {
      const rid = (bar.run_id ?? '').trim() || 'adhoc';
      const list = barsByRun.get(rid) ?? [];
      list.push(bar);
      barsByRun.set(rid, list);
    }
    for (const run of snap.runs ?? []) {
      const runBars = barsByRun.get(run.run_id) ?? [];
      if (runBars.length === 0) {
        continue;
      }
      lanes.push({
        id: run.run_id,
        label: run.label || run.run_id,
        kind: run.status,
        depth: 0,
        archived: runBars.every((b) => b.archived),
        issueId: '',
        thoughtId: snap.root_thought.id,
        bars: runBars,
        milestones: [],
      });
    }
    return lanes;
  }

  const barsByLane = new Map<string, FeatureGanttBar[]>();
  for (const bar of visibleBars) {
    const list = barsByLane.get(bar.lane_id) ?? [];
    list.push(bar);
    barsByLane.set(bar.lane_id, list);
  }
  const milestonesByLane = new Map<string, FeatureGanttMilestone[]>();
  for (const m of visibleMilestones) {
    const list = milestonesByLane.get(m.lane_id) ?? [];
    list.push(m);
    milestonesByLane.set(m.lane_id, list);
  }

  const hasAnyBars = visibleBars.length > 0;
  const lanes: GanttLane[] = [];
  for (const node of snap.nodes ?? []) {
    const laneBars = barsByLane.get(node.id) ?? [];
    const laneMiles = milestonesByLane.get(node.id) ?? [];
    if (!filters.showArchived && node.archived && laneBars.length === 0) {
      continue;
    }
    const hasSignificantMilestone = laneMiles.some((m) => m.kind !== 'thought_created');
    // Drop non-root rows that only carry passive thought_created dots when builds exist,
    // keeping the Gantt compact and focused on actionable/completed work.
    if (
      node.kind !== 'root' &&
      laneBars.length === 0 &&
      (hasAnyBars ? !hasSignificantMilestone : laneMiles.length === 0)
    ) {
      continue;
    }
    lanes.push({
      id: node.id,
      label: node.title || node.id,
      kind: node.kind,
      depth: node.depth,
      archived: node.archived,
      issueId: node.issue_id ?? '',
      thoughtId: node.id.startsWith('orphan:') ? '' : node.id,
      bars: laneBars,
      milestones: laneMiles,
    });
  }
  return lanes;
}

const TICK_STEPS_MS: readonly number[] = [
  5_000, 10_000, 15_000, 30_000, 60_000, 120_000, 300_000, 600_000, 900_000, 1_800_000, 3_600_000,
  7_200_000, 21_600_000, 43_200_000, 86_400_000,
];

export function buildTimeTicks(
  startMs: number,
  endMs: number,
  widthPx: number,
): readonly GanttTick[] {
  const span = Math.max(1000, endMs - startMs);
  const safeWidth = Math.max(200, widthPx);
  const targetCount = Math.max(3, Math.floor(safeWidth / 110));
  const rawStep = span / targetCount;
  const step = TICK_STEPS_MS.find((s) => s >= rawStep) ?? 86_400_000;
  const multiDay = span >= 86_400_000;
  const showSeconds = step < 60_000;

  const firstTick = Math.ceil(startMs / step) * step;
  const out: GanttTick[] = [];
  for (let ms = firstTick; ms <= endMs; ms += step) {
    const ratio = (ms - startMs) / span;
    const x = ratio * safeWidth;
    const d = new Date(ms);
    const hh = String(d.getHours()).padStart(2, '0');
    const mm = String(d.getMinutes()).padStart(2, '0');
    const ss = String(d.getSeconds()).padStart(2, '0');
    let label = showSeconds ? `${hh}:${mm}:${ss}` : `${hh}:${mm}`;
    if (multiDay) {
      const mo = String(d.getMonth() + 1).padStart(2, '0');
      const day = String(d.getDate()).padStart(2, '0');
      label = `${mo}-${day} ${hh}:${mm}`;
    }
    out.push({
      ms,
      x,
      label,
      major: out.length % 2 === 0,
    });
  }
  return out;
}

export function timeToX(ms: number, window: GanttTimeWindow, widthPx: number): number {
  const span = Math.max(1000, window.spanMs);
  return ((ms - window.startMs) / span) * widthPx;
}

export function buildDependencyPaths(
  input: BuildDependencyPathsInput,
): readonly GanttDependencyPath[] {
  const { lanes, window, nowMs, widthPx, rowHeightPx } = input;
  const deps = input.deps ?? [];
  const barPos = new Map<
    string,
    { readonly xStart: number; readonly xEnd: number; readonly yMid: number }
  >();
  lanes.forEach((lane, rowIdx) => {
    const yMid = rowIdx * rowHeightPx + rowHeightPx / 2;
    for (const bar of lane.bars) {
      const bounds = projectBarTimeBounds(bar, nowMs);
      const xStart = timeToX(bounds.startMs, window, widthPx);
      const xEnd = bar.is_milestone
        ? xStart
        : Math.max(xStart + 6, timeToX(bounds.endMs, window, widthPx));
      barPos.set(bar.id, { xStart, xEnd, yMid });
    }
  });

  const out: GanttDependencyPath[] = [];
  for (const dep of deps) {
    const from = barPos.get(dep.from_bar_id);
    const to = barPos.get(dep.to_bar_id);
    if (from === undefined || to === undefined) {
      continue;
    }
    const x1 = from.xEnd;
    const y1 = from.yMid;
    const x2 = to.xStart;
    const y2 = to.yMid;
    const dx = Math.max(18, Math.abs(x2 - x1) * 0.45);
    const path = `M ${x1.toFixed(1)} ${y1.toFixed(1)} C ${(x1 + dx).toFixed(1)} ${y1.toFixed(1)}, ${(x2 - dx).toFixed(1)} ${y2.toFixed(1)}, ${x2.toFixed(1)} ${y2.toFixed(1)}`;
    out.push({
      id: `${dep.from_bar_id}->${dep.to_bar_id}:${dep.kind}`,
      fromBarId: dep.from_bar_id,
      toBarId: dep.to_bar_id,
      kind: dep.kind,
      isCritical: dep.is_critical,
      path,
    });
  }
  return out;
}
