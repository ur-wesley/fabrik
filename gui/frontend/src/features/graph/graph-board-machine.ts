import { createSignal } from 'solid-js';
import { createAsyncDecisionPreset } from '../../lib/decision-machine';
import { ensureProjectBoardForRepo } from '../../lib/canvas-project';
import {
  fetchCanvasACPSessions,
  fetchCanvasBranches,
  fetchCanvasEdges,
  fetchCanvasLayout,
  fetchCanvasOutcomes,
  fetchCanvasThoughts,
  fetchIssues,
  fetchQueueJobs,
  invalidateCanvasBoard,
  invalidateIssueQueries,
} from '../../lib/queries';
import type { CanvasACPSession, CanvasBranch, CanvasEdge, CanvasThought } from '../../types/canvas';
import type {
  CanvasOutcome,
  CanvasPosition,
  CanvasQueueJob,
} from '../../../bindings/github.com/ur-wesley/fabrik/gui/models.js';
import type { Issue } from '../../types/issue';

export interface GraphBoardLoadedPayload {
  readonly thoughtList: readonly CanvasThought[];
  readonly edgeList: readonly CanvasEdge[];
  readonly layoutList: readonly CanvasPosition[];
  readonly queueList: readonly CanvasQueueJob[];
  readonly branchList: readonly CanvasBranch[];
  readonly sessionList: readonly CanvasACPSession[];
  readonly outcomeList: readonly CanvasOutcome[];
  readonly issueList: readonly Issue[] | null;
}

export interface GraphBoardMachineOptions {
  readonly getRepoPath: () => string;
  readonly onBoardResolved: (resolvedBoardId: string) => void;
  readonly onBoardMissing: () => void;
  readonly onBoardLoaded: (payload: GraphBoardLoadedPayload) => void;
  readonly onBoardError: (message: string) => void;
}

/**
 * Coordinates Graph canvas board resolution (`ensureProjectBoardForRepo`) and
 * 8-way parallel board data loading through `createAsyncDecisionPreset` so
 * rapid repo or board switches cancel/drop stale out-of-order responses.
 */
export function createGraphBoardMachine(options: GraphBoardMachineOptions) {
  const [silentRefresh, setSilentRefresh] = createSignal(false);

  const loadMachine = createAsyncDecisionPreset<
    { readonly board: string; readonly repo: string },
    GraphBoardLoadedPayload
  >({
    id: 'graph-view:board-load',
    run: async ({ board, repo }) => {
      const [
        thoughtList,
        edgeList,
        layoutList,
        queueList,
        branchList,
        sessionList,
        outcomeList,
        issueList,
      ] = await Promise.all([
        fetchCanvasThoughts(board),
        fetchCanvasEdges(board),
        fetchCanvasLayout(board),
        fetchQueueJobs(board),
        fetchCanvasBranches(board),
        fetchCanvasACPSessions(board),
        fetchCanvasOutcomes(board),
        repo !== '' ? fetchIssues(repo) : Promise.resolve(null),
      ]);
      return {
        thoughtList,
        edgeList,
        layoutList,
        queueList,
        branchList,
        sessionList,
        outcomeList,
        issueList,
      };
    },
    onTransition: (entry, snap) => {
      if (entry.eventType === '$OK' && snap.context.data !== null) {
        options.onBoardLoaded(snap.context.data);
      } else if (entry.eventType === '$ERR' && snap.context.error !== null) {
        options.onBoardError(snap.context.error);
      }
    },
  });

  const resolveMachine = createAsyncDecisionPreset<string, string | null>({
    id: 'graph-view:board-resolve',
    run: async (repo) => {
      const resolved = await ensureProjectBoardForRepo(repo);
      return resolved?.boardId ?? null;
    },
    onTransition: (entry, snap) => {
      if (entry.eventType === '$OK') {
        const bid = snap.context.data;
        if (bid === null || bid === '') {
          options.onBoardMissing();
        } else {
          options.onBoardResolved(bid);
        }
      }
    },
  });

  const loading = (): boolean => {
    const resolving =
      resolveMachine.status() === 'loading' || resolveMachine.status() === 'revalidating';
    const fetching = loadMachine.status() === 'loading' || loadMachine.status() === 'revalidating';
    return resolving || (fetching && !silentRefresh());
  };

  const refreshBoard = async (board: string, silent = false): Promise<void> => {
    if (board === '') {
      return;
    }
    invalidateCanvasBoard(board);
    const repo = options.getRepoPath().trim();
    if (repo !== '') {
      invalidateIssueQueries(repo);
    }
    setSilentRefresh(silent);
    loadMachine.send({ type: 'LOAD', input: { board, repo }, force: true });
    await loadMachine.tryWaitFor(
      (snap) => snap.status !== 'loading' && snap.status !== 'revalidating',
    );
  };

  const resolveForRepo = async (repo: string): Promise<void> => {
    setSilentRefresh(false);
    resolveMachine.send({ type: 'LOAD', input: repo, force: true });
    await resolveMachine.tryWaitFor(
      (snap) => snap.status !== 'loading' && snap.status !== 'revalidating',
    );
  };

  const cancelAll = (): void => {
    setSilentRefresh(false);
    resolveMachine.send({ type: 'RESET' });
    loadMachine.send({ type: 'RESET' });
  };

  return {
    loading,
    refreshBoard,
    resolveForRepo,
    cancelAll,
  };
}
