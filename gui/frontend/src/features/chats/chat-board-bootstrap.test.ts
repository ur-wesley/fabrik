import { describe, expect, it } from 'bun:test';
import type { ResolvedProjectBoard } from '../../lib/canvas-project';
import type { CanvasBoard, CanvasProject } from '../../types/canvas';
import { pickScratchProject, resolveChatBoard, type ChatBoardDeps } from './chat-board-bootstrap';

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
