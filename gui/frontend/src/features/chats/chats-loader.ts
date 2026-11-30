import { api } from '../../lib/api';
import { findProjectForRepo } from '../../lib/canvas-project';
import { canvasBoardLabel, canvasProjectLabel, type CanvasProject } from '../../types/canvas';
import { pickScratchProject } from './chat-board-bootstrap';
import type { ChatViewFilter } from './chat-thread-list';
import {
  compareChatThreadsDesc,
  isChatArchived,
  parseScopeIds,
  type ChatThreadItem,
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
  // Auto-selection prefers a project thread, so a newer Home thread does not steal the view.
  const first = result.rows.find((row) => !row.isHome) ?? result.rows[0];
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
    return matchesThreadQuery(entry, query);
  });
}

export async function loadProjectChatThreads(
  target: ThreadsLoadTarget,
  signal: AbortSignal,
): Promise<ThreadsLoadResult> {
  const projectsRes = await api.canvasListProjects();
  if (signal.aborted) {
    throw new Error('Cancelled');
  }
  if (!projectsRes.isOk()) {
    throw new Error(projectsRes.error.message);
  }
  let activeProject =
    target.wantProject !== ''
      ? projectsRes.value.find((p) => p.id === target.wantProject)
      : undefined;
  if (activeProject === undefined && target.wantRepo !== '') {
    activeProject = findProjectForRepo(projectsRes.value, target.wantRepo);
  }
  if (activeProject === undefined && target.wantBoard !== '') {
    const boardRes = await api.canvasGetBoard(target.wantBoard);
    if (signal.aborted) {
      throw new Error('Cancelled');
    }
    if (boardRes.isOk()) {
      activeProject = projectsRes.value.find((p) => p.id === boardRes.value.project_id);
    }
  }
  // The Scratch project is Home: its threads show alongside the active project's, flagged isHome.
  const scratch = pickScratchProject(projectsRes.value);
  const sections: ProjectRowsLoad[] = [];
  let activeLoad: ProjectRowsLoad | null = null;
  if (activeProject !== undefined) {
    activeLoad = await loadRowsForProject(activeProject, activeProject.id === scratch?.id, signal);
    sections.push(activeLoad);
  }
  let homeBoardIds: readonly string[] = [];
  if (scratch !== undefined) {
    if (scratch.id === activeProject?.id) {
      homeBoardIds = activeLoad?.boardIds ?? [];
    } else {
      try {
        const homeLoad = await loadRowsForProject(scratch, true, signal);
        sections.push(homeLoad);
        homeBoardIds = homeLoad.boardIds;
      } catch (error) {
        if (signal.aborted) {
          throw error;
        }
        // Home is secondary: a failed Scratch load must not hide the active project's threads.
      }
    }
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
): Promise<ProjectRowsLoad> {
  const boardsRes = await api.canvasListBoards(project.id);
  if (signal.aborted) {
    throw new Error('Cancelled');
  }
  if (!boardsRes.isOk()) {
    throw new Error(boardsRes.error.message);
  }
  const rows: ChatThreadItem[] = [];
  const boardMetaById: Record<string, ChatBoardMeta> = {};
  let firstBoardId: string | null = null;
  for (const board of boardsRes.value) {
    if (signal.aborted) {
      throw new Error('Cancelled');
    }
    if (firstBoardId === null) {
      firstBoardId = board.id;
    }
    const boardTitle = canvasBoardLabel(board);
    const projectTitle = canvasProjectLabel(project);
    boardMetaById[board.id] = { boardTitle, projectId: project.id, projectTitle };
    const [sessionsRes, thoughtsRes] = await Promise.all([
      api.canvasListACPSessions(board.id),
      api.canvasListThoughts(board.id),
    ]);
    if (signal.aborted) {
      throw new Error('Cancelled');
    }
    if (!sessionsRes.isOk()) {
      continue;
    }
    const thoughtById = new Map(
      (thoughtsRes.isOk() ? thoughtsRes.value : []).map((thought) => [thought.id, thought]),
    );
    for (const session of sessionsRes.value) {
      const scopeIds = parseScopeIds(session.scope_json);
      const firstScope = scopeIds[0] ?? null;
      const linked = firstScope !== null ? (thoughtById.get(firstScope) ?? null) : null;
      rows.push({
        session,
        boardId: board.id,
        boardTitle,
        projectId: project.id,
        projectTitle,
        thoughtId: linked?.id ?? null,
        thoughtTitle: linked?.title ?? '',
        thoughtKind: linked?.kind ?? 'thread',
        isHome,
      });
    }
  }
  return {
    rows,
    boardIds: boardsRes.value.map((board) => board.id),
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
