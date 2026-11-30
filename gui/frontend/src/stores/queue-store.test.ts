import { describe, expect, test } from 'bun:test';
import { createRoot } from 'solid-js';
import type { CanvasQueueJob } from '../../bindings/github.com/ur-wesley/fabrik/gui/models';
import { createIsolatedQueueStore } from './queue-store';

function makeJob(overrides: Partial<CanvasQueueJob>): CanvasQueueJob {
  return {
    id: 'cq-1',
    board_id: 'cb-1',
    repo_path: '/repo',
    thought_id: null,
    issue_id: null,
    title: 'Test Job',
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

describe('queue-store hardening', () => {
  test('filters queue updated and stream events strictly by active board_id', () => {
    createRoot((dispose) => {
      const store = createIsolatedQueueStore();
      store.actions.setBoardId('cb-1');

      // Event for another board must be ignored.
      const ignoredUpdate = store.actions.handleQueueUpdatedEvent(
        { board_id: 'cb-2', job_id: 'cq-other', event: 'diff', message: 'diff-other' },
        'cb-1',
      );
      expect(ignoredUpdate).toBe(false);
      expect(store.state.liveDiffs()['cq-other']).toBeUndefined();

      const ignoredStream = store.actions.handleQueueStreamEvent(
        {
          board_id: 'cb-2',
          job_id: 'cq-other',
          index: 0,
          phase: 'tool',
          event: { kind: 'text', reply: 'foreign' },
        },
        'cb-1',
      );
      expect(ignoredStream).toBe(false);
      expect(store.state.liveStreams()['cq-other']).toBeUndefined();

      // Early stream event on active board buffers even before refresh() adds the job.
      const acceptedStream = store.actions.handleQueueStreamEvent(
        {
          board_id: 'cb-1',
          job_id: 'cq-early',
          index: 0,
          phase: 'thinking',
          tokens_in: 120,
          tokens_out: 45,
          event: { kind: 'text', reply: 'hello' },
        },
        'cb-1',
      );
      expect(acceptedStream).toBe(true);
      expect(store.state.livePhases()['cq-early']).toBe('thinking');
      expect(store.state.liveTokens()['cq-early']).toEqual({ in: 120, out: 45 });
      expect(store.state.liveStreams()['cq-early']?.length).toBe(1);

      // Board state paused event updates paused signal.
      store.actions.handleQueueUpdatedEvent(
        { board_id: 'cb-1', event: 'board_state', paused: true },
        'cb-1',
      );
      expect(store.state.paused()).toBe(true);
      dispose();
    });
  });

  test('sequence-guarded refresh discards stale out-of-order responses', async () => {
    let resolveFirst!: (jobs: readonly CanvasQueueJob[]) => void;
    let resolveSecond!: (jobs: readonly CanvasQueueJob[]) => void;
    let callCount = 0;

    await createRoot(async (dispose) => {
      const store = createIsolatedQueueStore({
        loadJobs: () => {
          callCount += 1;
          if (callCount === 1) {
            return new Promise((r) => {
              resolveFirst = r;
            });
          }
          return new Promise((r) => {
            resolveSecond = r;
          });
        },
        loadBoardState: async () => ({ paused: false }),
      });

      const p1 = store.actions.refresh('cb-1');
      const p2 = store.actions.refresh('cb-1');

      resolveSecond([makeJob({ id: 'cq-fresh', title: 'Fresh' })]);
      await p2;
      expect(store.state.jobs().map((j) => j.id)).toEqual(['cq-fresh']);

      resolveFirst([makeJob({ id: 'cq-stale', title: 'Stale' })]);
      await p1;
      expect(store.state.jobs().map((j) => j.id)).toEqual(['cq-fresh']);
      dispose();
    });
  });

  test('tracks multiple concurrent sequential and parallel running workers', () => {
    createRoot((dispose) => {
      const store = createIsolatedQueueStore();
      store.actions.setJobs([
        makeJob({ id: 's1', kind: 'build', lane: 'sequential', status: 'running' }),
        makeJob({ id: 'p1', kind: 'discuss', lane: 'parallel', status: 'running' }),
        makeJob({ id: 'p2', kind: 'improve', lane: 'parallel', status: 'queued' }),
      ]);
      expect(store.state.runningJobs().length).toBe(2);
      expect(store.state.runningSequential().map((j) => j.id)).toEqual(['s1']);
      expect(store.state.runningParallel().map((j) => j.id)).toEqual(['p1']);
      dispose();
    });
  });
});
