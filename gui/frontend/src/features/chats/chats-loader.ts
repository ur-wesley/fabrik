import { api } from '../../lib/api';
import { findProjectForRepo } from '../../lib/canvas-project';
import {
  cachedFetchQuery,
  fabrikKeys,
  fetchCanvasACPSessions,
  fetchCanvasBoards,
  fetchCanvasProjects,
  fetchCanvasThoughts,
} from '../../lib/queries';
import { queryClient } from '../../lib/query-client';
import { canvasBoardLabel, canvasProjectLabel, type CanvasProject } from '../../types/canvas';
import { pickScratchProject } from './chat-board-bootstrap';
import type { ChatThreadItem, ChatViewFilter } from './chats-types';
import {
  compareChatThreadsDesc,
  isBuildThread,
  isChatArchived,
  parseScopeIds,
} from './chats-types';

export interface ChatBoardMeta {
  readonly boardTitle: string;
  readonly projectId: string;
  readonly projectTitle: string;
}

export interface ThreadsLoadTarget {
  readonly wantProject: string;
  readonly wantRepo: string;
  readonly wantBoard: string;
}

export interface ThreadsLoadResult {
  readonly resolvedRepoPath: string | null;
  readonly boardMetaById: Record<string, ChatBoardMeta>;
  readonly rows: readonly ChatThreadItem[];
  readonly firstBoardId: string | null;
  readonly clearSelection: boolean;
  readonly homeBoardIds: readonly string[];
}

export interface ChatSelection {
  readonly boardId: string | null;
  readonly sessionId: string | null;
}

/**
 * Selection after a threads load. Keeps the current selection while its session is still listed,
 * or while it is a board-only selection on a known board (a fresh empty chat, such as a new Home
 * chat), so a refresh does not move it. Otherwise falls back to the first row, then the given board.
 */
export function nextSelectionAfterLoad(input: {
  readonly current: ChatSelection;
  readonly result: Pick<ThreadsLoadResult, 'rows' | 'boardMetaById' | 'homeBoardIds'>;
  readonly fallbackBoardId: string | null;
}): ChatSelection {
  const { current, result } = input;
  if (
    current.sessionId !== null &&
    result.rows.some((row) => row.session.id === current.sessionId)
  ) {
    return current;
  }
  if (
    current.sessionId === null &&
    current.boardId !== null &&
    (current.boardId in result.boardMetaById || result.homeBoardIds.includes(current.boardId))
  ) {
    return current;
  }
  // Auto-selection prefers an active project thread, so archived or newer Home threads do not
  // steal the view.
  const activeRows = result.rows.filter((row) => !isChatArchived(row.session));
  const first = activeRows.find((row) => !row.isHome) ?? activeRows[0];
  if (first !== undefined) {
    return { boardId: first.boardId, sessionId: first.session.id };
  }
  return { boardId: input.fallbackBoardId, sessionId: null };
}

export function matchesThreadQuery(entry: ChatThreadItem, query: string): boolean {
  if (query === '') {
    return true;
  }
  const title = entry.session.title ?? '';
  const haystacks = [
    title,
    entry.thoughtTitle,
    entry.session.model,
    entry.session.provider,
    entry.boardTitle,
    entry.projectTitle,
  ];
  return haystacks.some((field) => field.toLowerCase().includes(query));
}

export function filterThreads(
  rows: readonly ChatThreadItem[],
  filter: ChatViewFilter,
  rawQuery: string,
): readonly ChatThreadItem[] {
  const query = rawQuery.trim().toLowerCase();
  return rows.filter((entry) => {
    const archived = isChatArchived(entry.session);
    if (filter === 'active' && archived) {
      return false;
    }
    if (filter === 'archived' && !archived) {
      return false;
    }
    if (filter === 'builds') {
      if (archived || !isBuildThread(entry.session)) {
        return false;
      }
    }
    return matchesThreadQuery(entry, query);
  });
}

export async function loadProjectChatThreads(
  target: ThreadsLoadTarget,
  signal: AbortSignal,
  fresh = false,
): Promise<ThreadsLoadResult> {
  const fetchOpts = fresh ? { fresh: true } : undefined;
  const projects = await fetchCanvasProjects(fetchOpts);
  if (signal.aborted) {
    throw new Error('Cancelled');
  }
  let activeProject =
    target.wantProject !== '' ? projects.find((p) => p.id === target.wantProject) : undefined;
  if (activeProject === undefined && target.wantRepo !== '') {
    activeProject = findProjectForRepo(projects, target.wantRepo);
  }
  if (activeProject === undefined && target.wantBoard !== '') {
    const boardRes = await api.canvasGetBoard(target.wantBoard);
    if (signal.aborted) {
      throw new Error('Cancelled');
    }
    if (boardRes.isOk()) {
      activeProject = projects.find((p) => p.id === boardRes.value.project_id);
    }
  }
  // The Scratch project is Home: its threads show alongside the active project's, flagged isHome.
  const scratch = pickScratchProject(projects);
  const sections: ProjectRowsLoad[] = [];
  let homeBoardIds: readonly string[] = [];

  const activePromise =
    activeProject !== undefined
      ? loadRowsForProject(activeProject, activeProject.id === scratch?.id, signal, fresh)
      : Promise.resolve<ProjectRowsLoad | null>(null);
  const scratchPromise =
    scratch !== undefined && scratch.id !== activeProject?.id
      ? loadRowsForProject(scratch, true, signal, fresh).catch((error: unknown): null => {
          if (signal.aborted) {
            throw error;
          }
          // Home is secondary: a failed Scratch load must not hide the active project's threads.
          return null;
        })
      : Promise.resolve<ProjectRowsLoad | null>(null);

  const [activeLoad, homeLoad] = await Promise.all([activePromise, scratchPromise]);
  if (activeLoad !== null) {
    sections.push(activeLoad);
    if (scratch !== undefined && scratch.id === activeProject?.id) {
      homeBoardIds = activeLoad.boardIds;
    }
  }
  if (homeLoad !== null) {
    sections.push(homeLoad);
    homeBoardIds = homeLoad.boardIds;
  }

  const rows = sections.flatMap((section) => section.rows).toSorted(compareChatThreadsDesc);
  const boardMetaById = sections.reduce<Record<string, ChatBoardMeta>>(
    (merged, section) => ({ ...merged, ...section.boardMetaById }),
    {},
  );
  return {
    resolvedRepoPath:
      activeProject === undefined
        ? null
        : (activeProject.repo_path ?? '').trim() || target.wantRepo,
    boardMetaById,
    rows,
    firstBoardId: sections.find((section) => section.firstBoardId !== null)?.firstBoardId ?? null,
    clearSelection: activeProject === undefined && rows.length === 0,
    homeBoardIds,
  };
}

export function getCachedChatThreads(target: ThreadsLoadTarget): ThreadsLoadResult | undefined {
  return queryClient.getQueryData<ThreadsLoadResult>(
    fabrikKeys.canvas.chatThreads(target.wantProject, target.wantBoard, target.wantRepo),
  );
}

export function setCachedChatThreads(target: ThreadsLoadTarget, result: ThreadsLoadResult): void {
  queryClient.setQueryData(
    fabrikKeys.canvas.chatThreads(target.wantProject, target.wantBoard, target.wantRepo),
    result,
  );
}

export async function fetchChatThreadsCached(
  target: ThreadsLoadTarget,
  signal?: AbortSignal,
  fresh = false,
): Promise<ThreadsLoadResult> {
  const key = fabrikKeys.canvas.chatThreads(target.wantProject, target.wantBoard, target.wantRepo);
  const load = () => loadProjectChatThreads(target, signal ?? new AbortController().signal, fresh);
  if (fresh) {
    return queryClient.fetchQuery({ queryKey: key, queryFn: load, staleTime: 0 });
  }
  return cachedFetchQuery(key, load);
}

interface ProjectRowsLoad {
  readonly rows: readonly ChatThreadItem[];
  readonly boardIds: readonly string[];
  readonly boardMetaById: Record<string, ChatBoardMeta>;
  readonly firstBoardId: string | null;
}

async function loadRowsForProject(
  project: CanvasProject,
  isHome: boolean,
  signal: AbortSignal,
  fresh = false,
): Promise<ProjectRowsLoad> {
  const fetchOpts = fresh ? { fresh: true } : undefined;
  const boards = await fetchCanvasBoards(project.id, fetchOpts);
  if (signal.aborted) {
    throw new Error('Cancelled');
  }
  const boardMetaById: Record<string, ChatBoardMeta> = {};
  const firstBoardId = boards[0]?.id ?? null;
  const projectTitle = canvasProjectLabel(project);
  for (const board of boards) {
    boardMetaById[board.id] = {
      boardTitle: canvasBoardLabel(board),
      projectId: project.id,
      projectTitle,
    };
  }

  const perBoardRows = await Promise.all(
    boards.map(async (board): Promise<readonly ChatThreadItem[]> => {
      const boardTitle = canvasBoardLabel(board);
      try {
        const [sessions, thoughts] = await Promise.all([
          fetchCanvasACPSessions(board.id, fetchOpts),
          fetchCanvasThoughts(board.id, fetchOpts).catch(() => []),
        ]);
        if (signal.aborted) {
          throw new Error('Cancelled');
        }
        const thoughtById = new Map(thoughts.map((thought) => [thought.id, thought]));
        return sessions.map((session) => {
          const scopeIds = parseScopeIds(session.scope_json);
          const firstScope = scopeIds[0] ?? null;
          const linked = firstScope !== null ? (thoughtById.get(firstScope) ?? null) : null;
          return {
            session,
            boardId: board.id,
            boardTitle,
            projectId: project.id,
            projectTitle,
            thoughtId: linked?.id ?? null,
            thoughtTitle: linked?.title ?? '',
            thoughtKind: linked?.kind ?? 'thread',
            isHome,
          };
        });
      } catch (error: unknown) {
        if (signal.aborted) {
          throw error;
        }
        return [];
      }
    }),
  );

  return {
    rows: perBoardRows.flat(),
    boardIds: boards.map((board) => board.id),
    boardMetaById,
    firstBoardId,
  };
}

/**
 * Board for a regular "New thread": an explicit board, else the selected board when it is not
 * Home, else the first project (non-Home) thread's board. Null means no project board is known.
 */
export function pickProjectBoardForNewThread(
  explicitBoardId: string | null,
  selectedBoardId: string | null,
  homeBoardIds: readonly string[],
  threads: readonly Pick<ChatThreadItem, 'boardId' | 'isHome'>[],
): string | null {
  if (explicitBoardId !== null) {
    return explicitBoardId;
  }
  if (selectedBoardId !== null && !homeBoardIds.includes(selectedBoardId)) {
    return selectedBoardId;
  }
  return threads.find((entry) => !entry.isHome)?.boardId ?? null;
}
