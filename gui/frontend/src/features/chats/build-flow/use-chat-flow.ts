import { createMemo, createSignal } from 'solid-js';
import { toast } from 'solid-sonner';
import { useWorkflowPrefs } from '../../../stores/workflow-prefs';
import type { CanvasChatAgentId } from '../../../types/canvas';
import { createBuildFlowDeps, type CreateBuildFlowDepsInput } from './build-flow-deps';
import {
  isBuildFlowActionName,
  runBuildFlowAction,
  type BuildFlowAction,
} from './build-flow-actions';
import type { ThreadBuildFlow } from './use-thread-build-flow';
import { useThreadBuildFlow } from './use-thread-build-flow';
import { useGateVerdict, useThreadFlowPrefs, type ThreadFlowPrefsStore } from './use-thread-flow';
import { useFlowAutopilot, type AutopilotState } from './use-flow-autopilot';
import { createFlowRunner, createTaskFromRoot, type FlowRunner } from './flow-actions';
import {
  clearPin,
  approvalAfterAccept,
  currentVerdictReady,
  deriveFlow,
  markGate,
  setBarMode,
  setGatePolicy,
  setMode,
  skipConfirmMessage,
  skipNeedsConfirm,
  withContinue,
  type FlowBarMode,
  type FlowFacts,
  type FlowMode,
  type FlowView,
  type GateId,
  type GatePolicy,
  type GateVerdict,
} from './flow-gates';
import { FLOW_AGENT } from './stage-agent';
import { flowBarTier, type FlowBarTier } from './flow-visibility';
import type { FlowSlashCommand } from '../slash-commands';

export interface UseChatFlowOptions {
  readonly boardId: () => string | null;
  readonly sessionId: () => string | null;
  readonly repoPath: () => string | null;
  readonly sending: () => boolean;
  readonly pendingPatchCount: () => number;
  readonly appActions: CreateBuildFlowDepsInput['appActions'];
  readonly sendPrompt: (prompt: string) => void;
  /** Raw plan accept from the pane; the wrapper below records the approval. */
  readonly acceptPlan: () => Promise<void>;
  readonly switchAgent: (agent: CanvasChatAgentId) => Promise<void>;
  /** Compact panes never show the bar. */
  readonly compact: () => boolean;
  /** The thread looks like build work and has at least one turn (see `flowBarTier`). */
  readonly intent: () => boolean;
  /** Active chat provider; used when no explicit build model is configured. */
  readonly chatProvider?: () => string;
  /** Active chat model; used when no explicit build model is configured. */
  readonly chatModel?: () => string;
}

/** Handlers for the stage bar's controls; each one writes the flow prefs or runs through the runner. */
export interface FlowStageHandlers {
  readonly onNext: () => void;
  readonly onCancelAuto: () => void;
  readonly onMode: (m: FlowMode | null) => void;
  readonly onPolicy: (g: GateId, p: GatePolicy | null) => void;
  readonly onSkip: (g: GateId) => void;
  readonly onMarkDone: (g: GateId) => void;
  readonly onReopen: (g: GateId) => void;
  readonly onOpenCanvas: () => void;
  readonly onOpenTracker: () => void;
  readonly onHide: () => void;
}

export interface ChatFlow {
  readonly flow: ThreadBuildFlow;
  readonly flowPrefs: ThreadFlowPrefsStore;
  readonly view: () => FlowView;
  readonly autopilot: AutopilotState;
  readonly runner: FlowRunner;
  /** Runs a flow action without touching the pin (navigation and internal steps). */
  readonly runFlow: (action: BuildFlowAction) => void;
  /** A user-run next action: clears the pin, hands over to the owning agent, then runs. */
  readonly runStep: (action: BuildFlowAction) => void;
  /** Runs the view's next action. */
  readonly onNext: () => void;
  /** Accepts the plan and marks approve done when the pending changes are gone. */
  readonly acceptPlan: () => Promise<void>;
  /** Stage bar handlers, spread onto `FlowStageBar`. */
  readonly stageBar: FlowStageHandlers;
  /** Runs a `/skip`, `/mode` or `/why` composer command in the app. */
  readonly onFlowCommand: (cmd: FlowSlashCommand) => void;
  /** True while `/why` asks the stage bar to open its Why panel. */
  readonly whyOpen: () => boolean;
  /** Which bar the thread shows: nothing, the suggest chip, the full stage bar, or the shipped strip. */
  readonly tier: () => FlowBarTier;
  /** Sets this thread's bar override. */
  readonly setBar: (bar: FlowBarMode) => void;
  /** Shows the bar and drafts the plan (the suggest chip's action). */
  readonly startFlow: () => void;
  /** Hides the "Shipped" strip for this thread until the thread changes. */
  readonly dismissDone: () => void;
  /** Hides the suggest chip for this thread until the thread changes. */
  readonly dismissSuggest: () => void;
  /** Bare `/flow`: hides the bar when it shows, shows it otherwise. */
  readonly toggleBar: () => void;
}

const now = (): string => new Date().toISOString();

/**
 * Wires the chat thread's build flow: flow state, per-thread prefs, the gate verdict, the
 * derived view, the autopilot countdown and the action runner. Must be called inside a reactive owner.
 */
export function useChatFlow(opts: UseChatFlowOptions): ChatFlow {
  const workflow = useWorkflowPrefs();
  const flow = useThreadBuildFlow({
    boardId: opts.boardId,
    sessionId: opts.sessionId,
    pendingPatchCount: opts.pendingPatchCount,
  });
  const flowPrefs = useThreadFlowPrefs({ sessionId: opts.sessionId });

  const facts = (): FlowFacts => ({
    build: flow.state(),
    pendingPatchCount: opts.pendingPatchCount(),
  });
  const defaultMode = (): FlowView['mode'] => workflow.prefs().defaultMode;

  // Pre-view without verdicts: finds the gate whose verdict to fetch, without a reactive loop.
  const preView = createMemo(() =>
    deriveFlow({
      facts: facts(),
      prefs: flowPrefs.prefs(),
      defaultMode: defaultMode(),
      verdicts: {},
    }),
  );
  const verdict = useGateVerdict({
    boardId: opts.boardId,
    rootId: () => flow.state().rootId,
    sessionId: opts.sessionId,
    gate: () => preView().current,
    pendingPatchCount: opts.pendingPatchCount,
    verifySkipped: () => flowPrefs.prefs().marks.verify === 'skipped',
    workflow: workflow.prefs,
  });

  const view = createMemo<FlowView>(() => {
    const f = facts();
    const prefs = flowPrefs.prefs();
    const current = preView().current;
    const v = verdict();
    const verdicts: Partial<Record<GateId, GateVerdict>> = {};
    if (current !== null && v !== null) {
      verdicts[current] = v;
    }
    const derived = deriveFlow({ facts: f, prefs, defaultMode: defaultMode(), verdicts });
    return withContinue(derived, f, prefs);
  });

  // Accepting the plan with pending changes records the approval once they are gone.
  const [accepting, setAccepting] = createSignal(false);
  const acceptPlan = async (): Promise<void> => {
    const sid = opts.sessionId();
    const before = opts.pendingPatchCount();
    setAccepting(true);
    try {
      await opts.acceptPlan();
    } finally {
      setAccepting(false);
    }
    // The pending count read after the await belongs to whichever thread is current now.
    const sameSession = opts.sessionId() === sid;
    if (
      approvalAfterAccept({
        before,
        after: opts.pendingPatchCount(),
        sameSession,
      })
    ) {
      flowPrefs.updateFor(sid, (p) => markGate(p, 'approve', 'done', 'Plan accepted', now()));
    }
  };

  const flowDeps = createBuildFlowDeps({
    boardId: opts.boardId,
    repoPath: opts.repoPath,
    rootId: () => flow.state().rootId,
    latestRunId: () => flow.state().latestRunId,
    jobs: () => flow.state().jobs,
    appActions: opts.appActions,
    sendPrompt: opts.sendPrompt,
    acceptPlan,
    chatProvider: opts.chatProvider,
    chatModel: opts.chatModel,
  });

  const runFlow = (action: BuildFlowAction): void => {
    void runBuildFlowAction(action, flowDeps);
  };
  /** Hands the thread to the step's owning agent first (Draft plan → Architect, Build → Dispatch). */
  const runWithOwner = (action: BuildFlowAction): void => {
    const owner = FLOW_AGENT[action.name];
    void (async () => {
      if (owner !== undefined) {
        await opts.switchAgent(owner);
      }
      runFlow(action);
    })();
  };
  const runStep = (action: BuildFlowAction): void => {
    // A manual action wins over a pending countdown for the gate that was current.
    autopilot.cancel();
    flowPrefs.update(clearPin);
    runWithOwner(action);
  };

  const runner = createFlowRunner({
    boardId: opts.boardId,
    rootId: () => flow.state().rootId,
    taskCount: () => flow.state().taskCount,
    pendingPatchCount: opts.pendingPatchCount,
    runFlow: runWithOwner,
    acceptPlan: opts.acceptPlan,
    sessionId: opts.sessionId,
    updatePrefsFor: flowPrefs.updateFor,
    notify: (kind, message) => {
      if (kind === 'success') {
        toast.success(message);
        return;
      }
      toast.error(message);
    },
    createTaskFromRoot,
  });

  const autopilot = useFlowAutopilot({
    view,
    sessionId: opts.sessionId,
    // Never act on a thread whose prefs are still loading, or before the current gate's verdict is in.
    ready: () => flowPrefs.loaded() && currentVerdictReady(view()),
    sending: () => opts.sending() || accepting(),
    countdownSec: () => workflow.prefs().countdownSec,
    run: (gate, resolution) => {
      if (resolution === 'skip') {
        return runner.skip(gate);
      }
      const reasons = view().gates.find((g) => g.id === gate)?.verdict?.reasons ?? [];
      return runner.runAuto(gate, reasons);
    },
  });

  const onNext = (): void => {
    const next = view().next;
    if (next === null) {
      return;
    }
    autopilot.cancel();
    if (next.action === 'continue') {
      flowPrefs.update(clearPin);
      return;
    }
    if (next.action === 'approve_plan') {
      flowPrefs.update((p) => clearPin(markGate(p, 'approve', 'done', 'Approved by you', now())));
      return;
    }
    if (isBuildFlowActionName(next.action)) {
      runStep({ name: next.action, target: null });
    }
  };

  // Sessions whose "Shipped" strip or suggest chip was dismissed; both stay gone until the thread
  // changes. Not persisted, so a real plan later still shows the bar.
  const [doneDismissedFor, setDoneDismissedFor] = createSignal<string | null>(null);
  const [suggestDismissedFor, setSuggestDismissedFor] = createSignal<string | null>(null);
  const tier = createMemo<FlowBarTier>(() => {
    const sid = opts.sessionId();
    const derived = flowBarTier({
      sessionId: sid,
      compact: opts.compact(),
      facts: facts(),
      prefs: flowPrefs.prefs(),
      view: view(),
      autopilotPending: autopilot.pending() !== null,
      globalDefault: workflow.prefs().flowBar,
      intent: opts.intent(),
    });
    if (derived === 'done' && doneDismissedFor() === sid) {
      return 'hidden';
    }
    if (derived === 'suggest' && suggestDismissedFor() === sid) {
      return 'hidden';
    }
    return derived;
  });
  const setBar = (bar: FlowBarMode): void => {
    flowPrefs.update((p) => setBarMode(p, bar));
  };
  const hideBar = (): void => {
    setBar('hidden');
    toast.message('Build flow hidden', {
      description: 'Type /flow or use the thread menu to show it again',
      action: { label: 'Undo', onClick: () => setBar('auto') },
    });
  };
  const startFlow = (): void => {
    setBar('shown');
    runStep({ name: 'draft_plan', target: null });
  };

  const stageBar: FlowStageHandlers = {
    onNext,
    onCancelAuto: () => autopilot.cancel(),
    onMode: (m) => flowPrefs.update((p) => setMode(p, m)),
    onPolicy: (g, pol) => flowPrefs.update((p) => setGatePolicy(p, g, pol)),
    onSkip: (g) => {
      void runner.skip(g);
    },
    onMarkDone: (g) => runner.markDone(g),
    onReopen: (g) => runner.reopen(g),
    onOpenCanvas: () => runFlow({ name: 'open_canvas', target: null }),
    onOpenTracker: () => runFlow({ name: 'open_tracker', target: null }),
    onHide: hideBar,
  };

  const [whyOpen, setWhyOpen] = createSignal(false);
  /** Skips a gate, asking first when a verify skip is not confirmed reversible. */
  const skipGate = (gate: GateId): void => {
    const reversibility = view().gates.find((g) => g.id === gate)?.verdict?.reversibility;
    if (skipNeedsConfirm(gate, reversibility)) {
      toast.warning(skipConfirmMessage(reversibility), {
        action: {
          label: 'Skip anyway',
          onClick: () => {
            void runner.skip(gate);
          },
        },
      });
      return;
    }
    void runner.skip(gate);
  };
  const onFlowCommand = (cmd: FlowSlashCommand): void => {
    if (cmd.kind === 'skip') {
      if (cmd.invalid !== null) {
        toast.error(
          `Unknown stage "${cmd.invalid}" — use shape, plan, approve, build, verify or ship`,
        );
        return;
      }
      const gate = cmd.gate ?? view().current;
      if (gate !== null) {
        autopilot.cancel();
        skipGate(gate);
      }
      return;
    }
    if (cmd.kind === 'mode') {
      if (cmd.invalid !== null) {
        toast.error(`Unknown mode "${cmd.invalid}" — use manual, guided or autopilot`);
        return;
      }
      const mode = cmd.mode;
      if (mode === null) {
        toast.error('Use /mode manual, guided or autopilot');
        return;
      }
      flowPrefs.update((p) => setMode(p, mode));
      return;
    }
    if (cmd.kind === 'flow') {
      if (cmd.invalid !== null) {
        toast.error(`Unknown option "${cmd.invalid}" — use /flow on, off or auto`);
        return;
      }
      if (cmd.bar !== null) {
        setBar(cmd.bar);
        return;
      }
      // Bare /flow toggles what the thread shows right now.
      const shown = tier() === 'full' || tier() === 'done';
      if (shown) {
        hideBar();
      } else {
        setBar('shown');
      }
      return;
    }
    // Reset on the next tick so a repeated /why opens the panel again.
    setWhyOpen(true);
    queueMicrotask(() => setWhyOpen(false));
  };

  return {
    flow,
    flowPrefs,
    view,
    autopilot,
    runner,
    runFlow,
    runStep,
    onNext,
    acceptPlan,
    stageBar,
    onFlowCommand,
    whyOpen,
    tier,
    setBar,
    startFlow,
    dismissDone: () => setDoneDismissedFor(opts.sessionId()),
    dismissSuggest: () => setSuggestDismissedFor(opts.sessionId()),
    toggleBar: () => onFlowCommand({ kind: 'flow', bar: null, invalid: null }),
  };
}
