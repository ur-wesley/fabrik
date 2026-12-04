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

  test('tracks runningByRepo across boards without leaking to active tab', async () => {
    await createRoot(async (dispose) => {
      const store = createIsolatedQueueStore({
        loadJobs: async () => [],
        loadBoardState: async () => ({ paused: false }),
      });
      await store.actions.refresh('cb-alpha', 'C:\\Arbeit\\Alpha');

      // Event for another board (cb-beta) does not match cb-alpha, yet tracks beta's running count.
      const matched = store.actions.handleQueueUpdatedEvent(
        {
          board_id: 'cb-beta',
          repo_path: 'C:\\Arbeit\\Beta',
          job_id: 'cq-beta-1',
          event: 'running',
          status: 'running',
        },
        'cb-alpha',
      );
      expect(matched).toBe(false);
      expect(store.state.runningByRepo()).toEqual({ 'c:\\arbeit\\beta': 1 });

      // Switching away / clearing active board keeps background runningByRepo intact.
      await store.actions.refresh('');
      expect(store.state.runningByRepo()).toEqual({ 'c:\\arbeit\\beta': 1 });

      // Terminal event on cb-beta clears its running count.
      store.actions.handleQueueUpdatedEvent(
        {
          board_id: 'cb-beta',
          repo_path: 'C:\\Arbeit\\Beta',
          job_id: 'cq-beta-1',
          event: 'done',
          status: 'done',
        },
        null,
      );
      expect(store.state.runningByRepo()).toEqual({});
      dispose();
    });
  });

  test('caps liveStreams at 500 events per job and defers terminal eviction to refresh', () => {
    createRoot((dispose) => {
      const store = createIsolatedQueueStore();
      store.actions.setBoardId('cb-1');

      for (let i = 0; i < 560; i += 1) {
        store.actions.handleQueueStreamEvent(
          {
            board_id: 'cb-1',
            job_id: 'cq-cap',
            index: i,
            phase: 'build',
            event: { kind: 'tool_start', tool: 'read', title: `step-${i}` },
          },
          'cb-1',
        );
      }

      const stream = store.state.liveStreams()['cq-cap'];
      expect(stream).toBeDefined();
      expect(stream?.length).toBe(500);
      expect(stream?.[0]?.id).toBe('cq-cap-stream-60');
      expect(stream?.[499]?.id).toBe('cq-cap-stream-559');

      store.actions.handleQueueUpdatedEvent(
        {
          board_id: 'cb-1',
          job_id: 'cq-cap',
          event: 'diff',
          message: '+added line',
        },
        'cb-1',
      );
      expect(store.state.liveDiffs()['cq-cap']).toBe('+added line');
      expect(store.state.livePhases()['cq-cap']).toBe('build');

      store.actions.handleQueueUpdatedEvent(
        {
          board_id: 'cb-1',
          job_id: 'cq-cap',
          event: 'done',
          status: 'done',
        },
        'cb-1',
      );
      // No persisted job yet: the live buffer survives so the console never
      // flashes empty while SQLite catches up.
      expect(store.state.liveStreams()['cq-cap']?.length).toBe(500);
      expect(store.state.liveDiffs()['cq-cap']).toBe('+added line');
      expect(store.state.livePhases()['cq-cap']).toBeUndefined();
      dispose();
    });
  });

  test('terminal failure event patches status and error reason immediately', () => {
    createRoot((dispose) => {
      const store = createIsolatedQueueStore();
      store.actions.setBoardId('cb-1');
      store.actions.setJobs([
        makeJob({ id: 'cq-fail', status: 'running' }),
        makeJob({ id: 'cq-other', status: 'running' }),
      ]);

      store.actions.handleQueueUpdatedEvent(
        {
          board_id: 'cb-1',
          job_id: 'cq-fail',
          event: 'failed',
          status: 'failed',
          message: 'build failed: exit 1',
          blocked_by_job_id: 'cq-upstream',
        },
        'cb-1',
      );

      const failed = store.state.jobs().find((job) => job.id === 'cq-fail');
      expect(failed?.status).toBe('failed');
      expect(failed?.error_text).toBe('build failed: exit 1');
      expect(failed?.blocked_by_job_id).toBe('cq-upstream');
      expect(store.state.jobs().find((job) => job.id === 'cq-other')?.status).toBe('running');
      dispose();
    });
  });

  test('does not overwrite an existing error_text from a terminal event', () => {
    createRoot((dispose) => {
      const store = createIsolatedQueueStore();
      store.actions.setBoardId('cb-1');
      store.actions.setJobs([
        makeJob({ id: 'cq-fail', status: 'running', error_text: 'original failure' }),
      ]);

      store.actions.handleQueueUpdatedEvent(
        {
          board_id: 'cb-1',
          job_id: 'cq-fail',
          event: 'failed',
          status: 'failed',
          message: 'late duplicate message',
        },
        'cb-1',
      );

      expect(store.state.jobs()[0]?.error_text).toBe('original failure');
      dispose();
    });
  });

  test('refresh clears live streams and diffs for terminal jobs once persisted jobs arrive', async () => {
    await createRoot(async (dispose) => {
      const store = createIsolatedQueueStore({
        loadJobs: async () => [
          makeJob({ id: 'cq-done', status: 'done', log_text: 'persisted log' }),
          makeJob({ id: 'cq-running', status: 'running' }),
        ],
        loadBoardState: async () => ({ paused: false }),
      });
      store.actions.setBoardId('cb-1');
      store.actions.setJobs([
        makeJob({ id: 'cq-done', status: 'running' }),
        makeJob({ id: 'cq-running', status: 'running' }),
      ]);
      for (const jobId of ['cq-done', 'cq-running']) {
        store.actions.handleQueueStreamEvent(
          {
            board_id: 'cb-1',
            job_id: jobId,
            index: 0,
            phase: 'build',
            event: { kind: 'text', reply: `live ${jobId}` },
          },
          'cb-1',
        );
        store.actions.handleQueueUpdatedEvent(
          { board_id: 'cb-1', job_id: jobId, event: 'diff', message: `+${jobId}` },
          'cb-1',
        );
      }

      await store.actions.refresh('cb-1');

      expect(store.state.liveStreams()['cq-done']).toBeUndefined();
      expect(store.state.liveDiffs()['cq-done']).toBeUndefined();
      expect(store.state.liveStreams()['cq-running']?.length).toBe(1);
      expect(store.state.liveDiffs()['cq-running']).toBe('+cq-running');
      dispose();
    });
  });
});
