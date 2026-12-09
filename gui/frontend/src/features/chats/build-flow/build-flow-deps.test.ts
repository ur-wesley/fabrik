import { afterEach, describe, expect, it, spyOn } from 'bun:test';
import { okAsync } from '@ur-wesley/ts-prelude/result';
import type { AppActions } from '../../../context/app-context/types';
import { api } from '../../../lib/api';
import { FABRIK_ISSUES_CHANGED } from '../../../lib/issue-events';
import type { CanvasQueueJob } from '../../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import { STORAGE_BUILD_QUEUE_PREFS_KEY } from '../../../core/constants';
import { writePreferredBuildModel } from '../../../lib/use-acp-model-selection';
import { createBuildFlowDeps, pickTrackerJob } from './build-flow-deps';

function job(
  id: string,
  opts: { runId?: string; status?: string; createdAt?: string },
): CanvasQueueJob {
  return {
    id,
    run_id: opts.runId ?? '',
    status: opts.status ?? 'done',
    created_at: opts.createdAt ?? '2026-01-01T00:00:00Z',
  } as unknown as CanvasQueueJob;
}

describe('pickTrackerJob', () => {
  const jobs = [
    job('old-running', { runId: 'cqr-a', status: 'running', createdAt: '2026-01-01T00:00:00Z' }),
    job('new-running', { runId: 'cqr-b', status: 'running', createdAt: '2026-01-03T00:00:00Z' }),
    job('run-a-done', { runId: 'cqr-a', status: 'done', createdAt: '2026-01-02T00:00:00Z' }),
    job('run-b-done', { runId: 'cqr-b', status: 'done', createdAt: '2026-01-04T00:00:00Z' }),
  ];

  it('prefers the newest running job', () => {
    expect(pickTrackerJob(jobs, 'cqr-a')?.id).toBe('new-running');
    expect(pickTrackerJob(jobs, null)?.id).toBe('new-running');
  });

  it('otherwise picks the newest job of the given run', () => {
    const idle = jobs.filter((entry) => entry.status !== 'running');
    expect(pickTrackerJob(idle, 'cqr-a')?.id).toBe('run-a-done');
  });

  it('falls back to the newest thread job when the target is null', () => {
    const idle = jobs.filter((entry) => entry.status !== 'running');
    expect(pickTrackerJob(idle, null)?.id).toBe('run-b-done');
  });

  it('returns null when nothing matches', () => {
    expect(pickTrackerJob([], null)).toBeNull();
    const idle = jobs.filter((entry) => entry.status !== 'running');
    expect(pickTrackerJob(idle, 'cqr-missing')).toBeNull();
  });
});

interface FakeAppActions {
  readonly calls: string[];
  readonly appActions: Pick<AppActions, 'openEntity' | 'setScreen' | 'navigateCanvas'>;
}

function fakeAppActions(): FakeAppActions {
  const calls: string[] = [];
  const appActions: Pick<AppActions, 'openEntity' | 'setScreen' | 'navigateCanvas'> = {
    openEntity: (ref) => {
      calls.push(`openEntity:${ref.kind}:${ref.id}`);
      return Promise.resolve();
    },
    setScreen: (screen) => {
      calls.push(`setScreen:${screen}`);
    },
    navigateCanvas: (patch) => {
      calls.push(
        `navigateCanvas:${patch.sub ?? ''}:${patch.boardId ?? ''}:${patch.thoughtId ?? ''}`,
      );
    },
  };
  return { calls, appActions };
}

function depsWith(
  appActions: FakeAppActions['appActions'],
  repoPath = '/repo',
  jobs: readonly CanvasQueueJob[] = [],
  chat?: { readonly provider: () => string; readonly model: () => string },
) {
  return createBuildFlowDeps({
    boardId: () => 'b1',
    repoPath: () => repoPath,
    rootId: () => 'root',
    latestRunId: () => 'run-1',
    jobs: () => jobs,
    appActions,
    sendPrompt: () => {},
    acceptPlan: () => Promise.resolve(),
    chatProvider: chat?.provider,
    chatModel: chat?.model,
  });
}

describe('createBuildFlowDeps archiveTree', () => {
  const spies: Array<{ mockRestore: () => void }> = [];

  afterEach(() => {
    for (const spy of spies.splice(0)) {
      spy.mockRestore();
    }
  });

  it('notifies issue and graph listeners when the archive closed issues', async () => {
    spies.push(
      spyOn(api, 'canvasArchiveThought').mockImplementation(
        () => okAsync({ thoughts: [], closed_issues: ['f-1'] }) as never,
      ),
    );
    const issueEvents: string[] = [];
    let graphChanged = 0;
    const onIssues = (event: Event): void => {
      issueEvents.push((event as CustomEvent<string>).detail);
    };
    const onGraph = (): void => {
      graphChanged += 1;
    };
    window.addEventListener(FABRIK_ISSUES_CHANGED, onIssues);
    window.addEventListener('fabrik:graph-changed', onGraph);
    try {
      const fake = fakeAppActions();
      const error = await depsWith(fake.appActions, '/repo/alpha').archiveTree('root');
      expect(error).toBeNull();
      expect(issueEvents).toEqual(['/repo/alpha']);
      expect(graphChanged).toBe(1);
    } finally {
      window.removeEventListener(FABRIK_ISSUES_CHANGED, onIssues);
      window.removeEventListener('fabrik:graph-changed', onGraph);
    }
  });
});

describe('createBuildFlowDeps verify', () => {
  const spies: Array<{ mockRestore: () => void }> = [];

  afterEach(() => {
    for (const spy of spies.splice(0)) {
      spy.mockRestore();
    }
  });

  it('enqueues verify into the latest run and starts the board', async () => {
    const enqueue = spyOn(api, 'canvasSchedulerEnqueue').mockImplementation(
      () => okAsync({ id: 'v-1' }) as never,
    );
    const start = spyOn(api, 'canvasSchedulerStartBoard').mockImplementation(
      () => okAsync(undefined) as never,
    );
    spies.push(
      enqueue,
      start,
      spyOn(api, 'canvasSchedulerGetBoardState').mockImplementation(
        () => okAsync({ paused: false }) as never,
      ),
      spyOn(api, 'canvasGetThought').mockImplementation(
        () => okAsync({ title: 'Feature', issue_id: null }) as never,
      ),
    );
    const fake = fakeAppActions();
    const error = await depsWith(fake.appActions).enqueueVerify('b1', 'root');
    expect(error).toBeNull();
    expect(enqueue.mock.calls[0]?.[1]).toMatchObject({
      Kind: 'verify',
      RunID: 'run-1',
      ThoughtID: 'root',
    });
    expect(start).toHaveBeenCalledWith('b1');
  });
});

describe('createBuildFlowDeps build model resolution', () => {
  const spies: Array<{ mockRestore: () => void }> = [];

  afterEach(() => {
    for (const spy of spies.splice(0)) {
      spy.mockRestore();
    }
    localStorage.removeItem(STORAGE_BUILD_QUEUE_PREFS_KEY);
  });

  function stubEnqueue() {
    const enqueue = spyOn(api, 'canvasSchedulerEnqueueSubtreeBuild').mockImplementation(
      () => okAsync({ run_id: 'r1', jobs: [] }) as never,
    );
    spies.push(
      enqueue,
      spyOn(api, 'canvasSchedulerStartBoard').mockImplementation(() => okAsync(undefined) as never),
      spyOn(api, 'canvasSchedulerGetBoardState').mockImplementation(
        () => okAsync({ paused: false }) as never,
      ),
    );
    return enqueue;
  }

  it('falls back to the active chat provider and model when no build model is saved', async () => {
    localStorage.removeItem(STORAGE_BUILD_QUEUE_PREFS_KEY);
    const enqueue = stubEnqueue();
    const fake = fakeAppActions();
    const error = await depsWith(fake.appActions, '/repo', [], {
      provider: () => 'claude',
      model: () => 'claude-opus-4-1',
    }).enqueueSubtreeBuild('b1', 'root');
    expect(error).toBeNull();
    expect(enqueue.mock.calls[0]?.[1]).toMatchObject({
      provider: 'claude',
      model: 'claude-opus-4-1',
    });
  });

  it('keeps an explicit cross-provider build model over the chat model', async () => {
    writePreferredBuildModel('opencode', 'deepseek-v4.1-flash');
    const enqueue = stubEnqueue();
    const fake = fakeAppActions();
    await depsWith(fake.appActions, '/repo', [], {
      provider: () => 'claude',
      model: () => 'claude-opus-4-1',
    }).enqueueSubtreeBuild('b1', 'root');
    expect(enqueue.mock.calls[0]?.[1]).toMatchObject({
      provider: 'opencode',
      model: 'deepseek-v4.1-flash',
    });
  });

  it('defaults the provider to opencode when neither a build nor a chat provider is set', async () => {
    localStorage.removeItem(STORAGE_BUILD_QUEUE_PREFS_KEY);
    const enqueue = stubEnqueue();
    const fake = fakeAppActions();
    await depsWith(fake.appActions, '/repo', [], {
      provider: () => '',
      model: () => 'gemini-2.5-flash',
    }).enqueueSubtreeBuild('b1', 'root');
    expect(enqueue.mock.calls[0]?.[1]).toMatchObject({
      provider: 'opencode',
      model: 'gemini-2.5-flash',
    });
  });
});

describe('createBuildFlowDeps verify model resolution', () => {
  const spies: Array<{ mockRestore: () => void }> = [];

  afterEach(() => {
    for (const spy of spies.splice(0)) {
      spy.mockRestore();
    }
    localStorage.removeItem(STORAGE_BUILD_QUEUE_PREFS_KEY);
  });

  it('falls back to the active chat model for verify jobs', async () => {
    localStorage.removeItem(STORAGE_BUILD_QUEUE_PREFS_KEY);
    const enqueue = spyOn(api, 'canvasSchedulerEnqueue').mockImplementation(
      () => okAsync({ id: 'v-1' }) as never,
    );
    spies.push(
      enqueue,
      spyOn(api, 'canvasSchedulerStartBoard').mockImplementation(() => okAsync(undefined) as never),
      spyOn(api, 'canvasSchedulerGetBoardState').mockImplementation(
        () => okAsync({ paused: false }) as never,
      ),
      spyOn(api, 'canvasGetThought').mockImplementation(
        () => okAsync({ title: 'Feature', issue_id: null }) as never,
      ),
    );
    const fake = fakeAppActions();
    const error = await depsWith(fake.appActions, '/repo', [], {
      provider: () => 'cursor',
      model: () => 'composer-1',
    }).enqueueVerify('b1', 'root');
    expect(error).toBeNull();
    expect(enqueue.mock.calls[0]?.[1]).toMatchObject({
      Provider: 'cursor',
      Model: 'composer-1',
    });
  });
});

describe('createBuildFlowDeps navigation', () => {
  it('opens a thought entity', () => {
    const fake = fakeAppActions();
    depsWith(fake.appActions).openThought('t-1');
    expect(fake.calls).toEqual(['openEntity:thought:t-1']);
  });

  it('opens the Chat screen for queue activity', () => {
    const fake = fakeAppActions();
    depsWith(fake.appActions).openChats();
    expect(fake.calls).toEqual(['setScreen:chats']);
  });

  it('opens the gantt sub-view on the graph screen', () => {
    const fake = fakeAppActions();
    depsWith(fake.appActions).openGantt('b1', 'root');
    expect(fake.calls).toEqual(['setScreen:graph', 'navigateCanvas:gantt:b1:root']);
  });
});
