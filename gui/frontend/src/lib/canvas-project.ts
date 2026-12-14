import { api } from './api';
import { messageOf } from './error-message';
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

/**
 * A board resolution that keeps the backend's own message on failure, so callers can
 * surface `ErrSchemaNewer` and friends instead of a generic "could not create" toast.
 */
export type ProjectBoardResolution =
  | { readonly ok: true; readonly value: ResolvedProjectBoard | null }
  | { readonly ok: false; readonly error: string };

function resolutionFailed(error: unknown): ProjectBoardResolution {
  return { ok: false, error: messageOf(error) };
}

/** Resolves the preferred board (and its project) for a blank repo path, i.e. Canvas/Home. */
async function resolveHomeProjectBoard(
  preferredBoardId: string | null | undefined,
): Promise<ProjectBoardResolution> {
  if (!preferredIsNonEmpty(preferredBoardId)) {
    return { ok: true, value: null };
  }
  const want = (preferredBoardId ?? '').trim();
  const boardRes = await api.canvasGetBoard(want);
  if (boardRes.isErr()) {
    return resolutionFailed(boardRes.error);
  }
  const projectRes = await api.canvasGetProject(boardRes.value.project_id);
  if (projectRes.isErr()) {
    return resolutionFailed(projectRes.error);
  }
  if (normalizeProjectRepoPath(projectRes.value.repo_path) !== '') {
    return { ok: true, value: null };
  }
  return {
    ok: true,
    value: {
      projectId: projectRes.value.id,
      projectTitle: projectRes.value.title,
      boardId: boardRes.value.id,
      boardTitle: boardRes.value.title,
    },
  };
}

/** Body of {@link ensureProjectBoardForRepoDetailed}; rejects only on unexpected failures. */
async function resolveProjectBoardForRepo(
  repoPath: string | null | undefined,
  preferredBoardId: string | null | undefined,
): Promise<ProjectBoardResolution> {
  if (normalizeProjectRepoPath(repoPath) === '') {
    return await resolveHomeProjectBoard(preferredBoardId);
  }
  const projects = await fetchCanvasProjects();
  let project = findProjectForRepo(projects, repoPath);
  if (project === undefined) {
    const rawTrimmed = (repoPath ?? '').trim();
    const created = await api.canvasCreateProject(repoDisplayName(repoPath), rawTrimmed);
    if (created.isErr()) {
      return resolutionFailed(created.error);
    }
    project = created.value;
    invalidateCanvasProjects();
  }
  const current = project;
  const boards = await fetchCanvasBoards(current.id);
  const want = (preferredBoardId ?? '').trim();
  let board = want === '' ? undefined : boards.find((candidate) => candidate.id === want);
  if (board === undefined) {
    board = boards[0];
  }
  if (board === undefined) {
    const createdBoard = await api.canvasCreateBoard(current.id, 'Main');
    if (createdBoard.isErr()) {
      return resolutionFailed(createdBoard.error);
    }
    board = createdBoard.value;
    invalidateCanvasBoards(current.id);
  }
  const chosen = board;
  return {
    ok: true,
    value: {
      projectId: current.id,
      projectTitle: current.title,
      boardId: chosen.id,
      boardTitle: chosen.title,
    },
  };
}

/**
 * Resolves the project board for a repo (or the preferred Canvas board when `repoPath` is
 * blank), keeping the backend error message when any canvas call fails.
 */
export async function ensureProjectBoardForRepoDetailed(
  repoPath: string | null | undefined,
  preferredBoardId?: string | null,
): Promise<ProjectBoardResolution> {
  try {
    return await resolveProjectBoardForRepo(repoPath, preferredBoardId);
  } catch (err) {
    return resolutionFailed(err);
  }
}

/**
 * Resolves the project board for a repo, or null when it cannot be resolved.
 * Use {@link ensureProjectBoardForRepoDetailed} when the backend's message matters.
 */
export async function ensureProjectBoardForRepo(
  repoPath: string | null | undefined,
  preferredBoardId?: string | null,
): Promise<ResolvedProjectBoard | null> {
  const res = await ensureProjectBoardForRepoDetailed(repoPath, preferredBoardId);
  return res.ok ? res.value : null;
}
