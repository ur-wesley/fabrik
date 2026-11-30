import { createEffect } from 'solid-js';
import { api } from '../../../lib/api';
import { createAsyncDecisionPreset } from '../../../lib/decision-machine';
import type { CanvasACPSession, CanvasChatMessage, CanvasThought } from '../../../types/canvas';

export function useChatContextData(input: {
  readonly boardId: () => string | null;
  readonly sessionId: () => string | null;
  readonly session: () => CanvasACPSession | null;
  readonly collapsed: () => boolean;
}) {
  const boardDataMachine = createAsyncDecisionPreset<string, readonly CanvasThought[]>({
    id: 'chat-context-sidebar:board-thoughts',
    run: async (bid) => {
      const res = await api.canvasListThoughts(bid);
      if (!res.isOk()) {
        throw new Error(res.error.message);
      }
      return res.value;
    },
  });

  const messagesMachine = createAsyncDecisionPreset<
    { readonly sid: string; readonly countKey: number },
    readonly CanvasChatMessage[]
  >({
    id: 'chat-context-sidebar:chat-messages',
    run: async ({ sid }) => {
      const res = await api.canvasChatHistory(sid, -1);
      if (!res.isOk()) {
        throw new Error(res.error.message);
      }
      return res.value;
    },
  });

  const thoughts = (): readonly CanvasThought[] => boardDataMachine.context().data ?? [];
  const messages = (): readonly CanvasChatMessage[] => messagesMachine.context().data ?? [];
  const loading = (): boolean =>
    boardDataMachine.status() === 'loading' || boardDataMachine.status() === 'revalidating';
  const loadError = (): string | null => boardDataMachine.context().error;

  const fetchBoardData = (id: string, force = false): void => {
    const cur = boardDataMachine.context().input;
    const active =
      boardDataMachine.status() === 'loading' ||
      boardDataMachine.status() === 'revalidating' ||
      boardDataMachine.status() === 'ready';
    if (!force && cur === id && active) {
      return;
    }
    boardDataMachine.send({ type: 'LOAD', input: id, force });
  };

  const fetchMessages = (sid: string, countKey: number, force = false): void => {
    const cur = messagesMachine.context().input;
    const active =
      messagesMachine.status() === 'loading' ||
      messagesMachine.status() === 'revalidating' ||
      messagesMachine.status() === 'ready';
    if (!force && cur !== null && cur.sid === sid && cur.countKey === countKey && active) {
      return;
    }
    messagesMachine.send({ type: 'LOAD', input: { sid, countKey }, force });
  };

  createEffect(() => {
    if (input.collapsed()) {
      boardDataMachine.send({ type: 'CANCEL' });
      messagesMachine.send({ type: 'CANCEL' });
      return;
    }
    const bid = input.boardId();
    if (bid === null || bid === '') {
      boardDataMachine.send({ type: 'RESET' });
    } else {
      fetchBoardData(bid);
    }
    const sid = input.sessionId();
    const msgCount = input.session()?.message_count ?? 0;
    if (sid === null || sid === '') {
      messagesMachine.send({ type: 'RESET' });
    } else {
      fetchMessages(sid, msgCount);
    }
  });

  return {
    thoughts,
    messages,
    loading,
    loadError,
    fetchBoardData,
    fetchMessages,
  };
}
