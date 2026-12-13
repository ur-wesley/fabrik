import { toast } from 'solid-sonner';
import { api } from '../../lib/api';
import { CANVAS_CHAT_AGENTS, type CanvasChatAgentId } from '../../types/canvas';
import type { BuildFlowActionName } from './build-flow/build-flow-actions';
import { buildFlowForSlashId, type SlashSubmitDecision } from './slash-commands';

export function agentLabel(id: CanvasChatAgentId): string {
  const found = CANVAS_CHAT_AGENTS.find((entry) => entry.id === id);
  if (found !== undefined) return found.label;
  if (id === 'dispatch' || id === 'canvas') return 'Build';
  return id;
}

export function createChatHandoff(deps: {
  readonly getAgent: () => CanvasChatAgentId;
  readonly setAgent: (next: CanvasChatAgentId) => void;
  readonly getSessionId: () => string | null;
  readonly handleAgentChange: (next: CanvasChatAgentId) => Promise<void>;
  readonly sendMessage: (prompt: string) => Promise<void>;
  readonly runBuildStep: (name: BuildFlowActionName) => void;
}): {
  readonly switchAgent: (next: CanvasChatAgentId) => Promise<void>;
  readonly autoHandoff: (next: CanvasChatAgentId, description: string) => Promise<void>;
  /** True when the decision ran (or had nothing to run); false when a redirect or failed switch canceled it. */
  readonly runSlashDecision: (decision: SlashSubmitDecision, text: string) => Promise<boolean>;
} {
  const switchAgent = async (next: CanvasChatAgentId): Promise<void> => {
    if (deps.getAgent() === next) {
      return;
    }
    const sid = deps.getSessionId();
    await deps.handleAgentChange(next);
    if (sid !== deps.getSessionId() || deps.getAgent() !== next) return;
    toast.message(`${agentLabel(next)} agent takes over`, {
      description: 'Handed over for this step',
    });
  };

  const autoHandoff = async (next: CanvasChatAgentId, description: string): Promise<void> => {
    deps.setAgent(next);
    toast.message(`${agentLabel(next)} agent takes over`, { description });
    const sid = deps.getSessionId();
    if (sid === null) {
      return;
    }
    const res = await api.canvasChatSetAgent(sid, next);
    if (!res.isOk()) {
      toast.error(`Agent update failed: ${res.error.message}`);
    }
  };

  const runSlashDecision = async (
    decision: SlashSubmitDecision,
    text: string,
  ): Promise<boolean> => {
    const sid = deps.getSessionId();
    if (decision.kind === 'flow') {
      if (decision.agent !== null && deps.getAgent() !== decision.agent) {
        await switchAgent(decision.agent);
      }
      if (
        sid !== deps.getSessionId() ||
        (decision.agent !== null && deps.getAgent() !== decision.agent)
      )
        return false;
      const name = buildFlowForSlashId(decision.id);
      if (name !== null) {
        deps.runBuildStep(name);
      }
      return true;
    }
    if (decision.kind === 'agent') {
      if (deps.getAgent() !== decision.agent) {
        await switchAgent(decision.agent);
      }
      if (sid !== deps.getSessionId() || deps.getAgent() !== decision.agent) return false;
      if (decision.message !== null) {
        await deps.sendMessage(decision.message);
      }
      return true;
    }
    // Control commands run inside the composer controller via the typed `api`
    // (worktree/ship/queue/delegate); the handoff never sends their raw text.
    if (decision.kind === 'control') {
      return true;
    }
    if (text !== '') {
      await deps.sendMessage(text);
      return true;
    }
    return false;
  };

  return { switchAgent, autoHandoff, runSlashDecision };
}
