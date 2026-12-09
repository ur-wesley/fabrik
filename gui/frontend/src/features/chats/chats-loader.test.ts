import { afterEach, describe, expect, it, spyOn } from 'bun:test';
import { errAsync, okAsync } from '@ur-wesley/ts-prelude/result';
import { api } from '../../lib/api';
import { fabrikKeys } from '../../lib/queries';
import { queryClient } from '../../lib/query-client';
import type { CanvasACPSession, CanvasBoard, CanvasProject } from '../../types/canvas';
import {
  filterThreads,
  loadProjectChatThreads,
  nextSelectionAfterLoad,
  pickProjectBoardForNewThread,
} from './chats-loader';
import type { ChatThreadItem } from './chats-types';

const NO_ABORT = new AbortController().signal;

function project(id: string, title: string, repoPath: string): CanvasProject {
  return {
    id,
    title,
    repo_path: repoPath,
    last_opened_at: '2026-11-29T10:00:00Z',
    created_at: '2026-11-29T10:00:00Z',
  };
}

function board(id: string, projectId: string): CanvasBoard {
  return {
    id,
    project_id: projectId,
    title: 'Main',
    created_at: '2026-11-29T10:00:00Z',
    updated_at: '2026-11-29T10:00:00Z',
  };
}

function session(id: string, boardId: string, archivedAt = ''): CanvasACPSession {
  return {
    id,
    board_id: boardId,
    provider: 'opencode',
    model: 'mock-default',
    provider_session_id: '',
    scope_json: '[]',
    agent: 'canvas',
    access_mode: 'full',
    title: id,
    message_count: 0,
    tokens_in: 0,
    tokens_out: 0,
    archived_at: archivedAt,
    created_at: '2026-11-29T10:00:00Z',
    last_message_at: '2026-11-29T10:00:00Z',
  } as CanvasACPSession;
}

const repoProject = project('p-repo', 'Fabrik', 'C:\\Arbeit\\fabrik');
const scratchProject = project('p-scratch', 'Scratch', '');
const repoBoard = board('b-repo', 'p-repo');
const scratchBoard = board('b-scratch', 'p-scratch');

const spies: { mockRestore: () => void }[] = [];

function stubCanvas(
  projects: readonly CanvasProject[],
  boardsByProject: Record<string, readonly CanvasBoard[]>,
  sessionsByBoard: Record<string, readonly CanvasACPSession[]>,
  failingBoardListProjectIds: readonly string[] = [],
): void {
  spies.push(
    spyOn(api, 'canvasListProjects').mockImplementation(() => okAsync(projects) as never),
    spyOn(api, 'canvasListBoards').mockImplementation((projectId: string) =>
      failingBoardListProjectIds.includes(projectId)
        ? (errAsync(new Error('boards unavailable')) as never)
        : (okAsync(boardsByProject[projectId] ?? []) as never),
    ),
    spyOn(api, 'canvasListACPSessions').mockImplementation(
      (boardId: string) => okAsync(sessionsByBoard[boardId] ?? []) as never,
    ),
    spyOn(api, 'canvasListThoughts').mockImplementation(() => okAsync([]) as never),
  );
}

afterEach(() => {
  for (const spy of spies.splice(0)) {
    spy.mockRestore();
  }
  queryClient.removeQueries({ queryKey: fabrikKeys.canvas.all });
});

describe('loadProjectChatThreads Home rows', () => {
  it('marks Scratch threads as home and keeps project threads', async () => {
    stubCanvas(
      [repoProject, scratchProject],
      { 'p-repo': [repoBoard], 'p-scratch': [scratchBoard] },
      {
        'b-repo': [session('s-repo', 'b-repo')],
        'b-scratch': [session('s-home', 'b-scratch')],
      },
    );
    const result = await loadProjectChatThreads(
      { wantProject: 'p-repo', wantRepo: '', wantBoard: '' },
      NO_ABORT,
    );
    expect(result.rows.length).toBe(2);
    const byId = new Map(result.rows.map((row) => [row.session.id, row]));
    expect(byId.get('s-home')?.isHome).toBe(true);
    expect(byId.get('s-repo')?.isHome).toBe(false);
    expect(result.homeBoardIds).toEqual(['b-scratch']);
    expect(result.clearSelection).toBe(false);
  });

  it('does not duplicate when active project is Scratch', async () => {
    stubCanvas(
      [repoProject, scratchProject],
      { 'p-repo': [repoBoard], 'p-scratch': [scratchBoard] },
      {
        'b-scratch': [session('s-a', 'b-scratch'), session('s-b', 'b-scratch')],
      },
    );
    const result = await loadProjectChatThreads(
      { wantProject: 'p-scratch', wantRepo: '', wantBoard: '' },
      NO_ABORT,
    );
    expect(result.rows.map((row) => row.session.id).toSorted()).toEqual(['s-a', 's-b']);
    expect(result.rows.every((row) => row.isHome)).toBe(true);
    expect(result.homeBoardIds).toEqual(['b-scratch']);
  });

  it('returns home rows when no project is active', async () => {
    stubCanvas(
      [repoProject, scratchProject],
      { 'p-repo': [repoBoard], 'p-scratch': [scratchBoard] },
      { 'b-scratch': [session('s-home', 'b-scratch')] },
    );
    const result = await loadProjectChatThreads(
      { wantProject: '', wantRepo: '', wantBoard: '' },
      NO_ABORT,
    );
    expect(result.rows.map((row) => [row.session.id, row.isHome])).toEqual([['s-home', true]]);
    expect(result.clearSelection).toBe(false);
    expect(result.resolvedRepoPath).toBeNull();
  });
});

describe('loadProjectChatThreads Home failure tolerance', () => {
  it('keeps the project rows when loading the Scratch boards fails', async () => {
    stubCanvas(
      [repoProject, scratchProject],
      { 'p-repo': [repoBoard], 'p-scratch': [scratchBoard] },
      {
        'b-repo': [session('s-repo', 'b-repo')],
        'b-scratch': [session('s-home', 'b-scratch')],
      },
      ['p-scratch'],
    );
    const result = await loadProjectChatThreads(
      { wantProject: 'p-repo', wantRepo: '', wantBoard: '' },
      NO_ABORT,
    );
    expect(result.rows.map((row) => row.session.id)).toEqual(['s-repo']);
    expect(result.homeBoardIds).toEqual([]);
    expect(result.clearSelection).toBe(false);
    expect(result.resolvedRepoPath).toBe('C:\\Arbeit\\fabrik');
  });
});

function homeRowItem(): ChatThreadItem {
  return {
    session: session('s-home', 'b-scratch'),
    boardId: 'b-scratch',
    boardTitle: 'Main',
    projectId: 'p-scratch',
    projectTitle: 'Scratch',
    thoughtId: null,
    thoughtTitle: '',
    thoughtKind: 'thread',
    isHome: true,
  };
}

describe('nextSelectionAfterLoad', () => {
  const repoRow = {
    ...session('s-repo', 'b-repo'),
  };
  const baseRepoRow: ChatThreadItem = {
    session: repoRow,
    boardId: 'b-repo',
    boardTitle: 'Main',
    projectId: 'p-repo',
    projectTitle: 'Fabrik',
    thoughtId: null,
    thoughtTitle: '',
    thoughtKind: 'thread',
    isHome: false,
  };
  const rows = [baseRepoRow];
  const boardMetaById = {
    'b-repo': { boardTitle: 'Main', projectId: 'p-repo', projectTitle: 'Fabrik' },
    'b-scratch': { boardTitle: 'Main', projectId: 'p-scratch', projectTitle: 'Scratch' },
  };
  const result = {
    rows,
    boardMetaById,
    homeBoardIds: ['b-scratch'],
    firstBoardId: 'b-repo',
  };

  it('keeps a fresh Home board selection (no session) across a refresh', () => {
    const next = nextSelectionAfterLoad({
      current: { boardId: 'b-scratch', sessionId: null },
      result,
      fallbackBoardId: 'b-repo',
    });
    expect(next).toEqual({ boardId: 'b-scratch', sessionId: null });
  });

  it('keeps the selected session when it is still listed', () => {
    const next = nextSelectionAfterLoad({
      current: { boardId: 'b-repo', sessionId: 's-repo' },
      result,
      fallbackBoardId: 'b-repo',
    });
    expect(next).toEqual({ boardId: 'b-repo', sessionId: 's-repo' });
  });

  it('falls back to the first row when the selection is stale', () => {
    const next = nextSelectionAfterLoad({
      current: { boardId: 'b-gone', sessionId: 's-gone' },
      result,
      fallbackBoardId: 'b-repo',
    });
    expect(next).toEqual({ boardId: 'b-repo', sessionId: 's-repo' });
  });

  it('falls back to a project thread rather than a newer Home thread', () => {
    const homeRow: ChatThreadItem = homeRowItem();
    const next = nextSelectionAfterLoad({
      current: { boardId: null, sessionId: null },
      result: { ...result, rows: [homeRow, ...rows] },
      fallbackBoardId: 'b-scratch',
    });
    expect(next).toEqual({ boardId: 'b-repo', sessionId: 's-repo' });
  });

  it('falls back to a Home thread when only Home threads exist', () => {
    const homeRow: ChatThreadItem = homeRowItem();
    const next = nextSelectionAfterLoad({
      current: { boardId: null, sessionId: null },
      result: { ...result, rows: [homeRow] },
      fallbackBoardId: 'b-repo',
    });
    expect(next).toEqual({ boardId: 'b-scratch', sessionId: 's-home' });
  });

  it('falls back to the given board when there are no rows and nothing is selected', () => {
    const next = nextSelectionAfterLoad({
      current: { boardId: null, sessionId: null },
      result: { ...result, rows: [] },
      fallbackBoardId: 'b-repo',
    });
    expect(next).toEqual({ boardId: 'b-repo', sessionId: null });
  });

  it('skips an archived project thread in favor of an active project or Home thread', () => {
    const archivedRepoRow: ChatThreadItem = {
      ...baseRepoRow,
      session: session('s-archived', 'b-repo', '2026-11-29T11:00:00Z'),
    };
    const homeRow = homeRowItem();
    const next = nextSelectionAfterLoad({
      current: { boardId: null, sessionId: null },
      result: { ...result, rows: [archivedRepoRow, homeRow] },
      fallbackBoardId: 'b-repo',
    });
    expect(next).toEqual({ boardId: 'b-scratch', sessionId: 's-home' });

    const nextActiveProject = nextSelectionAfterLoad({
      current: { boardId: null, sessionId: null },
      result: { ...result, rows: [archivedRepoRow, baseRepoRow, homeRow] },
      fallbackBoardId: 'b-repo',
    });
    expect(nextActiveProject).toEqual({ boardId: 'b-repo', sessionId: 's-repo' });
  });

  it('falls back to board-only selection when all threads are archived and nothing is selected', () => {
    const archivedRepoRow: ChatThreadItem = {
      ...baseRepoRow,
      session: session('s-archived', 'b-repo', '2026-11-29T11:00:00Z'),
    };
    const archivedHomeRow: ChatThreadItem = {
      ...homeRowItem(),
      session: session('s-home-archived', 'b-scratch', '2026-11-29T11:05:00Z'),
    };
    const next = nextSelectionAfterLoad({
      current: { boardId: null, sessionId: null },
      result: { ...result, rows: [archivedRepoRow, archivedHomeRow] },
      fallbackBoardId: 'b-repo',
    });
    expect(next).toEqual({ boardId: 'b-repo', sessionId: null });
  });

  it('preserves an explicitly selected archived thread across a refresh', () => {
    const archivedRepoRow: ChatThreadItem = {
      ...baseRepoRow,
      session: session('s-archived', 'b-repo', '2026-11-29T11:00:00Z'),
    };
    const next = nextSelectionAfterLoad({
      current: { boardId: 'b-repo', sessionId: 's-archived' },
      result: { ...result, rows: [archivedRepoRow] },
      fallbackBoardId: 'b-repo',
    });
    expect(next).toEqual({ boardId: 'b-repo', sessionId: 's-archived' });
  });
});

function fleetRow(id: string, overrides: Partial<CanvasACPSession> = {}): ChatThreadItem {
  const sess = session(id, 'b-repo');
  return {
    session: { ...sess, ...overrides },
    boardId: 'b-repo',
    boardTitle: 'Main',
    projectId: 'p-repo',
    projectTitle: 'Fabrik',
    thoughtId: null,
    thoughtTitle: '',
    thoughtKind: 'thread',
    isHome: false,
  };
}

describe('filterThreads builds fleet filter', () => {
  it('shows only non-archived build/verify threads for the builds filter', () => {
    const rows = [
      fleetRow('s-build', { thread_kind: 'build' }),
      fleetRow('s-verify', { thread_kind: 'verify' }),
      fleetRow('s-agent-build', { thread_kind: '', agent: 'build' }),
      fleetRow('s-discuss', { thread_kind: '', agent: 'discuss' }),
      fleetRow('s-archived-build', { thread_kind: 'build', archived_at: '2026-11-29T11:00:00Z' }),
    ];
    const ids = filterThreads(rows, 'builds', '')
      .map((entry) => entry.session.id)
      .toSorted();
    expect(ids).toEqual(['s-agent-build', 's-build', 's-verify']);
  });

  it('keeps active as the non-archived default', () => {
    const rows = [
      fleetRow('s-build', { thread_kind: 'build' }),
      fleetRow('s-discuss', { thread_kind: '', agent: 'discuss' }),
      fleetRow('s-archived', { archived_at: '2026-11-29T11:00:00Z' }),
    ];
    const ids = filterThreads(rows, 'active', '')
      .map((entry) => entry.session.id)
      .toSorted();
    expect(ids).toEqual(['s-build', 's-discuss']);
  });
});

describe('pickProjectBoardForNewThread', () => {
  const homeRow = { boardId: 'b-scratch', isHome: true };
  const projectRow = { boardId: 'b-main', isHome: false };

  it('returns the explicit board when one is given', () => {
    expect(
      pickProjectBoardForNewThread('b-explicit', 'b-scratch', ['b-scratch'], [homeRow, projectRow]),
    ).toBe('b-explicit');
  });

  it('skips a Home selection and falls back to the first project thread', () => {
    expect(
      pickProjectBoardForNewThread(null, 'b-scratch', ['b-scratch'], [homeRow, projectRow]),
    ).toBe('b-main');
  });

  it('keeps a non-Home selection', () => {
    expect(pickProjectBoardForNewThread(null, 'b-main', ['b-scratch'], [homeRow, projectRow])).toBe(
      'b-main',
    );
  });

  it('returns null when only Home threads exist and nothing is explicit', () => {
    expect(pickProjectBoardForNewThread(null, null, ['b-scratch'], [homeRow])).toBeNull();
  });
});
