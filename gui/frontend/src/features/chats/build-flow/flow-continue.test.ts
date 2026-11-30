import { describe, expect, it } from 'bun:test';
import type { ThreadBuildState } from './build-flow-model';
import {
  EMPTY_THREAD_FLOW,
  deriveFlow,
  withContinue,
  type FlowFacts,
  type ThreadFlowPrefs,
} from './flow-gates';

function facts(build: Partial<ThreadBuildState> = {}): FlowFacts {
  return {
    build: {
      stage: 'shape',
      next: { id: 'draft_plan', label: 'Draft plan' },
      rootId: 'root',
      subtree: [],
      taskCount: 0,
      jobs: [],
      latestRunId: null,
      activeCount: 0,
      failedCount: 0,
      ...build,
    },
    pendingPatchCount: 0,
  };
}

const ALL_DONE: ThreadFlowPrefs['marks'] = {
  shape: 'done',
  plan: 'done',
  approve: 'done',
  build: 'done',
  verify: 'done',
  ship: 'done',
};

function view(f: FlowFacts, prefs: ThreadFlowPrefs) {
  return deriveFlow({ facts: f, prefs, defaultMode: 'guided', verdicts: {} });
}

describe('withContinue', () => {
  it('offers Continue when the pinned gate is already satisfied by data', () => {
    // Plan has tasks, so its data is satisfied; pinning it keeps it current.
    const f = facts({ taskCount: 2 });
    const prefs: ThreadFlowPrefs = { ...EMPTY_THREAD_FLOW, pin: 'plan' };
    const next = withContinue(view(f, prefs), f, prefs);
    expect(next.current).toBe('plan');
    expect(next.next).toEqual({ action: 'continue', label: 'Continue' });
  });

  it('keeps the derived next action while the pinned gate is not satisfied', () => {
    const f = facts();
    const prefs: ThreadFlowPrefs = { ...EMPTY_THREAD_FLOW, pin: 'plan' };
    const base = view(f, prefs);
    expect(withContinue(base, f, prefs)).toBe(base);
  });

  it('leaves the view alone when nothing is pinned', () => {
    const f = facts({ taskCount: 2 });
    const base = view(f, EMPTY_THREAD_FLOW);
    expect(withContinue(base, f, EMPTY_THREAD_FLOW)).toBe(base);
  });

  it('leaves the view alone when the flow is finished', () => {
    const f = facts({ stage: 'done', taskCount: 2 });
    const prefs: ThreadFlowPrefs = { ...EMPTY_THREAD_FLOW, marks: ALL_DONE };
    const base = view(f, prefs);
    expect(base.current).toBeNull();
    expect(withContinue(base, f, prefs)).toBe(base);
  });
});
