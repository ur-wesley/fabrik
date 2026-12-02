import { Events } from '@wailsio/runtime';
import { afterEach, beforeEach, describe, expect, spyOn, test } from 'bun:test';
import { createRoot } from 'solid-js';
import type { CanvasQueueJob } from '../../bindings/github.com/ur-wesley/fabrik/gui/models';
import { CANVAS_EVENT_QUEUE_UPDATED } from '../types/canvas';
import { bindQueueCanvasListeners } from './queue-store-listeners';
import { createIsolatedQueueStore } from './queue-store';

type Handler = (payload: { data?: unknown }) => void;

const handlers = new Map<string, Handler>();
let onSpy: { mockRestore(): void } | undefined;

function job(id: string, boardId: string): CanvasQueueJob {
  return {
    id,
    board_id: boardId,
    repo_path: '/repo/a',
    thought_id: null,
    issue_id: null,
    title: `Job ${id}`,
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
    created_at: '2026-12-01T10:00:00Z',
    updated_at: '2026-12-01T10:00:00Z',
    step_index: 0,
    wave: 0,
  } as CanvasQueueJob;
}

async function settle(): Promise<void> {
  await new Promise((resolve) => setTimeout(resolve, 120));
}

beforeEach(() => {
  handlers.clear();
  onSpy = spyOn(Events, 'On').mockImplementation((name: string, cb: unknown) => {
    handlers.set(name, cb as Handler);
    return () => undefined;
  });
});

afterEach(() => {
  onSpy?.mockRestore();
});

describe('queue board refresh for jobs started elsewhere', () => {
  test('a job queued by another window appears for the board this window shows', async () => {
    // The host engine created the job; this window only learns of it through the queue event.
    let remoteJobs: CanvasQueueJob[] = [];
    const store = createRoot(() =>
      createIsolatedQueueStore({
        loadJobs: async () => remoteJobs,
        loadBoardState: async () => ({ paused: false }),
      }),
    );
    await store.actions.refresh('cb-1', '/repo/a');
    expect(store.state.jobs()).toHaveLength(0);

    bindQueueCanvasListeners(store, { getActiveBoardId: () => 'cb-1' });
    remoteJobs = [job('cq-remote', 'cb-1')];
    handlers.get(CANVAS_EVENT_QUEUE_UPDATED)?.({
      data: {
        board_id: 'cb-1',
        job_id: 'cq-remote',
        repo_path: '/repo/a',
        event: 'queued',
        status: 'queued',
        title: 'Job cq-remote',
      },
    });
    await settle();

    expect(store.state.jobs().map((j) => j.id)).toEqual(['cq-remote']);
  });

  test('a job queued on another board does not refresh this board', async () => {
    let loads = 0;
    const store = createRoot(() =>
      createIsolatedQueueStore({
        loadJobs: async () => {
          loads += 1;
          return [];
        },
        loadBoardState: async () => ({ paused: false }),
      }),
    );
    await store.actions.refresh('cb-1', '/repo/a');
    const before = loads;
    bindQueueCanvasListeners(store, { getActiveBoardId: () => 'cb-1' });
    handlers.get(CANVAS_EVENT_QUEUE_UPDATED)?.({
      data: { board_id: 'cb-2', job_id: 'cq-other', event: 'queued', status: 'queued' },
    });
    await settle();
    expect(loads).toBe(before);
  });
});
