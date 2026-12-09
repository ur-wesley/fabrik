import { toast } from 'solid-sonner';
import { api } from '../../lib/api';
import { CANVAS_CHAT_AGENTS, type CanvasChatAgentId } from '../../types/canvas';
import type { BuildFlowActionName } from './build-flow/build-flow-actions';
import { buildFlowForSlashId, type SlashSubmitDecision } from './slash-commands';

export function agentLabel(id: CanvasChatAgentId): string {
  const found = CANVAS_CHAT_AGENTS.find((entry) => entry.id === id);
  if (found !== undefined) return found.label;
  if (id === 'general' || id === 'dispatch' || id === 'canvas') return 'Build';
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
  readonly runSlashDecision: (decision: SlashSubmitDecision, text: string) => Promise<void>;
} {
  const switchAgent = async (next: CanvasChatAgentId): Promise<void> => {
    if (deps.getAgent() === next) {
      return;
    }
    await deps.handleAgentChange(next);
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

  const runSlashDecision = async (decision: SlashSubmitDecision, text: string): Promise<void> => {
    if (decision.kind === 'flow') {
      if (decision.agent !== null && deps.getAgent() !== decision.agent) {
        await switchAgent(decision.agent);
      }
      const name = buildFlowForSlashId(decision.id);
      if (name !== null) {
        deps.runBuildStep(name);
      }
      return;
    }
    if (decision.kind === 'agent') {
      if (deps.getAgent() !== decision.agent) {
        await switchAgent(decision.agent);
      }
      if (decision.message !== null) {
        await deps.sendMessage(decision.message);
      }
      return;
    }
    // Control commands run inside the composer controller via the typed `api`
    // (worktree/ship/queue/delegate); the handoff never sends their raw text.
    if (decision.kind === 'control') {
      return;
    }
    if (text !== '') {
      await deps.sendMessage(text);
    }
  };

  return { switchAgent, autoHandoff, runSlashDecision };
}
