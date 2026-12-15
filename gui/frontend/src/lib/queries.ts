import type { ResultAsync } from '@ur-wesley/ts-prelude/result';
import type {
  CanvasBoard,
  CanvasBranch,
  CanvasChatMessage,
  CanvasDecision,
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
import type { ListMemoryOptions } from './api/issues-memory';
import type { GraphStatus, SnapshotResult } from '../types/graph';
import type { CanvasACPDiscovery, CanvasConfigPublic, CanvasModel } from '../types/canvas';
import type { Issue, IssueDetail } from '../types/issue';
import type { MemListPage, MemTimeline, Observation } from '../types/memory';
import { queryClient } from './query-client';

const CANVAS_STALE_MS = 30_000;

export const fabrikKeys = {
  all: ['fabrik'] as const,
  issues: (repo: string) => [...fabrikKeys.all, 'issues', repo] as const,
  readyIssues: (repo: string) => [...fabrikKeys.all, 'readyIssues', repo] as const,
  issueDetail: (repo: string, id: string) => [...fabrikKeys.all, 'issue', repo, id] as const,
  codegraph: {
    all: ['codegraph'] as const,
    status: (repo: string) => [...fabrikKeys.codegraph.all, 'status', repo] as const,
    snapshot: (repo: string, includeExternal = false) =>
      [...fabrikKeys.codegraph.all, 'snapshot', repo, includeExternal] as const,
  },
  memory: {
    all: ['memory'] as const,
    listPage: (repo: string, opts: ListMemoryOptions) =>
      [
        ...fabrikKeys.memory.all,
        'listPage',
        repo,
        opts.project ?? '',
        opts.kind ?? '',
        opts.limit,
        opts.offset,
      ] as const,
    detail: (repo: string, id: string) => [...fabrikKeys.memory.all, 'detail', repo, id] as const,
    timeline: (repo: string, id: string, window: number, query: string) =>
      [...fabrikKeys.memory.all, 'timeline', repo, id, window, query] as const,
  },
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
    decision: (thoughtId: string) => [...fabrikKeys.canvas.all, 'decision', thoughtId] as const,
    gantt: (boardId: string, rootThoughtId: string) =>
      [...fabrikKeys.canvas.all, 'gantt', boardId, rootThoughtId] as const,
    drops: (projectId: string) => [...fabrikKeys.canvas.all, 'drops', projectId] as const,
    dropsByBoard: (boardId: string) => [...fabrikKeys.canvas.all, 'dropsByBoard', boardId] as const,
    acpConfig: () => [...fabrikKeys.canvas.all, 'config'] as const,
    acpModelsRoot: () => [...fabrikKeys.canvas.all, 'models'] as const,
    acpModels: (provider: string) => [...fabrikKeys.canvas.all, 'models', provider] as const,
    acpDiscovery: () => [...fabrikKeys.canvas.all, 'acpDiscovery'] as const,
    chatThreads: (projectId: string, boardId: string, repo: string) =>
      [...fabrikKeys.canvas.all, 'chatThreads', projectId, boardId, repo] as const,
    chatHistory: (sessionId: string, limit: number) =>
      [...fabrikKeys.canvas.all, 'chatHistory', sessionId, limit] as const,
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

export async function fetchIssueDetail(
  repo: string,
  id: string,
  options?: { readonly fresh?: boolean },
): Promise<IssueDetail> {
  return cachedFetchQuery(
    fabrikKeys.issueDetail(repo, id),
    () => unwrapResult(api.showIssue(repo, id)),
    options,
  );
}

export async function cachedFetchQuery<T>(
  queryKey: readonly unknown[],
  queryFn: () => Promise<T>,
  options?: { readonly fresh?: boolean },
): Promise<T> {
  return queryClient.fetchQuery({
    queryKey,
    queryFn,
    staleTime: options?.fresh === true ? 0 : CANVAS_STALE_MS,
  });
}

export async function fetchCanvasProjects(options?: {
  readonly fresh?: boolean;
}): Promise<readonly CanvasProject[]> {
  return cachedFetchQuery(
    fabrikKeys.canvas.projects(),
    () => unwrapResult(api.canvasListProjects()),
    options,
  );
}

export async function fetchCanvasBoards(
  projectId: string,
  options?: { readonly fresh?: boolean },
): Promise<readonly CanvasBoard[]> {
  return cachedFetchQuery(
    fabrikKeys.canvas.boards(projectId),
    () => unwrapResult(api.canvasListBoards(projectId)),
    options,
  );
}

export async function fetchDropItems(
  projectId: string,
  options?: { readonly fresh?: boolean },
): Promise<readonly CanvasDropItem[]> {
  return cachedFetchQuery(
    fabrikKeys.canvas.drops(projectId),
    () => unwrapResult(api.canvasListDropItems(projectId)),
    options,
  );
}

export async function fetchDropItemsByBoard(
  boardId: string,
  options?: { readonly fresh?: boolean },
): Promise<readonly CanvasDropItem[]> {
  const key = fabrikKeys.canvas.dropsByBoard(boardId);
  const load = () => unwrapResult(api.canvasListDropItemsByBoard(boardId));
  if (options?.fresh === true) {
    return queryClient.fetchQuery({ queryKey: key, queryFn: load, staleTime: 0 });
  }
  return cachedFetchQuery(key, load);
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

export async function fetchCanvasThoughts(
  boardId: string,
  options?: { readonly fresh?: boolean },
): Promise<readonly CanvasThought[]> {
  return cachedFetchQuery(
    fabrikKeys.canvas.thoughts(boardId),
    () => unwrapResult(api.canvasListThoughts(boardId)),
    options,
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
  options?: { readonly fresh?: boolean },
): Promise<readonly CanvasACPSession[]> {
  return cachedFetchQuery(
    fabrikKeys.canvas.sessions(boardId),
    () => unwrapResult(api.canvasListACPSessions(boardId)),
    options,
  );
}

export async function fetchCanvasDecision(thoughtId: string): Promise<CanvasDecision | null> {
  return cachedFetchQuery(fabrikKeys.canvas.decision(thoughtId), () =>
    unwrapResult(api.canvasGetDecision(thoughtId)),
  );
}

export async function fetchCanvasACPConfig(options?: {
  readonly fresh?: boolean;
}): Promise<CanvasConfigPublic> {
  return cachedFetchQuery(
    fabrikKeys.canvas.acpConfig(),
    () => unwrapResult(api.canvasGetConfig()),
    options,
  );
}

export async function fetchCanvasACPDiscovery(options?: {
  readonly fresh?: boolean;
}): Promise<readonly CanvasACPDiscovery[]> {
  return cachedFetchQuery(
    fabrikKeys.canvas.acpDiscovery(),
    () => unwrapResult(api.canvasACPDiscovery()),
    options,
  );
}

export async function fetchCanvasModels(
  provider: string,
  options?: { readonly fresh?: boolean },
): Promise<readonly CanvasModel[]> {
  return cachedFetchQuery(
    fabrikKeys.canvas.acpModels(provider),
    () => unwrapResult(api.canvasListModels(provider)),
    options,
  );
}

export async function fetchGraphStatus(
  repo: string,
  options?: { readonly fresh?: boolean },
): Promise<GraphStatus> {
  const key = fabrikKeys.codegraph.status(repo);
  const load = () => unwrapResult(api.getGraphStatus(repo));
  if (options?.fresh === true) {
    return queryClient.fetchQuery({ queryKey: key, queryFn: load, staleTime: 0 });
  }
  return cachedFetchQuery(key, load);
}

export async function fetchGraphSnapshot(
  repo: string,
  includeExternal = false,
  options?: { readonly fresh?: boolean },
): Promise<SnapshotResult> {
  const key = fabrikKeys.codegraph.snapshot(repo, includeExternal);
  const load = () => unwrapResult(api.graphSnapshot(repo, includeExternal));
  if (options?.fresh === true) {
    return queryClient.fetchQuery({ queryKey: key, queryFn: load, staleTime: 0 });
  }
  return cachedFetchQuery(key, load);
}

export async function fetchMemoryPage(repo: string, opts: ListMemoryOptions): Promise<MemListPage> {
  return cachedFetchQuery(fabrikKeys.memory.listPage(repo, opts), () =>
    unwrapResult(api.listMemory(repo, opts)),
  );
}

export async function fetchMemoryDetail(
  repo: string,
  id: string,
  options?: { readonly fresh?: boolean },
): Promise<Observation> {
  return cachedFetchQuery(
    fabrikKeys.memory.detail(repo, id),
    () => unwrapResult(api.memDetail(repo, id)),
    options,
  );
}

export interface MemoryTimelineOptions {
  readonly window?: number;
  readonly query?: string;
  readonly fresh?: boolean;
}

export async function fetchMemoryTimeline(
  repo: string,
  id: string,
  options?: MemoryTimelineOptions,
): Promise<MemTimeline> {
  const window = options?.window ?? 5;
  const query = options?.query ?? '';
  return cachedFetchQuery(
    fabrikKeys.memory.timeline(repo, id, window, query),
    () => unwrapResult(api.memTimeline(repo, id, window, query)),
    options,
  );
}

export async function fetchCanvasChatHistory(
  sessionId: string,
  limit = 150,
  options?: { readonly fresh?: boolean },
): Promise<readonly CanvasChatMessage[]> {
  const key = fabrikKeys.canvas.chatHistory(sessionId, limit);
  const load = () => unwrapResult(api.canvasChatHistory(sessionId, limit));
  if (options?.fresh === true) {
    return queryClient.fetchQuery({
      queryKey: key,
      queryFn: load,
      staleTime: 0,
    });
  }
  return cachedFetchQuery(key, load);
}

export async function fetchCanvasChatHistoryResult(
  sessionId: string,
  limit = 150,
  options?: { readonly fresh?: boolean },
): Promise<
  | { readonly ok: true; readonly value: readonly CanvasChatMessage[] }
  | { readonly ok: false; readonly message: string }
> {
  try {
    return { ok: true, value: await fetchCanvasChatHistory(sessionId, limit, options) };
  } catch (err: unknown) {
    return { ok: false, message: err instanceof Error ? err.message : String(err) };
  }
}

export function invalidateChatHistoryQueries(sessionId?: string): void {
  void queryClient.invalidateQueries({
    predicate: (query) => canvasKeyMatches(query.queryKey, 'chatHistory', sessionId),
  });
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
    predicate: (query) =>
      canvasKeyMatches(query.queryKey, 'drops', projectId) ||
      canvasKeyMatches(query.queryKey, 'dropsByBoard'),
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
  void queryClient.invalidateQueries({
    predicate: (query) => canvasKeyMatches(query.queryKey, 'chatThreads'),
  });
  invalidateQueueQueries(boardId);
  invalidateImproveQueries(boardId);
  invalidateOutcomeQueries(boardId);
}

export function invalidateCanvasACPQueries(): void {
  void queryClient.invalidateQueries({ queryKey: fabrikKeys.canvas.acpConfig() });
  void queryClient.invalidateQueries({ queryKey: fabrikKeys.canvas.acpDiscovery() });
  // Models are evicted rather than invalidated: a config save changes what is enabled for every
  // provider, so the next read must come from the backend, never from a cached inactive list.
  queryClient.removeQueries({ queryKey: fabrikKeys.canvas.acpModelsRoot() });
}

export function invalidateIssueQueries(repo?: string): void {
  void queryClient.invalidateQueries({
    predicate: (query) => {
      if (query.queryKey[0] !== 'fabrik') {
        return false;
      }
      const segment = query.queryKey[1];
      if (segment !== 'issues' && segment !== 'readyIssues' && segment !== 'issue') {
        return false;
      }
      return repo === undefined || query.queryKey[2] === repo;
    },
  });
}

export function invalidateCodegraphQueries(repo?: string): void {
  void queryClient.invalidateQueries({
    predicate: (query) => {
      if (query.queryKey[0] !== 'codegraph') {
        return false;
      }
      return repo === undefined || query.queryKey[2] === repo;
    },
  });
}

export function invalidateMemoryQueries(repo?: string): void {
  void queryClient.invalidateQueries({
    predicate: (query) => {
      if (query.queryKey[0] !== 'memory') {
        return false;
      }
      return repo === undefined || query.queryKey[2] === repo;
    },
  });
}
