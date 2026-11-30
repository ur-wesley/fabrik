import { api } from '../../../lib/api';
import type { BuildFlowAction } from './build-flow-actions';
import {
  GATE_LABEL,
  appendNote,
  markGate,
  reopenGate,
  type GateId,
  type GateMark,
  type GateNote,
  type ThreadFlowPrefs,
} from './flow-gates';

export interface FlowRunnerDeps {
  readonly boardId: () => string | null;
  readonly rootId: () => string | null;
  readonly taskCount: () => number;
  readonly pendingPatchCount: () => number;
  readonly runFlow: (action: BuildFlowAction) => void;
  readonly acceptPlan: () => Promise<void>;
  /** The current chat session id. A run that started on another session writes nothing and stops. */
  readonly sessionId: () => string | null;
  /** Writes prefs only while `sessionId` is still the current session (see `useThreadFlowPrefs`). */
  readonly updatePrefsFor: (
    sessionId: string | null,
    fn: (p: ThreadFlowPrefs) => ThreadFlowPrefs,
  ) => void;
  readonly notify: (kind: 'success' | 'error', message: string) => void;
  /** Returns the new task's id, or null when it could not be created and linked. */
  readonly createTaskFromRoot: (boardId: string, rootId: string) => Promise<string | null>;
  readonly now?: () => string;
}

export interface FlowRunner {
  /** Runs a gate's auto resolution. `reasons` come from the gate verdict. */
  readonly runAuto: (gate: GateId, reasons?: readonly string[]) => Promise<void>;
  readonly skip: (gate: GateId) => Promise<void>;
  readonly markDone: (gate: GateId) => void;
  readonly reopen: (gate: GateId) => void;
}

const AUTO_ACTIONS: Readonly<Partial<Record<GateId, BuildFlowAction['name']>>> = {
  build: 'build_subtree',
  verify: 'verify',
  ship: 'archive_tree',
};

/**
 * Creates a task under the plan root with a leads_to edge, so the plan gate has a task to show.
 * Returns the task id, or null when either the thought or the edge could not be created.
 */
export async function createTaskFromRoot(boardId: string, rootId: string): Promise<string | null> {
  const root = await api.canvasGetThought(rootId);
  if (!root.isOk()) {
    return null;
  }
  const created = await api.canvasCreateThought(boardId, {
    BranchID: '',
    Kind: 'task',
    Title: root.value.title,
    Body: root.value.body,
    FileRefsJSON: '[]',
    MetaJSON: '{}',
  });
  if (!created.isOk()) {
    return null;
  }
  const edge = await api.canvasCreateEdge(boardId, rootId, created.value.id, { kind: 'leads_to' });
  if (!edge.isOk()) {
    return null;
  }
  window.dispatchEvent(new CustomEvent('fabrik:graph-changed'));
  return created.value.id;
}

/** Runs and records gate actions for the flow: auto runs for autopilot, skips and manual marks. */
export function createFlowRunner(deps: FlowRunnerDeps): FlowRunner {
  const now = deps.now ?? (() => new Date().toISOString());

  // Each call captures the session it started on; every write and notification checks it.
  const startSession = (): { readonly sid: string | null; readonly stale: () => boolean } => {
    const sid = deps.sessionId();
    return { sid, stale: () => deps.sessionId() !== sid };
  };

  const mark = (sid: string | null, gate: GateId, value: GateMark, reason: string): void => {
    deps.updatePrefsFor(sid, (p) => markGate(p, gate, value, reason, now()));
  };
  const note = (sid: string | null, gate: GateId, reason: string): void => {
    const entry: GateNote = { at: now(), gate, action: 'auto', reason };
    deps.updatePrefsFor(sid, (p) => appendNote(p, entry));
  };

  /**
   * Accepts the pending plan. False when the thread changed (silently) or when some changes were
   * not applied (with an error toast).
   */
  const acceptPending = async (stale: () => boolean): Promise<boolean> => {
    await deps.acceptPlan();
    if (stale()) {
      return false;
    }
    if (deps.pendingPatchCount() === 0) {
      return true;
    }
    deps.notify('error', 'Some plan changes could not be applied');
    return false;
  };

  const runAuto = async (gate: GateId, reasons: readonly string[] = []): Promise<void> => {
    const { sid, stale } = startSession();
    if (gate === 'approve') {
      if (deps.pendingPatchCount() > 0 && !(await acceptPending(stale))) {
        return;
      }
      if (stale()) {
        return;
      }
      const reason = `Auto-approved: ${reasons[0] ?? 'reversible'}`;
      mark(sid, gate, 'done', reason);
      deps.notify('success', reason);
      return;
    }
    const action = AUTO_ACTIONS[gate];
    if (action !== undefined) {
      deps.runFlow({ name: action, target: null });
      const reason = `Auto-run: ${GATE_LABEL[gate]}`;
      note(sid, gate, reason);
      deps.notify('success', reason);
    }
    // Shape and plan are satisfied by data: nothing to run.
  };

  const skip = async (gate: GateId): Promise<void> => {
    const { sid, stale } = startSession();
    if (gate === 'plan') {
      const board = deps.boardId();
      const root = deps.rootId();
      if (board !== null && root !== null && deps.taskCount() === 0) {
        const taskId = await deps.createTaskFromRoot(board, root);
        if (stale()) {
          return;
        }
        if (taskId === null) {
          deps.notify('error', 'Could not create a task from the plan root');
          return;
        }
        mark(sid, gate, 'skipped', 'Skipped: task created from the plan root');
        deps.notify('success', 'Skipped Plan: task created from the root');
        return;
      }
    }
    if (gate === 'approve' && deps.pendingPatchCount() > 0) {
      if (!(await acceptPending(stale))) {
        return;
      }
      if (stale()) {
        return;
      }
      mark(sid, gate, 'skipped', 'Skipped: pending plan accepted');
      deps.notify('success', 'Skipped Approve: plan accepted');
      return;
    }
    mark(sid, gate, 'skipped', 'Skipped');
    deps.notify('success', `Skipped ${GATE_LABEL[gate]}`);
  };

  const markDone = (gate: GateId): void => {
    const { sid } = startSession();
    mark(sid, gate, 'done', 'Marked done');
    deps.notify('success', `${GATE_LABEL[gate]} marked done`);
  };

  const reopen = (gate: GateId): void => {
    const { sid } = startSession();
    deps.updatePrefsFor(sid, (p) => reopenGate(p, gate, now()));
    deps.notify('success', `Reopened ${GATE_LABEL[gate]}`);
  };

  return { runAuto, skip, markDone, reopen };
}
