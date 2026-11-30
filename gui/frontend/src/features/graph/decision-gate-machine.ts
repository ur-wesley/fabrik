import { api } from '../../lib/api';
import {
  cancelEffect,
  createAsyncDecisionPreset,
  createDecisionMachine,
  errorMessageOf,
  invokeTask,
  notifyEffect,
  type DecisionMachineInstance,
} from '../../lib/decision-machine';
import type {
  CanvasBranch,
  CanvasDecideClassifyOut,
  CanvasDecideCommitOut,
  CanvasDecideCriterion,
  CanvasDecideOptionInput,
  CanvasDecideScoreSuggestions,
  CanvasDecision,
  CanvasWorkingBackwards,
} from '../../types/canvas';

export type DecisionGateState = 'idle' | 'classifying' | 'scoring' | 'saving' | 'committing';

export interface DecisionGateContext {
  readonly thoughtId: string;
  readonly boardId: string;
  readonly classifyOut: CanvasDecideClassifyOut | null;
  readonly error: string | null;
}

export interface DecisionMatrixPayload {
  readonly reversibility: string;
  readonly confidence: number;
  readonly workingBackwards: CanvasWorkingBackwards;
  readonly criteria: readonly CanvasDecideCriterion[];
  readonly options: readonly CanvasDecideOptionInput[];
}

export interface DecisionCommitPayload {
  readonly selectedBranchId: string;
  readonly disagreeAndCommit: string;
  readonly decidedBy: string;
}

export type DecisionGateEvent =
  | { readonly type: 'SYNC_TARGET'; readonly thoughtId: string; readonly boardId: string }
  | { readonly type: 'CLASSIFY'; readonly modelOverride: string }
  | {
      readonly type: 'AUTO_SCORE';
      readonly modelOverride: string;
      readonly options: readonly CanvasDecideOptionInput[];
    }
  | { readonly type: 'SAVE'; readonly matrix: DecisionMatrixPayload }
  | {
      readonly type: 'COMMIT';
      readonly matrix: DecisionMatrixPayload;
      readonly commit: DecisionCommitPayload;
    }
  | { readonly type: '$CLASSIFY_OK'; readonly out: CanvasDecideClassifyOut }
  | { readonly type: '$SCORE_OK'; readonly out: CanvasDecideScoreSuggestions }
  | { readonly type: '$SAVE_OK'; readonly decision: CanvasDecision }
  | { readonly type: '$COMMIT_OK'; readonly out: CanvasDecideCommitOut }
  | { readonly type: '$ERR'; readonly op: string; readonly message: string };

export interface DecisionGateCallbacks {
  readonly onClassified: (out: CanvasDecideClassifyOut) => void;
  readonly onScored: (out: CanvasDecideScoreSuggestions) => void;
  readonly onSaved: (decision: CanvasDecision) => void;
  readonly onCommitted: (out: CanvasDecideCommitOut) => void;
  readonly onError: (op: string, message: string) => void;
}

export function createBranchesLoaderMachine() {
  return createAsyncDecisionPreset<string, readonly CanvasBranch[]>({
    id: 'decision-gate-branches',
    initialData: [],
    run: (boardId) => api.canvasListBranches(boardId),
  });
}

export function createDecisionGateMachine(
  initialThoughtId: string,
  initialBoardId: string,
  callbacks: DecisionGateCallbacks,
): DecisionMachineInstance<DecisionGateState, DecisionGateContext, DecisionGateEvent> {
  const opInvokeId = 'decision-gate-op';

  const syncRule = {
    target: 'idle' as const,
    reenter: true,
    guard: (
      snap: { readonly context: DecisionGateContext },
      ev: Extract<DecisionGateEvent, { readonly type: 'SYNC_TARGET' }>,
    ) => snap.context.thoughtId !== ev.thoughtId || snap.context.boardId !== ev.boardId,
    reduce: (
      snap: { readonly context: DecisionGateContext },
      ev: Extract<DecisionGateEvent, { readonly type: 'SYNC_TARGET' }>,
    ) => ({
      context: {
        thoughtId: ev.thoughtId,
        boardId: ev.boardId,
        classifyOut: snap.context.thoughtId === ev.thoughtId ? snap.context.classifyOut : null,
        error: null,
      },
      effects: [cancelEffect(opInvokeId)],
    }),
  };

  return createDecisionMachine<DecisionGateState, DecisionGateContext, DecisionGateEvent>({
    id: 'decision-gate',
    initial: 'idle',
    initialContext: () => ({
      thoughtId: initialThoughtId,
      boardId: initialBoardId,
      classifyOut: null,
      error: null,
    }),
    states: {
      idle: {
        on: {
          SYNC_TARGET: syncRule,
          CLASSIFY: {
            cooldownMs: 250,
            guard: (snap) => snap.context.thoughtId !== '',
            target: 'classifying',
            reduce: (snap, ev) => ({
              context: { ...snap.context, error: null },
              effects: [
                invokeTask({
                  id: opInvokeId,
                  cancelPrevious: true,
                  run: (ctx) => api.canvasDecideClassifyWithModel(ctx.thoughtId, ev.modelOverride),
                  onOk: (out) => ({ type: '$CLASSIFY_OK', out }),
                  onErr: (err) => ({
                    type: '$ERR',
                    op: 'Classification',
                    message: errorMessageOf(err),
                  }),
                }),
              ],
            }),
          },
          AUTO_SCORE: {
            cooldownMs: 250,
            guard: (snap, ev) => snap.context.thoughtId !== '' && ev.options.length > 0,
            target: 'scoring',
            reduce: (snap, ev) => ({
              context: { ...snap.context, error: null },
              effects: [
                invokeTask({
                  id: opInvokeId,
                  cancelPrevious: true,
                  run: (ctx) =>
                    api.canvasDecideScoreOptions(
                      ctx.thoughtId,
                      ev.modelOverride,
                      JSON.stringify(ev.options),
                    ),
                  onOk: (out) => ({ type: '$SCORE_OK', out }),
                  onErr: (err) => ({
                    type: '$ERR',
                    op: 'Auto-score',
                    message: errorMessageOf(err),
                  }),
                }),
              ],
            }),
          },
          SAVE: {
            cooldownMs: 200,
            guard: (snap, ev) => snap.context.thoughtId !== '' && ev.matrix.options.length > 0,
            target: 'saving',
            reduce: (snap, ev) => ({
              context: { ...snap.context, error: null },
              effects: [
                invokeTask({
                  id: opInvokeId,
                  cancelPrevious: true,
                  run: (ctx) => api.canvasDecideUpsert(ctx.thoughtId, ev.matrix),
                  onOk: (decision) => ({ type: '$SAVE_OK', decision }),
                  onErr: (err) => ({
                    type: '$ERR',
                    op: 'Save matrix',
                    message: errorMessageOf(err),
                  }),
                }),
              ],
            }),
          },
          COMMIT: {
            cooldownMs: 300,
            guard: (snap, ev) =>
              snap.context.thoughtId !== '' &&
              snap.context.boardId !== '' &&
              ev.matrix.options.length > 0 &&
              ev.commit.selectedBranchId.trim() !== '',
            target: 'committing',
            reduce: (snap, ev) => ({
              context: { ...snap.context, error: null },
              effects: [
                invokeTask({
                  id: opInvokeId,
                  cancelPrevious: true,
                  run: async (ctx) => {
                    const savedRes = await api.canvasDecideUpsert(ctx.thoughtId, ev.matrix);
                    if (savedRes.isErr()) {
                      throw savedRes.error;
                    }
                    const commitRes = await api.canvasDecideCommit(
                      ctx.boardId,
                      ctx.thoughtId,
                      savedRes.value,
                      ev.commit,
                    );
                    if (commitRes.isErr()) {
                      throw commitRes.error;
                    }
                    return commitRes.value;
                  },
                  onOk: (out) => ({ type: '$COMMIT_OK', out }),
                  onErr: (err) => ({
                    type: '$ERR',
                    op: 'Commit decision',
                    message: errorMessageOf(err),
                  }),
                }),
              ],
            }),
          },
        },
      },
      classifying: {
        on: {
          SYNC_TARGET: syncRule,
          $CLASSIFY_OK: {
            target: 'idle',
            reduce: (snap, ev) => ({
              context: { ...snap.context, classifyOut: ev.out, error: null },
              effects: [notifyEffect(() => callbacks.onClassified(ev.out), 'classify-ok')],
            }),
          },
          $ERR: {
            target: 'idle',
            reduce: (snap, ev) => ({
              context: { ...snap.context, error: ev.message },
              effects: [notifyEffect(() => callbacks.onError(ev.op, ev.message), 'classify-err')],
            }),
          },
        },
      },
      scoring: {
        on: {
          SYNC_TARGET: syncRule,
          $SCORE_OK: {
            target: 'idle',
            reduce: (snap, ev) => ({
              context: { ...snap.context, error: null },
              effects: [notifyEffect(() => callbacks.onScored(ev.out), 'score-ok')],
            }),
          },
          $ERR: {
            target: 'idle',
            reduce: (snap, ev) => ({
              context: { ...snap.context, error: ev.message },
              effects: [notifyEffect(() => callbacks.onError(ev.op, ev.message), 'score-err')],
            }),
          },
        },
      },
      saving: {
        on: {
          SYNC_TARGET: syncRule,
          $SAVE_OK: {
            target: 'idle',
            reduce: (snap, ev) => ({
              context: { ...snap.context, error: null },
              effects: [notifyEffect(() => callbacks.onSaved(ev.decision), 'save-ok')],
            }),
          },
          $ERR: {
            target: 'idle',
            reduce: (snap, ev) => ({
              context: { ...snap.context, error: ev.message },
              effects: [notifyEffect(() => callbacks.onError(ev.op, ev.message), 'save-err')],
            }),
          },
        },
      },
      committing: {
        on: {
          SYNC_TARGET: syncRule,
          $COMMIT_OK: {
            target: 'idle',
            reduce: (snap, ev) => ({
              context: { ...snap.context, error: null },
              effects: [notifyEffect(() => callbacks.onCommitted(ev.out), 'commit-ok')],
            }),
          },
          $ERR: {
            target: 'idle',
            reduce: (snap, ev) => ({
              context: { ...snap.context, error: ev.message },
              effects: [notifyEffect(() => callbacks.onError(ev.op, ev.message), 'commit-err')],
            }),
          },
        },
      },
    },
  });
}
