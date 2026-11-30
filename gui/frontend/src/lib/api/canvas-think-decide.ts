import type { ResultAsync } from '@ur-wesley/ts-prelude/result';
import { CanvasService } from '../../../bindings/github.com/ur-wesley/fabrik/gui/index.js';
import type {
  CanvasDecideClassifyOut as BindingDecideClassifyOut,
  CanvasHandoffCompileOut,
  CanvasHandoffExecuteResult,
} from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import type {
  ThinkBranchDiff,
  ThinkMergeResult,
} from '../../../bindings/github.com/ur-wesley/fabrik/cli/canvasapi/models';
import {
  promoteSpecToJSON,
  type CanvasBranch,
  type CanvasDecideClassifyOut,
  type CanvasDecideCommitInput,
  type CanvasDecideCommitOut,
  type CanvasDecideScoreSuggestions,
  type CanvasDecideUpsertInput,
  type CanvasDecision,
  type CanvasDecisionInput,
  type CanvasMaterializeResult,
  type CanvasPosition,
  type CanvasPromoteResult,
  type CanvasPromoteSpecInput,
  type CanvasThinkClusterOut,
  type CanvasThinkSplitOut,
  type CanvasThinkSplitPart,
} from '../../types/canvas';
import { isPlainRecord, recordBoolean, recordNumber, recordStringArray } from '../record-utils';
import { CANVAS_CORE_MOCK_HANDLERS } from './mock/mock-canvas-core';
import { callResult, requireNonNull, voidMock } from './runtime';

function normalizeSignals(
  rawSignals: unknown,
): CanvasDecideClassifyOut['classification']['signals'] {
  const s = isPlainRecord(rawSignals) ? rawSignals : {};
  const modelUsed = s['model_used'];
  const fallbackUsed = s['fallback_used'];
  const fallbackReason = s['fallback_reason'];
  return {
    virtual: recordBoolean(s, 'virtual', true),
    grounded: recordBoolean(s, 'grounded', false),
    touches_god_node: recordBoolean(s, 'touches_god_node', false),
    god_ids: recordStringArray(s, 'god_ids'),
    communities_crossed: recordNumber(s, 'communities_crossed', 0),
    impacted_symbols: recordNumber(s, 'impacted_symbols', 0),
    touches_public_route: recordBoolean(s, 'touches_public_route', false),
    route_handlers: recordStringArray(s, 'route_handlers'),
    touches_migration: recordBoolean(s, 'touches_migration', false),
    migration_paths: recordStringArray(s, 'migration_paths'),
    heuristic_type1: recordStringArray(s, 'heuristic_type1'),
    heuristic_type2: recordStringArray(s, 'heuristic_type2'),
    model_used: typeof modelUsed === 'string' ? modelUsed : undefined,
    fallback_used: typeof fallbackUsed === 'boolean' ? fallbackUsed : undefined,
    fallback_reason: typeof fallbackReason === 'string' ? fallbackReason : undefined,
  };
}

function normalizeClassifyOut(raw: BindingDecideClassifyOut): CanvasDecideClassifyOut {
  return {
    is_virtual: raw.is_virtual,
    decision: raw.decision ?? null,
    classification: {
      reversibility: raw.classification.reversibility,
      confidence: raw.classification.confidence,
      reasons: raw.classification.reasons ?? [],
      signals: normalizeSignals(raw.classification.signals),
    },
  };
}

function compactStringMap(
  raw: Readonly<Record<string, string | undefined>> | null | undefined,
): Readonly<Record<string, string>> {
  const out: Record<string, string> = {};
  if (!raw) {
    return out;
  }
  for (const [k, v] of Object.entries(raw)) {
    if (typeof v === 'string') {
      out[k] = v;
    }
  }
  return out;
}

export const canvasThinkDecideApi = {
  canvasThinkSplit(thoughtID: string, partsJSON: string): ResultAsync<CanvasThinkSplitOut, Error> {
    return callResult<CanvasThinkSplitOut>(
      async () =>
        requireNonNull(await CanvasService.ThinkSplit(thoughtID, partsJSON), 'CanvasThinkSplit'),
      'CanvasThinkSplit',
      CANVAS_CORE_MOCK_HANDLERS.CanvasThinkSplit,
    );
  },

  canvasThinkSuggestSplit(
    boardID: string,
    thoughtID: string,
    opts?: { readonly provider?: string; readonly model?: string; readonly instruction?: string },
  ): ResultAsync<readonly CanvasThinkSplitPart[], Error> {
    const provider = opts?.provider ?? '';
    const model = opts?.model ?? '';
    const instruction = opts?.instruction ?? '';
    return callResult<readonly CanvasThinkSplitPart[]>(
      async () =>
        (await CanvasService.ThinkSuggestSplit(boardID, thoughtID, provider, model, instruction)) ??
        [],
      'CanvasThinkSuggestSplit',
      CANVAS_CORE_MOCK_HANDLERS.CanvasThinkSuggestSplit,
    );
  },

  canvasThinkCluster(boardID: string): ResultAsync<CanvasThinkClusterOut, Error> {
    return callResult<CanvasThinkClusterOut>(
      async () => requireNonNull(await CanvasService.ThinkCluster(boardID), 'CanvasThinkCluster'),
      'CanvasThinkCluster',
      CANVAS_CORE_MOCK_HANDLERS.CanvasThinkCluster,
    );
  },

  canvasThinkSort(boardID: string, mode: string): ResultAsync<readonly CanvasPosition[], Error> {
    return callResult<readonly CanvasPosition[]>(
      async () => (await CanvasService.ThinkSort(boardID, mode)) ?? [],
      'CanvasThinkSort',
      CANVAS_CORE_MOCK_HANDLERS.CanvasThinkSort,
    );
  },

  canvasThinkCompare(branchAID: string, branchBID: string): ResultAsync<ThinkBranchDiff, Error> {
    return callResult<ThinkBranchDiff>(
      async () =>
        requireNonNull(
          await CanvasService.ThinkCompare(branchAID, branchBID),
          'CanvasThinkCompare',
        ),
      'CanvasThinkCompare',
      CANVAS_CORE_MOCK_HANDLERS.CanvasThinkCompare,
    );
  },

  canvasThinkMerge(
    winnerID: string,
    loserID: string,
    rationale: string,
  ): ResultAsync<ThinkMergeResult, Error> {
    return callResult<ThinkMergeResult>(
      async () =>
        requireNonNull(
          await CanvasService.ThinkMerge(winnerID, loserID, rationale),
          'CanvasThinkMerge',
        ),
      'CanvasThinkMerge',
      CANVAS_CORE_MOCK_HANDLERS.CanvasThinkMerge,
    );
  },

  canvasThinkCreateBranch(
    boardID: string,
    parentBranchID: string,
    name: string,
  ): ResultAsync<CanvasBranch, Error> {
    return callResult<CanvasBranch>(
      async () =>
        requireNonNull(
          await CanvasService.ThinkCreateBranch(boardID, parentBranchID, name),
          'CanvasThinkCreateBranch',
        ),
      'CanvasThinkCreateBranch',
    );
  },

  canvasThinkApplyEvent(boardID: string, eventJSON: string): ResultAsync<string, Error> {
    return callResult<string>(
      () => CanvasService.ThinkApplyEvent(boardID, eventJSON),
      'CanvasThinkApplyEvent',
      CANVAS_CORE_MOCK_HANDLERS.CanvasThinkApplyEvent,
    );
  },

  canvasGetDecision(thoughtID: string): ResultAsync<CanvasDecision | null, Error> {
    return callResult<CanvasDecision | null>(
      () => CanvasService.GetDecision(thoughtID),
      'CanvasGetDecision',
      CANVAS_CORE_MOCK_HANDLERS.CanvasGetDecision,
    );
  },

  canvasUpsertDecision(
    thoughtID: string,
    input: CanvasDecisionInput,
  ): ResultAsync<CanvasDecision, Error> {
    return callResult<CanvasDecision>(
      async () =>
        requireNonNull(
          await CanvasService.UpsertDecision(thoughtID, input),
          'CanvasUpsertDecision',
        ),
      'CanvasUpsertDecision',
    );
  },

  canvasDeleteDecision(thoughtID: string): ResultAsync<void, Error> {
    return callResult<void>(
      () => CanvasService.DeleteDecision(thoughtID),
      'CanvasDeleteDecision',
      voidMock,
    );
  },

  canvasDecideClassify(
    _boardID: string,
    thoughtID: string,
  ): ResultAsync<CanvasDecideClassifyOut, Error> {
    return callResult<CanvasDecideClassifyOut>(
      async () =>
        normalizeClassifyOut(
          requireNonNull(await CanvasService.DecideClassify(thoughtID), 'CanvasDecideClassify'),
        ),
      'CanvasDecideClassify',
      CANVAS_CORE_MOCK_HANDLERS.CanvasDecideClassify,
    );
  },

  canvasDecideClassifyWithModel(
    thoughtID: string,
    modelOverride: string,
  ): ResultAsync<CanvasDecideClassifyOut, Error> {
    return callResult<CanvasDecideClassifyOut>(
      async () =>
        normalizeClassifyOut(
          requireNonNull(
            await CanvasService.DecideClassifyWithModel(thoughtID, modelOverride),
            'CanvasDecideClassifyWithModel',
          ),
        ),
      'CanvasDecideClassifyWithModel',
      CANVAS_CORE_MOCK_HANDLERS.CanvasDecideClassifyWithModel,
    );
  },

  canvasDecideScoreOptions(
    thoughtID: string,
    modelKey: string,
    optionsJSON: string,
  ): ResultAsync<CanvasDecideScoreSuggestions, Error> {
    return callResult<CanvasDecideScoreSuggestions>(
      async () =>
        requireNonNull(
          await CanvasService.DecideScoreOptions(thoughtID, modelKey, optionsJSON),
          'CanvasDecideScoreOptions',
        ),
      'CanvasDecideScoreOptions',
      () => CANVAS_CORE_MOCK_HANDLERS.CanvasDecideScoreOptions([thoughtID, modelKey, optionsJSON]),
    );
  },

  canvasDecideUpsert(
    thoughtID: string,
    input: CanvasDecideUpsertInput,
  ): ResultAsync<CanvasDecision, Error> {
    const wbJSON = JSON.stringify({
      customer_problem: input.workingBackwards.customer_problem,
      press_release: input.workingBackwards.press_release,
      faq_risks: input.workingBackwards.faq_risks,
      reversal_cost: input.workingBackwards.reversal_cost,
    });
    const criteriaJSON = input.criteria.length > 0 ? JSON.stringify(input.criteria) : '';
    const optionsJSON = JSON.stringify(input.options);
    return callResult<CanvasDecision>(
      async () =>
        requireNonNull(
          await CanvasService.DecideUpsert(
            thoughtID,
            input.reversibility,
            input.confidence,
            wbJSON,
            criteriaJSON,
            optionsJSON,
          ),
          'CanvasDecideUpsert',
        ),
      'CanvasDecideUpsert',
      () => CANVAS_CORE_MOCK_HANDLERS.CanvasDecideUpsert([thoughtID, input]),
    );
  },

  canvasDecideCommit(
    boardID: string,
    thoughtID: string,
    _stored: CanvasDecision,
    input: CanvasDecideCommitInput,
  ): ResultAsync<CanvasDecideCommitOut, Error> {
    const decidedAt = new Date().toISOString();
    return callResult<CanvasDecideCommitOut>(
      async () =>
        requireNonNull(
          await CanvasService.DecideCommit(
            thoughtID,
            input.selectedBranchId,
            input.disagreeAndCommit,
            input.decidedBy,
            decidedAt,
          ),
          'CanvasDecideCommit',
        ),
      'CanvasDecideCommit',
      () =>
        CANVAS_CORE_MOCK_HANDLERS.CanvasDecideCommit([
          thoughtID,
          input.selectedBranchId,
          input.disagreeAndCommit,
          input.decidedBy,
          decidedAt,
          boardID,
        ]),
    );
  },

  canvasPromotePlan(
    boardID: string,
    winnerBranchID: string,
    input: CanvasPromoteSpecInput,
  ): ResultAsync<CanvasPromoteResult, Error> {
    const specJSON = promoteSpecToJSON(input);
    return callResult<CanvasPromoteResult>(
      async () =>
        requireNonNull(
          await CanvasService.PromotePlan(boardID, winnerBranchID, specJSON),
          'CanvasPromotePlan',
        ),
      'CanvasPromotePlan',
      CANVAS_CORE_MOCK_HANDLERS.CanvasPromotePlan,
    );
  },

  canvasPromoteRun(
    boardID: string,
    winnerBranchID: string,
    input: CanvasPromoteSpecInput,
  ): ResultAsync<CanvasPromoteResult, Error> {
    const specJSON = promoteSpecToJSON(input);
    return callResult<CanvasPromoteResult>(
      async () =>
        requireNonNull(
          await CanvasService.PromoteRun(boardID, winnerBranchID, specJSON),
          'CanvasPromoteRun',
        ),
      'CanvasPromoteRun',
      CANVAS_CORE_MOCK_HANDLERS.CanvasPromoteRun,
    );
  },

  canvasMaterializeThought(
    boardID: string,
    thoughtID: string,
  ): ResultAsync<CanvasMaterializeResult, Error> {
    return callResult<CanvasMaterializeResult>(
      async () =>
        requireNonNull(
          await CanvasService.MaterializeThought(boardID, thoughtID),
          'CanvasMaterializeThought',
        ),
      'CanvasMaterializeThought',
      CANVAS_CORE_MOCK_HANDLERS.CanvasMaterializeThought,
    );
  },

  canvasHandoffCompile(thoughtID: string): ResultAsync<CanvasHandoffCompileOut, Error> {
    return callResult<CanvasHandoffCompileOut>(
      async () =>
        requireNonNull(await CanvasService.HandoffCompile(thoughtID), 'CanvasHandoffCompile'),
      'CanvasHandoffCompile',
    );
  },

  canvasHandoffExecute(
    thoughtID: string,
    provider: string,
    model: string,
    dryRun = false,
  ): ResultAsync<CanvasHandoffExecuteResult, Error> {
    return callResult<CanvasHandoffExecuteResult>(
      async () =>
        requireNonNull(
          await CanvasService.HandoffExecute(thoughtID, provider, model, dryRun),
          'CanvasHandoffExecute',
        ),
      'CanvasHandoffExecute',
    );
  },

  canvasSyncIssueStatus(boardID: string): ResultAsync<Readonly<Record<string, string>>, Error> {
    return callResult<Readonly<Record<string, string>>>(
      async () => compactStringMap(await CanvasService.SyncIssueStatus(boardID)),
      'CanvasSyncIssueStatus',
    );
  },
};
