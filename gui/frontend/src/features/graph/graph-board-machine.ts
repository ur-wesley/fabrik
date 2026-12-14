import { createSignal } from 'solid-js';
import type { ResultAsync } from '@ur-wesley/ts-prelude/result';
import { createAsyncDecisionPreset } from '../../lib/decision-machine';
import { api } from '../../lib/api';
import type { TeamAgent, TeamSquad, TeamSquadActivity } from '../../lib/api/team-api';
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
  fabrikKeys,
  invalidateCanvasBoard,
  invalidateIssueQueries,
} from '../../lib/queries';
import { queryClient } from '../../lib/query-client';
import type { CanvasACPSession, CanvasBranch, CanvasEdge, CanvasThought } from '../../types/canvas';
import type { DelegatedTask, SessionDiffStat } from '../../types/canvas';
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
  readonly diffStatsList: readonly SessionDiffStat[];
  readonly teamAgentList: readonly TeamAgent[];
  readonly teamSquadList: readonly TeamSquad[];
  readonly delegateList: readonly DelegatedTask[];
  readonly squadActivityList: readonly TeamSquadActivity[];
}

export interface GraphBoardMachineOptions {
  readonly getRepoPath: () => string;
  readonly onBoardResolved: (resolvedBoardId: string) => void;
  readonly onBoardMissing: () => void;
  readonly onBoardLoaded: (payload: GraphBoardLoadedPayload) => void;
  readonly onBoardError: (message: string) => void;
}

async function listSafe<T>(load: () => ResultAsync<readonly T[], Error>): Promise<readonly T[]> {
  try {
    const res = await load();
    return res.isOk() ? [...res.value] : [];
  } catch {
    return [];
  }
}

export async function loadSquadActivity(
  squadIds: readonly string[],
  repo: string,
): Promise<readonly TeamSquadActivity[]> {
  if (squadIds.length === 0) {
    return [];
  }
  const lists = await Promise.all(
    squadIds.map((squadID) => listSafe(() => api.listSquadActivity(squadID, repo, '', 50))),
  );
  const byId = new Map<string, TeamSquadActivity>();
  for (const list of lists) {
    for (const row of list) {
      if (!byId.has(row.id)) {
        byId.set(row.id, row);
      }
    }
  }
  return [...byId.values()].toSorted((a, b) => {
    const diff = (a.created_at ?? '').localeCompare(b.created_at ?? '');
    return diff !== 0 ? diff : a.id.localeCompare(b.id);
  });
}

function getCachedBoard(board: string, repo: string): GraphBoardLoadedPayload | null {
  if (board === '') {
    return null;
  }
  const thoughtList = queryClient.getQueryData<readonly CanvasThought[]>(
    fabrikKeys.canvas.thoughts(board),
  );
  const edgeList = queryClient.getQueryData<readonly CanvasEdge[]>(fabrikKeys.canvas.edges(board));
  const layoutList = queryClient.getQueryData<readonly CanvasPosition[]>(
    fabrikKeys.canvas.layout(board),
  );
  if (thoughtList === undefined || edgeList === undefined || layoutList === undefined) {
    return null;
  }
  const queueList =
    queryClient.getQueryData<readonly CanvasQueueJob[]>(fabrikKeys.canvas.queue(board)) ?? [];
  const branchList =
    queryClient.getQueryData<readonly CanvasBranch[]>(fabrikKeys.canvas.branches(board)) ?? [];
  const sessionList =
    queryClient.getQueryData<readonly CanvasACPSession[]>(fabrikKeys.canvas.sessions(board)) ?? [];
  const outcomeList =
    queryClient.getQueryData<readonly CanvasOutcome[]>(fabrikKeys.canvas.outcomes(board)) ?? [];
  const issueList =
    repo !== ''
      ? (queryClient.getQueryData<readonly Issue[]>(fabrikKeys.issues(repo)) ?? null)
      : null;
  return {
    thoughtList,
    edgeList,
    layoutList,
    queueList,
    branchList,
    sessionList,
    outcomeList,
    issueList,
    diffStatsList: [],
    teamAgentList: [],
    teamSquadList: [],
    delegateList: [],
    squadActivityList: [],
  };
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
        diffStatsList,
        teamAgentList,
        teamSquadList,
        delegateList,
      ] = await Promise.all([
        fetchCanvasThoughts(board),
        fetchCanvasEdges(board),
        fetchCanvasLayout(board),
        fetchQueueJobs(board),
        fetchCanvasBranches(board),
        fetchCanvasACPSessions(board),
        fetchCanvasOutcomes(board),
        repo !== '' ? fetchIssues(repo) : Promise.resolve(null),
        (async (): Promise<readonly SessionDiffStat[]> => {
          try {
            const res = await api.canvasChatSessionDiffStats(board);
            return res.isOk() ? [...res.value] : [];
          } catch {
            return [];
          }
        })(),
        listSafe(() => api.listAgents(false)),
        listSafe(() => api.listSquads(false)),
        listSafe(() => api.canvasChatListBoardDelegates(board)),
      ]);
      const activeSquadIds = [
        ...new Set(
          queueList.map((job) => (job.squad_id ?? '').trim()).filter((squadId) => squadId !== ''),
        ),
      ];
      const squadActivityList = await loadSquadActivity(activeSquadIds, repo);
      return {
        thoughtList,
        edgeList,
        layoutList,
        queueList,
        branchList,
        sessionList,
        outcomeList,
        issueList,
        diffStatsList,
        teamAgentList,
        teamSquadList,
        delegateList,
        squadActivityList,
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

  const loadBoard = async (board: string, silent?: boolean): Promise<void> => {
    if (board === '') {
      return;
    }
    const repo = options.getRepoPath().trim();
    const cached = getCachedBoard(board, repo);
    if (cached !== null) {
      options.onBoardLoaded(cached);
    }
    setSilentRefresh(silent ?? cached !== null);
    loadMachine.send({ type: 'LOAD', input: { board, repo }, force: true });
    await loadMachine.tryWaitFor(
      (snap) => snap.status !== 'loading' && snap.status !== 'revalidating',
    );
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
    loadBoard,
    refreshBoard,
    resolveForRepo,
    cancelAll,
  };
}
