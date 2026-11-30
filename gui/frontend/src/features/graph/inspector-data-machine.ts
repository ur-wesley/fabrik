import type { CanvasOutcome } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models.js';
import { api } from '../../lib/api';
import { createAsyncDecisionPreset } from '../../lib/decision-machine';
import type { CanvasDecision } from '../../types/canvas';
import type { IssueDetail } from '../../types/issue';

export interface RollupTranscriptItem {
  readonly role: string;
  readonly body: string;
}

export function createRollupTranscriptMachine() {
  return createAsyncDecisionPreset<string, readonly RollupTranscriptItem[]>({
    id: 'inspector-rollup-transcript',
    initialData: [],
    run: async (sessionId) => {
      const res = await api.canvasChatHistory(sessionId, 100);
      if (!res.isOk()) {
        throw res.error;
      }
      return res.value
        .filter((msg) => msg.body.trim() !== '')
        .map((msg) => ({ role: msg.role, body: msg.body }));
    },
  });
}

export function createInspectorIssueMachine() {
  return createAsyncDecisionPreset<
    { readonly repoPath: string; readonly issueId: string },
    IssueDetail | null
  >({
    id: 'inspector-issue',
    initialData: null,
    run: (input) => api.showIssue(input.repoPath, input.issueId),
  });
}

export function createInspectorOutcomesMachine() {
  return createAsyncDecisionPreset<string, readonly CanvasOutcome[]>({
    id: 'inspector-outcomes',
    initialData: [],
    run: (boardId) => api.canvasListOutcomes(boardId),
  });
}

export function createInspectorDecisionMachine() {
  return createAsyncDecisionPreset<string, CanvasDecision | null>({
    id: 'inspector-decision',
    initialData: null,
    run: (thoughtId) => api.canvasGetDecision(thoughtId),
  });
}
