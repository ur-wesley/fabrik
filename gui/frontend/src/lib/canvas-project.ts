import { api } from './api';
import {
  fetchCanvasBoards,
  fetchCanvasProjects,
  invalidateCanvasBoards,
  invalidateCanvasProjects,
} from './queries';
import type { CanvasProject } from '../types/canvas';

export function normalizeProjectRepoPath(raw: string | null | undefined): string {
  if (raw === null || raw === undefined) {
    return '';
  }
  let out = raw.trim().replace(/\\/gu, '/');
  while (out.length > 1 && out.endsWith('/')) {
    out = out.slice(0, -1);
  }
  if (/^[a-zA-Z]:/u.test(out)) {
    return out.toLowerCase();
  }
  return out;
}

export function repoDisplayName(repoPath: string | null | undefined): string {
  const norm = normalizeProjectRepoPath(repoPath);
  if (norm === '') {
    return 'Canvas';
  }
  const parts = norm.split('/').filter((part) => part !== '');
  const last = parts[parts.length - 1];
  if (last === undefined || last === '') {
    return 'Canvas';
  }
  return last;
}

export function findProjectForRepo(
  projects: readonly CanvasProject[],
  repoPath: string | null | undefined,
): CanvasProject | undefined {
  const target = normalizeProjectRepoPath(repoPath);
  if (target === '') {
    return undefined;
  }
  return projects.find((p) => normalizeProjectRepoPath(p.repo_path) === target);
}

export interface ResolvedProjectBoard {
  readonly projectId: string;
  readonly projectTitle: string;
  readonly boardId: string;
  readonly boardTitle: string;
}

function preferredIsNonEmpty(preferredBoardId: string | null | undefined): boolean {
  return preferredBoardId !== null && preferredBoardId !== undefined && preferredBoardId !== '';
}

export async function ensureProjectBoardForRepo(
  repoPath: string | null | undefined,
  preferredBoardId?: string | null,
): Promise<ResolvedProjectBoard | null> {
  const normRepo = normalizeProjectRepoPath(repoPath);
  if (normRepo === '') {
    if (preferredIsNonEmpty(preferredBoardId)) {
      const want = (preferredBoardId ?? '').trim();
      const boardRes = await api.canvasGetBoard(want);
      if (boardRes.isOk()) {
        const projectRes = await api.canvasGetProject(boardRes.value.project_id);
        if (projectRes.isOk() && normalizeProjectRepoPath(projectRes.value.repo_path) === '') {
          return {
            projectId: projectRes.value.id,
            projectTitle: projectRes.value.title,
            boardId: boardRes.value.id,
            boardTitle: boardRes.value.title,
          };
        }
      }
    }
    return null;
  }
  const projects = await fetchCanvasProjects().catch(() => null);
  if (projects === null) {
    return null;
  }
  let project = findProjectForRepo(projects, repoPath);
  if (project === undefined) {
    const rawTrimmed = (repoPath ?? '').trim();
    const created = await api.canvasCreateProject(repoDisplayName(repoPath), rawTrimmed);
    if (created.isErr()) {
      return null;
    }
    project = created.value;
    invalidateCanvasProjects();
  }
  const current = project;
  const boards = await fetchCanvasBoards(current.id).catch(() => null);
  if (boards === null) {
    return null;
  }
  const want = (preferredBoardId ?? '').trim();
  let board = want === '' ? undefined : boards.find((candidate) => candidate.id === want);
  if (board === undefined) {
    const first = boards[0];
    if (first !== undefined) {
      board = first;
    }
  }
  if (board === undefined) {
    const createdBoard = await api.canvasCreateBoard(current.id, 'Main');
    if (createdBoard.isErr()) {
      return null;
    }
    board = createdBoard.value;
    invalidateCanvasBoards(current.id);
  }
  return {
    projectId: current.id,
    projectTitle: current.title,
    boardId: board.id,
    boardTitle: board.title,
  };
}
