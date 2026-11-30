import { describe, expect, it } from 'bun:test';
import type { CanvasSuggestedAction } from '../../../types/canvas';
import {
  BUILD_FLOW_ACTION_NAMES,
  type BuildFlowAction,
  type BuildFlowDeps,
  buildFlowActionFromSuggested,
  DRAFT_PLAN_PROMPT,
  isBuildFlowActionName,
  runBuildFlowAction,
  SPLIT_TASKS_PROMPT,
} from './build-flow-actions';

type Notice = readonly ['success' | 'error', string];

interface FakeOpts {
  readonly boardId?: string | null;
  readonly repoPath?: string | null;
  readonly rootId?: string | null;
  readonly latestRunId?: string | null;
  readonly enqueueResult?: string | null;
  readonly verifyResult?: string | null;
  readonly retryResult?: string | null;
  readonly archiveResult?: string | null;
}

interface FakeDeps {
  readonly deps: BuildFlowDeps;
  readonly calls: string[];
  readonly notices: Notice[];
}

function makeDeps(opts: FakeOpts = {}): FakeDeps {
  const calls: string[] = [];
  const notices: Notice[] = [];
  const boardId = opts.boardId === undefined ? 'board-1' : opts.boardId;
  const rootId = opts.rootId === undefined ? 'root-1' : opts.rootId;
  const latestRunId = opts.latestRunId === undefined ? 'run-latest' : opts.latestRunId;
  const deps: BuildFlowDeps = {
    boardId: () => boardId,
    repoPath: () => opts.repoPath ?? '/repo',
    rootId: () => rootId,
    latestRunId: () => latestRunId,
    openThought: (thoughtId) => {
      calls.push(`openThought:${thoughtId}`);
    },
    openTracker: (jobOrRunId) => {
      calls.push(`openTracker:${jobOrRunId ?? 'null'}`);
    },
    openGantt: (b, r) => {
      calls.push(`openGantt:${b}:${r}`);
    },
    acceptPlan: () => {
      calls.push('acceptPlan');
      return Promise.resolve();
    },
    sendPrompt: (prompt) => {
      calls.push(`sendPrompt:${prompt}`);
    },
    enqueueSubtreeBuild: (b, r) => {
      calls.push(`enqueueSubtreeBuild:${b}:${r}`);
      return Promise.resolve(opts.enqueueResult ?? null);
    },
    enqueueVerify: (b, r) => {
      calls.push(`enqueueVerify:${b}:${r}`);
      return Promise.resolve(opts.verifyResult ?? null);
    },
    retryRun: (b, runId) => {
      calls.push(`retryRun:${b}:${runId}`);
      return Promise.resolve(opts.retryResult ?? null);
    },
    archiveTree: (r) => {
      calls.push(`archiveTree:${r}`);
      return Promise.resolve(opts.archiveResult ?? null);
    },
    notify: (kind, message) => {
      notices.push([kind, message]);
    },
  };
  return { deps, calls, notices };
}

function suggested(overrides: Partial<CanvasSuggestedAction>): CanvasSuggestedAction {
  return { label: 'Go', prompt: 'Go', ...overrides };
}

describe('BUILD_FLOW_ACTION_NAMES', () => {
  it('lists the ten typed build-flow actions', () => {
    expect([...BUILD_FLOW_ACTION_NAMES]).toEqual([
      'open_canvas',
      'open_tracker',
      'open_gantt',
      'accept_plan',
      'build_subtree',
      'verify',
      'retry_run',
      'archive_tree',
      'split_tasks',
      'draft_plan',
    ]);
  });
});

describe('isBuildFlowActionName', () => {
  it('accepts known names and rejects unknown ones', () => {
    expect(isBuildFlowActionName('build_subtree')).toBe(true);
    expect(isBuildFlowActionName('delete_everything')).toBe(false);
    expect(isBuildFlowActionName('')).toBe(false);
  });
});

describe('buildFlowActionFromSuggested', () => {
  it('maps a valid action-kind suggestion with a trimmed target', () => {
    const result = buildFlowActionFromSuggested(
      suggested({ kind: 'action', action: 'build_subtree', target: '  ct-1  ' }),
    );
    expect(result).toEqual({ name: 'build_subtree', target: 'ct-1' });
  });

  it('uses a null target when the target is missing or blank', () => {
    expect(buildFlowActionFromSuggested(suggested({ kind: 'action', action: 'verify' }))).toEqual({
      name: 'verify',
      target: null,
    });
    expect(
      buildFlowActionFromSuggested(suggested({ kind: 'action', action: 'verify', target: '   ' })),
    ).toEqual({ name: 'verify', target: null });
  });

  it('rejects an invalid action name', () => {
    expect(
      buildFlowActionFromSuggested(suggested({ kind: 'action', action: 'drop_tables' })),
    ).toBeNull();
  });

  it('rejects a suggestion whose kind is not action', () => {
    expect(
      buildFlowActionFromSuggested(suggested({ kind: 'send', action: 'build_subtree' })),
    ).toBeNull();
    expect(buildFlowActionFromSuggested(suggested({ action: 'build_subtree' }))).toBeNull();
  });
});

const act = (name: BuildFlowAction['name'], target: string | null = null): BuildFlowAction => ({
  name,
  target,
});

describe('runBuildFlowAction', () => {
  it('open_canvas opens the target thought when given one', async () => {
    const f = makeDeps();
    await runBuildFlowAction(act('open_canvas', 'ct-9'), f.deps);
    expect(f.calls).toEqual(['openThought:ct-9']);
    expect(f.notices).toEqual([]);
  });

  it('open_canvas falls back to the thread root', async () => {
    const f = makeDeps();
    await runBuildFlowAction(act('open_canvas'), f.deps);
    expect(f.calls).toEqual(['openThought:root-1']);
  });

  it('open_canvas notifies an error when there is no root', async () => {
    const f = makeDeps({ rootId: null });
    await runBuildFlowAction(act('open_canvas'), f.deps);
    expect(f.calls).toEqual([]);
    expect(f.notices).toEqual([['error', 'No plan node yet']]);
  });

  it('open_tracker uses the target, else the latest run id', async () => {
    const targeted = makeDeps();
    await runBuildFlowAction(act('open_tracker', 'job-7'), targeted.deps);
    expect(targeted.calls).toEqual(['openTracker:job-7']);

    const latest = makeDeps();
    await runBuildFlowAction(act('open_tracker'), latest.deps);
    expect(latest.calls).toEqual(['openTracker:run-latest']);
  });

  it('open_gantt opens with board and root', async () => {
    const f = makeDeps();
    await runBuildFlowAction(act('open_gantt'), f.deps);
    expect(f.calls).toEqual(['openGantt:board-1:root-1']);
  });

  it('open_gantt notifies when the board is missing', async () => {
    const f = makeDeps({ boardId: null });
    await runBuildFlowAction(act('open_gantt'), f.deps);
    expect(f.calls).toEqual([]);
    expect(f.notices).toEqual([['error', 'No board selected']]);
  });

  it('open_gantt notifies when the root is missing', async () => {
    const f = makeDeps({ rootId: null });
    await runBuildFlowAction(act('open_gantt'), f.deps);
    expect(f.calls).toEqual([]);
    expect(f.notices).toEqual([['error', 'No plan node yet']]);
  });

  it('accept_plan awaits acceptPlan', async () => {
    const f = makeDeps();
    await runBuildFlowAction(act('accept_plan'), f.deps);
    expect(f.calls).toEqual(['acceptPlan']);
  });

  it('split_tasks sends the split prompt', async () => {
    const f = makeDeps();
    await runBuildFlowAction(act('split_tasks'), f.deps);
    expect(f.calls).toEqual([`sendPrompt:${SPLIT_TASKS_PROMPT}`]);
    expect(SPLIT_TASKS_PROMPT).toBe(
      'Split the scoped feature card into buildable task cards (kind "task") on the Canvas: link each from the feature with a leads_to edge, order them with blocks edges, and give each acceptance criteria.',
    );
  });

  it('draft_plan sends the draft prompt', async () => {
    const f = makeDeps();
    await runBuildFlowAction(act('draft_plan'), f.deps);
    expect(f.calls).toEqual([`sendPrompt:${DRAFT_PLAN_PROMPT}`]);
    expect(DRAFT_PLAN_PROMPT).toBe(
      'Turn this conversation into a plan on the Canvas board: one feature card plus buildable task cards (kind "task"), each linked from the feature with a leads_to edge, ordered with blocks edges, and with acceptance criteria. Reply with the feature card id.',
    );
  });

  it('build_subtree enqueues and notifies success', async () => {
    const f = makeDeps();
    await runBuildFlowAction(act('build_subtree', 'ct-2'), f.deps);
    expect(f.calls).toEqual(['enqueueSubtreeBuild:board-1:ct-2']);
    expect(f.notices).toEqual([['success', 'Build started']]);
  });

  it('build_subtree notifies the error message on failure', async () => {
    const f = makeDeps({ enqueueResult: 'queue full' });
    await runBuildFlowAction(act('build_subtree'), f.deps);
    expect(f.notices).toEqual([['error', 'queue full']]);
  });

  it('build_subtree notifies when the board is missing', async () => {
    const f = makeDeps({ boardId: null });
    await runBuildFlowAction(act('build_subtree'), f.deps);
    expect(f.calls).toEqual([]);
    expect(f.notices).toEqual([['error', 'No board selected']]);
  });

  it('build_subtree notifies when the root is missing', async () => {
    const f = makeDeps({ rootId: null });
    await runBuildFlowAction(act('build_subtree'), f.deps);
    expect(f.calls).toEqual([]);
    expect(f.notices).toEqual([['error', 'No plan node yet']]);
  });

  it('verify enqueues and notifies success', async () => {
    const f = makeDeps();
    await runBuildFlowAction(act('verify'), f.deps);
    expect(f.calls).toEqual(['enqueueVerify:board-1:root-1']);
    expect(f.notices).toEqual([['success', 'Verify queued']]);
  });

  it('verify notifies the error message on failure', async () => {
    const f = makeDeps({ verifyResult: 'no build output' });
    await runBuildFlowAction(act('verify'), f.deps);
    expect(f.notices).toEqual([['error', 'no build output']]);
  });

  it('verify notifies when the board or root is missing', async () => {
    const noBoard = makeDeps({ boardId: null });
    await runBuildFlowAction(act('verify'), noBoard.deps);
    expect(noBoard.notices).toEqual([['error', 'No board selected']]);

    const noRoot = makeDeps({ rootId: null });
    await runBuildFlowAction(act('verify'), noRoot.deps);
    expect(noRoot.notices).toEqual([['error', 'No plan node yet']]);
  });

  it('retry_run retries the target run and notifies success', async () => {
    const f = makeDeps();
    await runBuildFlowAction(act('retry_run', 'run-3'), f.deps);
    expect(f.calls).toEqual(['retryRun:board-1:run-3']);
    expect(f.notices).toEqual([['success', 'Retry queued']]);
  });

  it('retry_run falls back to the latest run id', async () => {
    const f = makeDeps();
    await runBuildFlowAction(act('retry_run'), f.deps);
    expect(f.calls).toEqual(['retryRun:board-1:run-latest']);
  });

  it('retry_run notifies the error message on failure', async () => {
    const f = makeDeps({ retryResult: 'run still active' });
    await runBuildFlowAction(act('retry_run'), f.deps);
    expect(f.notices).toEqual([['error', 'run still active']]);
  });

  it('retry_run notifies when the board is missing', async () => {
    const f = makeDeps({ boardId: null });
    await runBuildFlowAction(act('retry_run'), f.deps);
    expect(f.calls).toEqual([]);
    expect(f.notices).toEqual([['error', 'No board selected']]);
  });

  it('retry_run notifies when there is no run id', async () => {
    const f = makeDeps({ latestRunId: null });
    await runBuildFlowAction(act('retry_run'), f.deps);
    expect(f.calls).toEqual([]);
    expect(f.notices).toEqual([['error', 'No run to retry']]);
  });

  it('archive_tree archives the root and notifies success', async () => {
    const f = makeDeps();
    await runBuildFlowAction(act('archive_tree', 'ct-4'), f.deps);
    expect(f.calls).toEqual(['archiveTree:ct-4']);
    expect(f.notices).toEqual([['success', 'Archived']]);
  });

  it('archive_tree notifies the error message on failure', async () => {
    const f = makeDeps({ archiveResult: 'locked' });
    await runBuildFlowAction(act('archive_tree'), f.deps);
    expect(f.notices).toEqual([['error', 'locked']]);
  });

  it('archive_tree notifies when the board is missing', async () => {
    const f = makeDeps({ boardId: null });
    await runBuildFlowAction(act('archive_tree'), f.deps);
    expect(f.calls).toEqual([]);
    expect(f.notices).toEqual([['error', 'No board selected']]);
  });

  it('archive_tree notifies when the root is missing', async () => {
    const f = makeDeps({ rootId: null });
    await runBuildFlowAction(act('archive_tree'), f.deps);
    expect(f.calls).toEqual([]);
    expect(f.notices).toEqual([['error', 'No plan node yet']]);
  });
});
