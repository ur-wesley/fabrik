import { describe, expect, test } from 'bun:test';
import { createRoot } from 'solid-js';
import type {
  CanvasDropItem,
  CanvasQueueJob,
  CanvasThought,
} from '../../bindings/github.com/ur-wesley/fabrik/gui/models';
import { createDropStore } from './drop-store';
import { createGraphStore } from './graph-store';
import { createIsolatedQueueStore } from './queue-store';

function makeDrop(id: string, body: string): CanvasDropItem {
  return {
    id,
    project_id: 'proj-1',
    body,
    kind: 'idea',
    source: 'manual',
    tags_json: '[]',
    status: 'unsorted',
    created_at: '2026-11-24T10:00:00Z',
    updated_at: '2026-11-24T10:00:00Z',
  };
}

function makeThought(id: string, boardID: string): CanvasThought {
  return {
    id,
    board_id: boardID,
    title: id,
    body: '',
    kind: 'idea',
    branch_id: '',
    issue_id: null,
    file_refs_json: '[]',
    meta_json: '{}',
    created_at: '2026-11-24T10:00:00Z',
    updated_at: '2026-11-24T10:00:00Z',
  };
}

function makeGraphSnapshot(id: string, boardID: string) {
  return {
    thoughts: [makeThought(id, boardID)],
    branches: [],
    edges: [],
    positions: [],
    outcomes: [],
  };
}

function makeQueueJob(id: string): CanvasQueueJob {
  return {
    id,
    board_id: 'cb-1',
    repo_path: '/repo',
    thought_id: null,
    issue_id: null,
    title: id,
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
  };
}

describe('Wave 4 store decision-machine hardening', () => {
  test('drop-store drops stale project refresh responses on rapid switch', async () => {
    let resolveFirst!: (items: readonly CanvasDropItem[]) => void;
    let resolveSecond!: (items: readonly CanvasDropItem[]) => void;
    let call = 0;

    const store = createDropStore(false, {
      loadByProject: () => {
        call += 1;
        return new Promise((resolve) => {
          if (call === 1) {
            resolveFirst = resolve;
          } else {
            resolveSecond = resolve;
          }
        });
      },
    });

    const p1 = store.actions.refresh('proj-a');
    const p2 = store.actions.refresh('proj-b');

    resolveSecond([makeDrop('d-fresh', 'Fresh item')]);
    await p2;
    expect(store.state.items().map((i) => i.id)).toEqual(['d-fresh']);

    resolveFirst([makeDrop('d-stale', 'Stale item')]);
    await p1;
    expect(store.state.items().map((i) => i.id)).toEqual(['d-fresh']);
  });

  test('graph-store drops stale board loads on rapid switch', async () => {
    let resolveFirst!: () => void;
    let resolveSecond!: () => void;
    let call = 0;

    const store = createGraphStore({
      loadBoard: (boardID) => {
        call += 1;
        return new Promise((resolve) => {
          if (call === 1) {
            resolveFirst = () => resolve(makeGraphSnapshot('t-stale', boardID));
          } else {
            resolveSecond = () => resolve(makeGraphSnapshot('t-fresh', boardID));
          }
        });
      },
    });

    const p1 = store.actions.refresh('board-1');
    const p2 = store.actions.refresh('board-2');

    resolveSecond();
    await p2;
    expect(store.state.thoughts().map((t) => t.id)).toEqual(['t-fresh']);

    resolveFirst();
    await p1;
    expect(store.state.thoughts().map((t) => t.id)).toEqual(['t-fresh']);
  });

  test('queue-store scheduleRefresh coalesces rapid updates within debounce window', async () => {
    const calls: string[] = [];

    await createRoot(async (dispose) => {
      const store = createIsolatedQueueStore({
        loadJobs: async (boardID) => {
          calls.push(boardID);
          return [makeQueueJob(`job-${calls.length}`)];
        },
        loadBoardState: async () => ({ paused: false }),
      });

      store.actions.scheduleRefresh('cb-1');
      store.actions.scheduleRefresh('cb-1');
      store.actions.scheduleRefresh('cb-1');

      await new Promise((r) => setTimeout(r, 90));
      expect(calls).toEqual(['cb-1']);
      expect(store.state.jobs().map((j) => j.id)).toEqual(['job-1']);
      dispose();
    });
  });
});
