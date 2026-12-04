import { createEffect, untrack } from 'solid-js';
import type { AgentStreamEvent } from '../../../components/agent-stream/agent-stream-console';
import {
  extractAgentHandoffFromMarkdown,
  type AgentHandoffDirective,
} from '../../../components/agent-stream/suggested-actions';
import type { CanvasChatAgentId } from '../../../types/canvas';
import { turnEnded } from './stage-agent';

export interface TurnHandoffMatch {
  readonly eventId: string;
  readonly directive: AgentHandoffDirective;
}

/**
 * Finds the last fenced `handoff` directive emitted by the assistant in the most recent turn.
 * Stops scanning at the latest user message so older turns never re-trigger.
 */
export function latestTurnHandoff(events: readonly AgentStreamEvent[]): TurnHandoffMatch | null {
  for (let i = events.length - 1; i >= 0; i -= 1) {
    const item = events[i];
    if (item === undefined) {
      continue;
    }
    if (item.role === 'user' || item.label === 'You') {
      return null;
    }
    if (item.kind !== 'text') {
      continue;
    }
    const directive = extractAgentHandoffFromMarkdown(item.body);
    if (directive !== null) {
      return { eventId: item.id, directive };
    }
  }
  return null;
}

export interface UseAgentHandoffOptions {
  readonly sessionId: () => string | null;
  readonly sending: () => boolean;
  readonly events: () => readonly AgentStreamEvent[];
  readonly agent: () => CanvasChatAgentId;
  readonly handoff: (agent: CanvasChatAgentId, reason?: string) => void;
}

/**
 * Applies an agent-emitted fenced `handoff` directive once a live turn finishes.
 * Never fires on history load or twice for the same assistant message.
 */
export function useAgentHandoff(opts: UseAgentHandoffOptions): void {
  let session: string | null = null;
  let wasSending = false;
  let handledKey = '';
  createEffect(() => {
    const sid = opts.sessionId();
    const sending = opts.sending();
    if (sid !== session) {
      session = sid;
      wasSending = sending;
      handledKey = '';
      return;
    }
    const ended = turnEnded(wasSending, sending);
    wasSending = sending;
    if (!ended || sid === null) {
      return;
    }
    const match = latestTurnHandoff(untrack(opts.events));
    if (match === null) {
      return;
    }
    const key = `${sid}:${match.eventId}`;
    if (key === handledKey) {
      return;
    }
    handledKey = key;
    if (match.directive.agent !== untrack(opts.agent)) {
      opts.handoff(match.directive.agent, match.directive.reason);
    }
  });
}
