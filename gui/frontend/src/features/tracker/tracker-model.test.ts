import { describe, expect, test } from 'bun:test';
import type { CanvasQueueJob } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import {
  buildReorderPayload,
  getBlockedDownstreamJobs,
  getJobDependencies,
  getJobDependents,
  groupSequentialRuns,
  isJobSuperseded,
  isSequentialQueueJob,
  resolveJobDependencyState,
} from './tracker-model';

function makeJob(overrides: Partial<CanvasQueueJob>): CanvasQueueJob {
  return {
    id: 'cq-1',
    board_id: 'cb-1',
    repo_path: '/repo',
    thought_id: null,
    issue_id: null,
    title: 'Job',
    kind: 'build',
    lane: 'sequential',
    provider: 'opencode',
    model: 'mock',
    status: 'queued',
    position: 0,
    log_text: '',
    diff_text: '',
    tokens_in: 0,
    tokens_out: 0,
    error_text: '',
    started_at: null,
    finished_at: null,
    created_at: '2026-11-24T10:00:00Z',
    updated_at: '2026-11-24T10:00:00Z',
    step_index: 0,
    wave: 0,
    ...overrides,
  };
}

describe('tracker-model', () => {
  test('classifies sequential vs parallel lanes canonically by kind', () => {
    expect(isSequentialQueueJob({ kind: 'build', lane: 'sequential' })).toBe(true);
    expect(isSequentialQueueJob({ kind: 'verify', lane: 'sequential' })).toBe(true);
    expect(isSequentialQueueJob({ kind: 'discuss', lane: 'sequential' })).toBe(false);
    expect(isSequentialQueueJob({ kind: 'thread', lane: 'parallel' })).toBe(false);
    expect(isSequentialQueueJob({ kind: 'improve', lane: 'parallel' })).toBe(false);
    expect(isSequentialQueueJob({ kind: 'drop-triage', lane: 'parallel' })).toBe(false);
  });

  test('resolves multi-parent DAG dependencies, waiting blockers, and dependents', () => {
    const jA = makeJob({ id: 'cq-a', title: 'Task A', status: 'done' });
    const jB = makeJob({ id: 'cq-b', title: 'Task B', status: 'running' });
    const jC = makeJob({
      id: 'cq-c',
      title: 'Task C',
      status: 'queued',
      depends_on_job_id: 'cq-a',
      depends_on_job_ids: ['cq-a', 'cq-b'],
    });
    const byId = new Map([jA, jB, jC].map((j) => [j.id, j] as const));

    expect(getJobDependencies(jC)).toEqual(['cq-a', 'cq-b']);
    const state = resolveJobDependencyState(jC, byId);
    expect(state.blockers.map((j) => j.id)).toEqual(['cq-a', 'cq-b']);
    expect(state.waitingOn.map((j) => j.id)).toEqual(['cq-b']);
    expect(state.isBlockedFailure).toBe(false);
    expect(getJobDependents('cq-a', [jA, jB, jC]).map((j) => j.id)).toEqual(['cq-c']);
  });

  test('groups run batches separately from standalone queue and orders by wave/position', () => {
    const jobs = [
      makeJob({ id: 's2', title: 'Standalone 2', position: 2, run_id: '' }),
      makeJob({ id: 's1', title: 'Standalone 1', position: 1, run_id: '' }),
      makeJob({
        id: 'r2',
        title: 'Run Verify',
        kind: 'verify',
        run_id: 'cqr-1',
        wave: 1,
        step_index: 1,
        position: 3,
      }),
      makeJob({
        id: 'r1',
        title: 'Run Build',
        kind: 'build',
        run_id: 'cqr-1',
        wave: 0,
        step_index: 0,
        position: 4,
      }),
      makeJob({
        id: 'p1',
        title: 'Parallel Discuss',
        kind: 'discuss',
        lane: 'parallel',
        position: 5,
      }),
    ];

    const grouped = groupSequentialRuns(jobs, 'all');
    expect(grouped.runs.length).toBe(1);
    expect(grouped.runs[0]?.jobs.map((j) => j.id)).toEqual(['r1', 'r2']);
    expect(grouped.standalone.map((j) => j.id)).toEqual(['s1', 's2']);
  });

  test('validates reorder against queued DAG dependencies', () => {
    const q1 = makeJob({ id: 'q1', title: 'First', status: 'queued', position: 0 });
    const q2 = makeJob({
      id: 'q2',
      title: 'Second',
      status: 'queued',
      position: 1,
      depends_on_job_ids: ['q1'],
    });
    const q3 = makeJob({ id: 'q3', title: 'Third', status: 'queued', position: 2 });
    const list = [q1, q2, q3];
    const byId = new Map(list.map((j) => [j.id, j] as const));

    const bad = buildReorderPayload('q2', 0, list, byId);
    expect(bad.ok).toBe(false);

    const good = buildReorderPayload('q3', 0, list, byId);
    expect(good.ok).toBe(true);
    if (good.ok) {
      expect(good.orderedIds).toEqual(['q3', 'q1', 'q2']);
    }
  });

  test('detects superseded cancelled/failed runs and collects blocked downstream jobs', () => {
    const jDone = makeJob({
      id: 'j1',
      run_id: 'cqr-1',
      thought_id: 'ct-1',
      title: 'Step 1',
      status: 'done',
      position: 0,
    });
    const jCancel = makeJob({
      id: 'j2',
      run_id: 'cqr-1',
      thought_id: 'ct-2',
      title: 'Step 2',
      status: 'cancelled',
      position: 1,
    });
    const jVerify = makeJob({
      id: 'j3',
      run_id: 'cqr-1',
      thought_id: 'ct-root',
      kind: 'verify',
      title: 'Verify',
      status: 'cancelled',
      blocked_by_job_id: 'j2',
      depends_on_job_id: 'j2',
      depends_on_job_ids: ['j2'],
      position: 2,
    });

    expect(getBlockedDownstreamJobs('j2', [jDone, jCancel, jVerify]).map((j) => j.id)).toEqual([
      'j3',
    ]);
    const beforeRetry = groupSequentialRuns([jDone, jCancel, jVerify], 'all');
    expect(beforeRetry.runs[0]?.superseded).toBe(false);
    expect(beforeRetry.runs[0]?.hasRetryable).toBe(true);

    const retry2 = makeJob({
      id: 'j4',
      run_id: 'cqr-2',
      thought_id: 'ct-2',
      title: 'Step 2',
      status: 'queued',
      position: 3,
      created_at: '2026-11-24T10:01:00Z',
    });
    const retry3 = makeJob({
      id: 'j5',
      run_id: 'cqr-2',
      thought_id: 'ct-root',
      kind: 'verify',
      title: 'Verify',
      status: 'queued',
      depends_on_job_id: 'j4',
      depends_on_job_ids: ['j4'],
      position: 4,
      created_at: '2026-11-24T10:01:00Z',
    });

    expect(isJobSuperseded(jCancel, [jDone, jCancel, jVerify, retry2, retry3])).toBe(true);
    const afterRetry = groupSequentialRuns([jDone, jCancel, jVerify, retry2, retry3], 'all');
    const oldRun = afterRetry.runs.find((r) => r.runId === 'cqr-1');
    expect(oldRun?.superseded).toBe(true);
    expect(oldRun?.hasRetryable).toBe(false);
  });
});
