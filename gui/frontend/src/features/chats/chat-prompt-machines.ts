import { api } from '../../lib/api';
import {
  cancelEffect,
  createDecisionMachine,
  delayEffect,
  errorMessageOf,
  invokeTask,
  notifyEffect,
  type DecisionMachineInstance,
} from '../../lib/decision-machine';
import { AUTO_TITLE_POLL_DELAYS_MS, sanitizeAutoTitle } from './chats-types';

export type PromptReplyState = 'idle' | 'submitting';

export type PromptReplyAction =
  | {
      readonly kind: 'question_reply';
      readonly sessionId: string;
      readonly promptId: string;
      readonly answers: Record<string, unknown>;
    }
  | {
      readonly kind: 'question_reject';
      readonly sessionId: string;
      readonly promptId: string;
    }
  | {
      readonly kind: 'permission_reply';
      readonly sessionId: string;
      readonly promptId: string;
      readonly decision: 'once' | 'always' | 'reject';
    };

export interface PromptReplyContext {
  readonly activeSessionId: string | null;
  readonly inFlightPromptId: string | null;
}

export type PromptReplyEvent =
  | { readonly type: 'SYNC_SESSION'; readonly sessionId: string | null }
  | { readonly type: 'SUBMIT'; readonly action: PromptReplyAction }
  | { readonly type: '$DONE'; readonly action: PromptReplyAction }
  | { readonly type: '$FAILED'; readonly action: PromptReplyAction; readonly error: string };

export interface PromptReplyMachineOptions {
  readonly onResolved: (action: PromptReplyAction) => void;
  readonly onFailed: (action: PromptReplyAction, error: string) => void;
}

export function createPromptReplyMachine(
  options: PromptReplyMachineOptions,
): DecisionMachineInstance<PromptReplyState, PromptReplyContext, PromptReplyEvent> {
  const invokeId = 'chat-prompt-reply';

  return createDecisionMachine<PromptReplyState, PromptReplyContext, PromptReplyEvent>({
    id: 'chat-prompt-reply',
    initial: 'idle',
    initialContext: () => ({
      activeSessionId: null,
      inFlightPromptId: null,
    }),
    states: {
      idle: {
        on: {
          SYNC_SESSION: {
            reenter: true,
            reduce: (_snap, ev) => ({
              context: {
                activeSessionId: ev.sessionId,
                inFlightPromptId: null,
              },
              effects: [cancelEffect(invokeId)],
            }),
          },
          SUBMIT: {
            cooldownMs: 250,
            guard: (snap, ev) =>
              ev.action.sessionId.trim() !== '' &&
              (snap.context.activeSessionId === null ||
                snap.context.activeSessionId === ev.action.sessionId),
            target: 'submitting',
            reduce: (snap, ev) => ({
              context: {
                activeSessionId: snap.context.activeSessionId ?? ev.action.sessionId,
                inFlightPromptId: ev.action.promptId,
              },
              effects: [
                invokeTask({
                  id: invokeId,
                  cancelPrevious: true,
                  run: () => {
                    const act = ev.action;
                    if (act.kind === 'question_reply') {
                      return api.canvasChatReplyQuestion(
                        act.sessionId,
                        act.promptId,
                        JSON.stringify(act.answers),
                      );
                    }
                    if (act.kind === 'question_reject') {
                      return api.canvasChatRejectQuestion(act.sessionId, act.promptId);
                    }
                    return api.canvasChatReplyPermission(act.sessionId, act.promptId, act.decision);
                  },
                  onOk: () => ({ type: '$DONE', action: ev.action }),
                  onErr: (err) => ({
                    type: '$FAILED',
                    action: ev.action,
                    error: errorMessageOf(err),
                  }),
                }),
              ],
            }),
          },
        },
      },
      submitting: {
        on: {
          SYNC_SESSION: {
            target: 'idle',
            reenter: true,
            reduce: (_snap, ev) => ({
              context: {
                activeSessionId: ev.sessionId,
                inFlightPromptId: null,
              },
              effects: [cancelEffect(invokeId)],
            }),
          },
          $DONE: {
            target: 'idle',
            guard: (snap, ev) =>
              snap.context.activeSessionId === null ||
              snap.context.activeSessionId === ev.action.sessionId,
            reduce: (snap, ev) => ({
              context: { ...snap.context, inFlightPromptId: null },
              effects: [notifyEffect(() => options.onResolved(ev.action), 'prompt-resolved')],
            }),
          },
          $FAILED: {
            target: 'idle',
            guard: (snap, ev) =>
              snap.context.activeSessionId === null ||
              snap.context.activeSessionId === ev.action.sessionId,
            reduce: (snap, ev) => ({
              context: { ...snap.context, inFlightPromptId: null },
              effects: [notifyEffect(() => options.onFailed(ev.action, ev.error), 'prompt-failed')],
            }),
          },
        },
      },
    },
  });
}

export type AutoTitleState = 'idle' | 'waiting' | 'polling';

export interface AutoTitleContext {
  readonly sessionId: string | null;
  readonly baseline: string;
  readonly step: number;
}

export type AutoTitleEvent =
  | { readonly type: 'START'; readonly sessionId: string; readonly baseline: string }
  | { readonly type: 'STOP' }
  | { readonly type: '$TICK' }
  | { readonly type: '$FETCHED'; readonly title: string }
  | { readonly type: '$FAILED' };

export function createAutoTitleMachine(
  onTitleResolved: (sessionId: string, title: string) => void,
): DecisionMachineInstance<AutoTitleState, AutoTitleContext, AutoTitleEvent> {
  const delayId = 'auto-title-wait';
  const invokeId = 'auto-title-fetch';

  const scheduleStep = (sessionId: string, baseline: string, step: number) => {
    const delayMs = AUTO_TITLE_POLL_DELAYS_MS[step];
    if (delayMs === undefined) {
      return {
        target: 'idle' as const,
        context: { sessionId: null, baseline: '', step: 0 },
      };
    }
    return {
      target: 'waiting' as const,
      reenter: true,
      context: { sessionId, baseline, step },
      effects: [delayEffect<AutoTitleEvent>(delayId, delayMs, { type: '$TICK' })],
    };
  };

  return createDecisionMachine<AutoTitleState, AutoTitleContext, AutoTitleEvent>({
    id: 'chat-auto-title',
    initial: 'idle',
    initialContext: () => ({ sessionId: null, baseline: '', step: 0 }),
    states: {
      idle: {
        on: {
          START: {
            guard: (_snap, ev) => ev.sessionId.trim() !== '' && ev.baseline.trim() !== '',
            reduce: (_snap, ev) => scheduleStep(ev.sessionId, ev.baseline.trim(), 0),
          },
        },
      },
      waiting: {
        on: {
          START: {
            guard: (_snap, ev) => ev.sessionId.trim() !== '' && ev.baseline.trim() !== '',
            reduce: (_snap, ev) => scheduleStep(ev.sessionId, ev.baseline.trim(), 0),
          },
          $TICK: [
            {
              guard: () => typeof document !== 'undefined' && document.hidden,
              reduce: (snap) =>
                snap.context.sessionId === null
                  ? { target: 'idle' }
                  : scheduleStep(
                      snap.context.sessionId,
                      snap.context.baseline,
                      snap.context.step + 1,
                    ),
            },
            {
              target: 'polling',
              reduce: () => ({
                effects: [
                  invokeTask({
                    id: invokeId,
                    cancelPrevious: true,
                    run: (ctx) => {
                      if (ctx.sessionId === null) {
                        throw new Error('Missing session id');
                      }
                      return api.canvasGetACPSession(ctx.sessionId);
                    },
                    onOk: (sess) => ({
                      type: '$FETCHED',
                      title: sanitizeAutoTitle(sess.title ?? ''),
                    }),
                    onErr: () => ({ type: '$FAILED' }),
                  }),
                ],
              }),
            },
          ],
        },
      },
      polling: {
        on: {
          START: {
            guard: (_snap, ev) => ev.sessionId.trim() !== '' && ev.baseline.trim() !== '',
            reduce: (_snap, ev) => scheduleStep(ev.sessionId, ev.baseline.trim(), 0),
          },
          $FETCHED: {
            reduce: (snap, ev) => {
              const sid = snap.context.sessionId;
              if (sid !== null && ev.title !== '' && ev.title !== snap.context.baseline) {
                return {
                  target: 'idle',
                  context: { sessionId: null, baseline: '', step: 0 },
                  effects: [notifyEffect(() => onTitleResolved(sid, ev.title), 'auto-title-ok')],
                };
              }
              if (sid === null) {
                return { target: 'idle', context: { sessionId: null, baseline: '', step: 0 } };
              }
              return scheduleStep(sid, snap.context.baseline, snap.context.step + 1);
            },
          },
          $FAILED: {
            target: 'idle',
            reduce: () => ({ context: { sessionId: null, baseline: '', step: 0 } }),
          },
        },
      },
    },
    onAny: {
      STOP: {
        target: 'idle',
        reenter: true,
        reduce: () => ({
          context: { sessionId: null, baseline: '', step: 0 },
          effects: [cancelEffect(delayId), cancelEffect(invokeId)],
        }),
      },
    },
  });
}
