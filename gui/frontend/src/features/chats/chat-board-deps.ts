import { api } from '../../lib/api';
import { ensureProjectBoardForRepo } from '../../lib/canvas-project';
import { invalidateCanvasBoards, invalidateCanvasProjects } from '../../lib/queries';
import type { ChatBoardDeps } from './chat-board-bootstrap';

export const chatBoardDeps: ChatBoardDeps = {
  ensureRepoBoard: (repo) => ensureProjectBoardForRepo(repo, null).catch(() => null),
  listProjects: async () => {
    const res = await api.canvasListProjects();
    return res.isOk() ? res.value : null;
  },
  createProject: async (title, repoPath) => {
    const res = await api.canvasCreateProject(title, repoPath);
    if (!res.isOk()) {
      return null;
    }
    invalidateCanvasProjects();
    return res.value;
  },
  listBoards: async (projectId) => {
    const res = await api.canvasListBoards(projectId);
    return res.isOk() ? res.value : null;
  },
  createBoard: async (projectId, title) => {
    const res = await api.canvasCreateBoard(projectId, title);
    if (!res.isOk()) {
      return null;
    }
    invalidateCanvasBoards(projectId);
    return res.value;
  },
};
