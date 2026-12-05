import { Events } from '@wailsio/runtime';
import { afterEach, beforeEach, describe, expect, spyOn, test } from 'bun:test';
import { okAsync } from '@ur-wesley/ts-prelude/result';
import type { CanvasWorkflowRun } from '../../bindings/github.com/ur-wesley/fabrik/cli/canvasapi/models';
import { api } from '../lib/api';
import {
  activeFlowCountForRepo,
  hydrateActiveFlowRuns,
  mountRefCountedFlowEvents,
  resetActiveRunsForTest,
  upsertActiveRun,
} from './flow-store-active-runs';

const REPO = '/repo/a';

type Handler = (payload: { data?: unknown }) => void;

const handlers = new Map<string, Handler>();
let onSpy: { mockRestore(): void } | undefined;
let release: (() => void) | undefined;
let snapshot: CanvasWorkflowRun[] = [];
let snapshotSpy: ReturnType<typeof spyOn<typeof api, 'canvasListActiveWorkflowRuns'>> | undefined;

function fire(name: string, data: unknown): void {
  const h = handlers.get(name);
  if (h === undefined) {
    throw new Error(`no subscription for ${name}`);
  }
  h({ data });
}

function run(id: string, status: string, repoPath = REPO): CanvasWorkflowRun {
  return {
    id,
    workflow_id: 'wf-1',
    repo_path: repoPath,
    status,
    trigger_kind: 'manual',
    trigger_ref: '',
    current_node_id: '',
    context_json: '{}',
    inputs_json: '{}',
    trigger_payload_json: '{}',
    tokens_in: 0,
    tokens_out: 0,
    created_at: '2026-12-01T10:00:00Z',
    updated_at: '2026-12-01T10:00:00Z',
  } as CanvasWorkflowRun;
}

function stepEvent(runId: string, repoPath: string | undefined, status = 'running') {
  return {
    run_id: runId,
    node_id: 'n1',
    node_kind: 'agent',
    title: 'Step',
    status,
    ...(repoPath === undefined ? {} : { repo_path: repoPath }),
  };
}

async function flush(): Promise<void> {
  await new Promise((resolve) => setTimeout(resolve, 0));
}

function mountHandlers(): void {
  release = mountRefCountedFlowEvents({
    onStep: () => undefined,
    onUpdated: () => undefined,
  });
}

beforeEach(() => {
  handlers.clear();
  resetActiveRunsForTest();
  snapshot = [];
  onSpy = spyOn(Events, 'On').mockImplementation((name: string, cb: unknown) => {
    handlers.set(name, cb as Handler);
    return () => {
      handlers.delete(name);
    };
  });
  snapshotSpy = spyOn(api, 'canvasListActiveWorkflowRuns').mockImplementation(() =>
    okAsync(snapshot),
  );
});

afterEach(() => {
  release?.();
  release = undefined;
  onSpy?.mockRestore();
  snapshotSpy?.mockRestore();
  resetActiveRunsForTest();
});

describe('flow active runs: events from runs started elsewhere', () => {
  test('a step event for a run this window never saw counts as active', () => {
    mountHandlers();
    fire('canvas-workflow-step-stream', stepEvent('wr-1', REPO));
    expect(activeFlowCountForRepo(REPO)).toBe(1);
  });

  test('a queued run announced by an updated event counts as active', () => {
    mountHandlers();
    fire('canvas-workflow-updated', { id: 'wr-2', status: 'queued', repo_path: REPO });
    expect(activeFlowCountForRepo(REPO)).toBe(1);
  });

  test('a step event without a repo path asks the engine for the active runs', async () => {
    mountHandlers();
    await flush();
    const before = snapshotSpy?.mock.calls.length ?? 0;
    snapshot = [run('wr-3', 'running')];
    fire('canvas-workflow-step-stream', stepEvent('wr-3', undefined));
    await flush();
    expect(snapshotSpy?.mock.calls.length ?? 0).toBeGreaterThan(before);
  });

  test('a terminal update removes the run', () => {
    mountHandlers();
    fire('canvas-workflow-step-stream', stepEvent('wr-4', REPO));
    fire('canvas-workflow-updated', { id: 'wr-4', status: 'passed', repo_path: REPO });
    expect(activeFlowCountForRepo(REPO)).toBe(0);
  });
});

describe('flow active runs: hydrate and resync', () => {
  test('mounting hydrates the runs this window missed', async () => {
    snapshot = [run('wr-5', 'running'), run('wr-6', 'waiting_human')];
    mountHandlers();
    await flush();
    expect(activeFlowCountForRepo(REPO)).toBe(2);
  });

  test('env:resync hydrates again', async () => {
    mountHandlers();
    await flush();
    expect(activeFlowCountForRepo(REPO)).toBe(0);
    snapshot = [run('wr-7', 'running')];
    fire('env:resync', undefined);
    await flush();
    expect(activeFlowCountForRepo(REPO)).toBe(1);
  });

  test('a run absent from a later snapshot is reconciled to ended', async () => {
    mountHandlers();
    fire('canvas-workflow-step-stream', stepEvent('wr-8', REPO));
    expect(activeFlowCountForRepo(REPO)).toBe(1);
    snapshot = [];
    fire('env:resync', undefined);
    await flush();
    expect(activeFlowCountForRepo(REPO)).toBe(0);
  });

  test('a run learned while the snapshot was in flight is kept', async () => {
    let resolveSnapshot: ((v: unknown) => void) | undefined;
    snapshotSpy?.mockRestore();
    snapshotSpy = spyOn(api, 'canvasListActiveWorkflowRuns').mockImplementation(
      () =>
        new Promise((resolve) => {
          resolveSnapshot = resolve;
        }) as never,
    );
    mountHandlers();
    fire('canvas-workflow-step-stream', stepEvent('wr-9', REPO));
    resolveSnapshot?.(okAsync([]));
    await flush();
    expect(activeFlowCountForRepo(REPO)).toBe(1);
  });

  test('a run that finishes while the snapshot is in flight is not resurrected', async () => {
    const resolvers: ((v: unknown) => void)[] = [];
    snapshotSpy?.mockRestore();
    snapshotSpy = spyOn(api, 'canvasListActiveWorkflowRuns').mockImplementation(
      () =>
        new Promise((resolve) => {
          resolvers.push(resolve);
        }) as never,
    );
    mountHandlers();
    fire('canvas-workflow-step-stream', stepEvent('wr-12', REPO));
    fire('canvas-workflow-updated', { id: 'wr-12', status: 'passed', repo_path: REPO });
    expect(activeFlowCountForRepo(REPO)).toBe(0);
    // The snapshot was taken before the run finished and still lists it as running.
    resolvers[0]?.(okAsync([run('wr-12', 'running')]));
    await flush();
    expect(activeFlowCountForRepo(REPO)).toBe(0);
  });

  test('a snapshot that lists a run the window never saw does not resurrect it after it finished', async () => {
    const resolvers: ((v: unknown) => void)[] = [];
    snapshotSpy?.mockRestore();
    snapshotSpy = spyOn(api, 'canvasListActiveWorkflowRuns').mockImplementation(
      () =>
        new Promise((resolve) => {
          resolvers.push(resolve);
        }) as never,
    );
    mountHandlers();
    fire('canvas-workflow-updated', { id: 'wr-13', status: 'failed', repo_path: REPO });
    resolvers[0]?.(okAsync([run('wr-13', 'running')]));
    await flush();
    expect(activeFlowCountForRepo(REPO)).toBe(0);
  });

  test('a removal touch survives 600 later touches while a snapshot is in flight', async () => {
    const resolvers: ((v: unknown) => void)[] = [];
    snapshotSpy?.mockRestore();
    snapshotSpy = spyOn(api, 'canvasListActiveWorkflowRuns').mockImplementation(
      () =>
        new Promise((resolve) => {
          resolvers.push(resolve);
        }) as never,
    );
    mountHandlers();
    fire('canvas-workflow-step-stream', stepEvent('wr-14', REPO));
    fire('canvas-workflow-updated', { id: 'wr-14', status: 'passed', repo_path: REPO });
    for (let i = 0; i < 600; i += 1) {
      fire('canvas-workflow-step-stream', stepEvent(`wr-other-${i}`, REPO));
    }
    resolvers[0]?.(okAsync([run('wr-14', 'running')]));
    await flush();
    expect(activeFlowCountForRepo(REPO)).toBe(600);
  });

  test('a hydrate requested during flight resolves only after the follow-up read', async () => {
    const resolvers: ((v: unknown) => void)[] = [];
    snapshotSpy?.mockRestore();
    snapshotSpy = spyOn(api, 'canvasListActiveWorkflowRuns').mockImplementation(
      () =>
        new Promise((resolve) => {
          resolvers.push(resolve);
        }) as never,
    );
    mountHandlers();
    let settled = false;
    const awaited = hydrateActiveFlowRuns().then(() => {
      settled = true;
    });
    resolvers[0]?.(okAsync([]));
    await flush();
    expect(snapshotSpy.mock.calls.length).toBe(2);
    expect(settled).toBe(false);
    resolvers[1]?.(okAsync([]));
    await awaited;
    expect(settled).toBe(true);
  });

  test('hydrates do not overlap: a request during flight schedules one follow-up', async () => {
    const resolvers: ((v: unknown) => void)[] = [];
    snapshotSpy?.mockRestore();
    snapshotSpy = spyOn(api, 'canvasListActiveWorkflowRuns').mockImplementation(
      () =>
        new Promise((resolve) => {
          resolvers.push(resolve);
        }) as never,
    );
    mountHandlers();
    fire('env:resync', undefined);
    fire('env:resync', undefined);
    expect(snapshotSpy.mock.calls.length).toBe(1);
    resolvers[0]?.(okAsync([]));
    await flush();
    expect(snapshotSpy.mock.calls.length).toBe(2);
    resolvers[1]?.(okAsync([]));
    await flush();
    expect(snapshotSpy.mock.calls.length).toBe(2);
  });

  test('a run in both the snapshot and the events is counted once', async () => {
    snapshot = [run('wr-10', 'running')];
    mountHandlers();
    await flush();
    fire('canvas-workflow-step-stream', stepEvent('wr-10', REPO));
    fire('canvas-workflow-step-stream', stepEvent('wr-10', REPO));
    fire('canvas-workflow-updated', { id: 'wr-10', status: 'running', repo_path: REPO });
    expect(activeFlowCountForRepo(REPO)).toBe(1);
  });

  test('a locally known run is not duplicated by the snapshot', async () => {
    upsertActiveRun('wr-11', REPO, 'running');
    snapshot = [run('wr-11', 'running')];
    mountHandlers();
    await flush();
    expect(activeFlowCountForRepo(REPO)).toBe(1);
  });
});

describe('flow active runs: test isolation', () => {
  test('reset releases leaked subscribers so a later mount re-subscribes', () => {
    // A store module that mounted and never released leaves the ref count at 1.
    mountHandlers();
    handlers.clear();
    resetActiveRunsForTest();
    mountHandlers();
    // Without the reset, this second mount would skip Events.On and have no subscription.
    fire('canvas-workflow-step-stream', stepEvent('wr-leak', REPO));
    expect(activeFlowCountForRepo(REPO)).toBe(1);
  });

  test('a release held across a reset cannot tear down the next mount', () => {
    const staleRelease = mountRefCountedFlowEvents({
      onStep: () => undefined,
      onUpdated: () => undefined,
    });
    resetActiveRunsForTest();
    mountHandlers();
    staleRelease();
    fire('canvas-workflow-step-stream', stepEvent('wr-stale', REPO));
    expect(activeFlowCountForRepo(REPO)).toBe(1);
  });
});
