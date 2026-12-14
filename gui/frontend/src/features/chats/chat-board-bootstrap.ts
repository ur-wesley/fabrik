import type { ProjectBoardResolution, ResolvedProjectBoard } from '../../lib/canvas-project';
import { messageOf } from '../../lib/error-message';
import type { CanvasBoard, CanvasProject } from '../../types/canvas';

export const SCRATCH_PROJECT_TITLE = 'Scratch';
export const SCRATCH_BOARD_TITLE = 'Main';

export interface ChatBoardTarget {
  readonly projectId: string;
  readonly boardId: string;
}

/**
 * Api functions the resolver needs. Each returns null on failure so the resolver
 * stays free of Result handling and can be tested with plain fakes.
 */
export interface ChatBoardDeps {
  readonly ensureRepoBoard: (repoPath: string | null) => Promise<ResolvedProjectBoard | null>;
  readonly listProjects: () => Promise<readonly CanvasProject[] | null>;
  readonly createProject: (title: string, repoPath: string) => Promise<CanvasProject | null>;
  readonly listBoards: (projectId: string) => Promise<readonly CanvasBoard[] | null>;
  readonly createBoard: (projectId: string, title: string) => Promise<CanvasBoard | null>;
}

/** A backend call's outcome that keeps the backend's own error message. */
export type ChatBoardCall<T> =
  | { readonly ok: true; readonly value: T }
  | { readonly ok: false; readonly error: string };

/** The board a new chat thread lives on, or the backend message that stopped resolution. */
export type ChatBoardOutcome =
  | { readonly ok: true; readonly target: ChatBoardTarget }
  | { readonly ok: false; readonly error: string };

/**
 * Chat board deps that additionally report why a call failed. Every detailed method is
 * optional: without it the plain method runs and its failure yields an empty error text.
 */
export interface DetailedChatBoardDeps extends ChatBoardDeps {
  readonly ensureRepoBoardDetailed?: (repoPath: string | null) => Promise<ProjectBoardResolution>;
  readonly listProjectsDetailed?: () => Promise<ChatBoardCall<readonly CanvasProject[]>>;
  readonly createProjectDetailed?: (
    title: string,
    repoPath: string,
  ) => Promise<ChatBoardCall<CanvasProject>>;
  readonly listBoardsDetailed?: (
    projectId: string,
  ) => Promise<ChatBoardCall<readonly CanvasBoard[]>>;
  readonly createBoardDetailed?: (
    projectId: string,
    title: string,
  ) => Promise<ChatBoardCall<CanvasBoard>>;
}

/** Returns the first virtual (no repo) project titled `Scratch`, if any. */
export function pickScratchProject(projects: readonly CanvasProject[]): CanvasProject | undefined {
  return projects.find(
    (project) => project.title === SCRATCH_PROJECT_TITLE && (project.repo_path ?? '').trim() === '',
  );
}

/**
 * Picks the board a new chat thread should live on: the repo's project board when a repo
 * is known, otherwise a reusable Scratch board (created on first use). Returns null when no
 * board can be resolved.
 */
export async function resolveChatBoard(
  repoPath: string | null,
  deps: ChatBoardDeps,
): Promise<ChatBoardTarget | null> {
  const repo = (repoPath ?? '').trim();
  const repoBoard = await deps.ensureRepoBoard(repoPath).catch(() => null);
  if (repoBoard !== null) {
    return { projectId: repoBoard.projectId, boardId: repoBoard.boardId };
  }
  if (repo !== '') {
    // A real repo path that fails to resolve is an error, not a reason to use Scratch.
    return null;
  }

  const projects = await deps.listProjects();
  if (projects === null) {
    return null;
  }
  const project =
    pickScratchProject(projects) ?? (await deps.createProject(SCRATCH_PROJECT_TITLE, ''));
  if (project === null) {
    return null;
  }

  const boards = await deps.listBoards(project.id);
  if (boards === null) {
    return null;
  }
  const first = boards[0];
  if (first !== undefined) {
    return { projectId: project.id, boardId: first.id };
  }
  const created = await deps.createBoard(project.id, SCRATCH_BOARD_TITLE);
  return created === null ? null : { projectId: project.id, boardId: created.id };
}

/**
 * Resolves the board a new chat thread should live on, keeping the backend's message when a
 * canvas call fails so the UI can show the real reason. Thrown dep failures are reported the
 * same way instead of escaping.
 */
export async function resolveChatBoardDetailed(
  repoPath: string | null,
  deps: DetailedChatBoardDeps,
): Promise<ChatBoardOutcome> {
  try {
    return await resolveBoardOutcome(repoPath, deps);
  } catch (err) {
    return { ok: false, error: messageOf(err) };
  }
}

/** Runs the detailed dep when present, else the plain dep and maps its null to an empty error. */
async function callDep<T>(
  detailed: () => Promise<ChatBoardCall<T>> | undefined,
  plain: () => Promise<T | null>,
): Promise<ChatBoardCall<T>> {
  const result = await detailed();
  if (result !== undefined) {
    return result;
  }
  const value = await plain();
  return value === null ? { ok: false, error: '' } : { ok: true, value };
}

async function resolveBoardOutcome(
  repoPath: string | null,
  deps: DetailedChatBoardDeps,
): Promise<ChatBoardOutcome> {
  const repo = (repoPath ?? '').trim();
  const repoBoard = await callDep(
    () => deps.ensureRepoBoardDetailed?.(repoPath),
    () => deps.ensureRepoBoard(repoPath),
  );
  if (!repoBoard.ok) {
    return { ok: false, error: repoBoard.error };
  }
  if (repoBoard.value !== null) {
    return {
      ok: true,
      target: { projectId: repoBoard.value.projectId, boardId: repoBoard.value.boardId },
    };
  }
  if (repo !== '') {
    // A real repo path that fails to resolve is an error, not a reason to use Scratch.
    return { ok: false, error: '' };
  }

  const projects = await callDep(
    () => deps.listProjectsDetailed?.(),
    () => deps.listProjects(),
  );
  if (!projects.ok) {
    return { ok: false, error: projects.error };
  }
  let project = pickScratchProject(projects.value);
  if (project === undefined) {
    const created = await callDep(
      () => deps.createProjectDetailed?.(SCRATCH_PROJECT_TITLE, ''),
      () => deps.createProject(SCRATCH_PROJECT_TITLE, ''),
    );
    if (!created.ok) {
      return { ok: false, error: created.error };
    }
    project = created.value;
  }
  const current = project;

  const boards = await callDep(
    () => deps.listBoardsDetailed?.(current.id),
    () => deps.listBoards(current.id),
  );
  if (!boards.ok) {
    return { ok: false, error: boards.error };
  }
  const first = boards.value[0];
  if (first !== undefined) {
    return { ok: true, target: { projectId: current.id, boardId: first.id } };
  }
  const createdBoard = await callDep(
    () => deps.createBoardDetailed?.(current.id, SCRATCH_BOARD_TITLE),
    () => deps.createBoard(current.id, SCRATCH_BOARD_TITLE),
  );
  if (!createdBoard.ok) {
    return { ok: false, error: createdBoard.error };
  }
  return { ok: true, target: { projectId: current.id, boardId: createdBoard.value.id } };
}
