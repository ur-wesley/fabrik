import { describe, expect, it } from 'bun:test';
import type { ResolvedProjectBoard } from '../../lib/canvas-project';
import type { CanvasBoard, CanvasProject } from '../../types/canvas';
import {
  pickScratchProject,
  resolveChatBoard,
  resolveChatBoardDetailed,
  type ChatBoardCall,
  type ChatBoardDeps,
  type DetailedChatBoardDeps,
} from './chat-board-bootstrap';

function project(id: string, title: string, repoPath: string | null): CanvasProject {
  return { id, title, repo_path: repoPath, last_opened_at: '', created_at: '' };
}

function board(id: string, projectId: string, title = 'Main'): CanvasBoard {
  return { id, project_id: projectId, title, created_at: '', updated_at: '' };
}

interface FakeState {
  projects: CanvasProject[];
  boards: Record<string, CanvasBoard[]>;
  repoBoard: ResolvedProjectBoard | null;
  failListProjects: boolean;
  failCreateProject: boolean;
  failCreateBoard: boolean;
  calls: string[];
}

function makeDeps(overrides: Partial<FakeState> = {}): { deps: ChatBoardDeps; state: FakeState } {
  const state: FakeState = {
    projects: [],
    boards: {},
    repoBoard: null,
    failListProjects: false,
    failCreateProject: false,
    failCreateBoard: false,
    calls: [],
    ...overrides,
  };
  let seq = 0;
  const deps: ChatBoardDeps = {
    ensureRepoBoard: async (repoPath) => {
      state.calls.push(`ensure:${repoPath ?? 'null'}`);
      return state.repoBoard;
    },
    listProjects: async () => {
      state.calls.push('listProjects');
      return state.failListProjects ? null : [...state.projects];
    },
    createProject: async (title, repoPath) => {
      state.calls.push(`createProject:${title}:${repoPath}`);
      if (state.failCreateProject) {
        return null;
      }
      seq += 1;
      const created = project(`p-new-${seq}`, title, repoPath);
      state.projects.push(created);
      return created;
    },
    listBoards: async (projectId) => {
      state.calls.push(`listBoards:${projectId}`);
      return state.boards[projectId] ?? [];
    },
    createBoard: async (projectId, title) => {
      state.calls.push(`createBoard:${projectId}:${title}`);
      if (state.failCreateBoard) {
        return null;
      }
      seq += 1;
      const created = board(`b-new-${seq}`, projectId, title);
      state.boards[projectId] = [...(state.boards[projectId] ?? []), created];
      return created;
    },
  };
  return { deps, state };
}

describe('pickScratchProject', () => {
  it('returns the first Scratch project with an empty repo path', () => {
    const projects = [
      project('a', 'Scratch', '/repo/x'),
      project('b', 'Scratch', null),
      project('c', 'Scratch', '   '),
    ];
    expect(pickScratchProject(projects)?.id).toBe('b');
  });

  it('ignores projects with other titles or a repo path', () => {
    const projects = [project('a', 'Other', null), project('b', 'scratch', null)];
    expect(pickScratchProject(projects)).toBeUndefined();
  });

  it('returns undefined for an empty list', () => {
    expect(pickScratchProject([])).toBeUndefined();
  });
});

describe('resolveChatBoard', () => {
  it('uses the repo board when the repo resolves', async () => {
    const { deps, state } = makeDeps({
      repoBoard: { projectId: 'rp', projectTitle: 'Repo', boardId: 'rb', boardTitle: 'Main' },
    });
    const target = await resolveChatBoard('/repo/x', deps);
    expect(target).toEqual({ projectId: 'rp', boardId: 'rb' });
    expect(state.calls).toEqual(['ensure:/repo/x']);
  });

  it('reuses an existing Scratch project and its first board without creating', async () => {
    const { deps, state } = makeDeps({
      projects: [project('s1', 'Scratch', '')],
      boards: { s1: [board('sb1', 's1'), board('sb2', 's1')] },
    });
    const target = await resolveChatBoard(null, deps);
    expect(target).toEqual({ projectId: 's1', boardId: 'sb1' });
    expect(state.calls.some((c) => c.startsWith('create'))).toBe(false);
  });

  it('creates a Scratch project and Main board when none exist', async () => {
    const { deps, state } = makeDeps();
    const target = await resolveChatBoard(null, deps);
    expect(target).toEqual({ projectId: 'p-new-1', boardId: 'b-new-2' });
    expect(state.calls).toEqual([
      'ensure:null',
      'listProjects',
      'createProject:Scratch:',
      'listBoards:p-new-1',
      'createBoard:p-new-1:Main',
    ]);
  });

  it('creates a board inside an existing Scratch project that has none', async () => {
    const { deps, state } = makeDeps({ projects: [project('s1', 'Scratch', null)] });
    const target = await resolveChatBoard(null, deps);
    expect(target?.projectId).toBe('s1');
    expect(state.calls).toContain('createBoard:s1:Main');
    expect(state.calls.some((c) => c.startsWith('createProject'))).toBe(false);
  });

  it('is idempotent across repeated calls (no duplicate Scratch projects)', async () => {
    const { deps, state } = makeDeps();
    const first = await resolveChatBoard(null, deps);
    const second = await resolveChatBoard(null, deps);
    expect(second).toEqual(first);
    expect(state.projects.filter((p) => p.title === 'Scratch')).toHaveLength(1);
  });

  it('returns null when listing projects fails', async () => {
    const { deps } = makeDeps({ failListProjects: true });
    expect(await resolveChatBoard(null, deps)).toBeNull();
  });

  it('returns null when creating the project fails', async () => {
    const { deps } = makeDeps({ failCreateProject: true });
    expect(await resolveChatBoard(null, deps)).toBeNull();
  });

  it('returns null when creating the board fails', async () => {
    const { deps } = makeDeps({ failCreateBoard: true });
    expect(await resolveChatBoard(null, deps)).toBeNull();
  });

  it('returns null without Scratch calls when a repo is present but fails to resolve', async () => {
    const { deps, state } = makeDeps();
    expect(await resolveChatBoard('/repo/x', deps)).toBeNull();
    expect(state.calls).toEqual(['ensure:/repo/x']);
    expect(state.projects).toHaveLength(0);
  });

  it('returns null without Scratch calls when the repo resolver throws', async () => {
    const { deps, state } = makeDeps();
    const throwing: ChatBoardDeps = {
      ...deps,
      ensureRepoBoard: () => Promise.reject(new Error('boom')),
    };
    expect(await resolveChatBoard('/repo/x', throwing)).toBeNull();
    expect(state.calls).toEqual([]);
  });

  it('treats a blank repo path as no repo and uses Scratch', async () => {
    const { deps, state } = makeDeps();
    expect(await resolveChatBoard('   ', deps)).toEqual({
      projectId: 'p-new-1',
      boardId: 'b-new-2',
    });
    expect(state.calls).toContain('createProject:Scratch:');
  });
});

const SCHEMA_ERROR = 'fabrik: canvas schema 38 is newer than this fabrik (max 36); upgrade fabrik';

type FailureKey =
  | 'ensureRepoBoard'
  | 'listProjects'
  | 'createProject'
  | 'listBoards'
  | 'createBoard';

interface DetailedFake {
  projects: CanvasProject[];
  boards: Record<string, CanvasBoard[]>;
  repoBoard: ResolvedProjectBoard | null;
  failures: Partial<Record<FailureKey, string>>;
  throws: Partial<Record<FailureKey, string>>;
  calls: FailureKey[];
}

/** Drops the error text for the plain (null-on-failure) deps. */
function plain<T>(result: ChatBoardCall<T>): T | null {
  return result.ok ? result.value : null;
}

/** Records a fake canvas call, honouring the configured throw/failure for `key`. */
async function fakeCall<T>(
  state: DetailedFake,
  key: FailureKey,
  compute: () => T,
): Promise<ChatBoardCall<T>> {
  state.calls.push(key);
  const thrown = state.throws[key];
  if (thrown !== undefined) {
    throw new Error(thrown);
  }
  const failure = state.failures[key];
  return failure === undefined ? { ok: true, value: compute() } : { ok: false, error: failure };
}

function makeDetailedDeps(overrides: Partial<DetailedFake> = {}): {
  deps: DetailedChatBoardDeps;
  state: DetailedFake;
} {
  const state: DetailedFake = {
    projects: [],
    boards: {},
    repoBoard: null,
    failures: {},
    throws: {},
    calls: [],
    ...overrides,
  };
  let seq = 0;
  const ensureRepoBoardDetailed = (): Promise<ChatBoardCall<ResolvedProjectBoard | null>> =>
    fakeCall(state, 'ensureRepoBoard', () => state.repoBoard);
  const listProjectsDetailed = (): Promise<ChatBoardCall<readonly CanvasProject[]>> =>
    fakeCall(state, 'listProjects', () => [...state.projects]);
  const createProjectDetailed = (
    title: string,
    repoPath: string,
  ): Promise<ChatBoardCall<CanvasProject>> =>
    fakeCall(state, 'createProject', () => {
      seq += 1;
      const created = project(`p-new-${seq}`, title, repoPath);
      state.projects.push(created);
      return created;
    });
  const listBoardsDetailed = (projectId: string): Promise<ChatBoardCall<readonly CanvasBoard[]>> =>
    fakeCall(state, 'listBoards', () => state.boards[projectId] ?? []);
  const createBoardDetailed = (
    projectId: string,
    title: string,
  ): Promise<ChatBoardCall<CanvasBoard>> =>
    fakeCall(state, 'createBoard', () => {
      seq += 1;
      const created = board(`b-new-${seq}`, projectId, title);
      state.boards[projectId] = [...(state.boards[projectId] ?? []), created];
      return created;
    });

  const deps: DetailedChatBoardDeps = {
    ensureRepoBoard: async () => plain(await ensureRepoBoardDetailed()),
    ensureRepoBoardDetailed,
    listProjects: async () => plain(await listProjectsDetailed()),
    listProjectsDetailed,
    createProject: async (title, repoPath) => plain(await createProjectDetailed(title, repoPath)),
    createProjectDetailed,
    listBoards: async (projectId) => plain(await listBoardsDetailed(projectId)),
    listBoardsDetailed,
    createBoard: async (projectId, title) => plain(await createBoardDetailed(projectId, title)),
    createBoardDetailed,
  };
  return { deps, state };
}

describe('resolveChatBoardDetailed', () => {
  it('uses the repo board when it resolves', async () => {
    const { deps } = makeDetailedDeps({
      repoBoard: { projectId: 'rp', projectTitle: 'Repo', boardId: 'rb', boardTitle: 'Main' },
    });
    expect(await resolveChatBoardDetailed('/repo/x', deps)).toEqual({
      ok: true,
      target: { projectId: 'rp', boardId: 'rb' },
    });
  });

  it('propagates the repo board backend error without falling back to Scratch', async () => {
    const { deps, state } = makeDetailedDeps({ failures: { ensureRepoBoard: SCHEMA_ERROR } });
    expect(await resolveChatBoardDetailed('/repo/x', deps)).toEqual({
      ok: false,
      error: SCHEMA_ERROR,
    });
    expect(state.calls).toEqual(['ensureRepoBoard']);
    expect(state.projects).toHaveLength(0);
  });

  it('reports an empty error when a repo path resolves to no board', async () => {
    const { deps, state } = makeDetailedDeps();
    expect(await resolveChatBoardDetailed('/repo/x', deps)).toEqual({ ok: false, error: '' });
    expect(state.calls).toEqual(['ensureRepoBoard']);
  });

  it('propagates a listProjects backend error', async () => {
    const { deps } = makeDetailedDeps({
      failures: { listProjects: 'canvas: projects unreadable' },
    });
    expect(await resolveChatBoardDetailed(null, deps)).toEqual({
      ok: false,
      error: 'canvas: projects unreadable',
    });
  });

  it('propagates a createProject backend error', async () => {
    const { deps } = makeDetailedDeps({
      failures: { createProject: 'canvas: project create denied' },
    });
    expect(await resolveChatBoardDetailed(null, deps)).toEqual({
      ok: false,
      error: 'canvas: project create denied',
    });
  });

  it('propagates a listBoards backend error', async () => {
    const { deps } = makeDetailedDeps({
      projects: [project('s1', 'Scratch', '')],
      failures: { listBoards: 'canvas: boards unreadable' },
    });
    expect(await resolveChatBoardDetailed(null, deps)).toEqual({
      ok: false,
      error: 'canvas: boards unreadable',
    });
  });

  it('propagates a createBoard backend error', async () => {
    const { deps } = makeDetailedDeps({
      projects: [project('s1', 'Scratch', '')],
      failures: { createBoard: 'canvas: board create denied' },
    });
    expect(await resolveChatBoardDetailed(null, deps)).toEqual({
      ok: false,
      error: 'canvas: board create denied',
    });
  });

  it('propagates a thrown repo-board error as the outcome error', async () => {
    const { deps } = makeDetailedDeps({ throws: { ensureRepoBoard: 'canvas: bridge down' } });
    expect(await resolveChatBoardDetailed('/repo/x', deps)).toEqual({
      ok: false,
      error: 'canvas: bridge down',
    });
  });

  it('propagates a thrown Scratch error as the outcome error', async () => {
    const { deps } = makeDetailedDeps({ throws: { listProjects: 'canvas: bridge down' } });
    expect(await resolveChatBoardDetailed(null, deps)).toEqual({
      ok: false,
      error: 'canvas: bridge down',
    });
  });

  it('still creates a Scratch project and board through the detailed deps', async () => {
    const { deps } = makeDetailedDeps();
    expect(await resolveChatBoardDetailed(null, deps)).toEqual({
      ok: true,
      target: { projectId: 'p-new-1', boardId: 'b-new-2' },
    });
  });
});
