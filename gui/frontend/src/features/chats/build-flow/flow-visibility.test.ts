import { describe, expect, it } from 'bun:test';
import type { CanvasQueueJob } from '../../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import type { ThreadBuildState } from './build-flow-model';
import {
  EMPTY_THREAD_FLOW,
  deriveFlow,
  markGate,
  type FlowFacts,
  type FlowView,
  type GateId,
  type GateVerdict,
  type ThreadFlowPrefs,
} from './flow-gates';
import {
  flowBarTier,
  flowEngaged,
  type FlowBarDefault,
  type FlowBarTier,
  type FlowVisibilityInput,
} from './flow-visibility';

const BUILD_DONE = { kind: 'build', status: 'done', run_id: 'r1' } as unknown as CanvasQueueJob;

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

/** Builds the derived view the same way the pane does (default guided mode). */
function viewOf(
  facts: FlowFacts,
  prefs: ThreadFlowPrefs,
  verdicts: Partial<Record<GateId, GateVerdict>> = {},
): FlowView {
  return deriveFlow({ facts, prefs, defaultMode: 'guided', verdicts });
}

interface Case {
  readonly name: string;
  readonly expected: FlowBarTier;
  readonly sessionId?: string | null;
  readonly compact?: boolean;
  readonly facts?: FlowFacts;
  readonly prefs?: ThreadFlowPrefs;
  readonly verdicts?: Partial<Record<GateId, GateVerdict>>;
  readonly autopilotPending?: boolean;
  readonly globalDefault?: FlowBarDefault;
  readonly intent?: boolean;
}

const DONE_FACTS = makeFacts({
  build: {
    stage: 'done',
    rootId: 'root',
    taskCount: 2,
    jobs: [BUILD_DONE],
    next: { id: 'none', label: '' },
  },
});

const ACTIVE_FACTS = makeFacts({ build: { rootId: 'root', taskCount: 1 } });
const NEW_FACTS = makeFacts();
const BAR_HIDDEN: ThreadFlowPrefs = { ...EMPTY_THREAD_FLOW, bar: 'hidden' };
const BAR_SHOWN: ThreadFlowPrefs = { ...EMPTY_THREAD_FLOW, bar: 'shown' };

const CASES: readonly Case[] = [
  // Rule 1: no session or compact pane.
  { name: 'rule 1: no session', expected: 'hidden', sessionId: null, facts: ACTIVE_FACTS },
  {
    name: 'rule 1: compact pane beats a root',
    expected: 'hidden',
    compact: true,
    facts: ACTIVE_FACTS,
  },
  {
    name: 'rule 1: compact pane beats shown override',
    expected: 'hidden',
    compact: true,
    prefs: BAR_SHOWN,
  },
  {
    name: 'rule 1: compact pane beats autopilot countdown',
    expected: 'hidden',
    compact: true,
    autopilotPending: true,
  },
  // Rule 2: safety wins over hide.
  {
    name: 'rule 2: autopilot pending beats hide override',
    expected: 'full',
    prefs: BAR_HIDDEN,
    autopilotPending: true,
    facts: NEW_FACTS,
  },
  {
    name: 'rule 2: autopilot pending beats global never',
    expected: 'full',
    globalDefault: 'never',
    autopilotPending: true,
    facts: NEW_FACTS,
  },
  {
    name: 'rule 2: blocked current gate beats hide override',
    expected: 'full',
    prefs: BAR_HIDDEN,
    facts: NEW_FACTS,
    verdicts: { shape: verdict('shape', 'block') },
  },
  {
    name: 'rule 2: blocked current gate beats global never',
    expected: 'full',
    globalDefault: 'never',
    facts: NEW_FACTS,
    verdicts: { shape: verdict('shape', 'block') },
  },
  // Rule 3: hide override or global never.
  {
    name: 'rule 3: hide override on an engaged thread',
    expected: 'hidden',
    prefs: BAR_HIDDEN,
    facts: ACTIVE_FACTS,
  },
  {
    name: 'rule 3: global never on an engaged thread',
    expected: 'hidden',
    globalDefault: 'never',
    facts: ACTIVE_FACTS,
  },
  {
    name: 'rule 3: hide override on a done thread',
    expected: 'hidden',
    prefs: BAR_HIDDEN,
    facts: DONE_FACTS,
  },
  // Rule 4: shown override or global always.
  {
    name: 'rule 4: shown override on a new chat',
    expected: 'full',
    prefs: BAR_SHOWN,
    facts: NEW_FACTS,
  },
  {
    name: 'rule 4: global always on a new chat',
    expected: 'full',
    globalDefault: 'always',
    facts: NEW_FACTS,
  },
  {
    name: 'rule 4: shown override on a done thread is done',
    expected: 'done',
    prefs: BAR_SHOWN,
    facts: DONE_FACTS,
  },
  {
    name: 'rule 4: global always on a done thread is done',
    expected: 'done',
    globalDefault: 'always',
    facts: DONE_FACTS,
  },
  // Rule 5: stage done.
  { name: 'rule 5: done stage on auto', expected: 'done', facts: DONE_FACTS },
  {
    name: 'rule 5: done stage with intent still done',
    expected: 'done',
    facts: DONE_FACTS,
    intent: true,
  },
  // Rule 6: engaged.
  { name: 'rule 6: root present', expected: 'full', facts: ACTIVE_FACTS },
  {
    name: 'rule 6: pending patches only',
    expected: 'full',
    facts: makeFacts({ pendingPatchCount: 1 }),
  },
  {
    name: 'rule 6: jobs only',
    expected: 'full',
    facts: makeFacts({ build: { jobs: [BUILD_DONE] } }),
  },
  {
    name: 'rule 6: a mark',
    expected: 'full',
    facts: NEW_FACTS,
    prefs: markGate(EMPTY_THREAD_FLOW, 'shape', 'skipped', 'not needed', 't'),
  },
  {
    name: 'rule 6: a pin',
    expected: 'full',
    facts: NEW_FACTS,
    prefs: { ...EMPTY_THREAD_FLOW, pin: 'plan' },
  },
  {
    name: 'rule 6: a mode',
    expected: 'full',
    facts: NEW_FACTS,
    prefs: { ...EMPTY_THREAD_FLOW, mode: 'manual' },
  },
  {
    name: 'rule 6: a note',
    expected: 'full',
    facts: NEW_FACTS,
    prefs: markGate(EMPTY_THREAD_FLOW, 'plan', 'done', 'ok', 't'),
  },
  // Rule 7: intent.
  { name: 'rule 7: intent on a new chat', expected: 'suggest', facts: NEW_FACTS, intent: true },
  // Rule 8: otherwise.
  { name: 'rule 8: new chat is hidden', expected: 'hidden', facts: NEW_FACTS, intent: false },
  {
    name: 'rule 8: new chat with no prefs is hidden',
    expected: 'hidden',
    facts: NEW_FACTS,
    prefs: EMPTY_THREAD_FLOW,
  },
  {
    name: 'rule 8: auto bar with empty prefs and no intent is hidden',
    expected: 'hidden',
    prefs: { ...EMPTY_THREAD_FLOW, bar: 'auto' },
    facts: NEW_FACTS,
  },
];

describe('flowBarTier', () => {
  for (const c of CASES) {
    it(c.name, () => {
      const prefs = c.prefs ?? EMPTY_THREAD_FLOW;
      const facts = c.facts ?? NEW_FACTS;
      const input: FlowVisibilityInput = {
        sessionId: c.sessionId === undefined ? 'session-1' : c.sessionId,
        compact: c.compact ?? false,
        facts,
        prefs,
        view: viewOf(facts, prefs, c.verdicts),
        autopilotPending: c.autopilotPending ?? false,
        globalDefault: c.globalDefault ?? 'auto',
        intent: c.intent ?? false,
      };
      expect(flowBarTier(input)).toBe(c.expected);
    });
  }
});

describe('flowEngaged', () => {
  it('is false for a new chat with empty prefs', () => {
    expect(flowEngaged(NEW_FACTS, EMPTY_THREAD_FLOW)).toBe(false);
  });

  it('ignores the bar override on its own', () => {
    expect(flowEngaged(NEW_FACTS, BAR_SHOWN)).toBe(false);
    expect(flowEngaged(NEW_FACTS, BAR_HIDDEN)).toBe(false);
  });

  it('is true for a root, pending patches, or jobs', () => {
    expect(flowEngaged(ACTIVE_FACTS, EMPTY_THREAD_FLOW)).toBe(true);
    expect(flowEngaged(makeFacts({ pendingPatchCount: 2 }), EMPTY_THREAD_FLOW)).toBe(true);
    expect(flowEngaged(makeFacts({ build: { jobs: [BUILD_DONE] } }), EMPTY_THREAD_FLOW)).toBe(true);
  });
});
