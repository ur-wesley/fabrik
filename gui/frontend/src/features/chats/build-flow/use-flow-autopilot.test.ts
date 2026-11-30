import { describe, expect, it } from 'bun:test';
import type { ThreadBuildState } from './build-flow-model';
import {
  EMPTY_THREAD_FLOW,
  GATE_LABEL,
  deriveFlow,
  type FlowFacts,
  type FlowView,
  type GateId,
  type GateResolution,
  type GateStatus,
  type GateVerdict,
  type GateView,
  type ThreadFlowPrefs,
} from './flow-gates';
import { createRoot, createSignal } from 'solid-js';
import {
  autopilotTarget,
  sameAutopilotTarget,
  useFlowAutopilot,
  type ScopedAutopilotTarget,
} from './use-flow-autopilot';

function build(overrides: Partial<ThreadBuildState> = {}): ThreadBuildState {
  return {
    stage: 'shape',
    next: { id: 'draft_plan', label: 'Draft plan' },
    rootId: 'root',
    subtree: [],
    taskCount: 0,
    jobs: [],
    latestRunId: null,
    activeCount: 0,
    failedCount: 0,
    ...overrides,
  };
}

function verdict(gate: GateId, v: GateVerdict['verdict']): GateVerdict {
  return {
    gate,
    checks: [],
    verdict: v,
    reversibility: 'type2',
    confidence: 1,
    reasons: [],
    model: 'test',
  };
}

function viewOf(
  facts: Partial<ThreadBuildState>,
  prefs: Partial<ThreadFlowPrefs> = {},
  mode: 'manual' | 'guided' | 'autopilot' = 'guided',
  verdicts: Partial<Record<GateId, GateVerdict>> = {},
): FlowView {
  const f: FlowFacts = { build: build(facts), pendingPatchCount: 0 };
  return deriveFlow({
    facts: f,
    prefs: { ...EMPTY_THREAD_FLOW, ...prefs },
    defaultMode: mode,
    verdicts,
  });
}

describe('autopilotTarget', () => {
  it('targets a current gate whose resolution is auto', () => {
    // Build is current with no active or failed jobs and an auto policy under autopilot.
    const view = viewOf({ taskCount: 2, jobs: [] }, { marks: { approve: 'done' } }, 'autopilot', {
      build: verdict('build', 'auto'),
    });
    expect(view.current).toBe('build');
    expect(autopilotTarget(view, false, null, true)).toEqual({ gate: 'build', resolution: 'auto' });
  });

  it('targets a skip resolution', () => {
    const view = viewOf(
      { taskCount: 2 },
      { marks: { approve: 'done' }, policies: { build: 'skip' } },
    );
    expect(view.current).toBe('build');
    expect(autopilotTarget(view, false, null, true)).toEqual({ gate: 'build', resolution: 'skip' });
  });

  it('does nothing while a turn is sending', () => {
    const view = viewOf(
      { taskCount: 2 },
      { marks: { approve: 'done' }, policies: { build: 'skip' } },
    );
    expect(autopilotTarget(view, true, null, true)).toBeNull();
  });

  it('does nothing when the flow is finished', () => {
    const marks: ThreadFlowPrefs['marks'] = {
      shape: 'done',
      plan: 'done',
      approve: 'done',
      build: 'done',
      verify: 'done',
      ship: 'done',
    };
    const view = viewOf({ stage: 'done', taskCount: 2 }, { marks }, 'autopilot');
    expect(view.current).toBeNull();
    expect(autopilotTarget(view, false, null, true)).toBeNull();
  });

  it('never runs an auto shape or plan gate, which data satisfies', () => {
    // Shape: root is missing, so shape is current with an auto policy in autopilot.
    const shape = viewOf({ rootId: null }, {}, 'autopilot');
    expect(shape.current).toBe('shape');
    expect(shape.gates.find((g) => g.id === 'shape')?.resolution).toBe('auto');
    expect(autopilotTarget(shape, false, null, true)).toBeNull();

    // Plan: root exists but has no tasks yet.
    const plan = viewOf({ taskCount: 0 }, {}, 'autopilot');
    expect(plan.current).toBe('plan');
    expect(plan.gates.find((g) => g.id === 'plan')?.resolution).toBe('auto');
    expect(autopilotTarget(plan, false, null, true)).toBeNull();
  });

  it('does nothing for an ask resolution', () => {
    // Build under guided mode is an ask gate.
    const view = viewOf({ taskCount: 2 }, { marks: { approve: 'done' } }, 'guided');
    expect(view.current).toBe('build');
    expect(view.gates.find((g) => g.id === 'build')?.resolution).toBe('ask');
    expect(autopilotTarget(view, false, null, true)).toBeNull();
  });

  it('does nothing for a block verdict', () => {
    const view = viewOf(
      { taskCount: 2 },
      { marks: { approve: 'done' }, policies: { build: 'skip' } },
      'guided',
      { build: verdict('build', 'block') },
    );
    expect(view.gates.find((g) => g.id === 'build')?.resolution).toBe('block');
    expect(autopilotTarget(view, false, null, true)).toBeNull();
  });

  it('is suppressed for a cancelled gate and not for others', () => {
    const view = viewOf(
      { taskCount: 2 },
      { marks: { approve: 'done' }, policies: { build: 'skip' } },
    );
    expect(autopilotTarget(view, false, 'build', true)).toBeNull();
    expect(autopilotTarget(view, false, 'verify', true)).toEqual({
      gate: 'build',
      resolution: 'skip',
    });
  });

  it('gives null for a failed build whose next action is retry_run', () => {
    // Build is auto under autopilot, but failed jobs make the next action retry_run.
    const view = viewOf(
      { taskCount: 2, jobs: [], failedCount: 1 },
      { marks: { approve: 'done' } },
      'autopilot',
      { build: verdict('build', 'auto') },
    );
    expect(view.current).toBe('build');
    expect(view.next?.action).toBe('retry_run');
    expect(autopilotTarget(view, false, null, true)).toBeNull();
  });

  it('gives null while builds are running (next action open_tracker)', () => {
    const view = viewOf(
      { taskCount: 2, jobs: [], activeCount: 1 },
      { marks: { approve: 'done' } },
      'autopilot',
      { build: verdict('build', 'auto') },
    );
    expect(view.current).toBe('build');
    expect(view.next?.action).toBe('open_tracker');
    expect(autopilotTarget(view, false, null, true)).toBeNull();
  });

  it('gives null for an already-run gate until the current gate changes', () => {
    const view = viewOf(
      { taskCount: 2 },
      { marks: { approve: 'done' }, policies: { build: 'skip' } },
    );
    expect(view.current).toBe('build');
    // The run finished but the refresh has not moved the view on: suppressed.
    expect(autopilotTarget(view, false, 'build', true)).toBeNull();
    // Once the view moves on to another gate, the suppression no longer applies to it.
    const moved = viewOf(
      { taskCount: 2 },
      { marks: { approve: 'done', build: 'done' }, policies: { verify: 'skip' } },
      'guided',
      { verify: verdict('verify', 'auto') },
    );
    expect(moved.current).toBe('verify');
    expect(autopilotTarget(moved, false, 'build', true)).toEqual({
      gate: 'verify',
      resolution: 'skip',
    });
  });
});

function gateView(
  id: GateId,
  status: GateStatus,
  resolution: GateResolution | null = null,
): GateView {
  return {
    id,
    label: GATE_LABEL[id],
    status,
    policy: 'auto',
    overridden: false,
    resolution,
    verdict: null,
  };
}

describe('autopilotTarget user-only guards', () => {
  it('never targets the continue action of a pinned, satisfied gate', () => {
    const base: FlowView = {
      mode: 'autopilot',
      current: 'build',
      gates: [
        gateView('shape', 'done'),
        gateView('plan', 'done'),
        gateView('approve', 'done'),
        gateView('build', 'current', 'auto'),
        gateView('verify', 'pending'),
        gateView('ship', 'pending'),
      ],
      next: { action: 'continue', label: 'Continue' },
    };
    expect(autopilotTarget(base, false, null, true)).toBeNull();
    const ready: FlowView = { ...base, next: { action: 'build_subtree', label: 'Build it' } };
    expect(autopilotTarget(ready, false, null, true)).toEqual({
      gate: 'build',
      resolution: 'auto',
    });
  });
});

function verifySetup(verdicts: Partial<Record<GateId, GateVerdict>>): FlowView {
  return viewOf(
    { taskCount: 2 },
    { marks: { approve: 'done', build: 'done' }, policies: { verify: 'skip' } },
    'guided',
    verdicts,
  );
}

describe('autopilotTarget verify skip confirmation', () => {
  it('waits for the user when the verdict is one-way (type1)', () => {
    const view = verifySetup({ verify: { ...verdict('verify', 'auto'), reversibility: 'type1' } });
    expect(view.current).toBe('verify');
    expect(autopilotTarget(view, false, null, true)).toBeNull();
  });

  it('waits for the user when the verdict has no reversibility', () => {
    const view = verifySetup({ verify: { ...verdict('verify', 'auto'), reversibility: '' } });
    expect(autopilotTarget(view, false, null, true)).toBeNull();
  });

  it('waits for the user when there is no verdict yet', () => {
    expect(autopilotTarget(verifySetup({}), false, null, true)).toBeNull();
  });

  it('auto-skips only a confirmed Type-2 verdict', () => {
    const view = verifySetup({ verify: { ...verdict('verify', 'auto'), reversibility: 'type2' } });
    expect(autopilotTarget(view, false, null, true)).toEqual({
      gate: 'verify',
      resolution: 'skip',
    });
  });
});

const flush = (): Promise<void> => new Promise((resolve) => setTimeout(resolve, 0));

function eligibleView(): FlowView {
  return viewOf({ taskCount: 2 }, { marks: { approve: 'done' } }, 'autopilot', {
    build: verdict('build', 'auto'),
  });
}

function scoped(sessionId: string | null): ScopedAutopilotTarget {
  return { gate: 'build', resolution: 'auto', sessionId };
}

describe('autopilotTarget readiness', () => {
  it('gives null when the thread is not ready, even for an eligible auto gate', () => {
    const view = eligibleView();
    expect(autopilotTarget(view, false, null, true)).toEqual({ gate: 'build', resolution: 'auto' });
    expect(autopilotTarget(view, false, null, false)).toBeNull();
  });
});

describe('sameAutopilotTarget', () => {
  it('treats the same gate on another thread as a different target', () => {
    expect(sameAutopilotTarget(scoped('A'), scoped('A'))).toBe(true);
    expect(sameAutopilotTarget(scoped('A'), scoped('B'))).toBe(false);
    expect(sameAutopilotTarget(scoped(null), scoped('A'))).toBe(false);
    expect(sameAutopilotTarget(null, null)).toBe(true);
  });
});

describe('useFlowAutopilot across threads', () => {
  it('does not run until the thread is ready, then runs once', () => {
    const runs: string[] = [];
    const [ready, setReady] = createSignal(false);
    let dispose: (() => void) | undefined;
    createRoot((d) => {
      dispose = d;
      useFlowAutopilot({
        view: eligibleView,
        sessionId: () => 'A',
        ready,
        sending: () => false,
        countdownSec: () => 0,
        run: async (gate) => {
          runs.push(gate);
        },
      });
    });
    expect(runs).toEqual([]);
    setReady(true);
    expect(runs).toEqual(['build']);
    dispose?.();
  });

  it('clears suppression and the countdown when the thread changes', async () => {
    const runs: string[] = [];
    const [session, setSession] = createSignal('A');
    let dispose: (() => void) | undefined;
    createRoot((d) => {
      dispose = d;
      useFlowAutopilot({
        view: eligibleView,
        sessionId: session,
        ready: () => true,
        sending: () => false,
        countdownSec: () => 0,
        run: async (gate) => {
          runs.push(gate);
        },
      });
    });
    // Thread A runs its build once; the gate is then suppressed on A.
    await flush();
    expect(runs).toEqual(['build']);
    // Thread B is at the same gate with the same resolution: it must still run its own build.
    setSession('B');
    await flush();
    expect(runs).toEqual(['build', 'build']);
    dispose?.();
  });
});
