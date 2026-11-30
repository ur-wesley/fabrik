import type { ResultAsync } from '@ur-wesley/ts-prelude/result';
import type {
  CanvasBoard,
  CanvasBranch,
  CanvasDropItem,
  CanvasEdge,
  CanvasFeatureGanttSnap,
  CanvasImproveItem,
  CanvasOutcome,
  CanvasPosition,
  CanvasProject,
  CanvasQueueJob,
  CanvasACPSession,
  CanvasThought,
} from '../../bindings/github.com/ur-wesley/fabrik/gui/models';
import { api } from './api';
import type { Issue, IssueDetail } from '../types/issue';
import { queryClient } from './query-client';

const CANVAS_STALE_MS = 5_000;

export const fabrikKeys = {
  all: ['fabrik'] as const,
  issues: (repo: string) => [...fabrikKeys.all, 'issues', repo] as const,
  readyIssues: (repo: string) => [...fabrikKeys.all, 'readyIssues', repo] as const,
  issueDetail: (repo: string, id: string) => [...fabrikKeys.all, 'issue', repo, id] as const,
  canvas: {
    all: ['canvas'] as const,
    projects: () => [...fabrikKeys.canvas.all, 'projects'] as const,
    boards: (projectId: string) => [...fabrikKeys.canvas.all, 'boards', projectId] as const,
    thoughts: (boardId: string) => [...fabrikKeys.canvas.all, 'thoughts', boardId] as const,
    edges: (boardId: string) => [...fabrikKeys.canvas.all, 'edges', boardId] as const,
    layout: (boardId: string) => [...fabrikKeys.canvas.all, 'layout', boardId] as const,
    branches: (boardId: string) => [...fabrikKeys.canvas.all, 'branches', boardId] as const,
    sessions: (boardId: string) => [...fabrikKeys.canvas.all, 'sessions', boardId] as const,
    outcomes: (boardId: string) => [...fabrikKeys.canvas.all, 'outcomes', boardId] as const,
    queue: (boardId: string) => [...fabrikKeys.canvas.all, 'queue', boardId] as const,
    improve: (boardId: string) => [...fabrikKeys.canvas.all, 'improve', boardId] as const,
    gantt: (boardId: string, rootThoughtId: string) =>
      [...fabrikKeys.canvas.all, 'gantt', boardId, rootThoughtId] as const,
    drops: (projectId: string) => [...fabrikKeys.canvas.all, 'drops', projectId] as const,
    acpDiscovery: () => [...fabrikKeys.canvas.all, 'acpDiscovery'] as const,
  },
};

async function unwrapResult<T>(result: ResultAsync<T, unknown>): Promise<T> {
  const settled = await result;
  if (!settled.isOk()) {
    throw settled.error;
  }
  return settled.value;
}

export async function queryIssues(repo: string): Promise<readonly Issue[]> {
  return unwrapResult(api.listIssues(repo));
}

export async function fetchIssues(repo: string): Promise<readonly Issue[]> {
  return cachedFetchQuery(fabrikKeys.issues(repo), () => queryIssues(repo));
}

export async function queryReadyIssueIds(repo: string): Promise<readonly string[]> {
  return unwrapResult(api.readyIssues(repo));
}

export async function fetchReadyIssueIds(repo: string): Promise<readonly string[]> {
  return cachedFetchQuery(fabrikKeys.readyIssues(repo), () => queryReadyIssueIds(repo));
}

export async function fetchIssueDetail(repo: string, id: string): Promise<IssueDetail> {
  return unwrapResult(api.showIssue(repo, id));
}

export async function cachedFetchQuery<T>(
  queryKey: readonly unknown[],
  queryFn: () => Promise<T>,
): Promise<T> {
  return queryClient.fetchQuery({
    queryKey,
    queryFn,
    staleTime: CANVAS_STALE_MS,
  });
}

export async function fetchCanvasProjects(): Promise<readonly CanvasProject[]> {
  return cachedFetchQuery(fabrikKeys.canvas.projects(), () =>
    unwrapResult(api.canvasListProjects()),
  );
}

export async function fetchCanvasBoards(projectId: string): Promise<readonly CanvasBoard[]> {
  return cachedFetchQuery(fabrikKeys.canvas.boards(projectId), () =>
    unwrapResult(api.canvasListBoards(projectId)),
  );
}

export async function fetchDropItems(projectId: string): Promise<readonly CanvasDropItem[]> {
  return cachedFetchQuery(fabrikKeys.canvas.drops(projectId), () =>
    unwrapResult(api.canvasListDropItems(projectId)),
  );
}

export async function fetchDropItemsByBoard(boardId: string): Promise<readonly CanvasDropItem[]> {
  return cachedFetchQuery([...fabrikKeys.canvas.all, 'dropsByBoard', boardId] as const, () =>
    unwrapResult(api.canvasListDropItemsByBoard(boardId)),
  );
}

export async function fetchQueueJobs(
  boardId: string,
  options?: { readonly fresh?: boolean },
): Promise<readonly CanvasQueueJob[]> {
  const key = fabrikKeys.canvas.queue(boardId);
  const load = () => unwrapResult(api.canvasListQueueJobs(boardId));
  if (options?.fresh === true) {
    return queryClient.fetchQuery({
      queryKey: key,
      queryFn: load,
      staleTime: 0,
    });
  }
  return cachedFetchQuery(key, load);
}

export async function queryImproveItems(boardId: string): Promise<readonly CanvasImproveItem[]> {
  return unwrapResult(api.canvasListImproveItems(boardId));
}

export async function fetchImproveItems(boardId: string): Promise<readonly CanvasImproveItem[]> {
  return cachedFetchQuery(fabrikKeys.canvas.improve(boardId), () => queryImproveItems(boardId));
}

export async function fetchFeatureGantt(
  boardId: string,
  rootThoughtId: string,
  options?: { readonly fresh?: boolean },
): Promise<CanvasFeatureGanttSnap> {
  const key = fabrikKeys.canvas.gantt(boardId, rootThoughtId);
  const load = () => unwrapResult(api.canvasFeatureGantt(boardId, rootThoughtId));
  if (options?.fresh === true) {
    return queryClient.fetchQuery({
      queryKey: key,
      queryFn: load,
      staleTime: 0,
    });
  }
  return cachedFetchQuery(key, load);
}

export async function fetchCanvasThoughts(boardId: string): Promise<readonly CanvasThought[]> {
  return cachedFetchQuery(fabrikKeys.canvas.thoughts(boardId), () =>
    unwrapResult(api.canvasListThoughts(boardId)),
  );
}

export async function fetchCanvasBranches(boardId: string): Promise<readonly CanvasBranch[]> {
  return cachedFetchQuery(fabrikKeys.canvas.branches(boardId), () =>
    unwrapResult(api.canvasListBranches(boardId)),
  );
}

export async function fetchCanvasEdges(boardId: string): Promise<readonly CanvasEdge[]> {
  return cachedFetchQuery(fabrikKeys.canvas.edges(boardId), () =>
    unwrapResult(api.canvasListEdges(boardId)),
  );
}

export async function fetchCanvasLayout(boardId: string): Promise<readonly CanvasPosition[]> {
  return cachedFetchQuery(fabrikKeys.canvas.layout(boardId), () =>
    unwrapResult(api.canvasListLayout(boardId)),
  );
}

export async function fetchCanvasOutcomes(boardId: string): Promise<readonly CanvasOutcome[]> {
  return cachedFetchQuery(fabrikKeys.canvas.outcomes(boardId), () =>
    unwrapResult(api.canvasListOutcomes(boardId)),
  );
}

export async function fetchCanvasACPSessions(
  boardId: string,
): Promise<readonly CanvasACPSession[]> {
  return cachedFetchQuery(fabrikKeys.canvas.sessions(boardId), () =>
    unwrapResult(api.canvasListACPSessions(boardId)),
  );
}

function canvasKeyMatches(
  queryKey: readonly unknown[],
  segment: string,
  boardOrProjectId?: string,
): boolean {
  return (
    queryKey.length >= 2 &&
    queryKey[0] === 'canvas' &&
    queryKey[1] === segment &&
    (boardOrProjectId === undefined || queryKey[2] === boardOrProjectId)
  );
}

export function invalidateCanvasProjects(): void {
  void queryClient.invalidateQueries({ queryKey: fabrikKeys.canvas.projects() });
}

export function invalidateCanvasBoards(projectId?: string): void {
  void queryClient.invalidateQueries({
    predicate: (query) => canvasKeyMatches(query.queryKey, 'boards', projectId),
  });
}

export function invalidateDropQueries(projectId?: string): void {
  void queryClient.invalidateQueries({
    predicate: (query) => canvasKeyMatches(query.queryKey, 'drops', projectId),
  });
}

export function invalidateQueueQueries(boardId?: string): void {
  void queryClient.invalidateQueries({
    predicate: (query) => canvasKeyMatches(query.queryKey, 'queue', boardId),
  });
}

export function invalidateImproveQueries(boardId?: string): void {
  void queryClient.invalidateQueries({
    predicate: (query) => canvasKeyMatches(query.queryKey, 'improve', boardId),
  });
}

export function invalidateOutcomeQueries(boardId?: string): void {
  void queryClient.invalidateQueries({
    predicate: (query) => canvasKeyMatches(query.queryKey, 'outcomes', boardId),
  });
}

export function invalidateCanvasBoard(boardId: string): void {
  void queryClient.invalidateQueries({ queryKey: fabrikKeys.canvas.thoughts(boardId) });
  void queryClient.invalidateQueries({ queryKey: fabrikKeys.canvas.edges(boardId) });
  void queryClient.invalidateQueries({ queryKey: fabrikKeys.canvas.layout(boardId) });
  void queryClient.invalidateQueries({ queryKey: fabrikKeys.canvas.branches(boardId) });
  void queryClient.invalidateQueries({ queryKey: fabrikKeys.canvas.sessions(boardId) });
  invalidateQueueQueries(boardId);
  invalidateImproveQueries(boardId);
  invalidateOutcomeQueries(boardId);
}

export function invalidateIssueQueries(repo?: string): void {
  void queryClient.invalidateQueries({
    predicate: (query) => {
      if (query.queryKey[0] !== 'fabrik') {
        return false;
      }
      if (repo === undefined) {
        return query.queryKey[1] === 'issues' || query.queryKey[1] === 'readyIssues';
      }
      return (
        (query.queryKey[1] === 'issues' || query.queryKey[1] === 'readyIssues') &&
        query.queryKey[2] === repo
      );
    },
  });
}
