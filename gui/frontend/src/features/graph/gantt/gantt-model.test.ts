import { describe, expect, it } from 'bun:test';
import type { FeatureGanttSnapshot } from '../../../types/canvas';
import {
  buildDependencyPaths,
  buildGanttLanes,
  buildTimeTicks,
  computeGanttStats,
  computeTimeWindow,
  formatDurationHuman,
  projectBarTimeBounds,
  summarizeLaneStatus,
} from './gantt-model';

function makeSnap(): FeatureGanttSnapshot {
  const base = Date.UTC(2026, 10, 24, 12, 0, 0);
  const iso = (sec: number): string => new Date(base + sec * 1000).toISOString();
  return {
    board_id: 'cb-1',
    root_thought: {
      id: 'ct-root',
      board_id: 'cb-1',
      kind: 'root',
      title: 'Root Feature',
      body: '',
      file_refs_json: '[]',
      meta_json: '{}',
      created_at: iso(-600),
      updated_at: iso(0),
    },
    available_roots: [{ id: 'ct-root', kind: 'root', title: 'Root Feature' }],
    nodes: [
      { id: 'ct-root', kind: 'root', title: 'Root Feature', archived: false, depth: 0 },
      {
        id: 'ct-t1',
        parent_id: 'ct-root',
        kind: 'task',
        title: 'Task 1',
        archived: false,
        depth: 1,
      },
      {
        id: 'ct-t2',
        parent_id: 'ct-root',
        kind: 'task',
        title: 'Task 2 (archived)',
        archived: true,
        depth: 1,
      },
    ],
    bars: [
      {
        id: 'cq-1',
        lane_id: 'ct-t1',
        title: 'Build Task 1',
        kind: 'build',
        status: 'done',
        run_id: 'cqr-1',
        step_index: 0,
        job_id: 'cq-1',
        thought_id: 'ct-t1',
        start_at: iso(-300),
        end_at: iso(-180),
        duration_sec: 120,
        is_live: false,
        is_projected: false,
        is_milestone: false,
        is_critical: true,
        duration_source: 'actual',
        tokens_in: 100,
        tokens_out: 50,
        has_diff: true,
        archived: false,
      },
      {
        id: 'cq-2',
        lane_id: 'ct-t2',
        title: 'Build Archived',
        kind: 'build',
        status: 'done',
        run_id: 'cqr-0',
        step_index: 0,
        job_id: 'cq-2',
        thought_id: 'ct-t2',
        start_at: iso(-500),
        end_at: iso(-440),
        duration_sec: 60,
        is_live: false,
        is_projected: false,
        is_milestone: false,
        is_critical: false,
        duration_source: 'actual',
        tokens_in: 0,
        tokens_out: 0,
        has_diff: false,
        archived: true,
      },
      {
        id: 'cq-live',
        lane_id: 'ct-t1',
        title: 'Verify Root',
        kind: 'verify',
        status: 'running',
        run_id: 'cqr-1',
        step_index: 1,
        job_id: 'cq-live',
        thought_id: 'ct-root',
        start_at: iso(-30),
        end_at: iso(0),
        duration_sec: 30,
        is_live: true,
        is_projected: false,
        is_milestone: false,
        is_critical: true,
        duration_source: 'running',
        tokens_in: 10,
        tokens_out: 20,
        has_diff: false,
        depends_on_job_id: 'cq-1',
        archived: false,
      },
      {
        id: 'planned:ct-t3',
        lane_id: 'ct-t1',
        title: 'Planned Future',
        kind: 'build',
        status: 'planned',
        run_id: 'planned',
        step_index: 2,
        start_at: iso(30),
        end_at: iso(150),
        duration_sec: 120,
        is_live: false,
        is_projected: true,
        is_milestone: false,
        is_critical: false,
        duration_source: 'median',
        tokens_in: 0,
        tokens_out: 0,
        has_diff: false,
        archived: false,
      },
    ],
    milestones: [
      {
        id: 'm-1',
        thought_id: 'ct-root',
        lane_id: 'ct-root',
        kind: 'thought_created',
        title: 'Root created',
        start_at: iso(-600),
        end_at: iso(-600),
      },
    ],
    dependencies: [
      { from_bar_id: 'cq-1', to_bar_id: 'cq-live', kind: 'depends_on', is_critical: true },
    ],
    runs: [
      {
        run_id: 'cqr-0',
        label: 'cqr-0',
        status: 'done',
        step_count: 1,
        done_count: 1,
        failed_count: 0,
        running_count: 0,
        queued_count: 0,
        planned_count: 0,
        start_at: iso(-500),
        end_at: iso(-440),
        tokens_in: 0,
        tokens_out: 0,
      },
      {
        run_id: 'cqr-1',
        label: 'cqr-1',
        status: 'running',
        step_count: 2,
        done_count: 1,
        failed_count: 0,
        running_count: 1,
        queued_count: 0,
        planned_count: 0,
        start_at: iso(-300),
        end_at: iso(0),
        tokens_in: 110,
        tokens_out: 70,
      },
      {
        run_id: 'planned',
        label: 'Planned (not yet queued)',
        status: 'planned',
        step_count: 1,
        done_count: 0,
        failed_count: 0,
        running_count: 0,
        queued_count: 0,
        planned_count: 1,
        start_at: iso(30),
        end_at: iso(150),
        tokens_in: 0,
        tokens_out: 0,
      },
    ],
    estimated_build_sec: 120,
    estimated_verify_sec: 30,
    ahead_in_queue_count: 0,
    ahead_estimated_sec: 0,
    critical_path_sec: 150,
    projected_finish_at: iso(150),
    has_dependency_cycle: false,
    generated_at: iso(0),
  };
}

describe('gantt-model', () => {
  it('expands live running bar endMs with nowMs without shrinking', () => {
    const snap = makeSnap();
    const liveBar = (snap.bars ?? []).find((b) => b.id === 'cq-live');
    expect(liveBar).toBeDefined();
    if (liveBar === undefined) {
      return;
    }
    const futureNow = Date.parse(liveBar.start_at) + 75_000;
    const bounds = projectBarTimeBounds(liveBar, futureNow);
    expect(bounds.endMs - bounds.startMs).toBe(75_000);
  });

  it('builds task lanes and respects archived/planned/milestone filters', () => {
    const snap = makeSnap();
    const allLanes = buildGanttLanes(snap, 'task', {
      showArchived: true,
      showPlanned: true,
      showMilestones: true,
    });
    expect(allLanes.map((l) => l.id)).toEqual(['ct-root', 'ct-t1', 'ct-t2']);
    expect(allLanes[1]?.bars.map((b) => b.id)).toEqual(['cq-1', 'cq-live', 'planned:ct-t3']);

    const activeOnly = buildGanttLanes(snap, 'task', {
      showArchived: false,
      showPlanned: false,
      showMilestones: false,
    });
    expect(activeOnly.map((l) => l.id)).toEqual(['ct-root', 'ct-t1']);
    expect(activeOnly[0]?.milestones).toEqual([]);
    expect(activeOnly[1]?.bars.some((b) => b.status === 'planned')).toBe(false);
  });

  it('groups chronologically in run mode with optional lifecycle lane', () => {
    const snap = makeSnap();
    const runLanes = buildGanttLanes(snap, 'run', {
      showArchived: true,
      showPlanned: true,
      showMilestones: true,
    });
    expect(runLanes[0]?.id).toBe('__milestones__');
    expect(runLanes.slice(1).map((l) => l.id)).toEqual(['cqr-0', 'cqr-1', 'planned']);
  });

  it('computes non-overlapping ticks and SVG dependency connectors', () => {
    const snap = makeSnap();
    const now = Date.UTC(2026, 10, 24, 12, 0, 0);
    const win = computeTimeWindow({
      bars: snap.bars,
      milestones: snap.milestones,
      nowMs: now,
      preset: 'fit',
      zoomFactor: 1,
    });
    expect(win.spanMs).toBeGreaterThanOrEqual(15_000);

    const ticks = buildTimeTicks(win.startMs, win.endMs, 900);
    expect(ticks.length).toBeGreaterThan(2);
    for (let i = 1; i < ticks.length; i++) {
      const cur = ticks[i];
      const prev = ticks[i - 1];
      if (cur !== undefined && prev !== undefined) {
        expect(cur.x).toBeGreaterThan(prev.x + 40);
      }
    }

    const lanes = buildGanttLanes(snap, 'task', {
      showArchived: true,
      showPlanned: true,
      showMilestones: true,
    });
    const paths = buildDependencyPaths({
      lanes,
      deps: snap.dependencies,
      window: win,
      nowMs: now,
      widthPx: 900,
      rowHeightPx: 48,
    });
    expect(paths.length).toBe(1);
    expect(paths[0]?.isCritical).toBe(true);
    expect(paths[0]?.path.startsWith('M ')).toBe(true);
  });

  it('formats durations crisply', () => {
    expect(formatDurationHuman(0)).toBe('0s');
    expect(formatDurationHuman(45)).toBe('45s');
    expect(formatDurationHuman(125)).toBe('2m 05s');
    expect(formatDurationHuman(3665)).toBe('1h 01m');
  });

  it('prevents distant creation milestones from stretching fit window', () => {
    const snap = makeSnap();
    const base = Date.UTC(2026, 10, 24, 12, 0, 0);
    const ancientIso = new Date(base - 8 * 3600 * 1000).toISOString();
    const win = computeTimeWindow({
      bars: snap.bars,
      milestones: [
        ...(snap.milestones ?? []),
        {
          id: 'm-ancient',
          thought_id: 'ct-t1',
          lane_id: 'ct-t1',
          kind: 'thought_created',
          title: 'Created long ago',
          start_at: ancientIso,
          end_at: ancientIso,
        },
      ],
      nowMs: base,
      preset: 'fit',
      zoomFactor: 1,
    });
    expect(win.spanMs).toBeLessThan(3_600_000);
  });

  it('drops non-root lanes with only passive creation dots when bars exist', () => {
    const base = Date.UTC(2026, 10, 24, 12, 0, 0);
    const iso = (sec: number): string => new Date(base + sec * 1000).toISOString();
    const snap = makeSnap();
    const withNote: FeatureGanttSnapshot = {
      ...snap,
      nodes: [
        ...(snap.nodes ?? []),
        {
          id: 'ct-note',
          parent_id: 'ct-root',
          kind: 'note',
          title: 'Brainstorm Note',
          archived: false,
          depth: 1,
        },
      ],
      milestones: [
        ...(snap.milestones ?? []),
        {
          id: 'm-note',
          thought_id: 'ct-note',
          lane_id: 'ct-note',
          kind: 'thought_created',
          title: 'Created note',
          start_at: iso(-1000),
          end_at: iso(-1000),
        },
      ],
    };
    const lanes = buildGanttLanes(withNote, 'task', {
      showArchived: true,
      showPlanned: true,
      showMilestones: true,
    });
    expect(lanes.some((l) => l.id === 'ct-note')).toBe(false);
  });

  it('summarizes whats done when for lanes and summary strip', () => {
    const snap = makeSnap();
    const now = Date.UTC(2026, 10, 24, 12, 0, 0);
    const lanes = buildGanttLanes(snap, 'task', {
      showArchived: true,
      showPlanned: true,
      showMilestones: true,
    });
    const t1 = lanes.find((l) => l.id === 'ct-t1');
    const t2 = lanes.find((l) => l.id === 'ct-t2');
    expect(t1).toBeDefined();
    expect(t2).toBeDefined();
    if (t1 !== undefined) {
      const s1 = summarizeLaneStatus(t1, now);
      expect(s1.badge).toBe('Running');
      expect(s1.progressLabel).toBe('1/3');
    }
    if (t2 !== undefined) {
      const s2 = summarizeLaneStatus(t2, now);
      expect(s2.badge).toBe('Done');
      expect(s2.whenLabel).toContain('1m');
    }
    const stats = computeGanttStats({
      bars: snap.bars ?? [],
      runCount: 2,
      nowMs: now,
    });
    expect(stats.done).toBe(2);
    expect(stats.total).toBe(4);
    expect(stats.lastDoneLabel).toContain('Build Task 1');
    expect(stats.startedAtLabel).not.toBe('');
  });
});
