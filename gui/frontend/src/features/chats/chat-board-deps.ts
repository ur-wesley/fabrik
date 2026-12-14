import type { ResultAsync } from '@ur-wesley/ts-prelude/result';
import { api } from '../../lib/api';
import { ensureProjectBoardForRepoDetailed } from '../../lib/canvas-project';
import { invalidateCanvasBoards, invalidateCanvasProjects } from '../../lib/queries';
import type { CanvasBoard, CanvasProject } from '../../types/canvas';
import type { ChatBoardCall, DetailedChatBoardDeps } from './chat-board-bootstrap';

/** Runs a canvas api call and keeps the backend's message on failure. */
async function callCanvas<T>(call: () => ResultAsync<T, Error>): Promise<ChatBoardCall<T>> {
  const res = await call();
  return res.isOk() ? { ok: true, value: res.value } : { ok: false, error: res.error.message };
}

/** Drops the error text for callers that only care whether the value exists. */
function valueOrNull<T>(result: ChatBoardCall<T>): T | null {
  return result.ok ? result.value : null;
}

const listProjectsDetailed = (): Promise<ChatBoardCall<readonly CanvasProject[]>> =>
  callCanvas(() => api.canvasListProjects());

const createProjectDetailed = async (
  title: string,
  repoPath: string,
): Promise<ChatBoardCall<CanvasProject>> => {
  const res = await callCanvas(() => api.canvasCreateProject(title, repoPath));
  if (res.ok) {
    invalidateCanvasProjects();
  }
  return res;
};

const listBoardsDetailed = (projectId: string): Promise<ChatBoardCall<readonly CanvasBoard[]>> =>
  callCanvas(() => api.canvasListBoards(projectId));

const createBoardDetailed = async (
  projectId: string,
  title: string,
): Promise<ChatBoardCall<CanvasBoard>> => {
  const res = await callCanvas(() => api.canvasCreateBoard(projectId, title));
  if (res.ok) {
    invalidateCanvasBoards(projectId);
  }
  return res;
};

export const chatBoardDeps: DetailedChatBoardDeps = {
  ensureRepoBoard: async (repo) => valueOrNull(await ensureProjectBoardForRepoDetailed(repo, null)),
  ensureRepoBoardDetailed: (repo) => ensureProjectBoardForRepoDetailed(repo, null),
  listProjects: async () => valueOrNull(await listProjectsDetailed()),
  createProject: async (title, repoPath) =>
    valueOrNull(await createProjectDetailed(title, repoPath)),
  listBoards: async (projectId) => valueOrNull(await listBoardsDetailed(projectId)),
  createBoard: async (projectId, title) => valueOrNull(await createBoardDetailed(projectId, title)),
  listProjectsDetailed,
  createProjectDetailed,
  listBoardsDetailed,
  createBoardDetailed,
};
