/**
 * Pure flow model: gates, policies, modes, and the derived view of where a thread
 * is in its build flow. No UI, no storage. Persistence of per-thread prefs goes
 * through `parseThreadFlow` / `serializeThreadFlow` (stored in `flow_json`).
 */

import { z } from 'zod';
import type { FlowMode } from '../../../types/flow';
import type { ThreadBuildState } from './build-flow-model';

export type { FlowMode };
export type GateId = 'shape' | 'plan' | 'approve' | 'build' | 'verify' | 'ship';
export type GatePolicy = 'auto' | 'ask' | 'skip';

export interface GateCheck {
  readonly id: string;
  readonly ok: boolean;
  readonly severity: 'block' | 'warn';
  readonly message: string;
  readonly fix_action: string;
}

export interface GateVerdict {
  readonly gate: GateId;
  readonly checks: readonly GateCheck[];
  readonly verdict: 'auto' | 'ask' | 'block';
  readonly reversibility: 'type1' | 'type2' | '';
  readonly confidence: number;
  readonly reasons: readonly string[];
  readonly model: string;
}

export const GATE_ORDER: readonly GateId[] = [
  'shape',
  'plan',
  'approve',
  'build',
  'verify',
  'ship',
];

export const GATE_LABEL: Readonly<Record<GateId, string>> = {
  shape: 'Shape',
  plan: 'Plan',
  approve: 'Approve',
  build: 'Build',
  verify: 'Verify',
  ship: 'Ship',
};

export const MODE_LABEL: Readonly<Record<FlowMode, string>> = {
  manual: 'Manual',
  guided: 'Guided',
  autopilot: 'Autopilot',
};

export const MODE_POLICIES: Readonly<Record<FlowMode, Readonly<Record<GateId, GatePolicy>>>> = {
  manual: { shape: 'ask', plan: 'ask', approve: 'ask', build: 'ask', verify: 'ask', ship: 'ask' },
  guided: {
    shape: 'auto',
    plan: 'auto',
    approve: 'auto',
    build: 'ask',
    verify: 'auto',
    ship: 'ask',
  },
  autopilot: {
    shape: 'auto',
    plan: 'auto',
    approve: 'auto',
    build: 'auto',
    verify: 'auto',
    ship: 'ask',
  },
};

export type GateMark = 'done' | 'skipped';

/** Per-thread bar visibility override. 'auto' = derive from the thread. */
export type FlowBarMode = 'auto' | 'shown' | 'hidden';

export interface GateNote {
  readonly at: string;
  readonly gate: GateId;
  readonly action: 'auto' | 'skipped' | 'done' | 'reopened';
  readonly reason: string;
}

export interface ThreadFlowPrefs {
  readonly mode: FlowMode | null; // null = use workflow default
  readonly policies: Partial<Record<GateId, GatePolicy>>;
  readonly marks: Partial<Record<GateId, GateMark>>;
  readonly pin: GateId | null; // "jump back here"
  readonly notes: readonly GateNote[]; // newest last, max 20
  readonly bar: FlowBarMode; // per-thread bar visibility override, 'auto' = derive from the thread
}

const MAX_NOTES = 20;

export const EMPTY_THREAD_FLOW: ThreadFlowPrefs = {
  mode: null,
  policies: {},
  marks: {},
  pin: null,
  notes: [],
  bar: 'auto',
};

const GateIdSchema = z.enum(['shape', 'plan', 'approve', 'build', 'verify', 'ship']);
const FlowModeSchema = z.enum(['manual', 'guided', 'autopilot']);
const GatePolicySchema = z.enum(['auto', 'ask', 'skip']);
const GateMarkSchema = z.enum(['done', 'skipped']);
const FlowBarModeSchema = z.enum(['auto', 'shown', 'hidden']);
const GateNoteSchema = z.object({
  at: z.string(),
  gate: GateIdSchema,
  action: z.enum(['auto', 'skipped', 'done', 'reopened']),
  reason: z.string(),
});
const UnknownRecordSchema = z.record(z.string(), z.unknown());

function isPlainRecord(raw: unknown): raw is Record<string, unknown> {
  return typeof raw === 'object' && raw !== null && !Array.isArray(raw);
}

function parseGateRecord<V>(raw: unknown, valueSchema: z.ZodType<V>): Partial<Record<GateId, V>> {
  const out: Partial<Record<GateId, V>> = {};
  const parsed = UnknownRecordSchema.safeParse(raw);
  if (!parsed.success) {
    return out;
  }
  for (const gate of GATE_ORDER) {
    const value = valueSchema.safeParse(parsed.data[gate]);
    if (value.success) {
      out[gate] = value.data;
    }
  }
  return out;
}

function parseNotes(raw: unknown): readonly GateNote[] {
  if (!Array.isArray(raw)) {
    return [];
  }
  const notes: GateNote[] = [];
  for (const item of raw) {
    const parsed = GateNoteSchema.safeParse(item);
    if (parsed.success) {
      notes.push(parsed.data);
    }
  }
  return notes.slice(-MAX_NOTES);
}

/** Tolerant parse of `flow_json`. Anything unreadable becomes the empty prefs. */
export function parseThreadFlow(raw: string | null | undefined): ThreadFlowPrefs {
  if (raw === null || raw === undefined || raw === '') {
    return EMPTY_THREAD_FLOW;
  }
  let json: unknown;
  try {
    json = JSON.parse(raw);
  } catch {
    return EMPTY_THREAD_FLOW;
  }
  if (!isPlainRecord(json)) {
    return EMPTY_THREAD_FLOW;
  }
  const mode = FlowModeSchema.safeParse(json['mode']);
  const pin = GateIdSchema.safeParse(json['pin']);
  const bar = FlowBarModeSchema.safeParse(json['bar']);
  return {
    mode: mode.success ? mode.data : null,
    policies: parseGateRecord(json['policies'], GatePolicySchema),
    marks: parseGateRecord(json['marks'], GateMarkSchema),
    pin: pin.success ? pin.data : null,
    notes: parseNotes(json['notes']),
    bar: bar.success ? bar.data : 'auto',
  };
}

export function serializeThreadFlow(p: ThreadFlowPrefs): string {
  return JSON.stringify({
    mode: p.mode,
    policies: p.policies,
    marks: p.marks,
    pin: p.pin,
    notes: p.notes,
    bar: p.bar,
  });
}

export function appendNote(p: ThreadFlowPrefs, note: GateNote): ThreadFlowPrefs {
  return { ...p, notes: [...p.notes, note].slice(-MAX_NOTES) };
}

export interface FlowFacts {
  readonly build: ThreadBuildState;
  readonly pendingPatchCount: number;
}

/** True when the gate is satisfied by the thread's data, regardless of marks. */
export function dataSatisfied(gate: GateId, f: FlowFacts): boolean {
  const b = f.build;
  switch (gate) {
    case 'shape':
      return b.rootId !== null;
    case 'plan':
      return b.taskCount > 0;
    case 'approve':
      return b.jobs.length > 0;
    case 'build': {
      // The latest run's build jobs (all thread jobs without a run id). The trailing verify job is not a build.
      const latest = b.latestRunId;
      const buildJobs = b.jobs.filter(
        (j) => j.kind !== 'verify' && (latest === null || (j.run_id ?? '') === latest),
      );
      return buildJobs.length > 0 && buildJobs.every((j) => j.status === 'done');
    }
    case 'verify':
      return b.stage === 'ship' || b.stage === 'done';
    default:
      // ship
      return b.stage === 'done';
  }
}

const ACTIVE_JOB_STATUSES: ReadonlySet<string> = new Set<string>(['queued', 'running']);

export type GateStatus = 'done' | 'skipped' | 'current' | 'pending';
export type GateResolution = 'auto' | 'ask' | 'block' | 'skip';

export interface GateView {
  readonly id: GateId;
  readonly label: string;
  readonly status: GateStatus;
  readonly policy: GatePolicy;
  readonly overridden: boolean;
  readonly resolution: GateResolution | null; // only for the current gate
  readonly verdict: GateVerdict | null;
}

export interface FlowView {
  readonly mode: FlowMode;
  readonly gates: readonly GateView[];
  readonly current: GateId | null; // null = flow finished
  readonly next: { readonly action: string; readonly label: string } | null; // build-flow action name
}

export interface DeriveFlowInput {
  readonly facts: FlowFacts;
  readonly prefs: ThreadFlowPrefs;
  readonly defaultMode: FlowMode;
  readonly verdicts: Partial<Record<GateId, GateVerdict>>;
}

// Gates that need an explicit verdict before an auto policy may run unattended.
const VERDICT_REQUIRED_FOR_AUTO: ReadonlySet<GateId> = new Set<GateId>([
  'approve',
  'build',
  'ship',
]);

function passedByMark(p: ThreadFlowPrefs, g: GateId): boolean {
  return p.marks[g] !== undefined;
}

function isPassed(p: ThreadFlowPrefs, f: FlowFacts, g: GateId): boolean {
  return passedByMark(p, g) || dataSatisfied(g, f);
}

function passedStatus(p: ThreadFlowPrefs, f: FlowFacts, g: GateId): GateStatus {
  const mark = p.marks[g];
  if (mark === 'skipped') {
    return 'skipped';
  }
  if (mark === 'done') {
    return 'done';
  }
  // Built without an approval mark: approval was implicit, so it reads as skipped.
  if (g === 'approve') {
    return 'skipped';
  }
  return dataSatisfied(g, f) ? 'done' : 'pending';
}

function resolveCurrent(
  gate: GateId,
  policy: GatePolicy,
  verdict: GateVerdict | null,
): GateResolution {
  if (verdict?.verdict === 'block') {
    return 'block';
  }
  if (policy === 'skip') {
    return 'skip';
  }
  if (policy === 'ask') {
    return 'ask';
  }
  if (verdict === null && VERDICT_REQUIRED_FOR_AUTO.has(gate)) {
    return 'ask';
  }
  if (verdict?.verdict === 'ask') {
    return 'ask';
  }
  return 'auto';
}

function nextActionFor(
  gate: GateId,
  f: FlowFacts,
): { readonly action: string; readonly label: string } {
  const b = f.build;
  switch (gate) {
    case 'shape':
      return { action: 'draft_plan', label: 'Draft plan' };
    case 'plan':
      return { action: 'split_tasks', label: 'Split into tasks' };
    case 'approve':
      return f.pendingPatchCount > 0
        ? { action: 'accept_plan', label: 'Accept plan' }
        : { action: 'approve_plan', label: 'Approve plan' };
    case 'build':
      if (b.activeCount > 0) {
        return { action: 'open_tracker', label: 'Watch builds' };
      }
      if (b.failedCount > 0) {
        return { action: 'retry_run', label: 'Retry failed' };
      }
      return { action: 'build_subtree', label: 'Build it' };
    case 'verify':
      if (b.failedCount > 0) {
        return { action: 'retry_run', label: 'Retry failed' };
      }
      if (b.jobs.some((j) => j.kind === 'verify' && ACTIVE_JOB_STATUSES.has(j.status))) {
        return { action: 'open_tracker', label: 'Watch verify' };
      }
      if (b.activeCount > 0) {
        return { action: 'open_tracker', label: 'Watch builds' };
      }
      return { action: 'verify', label: 'Verify' };
    default:
      // ship
      return { action: 'archive_tree', label: 'Ship & archive' };
  }
}

/**
 * True when an accepted plan should mark approve done: there were pending changes before the
 * accept, none remain after it, and the thread is still the one the accept started on.
 */
export function approvalAfterAccept(input: {
  readonly before: number;
  readonly after: number;
  readonly sameSession: boolean;
}): boolean {
  return input.sameSession && input.before > 0 && input.after === 0;
}

/**
 * True when the current gate's verdict is in hand, or the gate never auto-runs on one.
 * Autopilot waits for this so it never acts on a verdict that is still missing or stale.
 */
export function currentVerdictReady(view: FlowView): boolean {
  if (view.current === null || !VERDICT_REQUIRED_FOR_AUTO.has(view.current)) {
    return true;
  }
  return view.gates.find((g) => g.id === view.current)?.verdict != null;
}

export function deriveFlow(input: DeriveFlowInput): FlowView {
  const { facts, prefs, verdicts } = input;
  const mode = prefs.mode ?? input.defaultMode;
  const policyOf = (g: GateId): GatePolicy => prefs.policies[g] ?? MODE_POLICIES[mode][g];

  const current: GateId | null =
    prefs.pin ?? GATE_ORDER.find((g) => !isPassed(prefs, facts, g)) ?? null;
  const currentIdx = current === null ? GATE_ORDER.length : GATE_ORDER.indexOf(current);

  const gates: GateView[] = GATE_ORDER.map((g, i): GateView => {
    const policy = policyOf(g);
    const verdict = verdicts[g] ?? null;
    let status: GateStatus;
    if (g === current) {
      status = 'current';
    } else if (i > currentIdx || !isPassed(prefs, facts, g)) {
      status = 'pending';
    } else {
      status = passedStatus(prefs, facts, g);
    }
    return {
      id: g,
      label: GATE_LABEL[g],
      status,
      policy,
      overridden: prefs.policies[g] !== undefined,
      resolution: g === current ? resolveCurrent(g, policy, verdict) : null,
      verdict,
    };
  });

  return {
    mode,
    gates,
    current,
    next: current === null ? null : nextActionFor(current, facts),
  };
}

/**
 * Marks a gate done or skipped. Clears the pin when it sits on this gate or an earlier one.
 * The five-argument signature is fixed by the flow contract, so max-params is suppressed here.
 */
// oxlint-disable-next-line eslint/max-params
export function markGate(
  p: ThreadFlowPrefs,
  gate: GateId,
  mark: GateMark,
  reason: string,
  at: string,
): ThreadFlowPrefs {
  const marks: Partial<Record<GateId, GateMark>> = { ...p.marks, [gate]: mark };
  const pinIdx = p.pin === null ? -1 : GATE_ORDER.indexOf(p.pin);
  const clearPinHere = pinIdx !== -1 && pinIdx <= GATE_ORDER.indexOf(gate);
  const next: ThreadFlowPrefs = { ...p, marks, pin: clearPinHere ? null : p.pin };
  return appendNote(next, {
    at,
    gate,
    action: mark === 'done' ? 'done' : 'skipped',
    reason,
  });
}

/** Pins the gate as current and clears its mark and every later gate's mark. */
export function reopenGate(p: ThreadFlowPrefs, gate: GateId, at: string): ThreadFlowPrefs {
  const fromIdx = GATE_ORDER.indexOf(gate);
  const marks: Partial<Record<GateId, GateMark>> = {};
  for (const g of GATE_ORDER) {
    const mark = p.marks[g];
    if (GATE_ORDER.indexOf(g) < fromIdx && mark !== undefined) {
      marks[g] = mark;
    }
  }
  return appendNote({ ...p, marks, pin: gate }, { at, gate, action: 'reopened', reason: '' });
}

export function setGatePolicy(
  p: ThreadFlowPrefs,
  gate: GateId,
  policy: GatePolicy | null,
): ThreadFlowPrefs {
  const policies: Partial<Record<GateId, GatePolicy>> = { ...p.policies };
  if (policy === null) {
    delete policies[gate];
  } else {
    policies[gate] = policy;
  }
  return { ...p, policies };
}

export function setMode(p: ThreadFlowPrefs, mode: FlowMode | null): ThreadFlowPrefs {
  return { ...p, mode };
}

/** Sets the per-thread bar visibility override. */
export function setBarMode(p: ThreadFlowPrefs, bar: FlowBarMode): ThreadFlowPrefs {
  return { ...p, bar };
}

export function clearPin(p: ThreadFlowPrefs): ThreadFlowPrefs {
  return { ...p, pin: null };
}

/**
 * A pin never clears by itself. When the pinned gate's data is already satisfied, the next
 * action becomes Continue (running it clears the pin); otherwise the view is returned as is.
 */
export function withContinue(view: FlowView, facts: FlowFacts, prefs: ThreadFlowPrefs): FlowView {
  const current = view.current;
  if (current === null || prefs.pin !== current || !dataSatisfied(current, facts)) {
    return view;
  }
  return { ...view, next: { action: 'continue', label: 'Continue' } };
}

/** A verify skip needs an explicit confirmation unless the verdict is a confirmed Type-2 (reversible). */
export function skipNeedsConfirm(
  gate: GateId,
  reversibility: GateVerdict['reversibility'] | undefined,
): boolean {
  return gate === 'verify' && reversibility !== 'type2';
}

/** Warning text for a verify skip that needs confirmation. */
export function skipConfirmMessage(
  reversibility: GateVerdict['reversibility'] | undefined,
): string {
  return reversibility === 'type1'
    ? 'Skipping verification on a risky (Type-1) change'
    : 'Skipping verification on a change not confirmed reversible';
}
