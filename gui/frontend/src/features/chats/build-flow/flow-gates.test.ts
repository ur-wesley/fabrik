import { describe, expect, it } from 'bun:test';
import type { CanvasQueueJob } from '../../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import type { ThreadBuildState } from './build-flow-model';
import { BUILD_FLOW_ACTION_NAMES } from './build-flow-actions';
import {
  EMPTY_THREAD_FLOW,
  GATE_ORDER,
  MODE_POLICIES,
  appendNote,
  approvalAfterAccept,
  clearPin,
  dataSatisfied,
  deriveFlow,
  markGate,
  parseThreadFlow,
  reopenGate,
  serializeThreadFlow,
  setBarMode,
  setGatePolicy,
  setMode,
  type FlowFacts,
  type GateId,
  type GateNote,
  type GateResolution,
  type GateVerdict,
  type ThreadFlowPrefs,
} from './flow-gates';

const JOB = {} as CanvasQueueJob;

function jobOf(fields: {
  readonly kind: string;
  readonly status: string;
  readonly run_id?: string;
  readonly created_at?: string;
}): CanvasQueueJob {
  return {
    run_id: 'r1',
    created_at: '2026-01-01T00:00:00Z',
    ...fields,
  } as unknown as CanvasQueueJob;
}

const BUILD_DONE = jobOf({ kind: 'build', status: 'done' });
const BUILD_RUNNING = jobOf({ kind: 'build', status: 'running' });
const VERIFY_RUNNING = jobOf({ kind: 'verify', status: 'running' });

function makeBuild(overrides: Partial<ThreadBuildState> = {}): ThreadBuildState {
  return {
    stage: 'shape',
    next: { id: 'draft_plan', label: 'Draft plan' },
    rootId: null,
    subtree: [],
    taskCount: 0,
    jobs: [],
    latestRunId: null,
    activeCount: 0,
    failedCount: 0,
    ...overrides,
  };
}

function makeFacts(
  overrides: {
    readonly build?: Partial<ThreadBuildState>;
    readonly pendingPatchCount?: number;
  } = {},
): FlowFacts {
  return {
    build: makeBuild(overrides.build),
    pendingPatchCount: overrides.pendingPatchCount ?? 0,
  };
}

// Everything satisfied by data: the flow is finished.
function finishedFacts(): FlowFacts {
  return makeFacts({
    build: {
      stage: 'done',
      rootId: 'root',
      taskCount: 2,
      jobs: [BUILD_DONE],
      next: { id: 'none', label: '' },
    },
  });
}

function noPrefs(): ThreadFlowPrefs {
  return EMPTY_THREAD_FLOW;
}

function pinned(gate: GateId): ThreadFlowPrefs {
  return { ...EMPTY_THREAD_FLOW, pin: gate };
}

function verdict(gate: GateId, v: GateVerdict['verdict']): GateVerdict {
  return {
    gate,
    checks: [],
    verdict: v,
    reversibility: '',
    confidence: 1,
    reasons: [],
    model: 'test',
  };
}

function statusesOf(view: ReturnType<typeof deriveFlow>): Record<string, string> {
  const out: Record<string, string> = {};
  for (const g of view.gates) {
    out[g.id] = g.status;
  }
  return out;
}

describe('flow-gates constants', () => {
  it('lists gates in order and every mode covers every gate', () => {
    expect(GATE_ORDER).toEqual(['shape', 'plan', 'approve', 'build', 'verify', 'ship']);
    for (const mode of ['manual', 'guided', 'autopilot'] as const) {
      for (const g of GATE_ORDER) {
        expect(MODE_POLICIES[mode][g]).toBeDefined();
      }
    }
  });
});

describe('deriveFlow resolutions', () => {
  it('default guided resolutions per gate', () => {
    const expected: Record<GateId, GateResolution> = {
      shape: 'auto',
      plan: 'auto',
      approve: 'ask',
      build: 'ask',
      verify: 'auto',
      ship: 'ask',
    };
    for (const g of GATE_ORDER) {
      const view = deriveFlow({
        facts: makeFacts(),
        prefs: pinned(g),
        defaultMode: 'guided',
        verdicts: {},
      });
      expect(view.current).toBe(g);
      expect(view.gates.find((x) => x.id === g)?.resolution).toBe(expected[g]);
    }
  });

  it('autopilot auto-runs build but still asks to ship', () => {
    const build = deriveFlow({
      facts: makeFacts(),
      prefs: pinned('build'),
      defaultMode: 'autopilot',
      verdicts: {},
    });
    expect(build.gates.find((g) => g.id === 'build')?.resolution).toBe('ask');
    const verdicts = { build: verdict('build', 'auto') };
    const buildOk = deriveFlow({
      facts: makeFacts(),
      prefs: pinned('build'),
      defaultMode: 'autopilot',
      verdicts,
    });
    expect(buildOk.gates.find((g) => g.id === 'build')?.resolution).toBe('auto');
    const ship = deriveFlow({
      facts: makeFacts(),
      prefs: pinned('ship'),
      defaultMode: 'autopilot',
      verdicts: {},
    });
    expect(ship.gates.find((g) => g.id === 'ship')?.resolution).toBe('ask');
  });

  it('verdict ask overrules policy auto', () => {
    const view = deriveFlow({
      facts: makeFacts(),
      prefs: noPrefs(),
      defaultMode: 'guided',
      verdicts: { shape: verdict('shape', 'ask') },
    });
    expect(view.current).toBe('shape');
    expect(view.gates[0]?.resolution).toBe('ask');
    expect(view.gates[0]?.verdict?.verdict).toBe('ask');
  });

  it('a missing verdict on approve gives ask under policy auto', () => {
    const view = deriveFlow({
      facts: makeFacts({ build: { rootId: 'root', taskCount: 1 } }),
      prefs: noPrefs(),
      defaultMode: 'autopilot',
      verdicts: {},
    });
    expect(view.current).toBe('approve');
    expect(view.gates.find((g) => g.id === 'approve')?.policy).toBe('auto');
    expect(view.gates.find((g) => g.id === 'approve')?.resolution).toBe('ask');
  });

  it('verdict block resolves to block', () => {
    const view = deriveFlow({
      facts: makeFacts(),
      prefs: noPrefs(),
      defaultMode: 'guided',
      verdicts: { shape: verdict('shape', 'block') },
    });
    expect(view.gates[0]?.resolution).toBe('block');
  });

  it('skip policy gives skip and marks the gate overridden', () => {
    const prefs = setGatePolicy(pinned('plan'), 'plan', 'skip');
    const view = deriveFlow({ facts: makeFacts(), prefs, defaultMode: 'guided', verdicts: {} });
    const plan = view.gates.find((g) => g.id === 'plan');
    expect(plan?.resolution).toBe('skip');
    expect(plan?.overridden).toBe(true);
    expect(plan?.policy).toBe('skip');
  });

  it('mode override beats the default mode', () => {
    const prefs = setMode(noPrefs(), 'manual');
    const view = deriveFlow({ facts: makeFacts(), prefs, defaultMode: 'autopilot', verdicts: {} });
    expect(view.mode).toBe('manual');
    expect(view.gates[0]?.policy).toBe('ask');
  });
});

describe('deriveFlow status', () => {
  it('approve built without an approval mark shows skipped', () => {
    const facts = makeFacts({
      build: {
        stage: 'verify',
        rootId: 'root',
        taskCount: 2,
        jobs: [BUILD_DONE],
        next: { id: 'verify', label: 'Verify' },
      },
    });
    const view = deriveFlow({ facts, prefs: noPrefs(), defaultMode: 'guided', verdicts: {} });
    const statuses = statusesOf(view);
    expect(statuses['shape']).toBe('done');
    expect(statuses['plan']).toBe('done');
    expect(statuses['approve']).toBe('skipped');
    expect(statuses['build']).toBe('done');
    expect(statuses['verify']).toBe('current');
    expect(statuses['ship']).toBe('pending');
    expect(view.current).toBe('verify');
  });

  it('an explicit approve done mark shows done', () => {
    const facts = makeFacts({
      build: { rootId: 'root', taskCount: 2, jobs: [BUILD_DONE], stage: 'verify' },
    });
    const prefs = markGate(noPrefs(), 'approve', 'done', 'ok', 't');
    const view = deriveFlow({ facts, prefs, defaultMode: 'guided', verdicts: {} });
    expect(statusesOf(view)['approve']).toBe('done');
  });

  it('a pin makes an earlier gate current and pends everything after it', () => {
    const view = deriveFlow({
      facts: finishedFacts(),
      prefs: pinned('plan'),
      defaultMode: 'guided',
      verdicts: {},
    });
    expect(view.current).toBe('plan');
    const statuses = statusesOf(view);
    expect(statuses['shape']).toBe('done');
    expect(statuses['plan']).toBe('current');
    expect(statuses['approve']).toBe('pending');
    expect(statuses['ship']).toBe('pending');
  });

  it('a mark advances current to the next gate', () => {
    const prefs = markGate(noPrefs(), 'shape', 'done', 'ok', '2026-01-01T00:00:00Z');
    const view = deriveFlow({ facts: makeFacts(), prefs, defaultMode: 'guided', verdicts: {} });
    expect(view.current).toBe('plan');
    expect(statusesOf(view)['shape']).toBe('done');
  });

  it('a skipped mark shows skipped', () => {
    const prefs = markGate(noPrefs(), 'shape', 'skipped', 'not needed', 't');
    const view = deriveFlow({ facts: makeFacts(), prefs, defaultMode: 'guided', verdicts: {} });
    expect(statusesOf(view)['shape']).toBe('skipped');
  });

  it('flow is finished when every gate is passed', () => {
    const view = deriveFlow({
      facts: finishedFacts(),
      prefs: noPrefs(),
      defaultMode: 'guided',
      verdicts: {},
    });
    expect(view.current).toBeNull();
    expect(view.next).toBeNull();
    // approve is built-without-mark here, so it reads as skipped.
    expect(view.gates.every((g) => g.status === 'done' || g.status === 'skipped')).toBe(true);
    expect(view.gates.find((g) => g.id === 'approve')?.status).toBe('skipped');
  });

  it('dataSatisfied follows the gate rules', () => {
    expect(dataSatisfied('shape', makeFacts({ build: { rootId: 'r' } }))).toBe(true);
    expect(dataSatisfied('shape', makeFacts())).toBe(false);
    expect(dataSatisfied('plan', makeFacts({ build: { taskCount: 1 } }))).toBe(true);
    expect(dataSatisfied('approve', makeFacts({ build: { jobs: [BUILD_DONE] } }))).toBe(true);
    expect(dataSatisfied('approve', makeFacts())).toBe(false);
    expect(dataSatisfied('build', makeFacts({ build: { jobs: [JOB], activeCount: 1 } }))).toBe(
      false,
    );
    expect(dataSatisfied('build', makeFacts({ build: { jobs: [JOB], failedCount: 1 } }))).toBe(
      false,
    );
    expect(dataSatisfied('build', makeFacts({ build: { jobs: [BUILD_DONE] } }))).toBe(true);
    expect(dataSatisfied('verify', makeFacts({ build: { stage: 'ship' } }))).toBe(true);
    expect(dataSatisfied('ship', makeFacts({ build: { stage: 'ship' } }))).toBe(false);
    expect(dataSatisfied('ship', makeFacts({ build: { stage: 'done' } }))).toBe(true);
  });

  it('build is satisfied while the trailing verify job runs', () => {
    const facts = makeFacts({
      build: { jobs: [BUILD_DONE, VERIFY_RUNNING], activeCount: 1 },
    });
    expect(dataSatisfied('build', facts)).toBe(true);
    // A verify job alone is not a build.
    expect(dataSatisfied('build', makeFacts({ build: { jobs: [VERIFY_RUNNING] } }))).toBe(false);
    // A build still running is not done.
    expect(dataSatisfied('build', makeFacts({ build: { jobs: [BUILD_RUNNING] } }))).toBe(false);
  });

  it('build only counts the latest run', () => {
    const oldFailed = jobOf({ kind: 'build', status: 'failed', run_id: 'r0' });
    const newDone = jobOf({ kind: 'build', status: 'done', run_id: 'r1' });
    const facts = makeFacts({
      build: { jobs: [oldFailed, newDone], latestRunId: 'r1', failedCount: 0 },
    });
    expect(dataSatisfied('build', facts)).toBe(true);
    const stillFailed = makeFacts({
      build: { jobs: [newDone, jobOf({ kind: 'build', status: 'failed', run_id: 'r1' })] },
    });
    expect(dataSatisfied('build', stillFailed)).toBe(false);
  });

  it('build done plus verify running makes verify current with Watch verify', () => {
    const view = deriveFlow({
      facts: makeFacts({
        build: { rootId: 'r', taskCount: 1, jobs: [BUILD_DONE, VERIFY_RUNNING], activeCount: 1 },
      }),
      prefs: { ...EMPTY_THREAD_FLOW, marks: { approve: 'done' } },
      defaultMode: 'guided',
      verdicts: {},
    });
    expect(view.current).toBe('verify');
    expect(view.gates.find((g) => g.id === 'build')?.status).toBe('done');
    expect(view.next).toEqual({ action: 'open_tracker', label: 'Watch verify' });
  });
});

describe('deriveFlow next action', () => {
  const cases: readonly {
    readonly name: string;
    readonly gate: GateId;
    readonly facts: FlowFacts;
    readonly action: string;
    readonly label: string;
  }[] = [
    { name: 'shape', gate: 'shape', facts: makeFacts(), action: 'draft_plan', label: 'Draft plan' },
    {
      name: 'plan',
      gate: 'plan',
      facts: makeFacts({ build: { rootId: 'r' } }),
      action: 'split_tasks',
      label: 'Split into tasks',
    },
    {
      name: 'approve with pending patches',
      gate: 'approve',
      facts: makeFacts({ pendingPatchCount: 2, build: { rootId: 'r', taskCount: 1 } }),
      action: 'accept_plan',
      label: 'Accept plan',
    },
    {
      name: 'approve without pending patches',
      gate: 'approve',
      facts: makeFacts({ build: { rootId: 'r', taskCount: 1 } }),
      action: 'approve_plan',
      label: 'Approve plan',
    },
    {
      name: 'build while active',
      gate: 'build',
      facts: makeFacts({ build: { jobs: [JOB], activeCount: 1 } }),
      action: 'open_tracker',
      label: 'Watch builds',
    },
    {
      name: 'build with failures',
      gate: 'build',
      facts: makeFacts({ build: { jobs: [JOB], failedCount: 1 } }),
      action: 'retry_run',
      label: 'Retry failed',
    },
    {
      name: 'build otherwise',
      gate: 'build',
      facts: makeFacts({ build: { rootId: 'r', taskCount: 1 } }),
      action: 'build_subtree',
      label: 'Build it',
    },
    {
      name: 'verify with failures',
      gate: 'verify',
      facts: makeFacts({ build: { jobs: [JOB], failedCount: 1 } }),
      action: 'retry_run',
      label: 'Retry failed',
    },
    {
      name: 'verify while a verify job runs',
      gate: 'verify',
      facts: makeFacts({ build: { jobs: [VERIFY_RUNNING], activeCount: 1 } }),
      action: 'open_tracker',
      label: 'Watch verify',
    },
    {
      name: 'verify while a build runs',
      gate: 'verify',
      facts: makeFacts({ build: { jobs: [BUILD_RUNNING], activeCount: 1 } }),
      action: 'open_tracker',
      label: 'Watch builds',
    },
    {
      name: 'verify otherwise',
      gate: 'verify',
      facts: makeFacts({ build: { jobs: [BUILD_DONE] } }),
      action: 'verify',
      label: 'Verify',
    },
    {
      name: 'ship',
      gate: 'ship',
      facts: makeFacts({ build: { stage: 'ship', jobs: [BUILD_DONE] } }),
      action: 'archive_tree',
      label: 'Ship & archive',
    },
  ];

  for (const c of cases) {
    it(`${c.name} -> ${c.action}`, () => {
      const view = deriveFlow({
        facts: c.facts,
        prefs: pinned(c.gate),
        defaultMode: 'guided',
        verdicts: {},
      });
      expect(view.current).toBe(c.gate);
      expect(view.next).toEqual({ action: c.action, label: c.label });
    });
  }

  it('every concrete next action is a known flow action name or approve_plan', () => {
    const known = new Set<string>([...BUILD_FLOW_ACTION_NAMES, 'approve_plan']);
    for (const c of cases) {
      expect(known.has(c.action)).toBe(true);
    }
  });
});

describe('thread flow prefs', () => {
  it('parseThreadFlow on garbage gives the empty prefs', () => {
    expect(parseThreadFlow(null)).toEqual(EMPTY_THREAD_FLOW);
    expect(parseThreadFlow(undefined)).toEqual(EMPTY_THREAD_FLOW);
    expect(parseThreadFlow('')).toEqual(EMPTY_THREAD_FLOW);
    expect(parseThreadFlow('not json{')).toEqual(EMPTY_THREAD_FLOW);
    expect(parseThreadFlow('[1,2,3]')).toEqual(EMPTY_THREAD_FLOW);
    expect(parseThreadFlow('"text"')).toEqual(EMPTY_THREAD_FLOW);
  });

  it('parseThreadFlow drops bad fields and keeps good ones', () => {
    const parsed = parseThreadFlow(
      JSON.stringify({
        mode: 'bogus',
        policies: { plan: 'skip', build: 'nope', nonsense: 'auto' },
        marks: { shape: 'done', verify: 'maybe' },
        pin: 'ghost',
        notes: [{ at: 't', gate: 'shape', action: 'done', reason: 'ok' }, { broken: true }],
      }),
    );
    expect(parsed.mode).toBeNull();
    expect(parsed.policies).toEqual({ plan: 'skip' });
    expect(parsed.marks).toEqual({ shape: 'done' });
    expect(parsed.pin).toBeNull();
    expect(parsed.notes).toEqual([{ at: 't', gate: 'shape', action: 'done', reason: 'ok' }]);
  });

  it('serialize and parse round-trip', () => {
    let prefs = setMode(noPrefs(), 'autopilot');
    prefs = setGatePolicy(prefs, 'build', 'ask');
    prefs = markGate(prefs, 'shape', 'done', 'drafted', 't1');
    expect(parseThreadFlow(serializeThreadFlow(prefs))).toEqual(prefs);
  });

  it('bar defaults to auto and round-trips through serialize and parse', () => {
    expect(EMPTY_THREAD_FLOW.bar).toBe('auto');
    expect(parseThreadFlow(null).bar).toBe('auto');
    for (const bar of ['auto', 'shown', 'hidden'] as const) {
      const prefs = setBarMode(noPrefs(), bar);
      expect(parseThreadFlow(serializeThreadFlow(prefs)).bar).toBe(bar);
    }
  });

  it('an invalid or missing bar parses to auto', () => {
    expect(parseThreadFlow(JSON.stringify({ bar: 'always' })).bar).toBe('auto');
    expect(parseThreadFlow(JSON.stringify({ bar: 1 })).bar).toBe('auto');
    expect(parseThreadFlow(JSON.stringify({ mode: 'guided' })).bar).toBe('auto');
  });

  it('setBarMode replaces only the bar', () => {
    const base = setMode(noPrefs(), 'guided');
    const shown = setBarMode(base, 'shown');
    expect(shown.bar).toBe('shown');
    expect(shown.mode).toBe('guided');
    expect(base.bar).toBe('auto');
    expect(setBarMode(shown, 'auto').bar).toBe('auto');
  });

  it('notes are capped at 20, newest last', () => {
    let prefs: ThreadFlowPrefs = noPrefs();
    for (let i = 0; i < 25; i++) {
      const note: GateNote = { at: `t${i}`, gate: 'shape', action: 'auto', reason: `n${i}` };
      prefs = appendNote(prefs, note);
    }
    expect(prefs.notes.length).toBe(20);
    expect(prefs.notes[0]?.reason).toBe('n5');
    expect(prefs.notes[19]?.reason).toBe('n24');
  });

  it('reopenGate pins the gate and clears its mark and every later mark', () => {
    const prefs: ThreadFlowPrefs = {
      ...noPrefs(),
      marks: { shape: 'done', plan: 'done', approve: 'skipped', build: 'done' },
    };
    const next = reopenGate(prefs, 'plan', 't');
    expect(next.pin).toBe('plan');
    expect(next.marks).toEqual({ shape: 'done' });
    expect(next.notes[next.notes.length - 1]?.action).toBe('reopened');
    expect(next.notes[next.notes.length - 1]?.gate).toBe('plan');
  });

  it('markGate clears a pin on the same gate or an earlier one', () => {
    const pinAtPlan = pinned('plan');
    expect(markGate(pinAtPlan, 'plan', 'done', '', 't').pin).toBeNull();
    expect(markGate(pinned('ship'), 'plan', 'done', '', 't').pin).toBe('ship');
  });

  it('markGate records a note with the mapped action', () => {
    const next = markGate(noPrefs(), 'build', 'skipped', 'manual', 'when');
    expect(next.marks.build).toBe('skipped');
    expect(next.notes).toEqual([
      { at: 'when', gate: 'build', action: 'skipped', reason: 'manual' },
    ]);
  });

  it('setGatePolicy with null removes the override', () => {
    const set = setGatePolicy(noPrefs(), 'plan', 'skip');
    expect(set.policies.plan).toBe('skip');
    const cleared = setGatePolicy(set, 'plan', null);
    expect(cleared.policies.plan).toBeUndefined();
    expect('plan' in cleared.policies).toBe(false);
  });

  it('clearPin removes the pin', () => {
    expect(clearPin(pinned('build')).pin).toBeNull();
  });
});

describe('approvalAfterAccept', () => {
  it('marks approve only when the pending changes cleared on the same thread', () => {
    expect(approvalAfterAccept({ before: 2, after: 0, sameSession: true })).toBe(true);
  });

  it('does not mark when the thread changed, even if the new thread has no pending changes', () => {
    expect(approvalAfterAccept({ before: 2, after: 0, sameSession: false })).toBe(false);
  });

  it('does not mark when changes remain or there was nothing to accept', () => {
    expect(approvalAfterAccept({ before: 2, after: 1, sameSession: true })).toBe(false);
    expect(approvalAfterAccept({ before: 0, after: 0, sameSession: true })).toBe(false);
  });
});
