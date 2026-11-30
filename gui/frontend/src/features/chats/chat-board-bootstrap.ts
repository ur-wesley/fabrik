import type { ResolvedProjectBoard } from '../../lib/canvas-project';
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
