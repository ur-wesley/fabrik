import { batch } from 'solid-js';
import { joinThinkingBlocks } from '../../components/agent-stream/stream-coalescer';
import { api } from '../../lib/api';
import {
  CANVAS_PATCH_KIND_SESSION,
  type CanvasPatchEvent,
  type CanvasQuestionRequest,
} from '../../types/canvas';
import { patchToStreamEvent } from './canvas-chat-text';
import { applyTodosEvent } from './chat-todos';
import { canvasPatchKindOf, isPatchReplyChunk } from './chats-types';
import type { ChatCenterStateStore } from './use-chat-center-state';

/**
 * RAF-coalesced live stream text/thinking delta buffer and question recommendation fetcher.
 */
export function createLiveStreamIngestor(
  state: ChatCenterStateStore,
  sessionId: () => string | null,
) {
  let liveSeq = 0;
  let pendingReplyDelta = '';
  let pendingThinking: { body: string; id: string; label?: string } | null = null;
  let deltaFlushRaf = 0;

  const commitLiveText = (delta: string): void => {
    if (delta === '') {
      return;
    }
    const stamp = new Date().toISOString();
    state.setEvents((prev) => {
      const last = prev[prev.length - 1];
      if (last !== undefined && last.kind === 'text' && last.label === 'Assistant live') {
        const next = [...prev];
        next[next.length - 1] = { ...last, body: `${last.body}${delta}` };
        return next;
      }
      liveSeq += 1;
      return [
        ...prev,
        {
          id: `live-${liveSeq}`,
          kind: 'text',
          label: 'Assistant live',
          body: delta,
          role: 'assistant',
          timestamp: stamp,
        },
      ];
    });
  };

  const commitLiveThinking = (body: string, id: string, label?: string): void => {
    const stamp = new Date().toISOString();
    state.setEvents((prev) => {
      const last = prev[prev.length - 1];
      if (last !== undefined && last.kind === 'thinking') {
        const next = [...prev];
        next[next.length - 1] = { ...last, body: joinThinkingBlocks(last.body, body) };
        return next;
      }
      return [...prev, { id, kind: 'thinking', label, body, role: 'assistant', timestamp: stamp }];
    });
  };

  const flushPendingDeltas = (): void => {
    if (deltaFlushRaf !== 0) {
      window.cancelAnimationFrame(deltaFlushRaf);
      deltaFlushRaf = 0;
    }
    const thinking = pendingThinking;
    const reply = pendingReplyDelta;
    if (thinking === null && reply === '') {
      return;
    }
    pendingThinking = null;
    pendingReplyDelta = '';
    batch(() => {
      if (thinking !== null) {
        commitLiveThinking(thinking.body, thinking.id, thinking.label);
      }
      if (reply !== '') {
        commitLiveText(reply);
      }
    });
  };

  const discardPendingDeltas = (): void => {
    if (deltaFlushRaf !== 0) {
      window.cancelAnimationFrame(deltaFlushRaf);
      deltaFlushRaf = 0;
    }
    pendingThinking = null;
    pendingReplyDelta = '';
  };

  const scheduleDeltaFlush = (): void => {
    if (typeof window.requestAnimationFrame !== 'function') {
      flushPendingDeltas();
      return;
    }
    if (deltaFlushRaf === 0) {
      deltaFlushRaf = window.requestAnimationFrame(() => {
        deltaFlushRaf = 0;
        flushPendingDeltas();
      });
    }
  };

  const fetchQuestionRecommendation = async (question: CanvasQuestionRequest): Promise<void> => {
    const sid = sessionId();
    if (sid === null) {
      return;
    }
    state.setQuestionRecLoading((prev) => ({ ...prev, [question.id]: true }));
    const res = await api.canvasChatRecommendQuestion(sid, JSON.stringify(question));
    state.setQuestionRecLoading((prev) => {
      const next = { ...prev };
      delete next[question.id];
      return next;
    });
    if (!res.isOk() || res.value === null || sessionId() !== sid) {
      return;
    }
    const rec = res.value;
    state.setQuestionRecs((prev) => ({ ...prev, [question.id]: rec }));
  };

  const ingestPatch = (event: CanvasPatchEvent, turnId?: string): void => {
    // Session metadata is live-only and never a timeline row, usage, or pending-state change.
    if (canvasPatchKindOf(event) === CANVAS_PATCH_KIND_SESSION) {
      return;
    }
    const tokIn = event.tokens_in ?? 0;
    const tokOut = event.tokens_out ?? 0;
    const ctxTok = event.context_tokens ?? tokIn;
    const reasonTok = event.reasoning_tokens ?? 0;
    const crTok = event.cache_read_tokens ?? 0;
    const cwTok = event.cache_write_tokens ?? 0;
    const cost = event.cost_usd ?? 0;
    if (tokIn > 0 || tokOut > 0 || ctxTok > 0 || cost > 0) {
      state.setLiveUsage((prev) => ({
        contextTokens: ctxTok > 0 ? ctxTok : (prev?.contextTokens ?? 0),
        inputTokens: (prev?.inputTokens ?? 0) + tokIn,
        outputTokens: (prev?.outputTokens ?? 0) + tokOut,
        reasoningTokens: (prev?.reasoningTokens ?? 0) + reasonTok,
        cacheReadTokens: (prev?.cacheReadTokens ?? 0) + crTok,
        cacheWriteTokens: (prev?.cacheWriteTokens ?? 0) + cwTok,
        costUSD: (prev?.costUSD ?? 0) + cost,
      }));
    }
    if (event.kind === 'question') {
      const qid = event.task_id ?? event.question?.id ?? '';
      if (event.status === 'pending' && event.question !== undefined && event.question !== null) {
        const q = event.question;
        state.setPendingQuestions((prev) => [...prev.filter((item) => item.id !== q.id), q]);
        void fetchQuestionRecommendation(q);
      } else if (qid !== '' && (event.status === 'replied' || event.status === 'cancelled')) {
        state.setPendingQuestions((prev) => prev.filter((item) => item.id !== qid));
      }
    }
    if (event.kind === 'permission') {
      const pid = event.task_id ?? event.permission?.id ?? '';
      if (
        event.status === 'pending' &&
        event.permission !== undefined &&
        event.permission !== null
      ) {
        const p = event.permission;
        state.setPendingPermissions((prev) => [...prev.filter((item) => item.id !== p.id), p]);
      } else if (pid !== '' && event.status !== 'pending') {
        state.setPendingPermissions((prev) => prev.filter((item) => item.id !== pid));
      }
    }
    if (event.kind === 'focus') {
      const raw = event.title ?? event.detail ?? '';
      const label = raw.trim();
      state.setLiveFocus(label !== '' ? label : null);
      return;
    }
    if (event.kind === 'todos') {
      const activeTurn = turnId ?? 'live';
      state.setTodos((prev) => applyTodosEvent(prev, activeTurn, event.todos ?? null));
    }
    if (isPatchReplyChunk(event)) {
      const delta = typeof event.reply === 'string' ? event.reply : '';
      if (delta !== '') {
        pendingReplyDelta = `${pendingReplyDelta}${delta}`;
        scheduleDeltaFlush();
      }
      return;
    }
    liveSeq += 1;
    const mapped = patchToStreamEvent(event, `live-${liveSeq}`);
    if (mapped === null) {
      return;
    }
    if (mapped.kind === 'thinking') {
      if (mapped.body.trim() === '') {
        return;
      }
      if (pendingReplyDelta !== '') {
        flushPendingDeltas();
      }
      pendingThinking =
        pendingThinking !== null
          ? { ...pendingThinking, body: joinThinkingBlocks(pendingThinking.body, mapped.body) }
          : { body: mapped.body, id: mapped.id, label: mapped.label };
      scheduleDeltaFlush();
      return;
    }
    flushPendingDeltas();
    const stamp = new Date().toISOString();
    if (mapped.kind === 'todos') {
      state.setEvents((prev) => {
        const stamped = { ...mapped, role: 'assistant' as const, timestamp: stamp };
        if (prev.length > 0 && prev[prev.length - 1]?.kind === 'todos') {
          const next = [...prev];
          next[next.length - 1] = stamped;
          return next;
        }
        let lastTodosIdx = -1;
        let lastUserIdx = -1;
        for (let i = 0; i < prev.length; i += 1) {
          const entry = prev[i];
          if (entry === undefined) {
            continue;
          }
          if (entry.role === 'user' || entry.label === 'You') {
            lastUserIdx = i;
          }
          if (entry.kind === 'todos') {
            lastTodosIdx = i;
          }
        }
        if (lastTodosIdx !== -1 && lastTodosIdx > lastUserIdx) {
          const next = [...prev];
          next[lastTodosIdx] = stamped;
          return next;
        }
        return [...prev, stamped];
      });
      return;
    }
    if (mapped.kind === 'focus') {
      return;
    }
    state.setEvents((prev) => [...prev, { ...mapped, role: 'assistant', timestamp: stamp }]);
  };

  return {
    ingestPatch,
    flushPendingDeltas,
    discardPendingDeltas,
  };
}
