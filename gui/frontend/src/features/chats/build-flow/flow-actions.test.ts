import { describe, expect, it } from 'bun:test';
import type { BuildFlowAction } from './build-flow-actions';
import { EMPTY_THREAD_FLOW, type GateId, type ThreadFlowPrefs } from './flow-gates';
import { createFlowRunner, type FlowRunnerDeps } from './flow-actions';

const NOW = '2026-01-01T00:00:00.000Z';

interface Harness {
  readonly prefs: () => ThreadFlowPrefs;
  readonly runFlow: BuildFlowAction[];
  readonly accepted: number[];
  readonly created: Array<readonly [string, string]>;
  readonly notes: Array<readonly ['success' | 'error', string]>;
  readonly runner: ReturnType<typeof createFlowRunner>;
  readonly switchSession: (sessionId: string) => void;
}

interface HarnessOptions {
  readonly board?: string | null;
  readonly root?: string | null;
  readonly taskCount?: number;
  readonly pending?: number;
  readonly createdId?: string | null;
  readonly prefs?: ThreadFlowPrefs;
  /** Runs inside acceptPlan, before it resolves; lets a test switch the thread mid-await. */
  readonly onAccept?: () => void;
}

function harness(opts: HarnessOptions = {}): Harness {
  let prefs: ThreadFlowPrefs = opts.prefs ?? EMPTY_THREAD_FLOW;
  let pending = opts.pending ?? 0;
  let session = 'A';
  const runFlow: BuildFlowAction[] = [];
  const accepted: number[] = [];
  const created: Array<readonly [string, string]> = [];
  const notes: Array<readonly ['success' | 'error', string]> = [];
  const deps: FlowRunnerDeps = {
    boardId: () => (opts.board === undefined ? 'board-1' : opts.board),
    rootId: () => (opts.root === undefined ? 'root-1' : opts.root),
    taskCount: () => opts.taskCount ?? 0,
    pendingPatchCount: () => pending,
    runFlow: (action) => {
      runFlow.push(action);
    },
    acceptPlan: async () => {
      accepted.push(1);
      pending = 0;
      opts.onAccept?.();
    },
    sessionId: () => session,
    // Same rule as useThreadFlowPrefs.updateFor: a write for another session is dropped.
    updatePrefsFor: (sid, fn) => {
      if (sid === session) {
        prefs = fn(prefs);
      }
    },
    notify: (kind, message) => {
      notes.push([kind, message]);
    },
    createTaskFromRoot: async (board, root) => {
      created.push([board, root]);
      return opts.createdId === undefined ? 'task-1' : opts.createdId;
    },
    now: () => NOW,
  };
  return {
    prefs: () => prefs,
    runFlow,
    accepted,
    created,
    notes,
    runner: createFlowRunner(deps),
    switchSession: (sessionId) => {
      session = sessionId;
    },
  };
}

describe('createFlowRunner across a thread switch', () => {
  it('writes no approve mark when the session changes during acceptPlan', async () => {
    const h = harness({
      pending: 1,
      onAccept: () => h.switchSession('B'),
    });
    await h.runner.runAuto('approve', ['low blast radius']);
    expect(h.accepted).toHaveLength(1);
    expect(h.prefs().marks.approve).toBeUndefined();
    expect(h.prefs().notes).toHaveLength(0);
    expect(h.notes).toEqual([]);
  });

  it('writes no skip mark and no notification when the session changes during a skip', async () => {
    const h = harness({
      pending: 1,
      onAccept: () => h.switchSession('B'),
    });
    await h.runner.skip('approve');
    expect(h.prefs().marks.approve).toBeUndefined();
    expect(h.notes).toEqual([]);
  });
});

describe('createFlowRunner.runAuto', () => {
  it('accepts a pending plan, then marks approve done with the first reason', async () => {
    const h = harness({ pending: 2 });
    await h.runner.runAuto('approve', ['low blast radius', 'second']);
    expect(h.accepted).toHaveLength(1);
    expect(h.prefs().marks.approve).toBe('done');
    expect(h.prefs().notes.at(-1)?.reason).toBe('Auto-approved: low blast radius');
    expect(h.notes).toEqual([['success', 'Auto-approved: low blast radius']]);
  });

  it('approves without accepting when nothing is pending, defaulting the reason', async () => {
    const h = harness({ pending: 0 });
    await h.runner.runAuto('approve');
    expect(h.accepted).toHaveLength(0);
    expect(h.prefs().marks.approve).toBe('done');
    expect(h.prefs().notes.at(-1)?.reason).toBe('Auto-approved: reversible');
  });

  it.each<readonly [GateId, BuildFlowAction['name']]>([
    ['build', 'build_subtree'],
    ['verify', 'verify'],
    ['ship', 'archive_tree'],
  ])('runs the %s gate action and notes it without marking', async (gate, name) => {
    const h = harness();
    await h.runner.runAuto(gate);
    expect(h.runFlow).toEqual([{ name, target: null }]);
    expect(h.prefs().marks[gate]).toBeUndefined();
    expect(h.prefs().notes).toHaveLength(1);
    expect(h.prefs().notes[0]?.action).toBe('auto');
    expect(h.prefs().notes[0]?.gate).toBe(gate);
  });

  it('runs nothing for shape or plan, which data satisfies', async () => {
    const h = harness();
    await h.runner.runAuto('shape');
    await h.runner.runAuto('plan');
    expect(h.runFlow).toHaveLength(0);
    expect(h.prefs()).toEqual(EMPTY_THREAD_FLOW);
  });
});

describe('createFlowRunner.skip', () => {
  it('creates a task from the root for plan when there are no tasks', async () => {
    const h = harness({ taskCount: 0 });
    await h.runner.skip('plan');
    expect(h.created).toEqual([['board-1', 'root-1']]);
    expect(h.prefs().marks.plan).toBe('skipped');
    expect(h.notes.at(-1)?.[0]).toBe('success');
  });

  it('does not create a task when tasks already exist', async () => {
    const h = harness({ taskCount: 3 });
    await h.runner.skip('plan');
    expect(h.created).toHaveLength(0);
    expect(h.prefs().marks.plan).toBe('skipped');
  });

  it('leaves plan unmarked and reports an error when the task cannot be created', async () => {
    const h = harness({ taskCount: 0, createdId: null });
    await h.runner.skip('plan');
    expect(h.prefs().marks.plan).toBeUndefined();
    expect(h.notes).toEqual([['error', 'Could not create a task from the plan root']]);
  });

  it('accepts a pending plan before skipping approve', async () => {
    const h = harness({ pending: 1 });
    await h.runner.skip('approve');
    expect(h.accepted).toHaveLength(1);
    expect(h.prefs().marks.approve).toBe('skipped');
  });

  it('skips approve without accepting when nothing is pending', async () => {
    const h = harness({ pending: 0 });
    await h.runner.skip('approve');
    expect(h.accepted).toHaveLength(0);
    expect(h.prefs().marks.approve).toBe('skipped');
  });

  it('marks any other gate skipped', async () => {
    const h = harness();
    await h.runner.skip('verify');
    expect(h.prefs().marks.verify).toBe('skipped');
    expect(h.prefs().notes.at(-1)?.action).toBe('skipped');
  });
});

describe('createFlowRunner.markDone and reopen', () => {
  it('marks a gate done', () => {
    const h = harness();
    h.runner.markDone('build');
    expect(h.prefs().marks.build).toBe('done');
    expect(h.notes).toEqual([['success', 'Build marked done']]);
  });

  it('reopens a gate: pins it and clears its mark and later marks', () => {
    const h = harness({
      prefs: { ...EMPTY_THREAD_FLOW, marks: { approve: 'done', build: 'done', verify: 'done' } },
    });
    h.runner.reopen('build');
    expect(h.prefs().pin).toBe('build');
    expect(h.prefs().marks).toEqual({ approve: 'done' });
    expect(h.prefs().notes.at(-1)?.action).toBe('reopened');
  });
});

function approveRunner(remainingAfterAccept: number): {
  readonly runner: ReturnType<typeof createFlowRunner>;
  readonly prefs: () => ThreadFlowPrefs;
  readonly notes: Array<readonly ['success' | 'error', string]>;
} {
  let pending = 3;
  let prefs: ThreadFlowPrefs = EMPTY_THREAD_FLOW;
  const notes: Array<readonly ['success' | 'error', string]> = [];
  const runner = createFlowRunner({
    boardId: () => 'board-1',
    rootId: () => 'root-1',
    taskCount: () => 0,
    pendingPatchCount: () => pending,
    runFlow: () => {},
    acceptPlan: async () => {
      pending = remainingAfterAccept;
    },
    sessionId: () => 'A',
    updatePrefsFor: (sid, fn) => {
      if (sid === 'A') {
        prefs = fn(prefs);
      }
    },
    notify: (kind, message) => {
      notes.push([kind, message]);
    },
    createTaskFromRoot: async () => null,
    now: () => NOW,
  });
  return { runner, prefs: () => prefs, notes };
}

describe('approve with a partial plan accept', () => {
  it('does not mark approve done when some changes were not applied', async () => {
    const h = approveRunner(1);
    await h.runner.runAuto('approve', ['reversible']);
    expect(h.prefs().marks.approve).toBeUndefined();
    expect(h.notes).toEqual([['error', 'Some plan changes could not be applied']]);
  });

  it('marks approve done once every change is applied', async () => {
    const h = approveRunner(0);
    await h.runner.runAuto('approve', ['reversible']);
    expect(h.prefs().marks.approve).toBe('done');
  });

  it('does not mark approve skipped after a partial accept', async () => {
    const h = approveRunner(2);
    await h.runner.skip('approve');
    expect(h.prefs().marks.approve).toBeUndefined();
    expect(h.notes.at(-1)?.[0]).toBe('error');
  });
});
