import { createEffect, untrack } from 'solid-js';
import type { CanvasChatAgentId } from '../../../types/canvas';
import type { BuildFlowActionName } from './build-flow-actions';
import type { BuildStage } from './build-flow-model';

/** The primary agent that owns each stage of a thread. */
export const STAGE_AGENT: Readonly<Record<BuildStage, CanvasChatAgentId>> = {
  shape: 'canvas',
  plan: 'architect',
  approve: 'architect',
  build: 'dispatch',
  verify: 'dispatch',
  ship: 'dispatch',
  done: 'canvas',
};

/** The agent that should own the thread when a build-flow step runs (navigation steps keep the agent). */
export const FLOW_AGENT: Readonly<Partial<Record<BuildFlowActionName, CanvasChatAgentId>>> = {
  draft_plan: 'architect',
  split_tasks: 'architect',
  build_subtree: 'dispatch',
  verify: 'dispatch',
  retry_run: 'dispatch',
  archive_tree: 'dispatch',
};

/** Composer hint per stage: what to type next, with the commands that move the thread on. */
export const STAGE_PLACEHOLDER: Readonly<Record<BuildStage, string>> = {
  shape: 'Describe an idea… (/discuss, /visualize, /plan)',
  plan: 'Shape the plan… (/plan, /visualize)',
  approve: 'Review the proposal… (/accept, or ask for changes)',
  build: 'Ask about the build… (/status)',
  verify: 'Check the results… (/verify, /status)',
  ship: 'Wrap up… (/ship)',
  done: 'Start the next idea…',
};

/** True only on the edge where an agent turn stops sending (true to false). */
export function turnEnded(prev: boolean, next: boolean): boolean {
  return prev && !next;
}

/**
 * The agent to hand over to when the stage moves from `prev` to `next`, or null.
 * Only real transitions switch, so a manual pick holds until the stage changes again.
 */
export function stageAgentHandoff(
  prev: BuildStage | null,
  next: BuildStage,
  current: CanvasChatAgentId,
): CanvasChatAgentId | null {
  if (prev === null || prev === next) {
    return null;
  }
  const target = STAGE_AGENT[next];
  return target === current ? null : target;
}

export interface UseStageAgentOptions {
  readonly sessionId: () => string | null;
  readonly stage: () => BuildStage;
  readonly loading: () => boolean;
  readonly sending: () => boolean;
  readonly agent: () => CanvasChatAgentId;
  readonly handoff: (agent: CanvasChatAgentId, stage: BuildStage) => void;
}

/**
 * Hands the thread to the stage's agent on stage transitions.
 * Opening a thread only records its stage (no switch), and nothing switches mid-turn:
 * a transition seen while sending is applied once the turn ends.
 */
export function useStageAgent(opts: UseStageAgentOptions): void {
  let session: string | null = null;
  let baseline: BuildStage | null = null;
  let sawLoad = false;
  createEffect(() => {
    const sid = opts.sessionId();
    const loading = opts.loading();
    const stage = opts.stage();
    const sending = opts.sending();
    if (sid !== session) {
      session = sid;
      baseline = null;
      sawLoad = false;
    }
    if (sid === null) {
      return;
    }
    if (loading) {
      sawLoad = true;
      return;
    }
    if (!sawLoad || sending) {
      return;
    }
    if (baseline === null) {
      baseline = stage;
      return;
    }
    const target = stageAgentHandoff(baseline, stage, untrack(opts.agent));
    baseline = stage;
    if (target !== null) {
      opts.handoff(target, stage);
    }
  });
}
