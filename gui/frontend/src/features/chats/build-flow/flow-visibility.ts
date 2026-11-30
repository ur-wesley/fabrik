/**
 * Pure visibility tier for the chat build-flow bar. No Solid, no storage. The caller computes
 * `intent` from the thread (flow slash used, architect/dispatch agent, canvas write, has turns).
 */

import type { FlowFacts, FlowView, ThreadFlowPrefs } from './flow-gates';

export type FlowBarTier = 'hidden' | 'suggest' | 'full' | 'done';
export type FlowBarDefault = 'auto' | 'always' | 'never';

export interface FlowVisibilityInput {
  readonly sessionId: string | null;
  readonly compact: boolean;
  readonly facts: FlowFacts;
  readonly prefs: ThreadFlowPrefs;
  readonly view: FlowView;
  readonly autopilotPending: boolean;
  readonly globalDefault: FlowBarDefault;
  /** Thread looks like build work (flow slash used, architect/dispatch agent, canvas write) and has at least one turn. Computed by the caller. */
  readonly intent: boolean;
}

/** True when the thread has real flow data or the user already touched flow controls. */
export function flowEngaged(facts: FlowFacts, prefs: ThreadFlowPrefs): boolean {
  return (
    facts.build.rootId !== null ||
    facts.pendingPatchCount > 0 ||
    facts.build.jobs.length > 0 ||
    Object.keys(prefs.marks).length > 0 ||
    prefs.pin !== null ||
    prefs.mode !== null ||
    prefs.notes.length > 0
  );
}

/** Picks which bar tier to show for a thread; the first matching rule wins. */
export function flowBarTier(input: FlowVisibilityInput): FlowBarTier {
  const { sessionId, compact, facts, prefs, view, autopilotPending, globalDefault, intent } = input;
  if (sessionId === null || compact) {
    return 'hidden';
  }
  const currentGate = view.gates.find((g) => g.id === view.current);
  if (autopilotPending || currentGate?.resolution === 'block') {
    return 'full';
  }
  if (prefs.bar === 'hidden' || globalDefault === 'never') {
    return 'hidden';
  }
  if (prefs.bar === 'shown' || globalDefault === 'always') {
    return facts.build.stage === 'done' ? 'done' : 'full';
  }
  if (facts.build.stage === 'done') {
    return 'done';
  }
  if (flowEngaged(facts, prefs)) {
    return 'full';
  }
  if (intent) {
    return 'suggest';
  }
  return 'hidden';
}
