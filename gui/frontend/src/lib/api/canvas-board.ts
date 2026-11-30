import type { ResultAsync } from '@ur-wesley/ts-prelude/result';
import { CanvasService } from '../../../bindings/github.com/ur-wesley/fabrik/gui/index.js';
import type {
  CanvasAutoLinkResult,
  CanvasThoughtInput,
} from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import type {
  CanvasArchiveThoughtInput,
  CanvasArchiveThoughtResult,
  CanvasBoard,
  CanvasBranch,
  CanvasConfigPublic,
  CanvasDecisionModelTest,
  CanvasEdge,
  CanvasPosition,
  CanvasProject,
  CanvasProjectFile,
  CanvasSaveConfigRequest,
  CanvasThought,
} from '../../types/canvas';
import { CANVAS_CORE_MOCK_HANDLERS } from './mock/mock-canvas-core';
import { CANVAS_CHAT_MOCK_HANDLERS } from './mock/mock-canvas-chat';
import { callResult, requireNonNull, voidMock } from './runtime';

export const canvasBoardApi = {
  canvasListProjects(): ResultAsync<readonly CanvasProject[], Error> {
    return callResult<readonly CanvasProject[]>(
      async () => (await CanvasService.ListProjects()) ?? [],
      'CanvasListProjects',
      CANVAS_CORE_MOCK_HANDLERS.CanvasListProjects,
    );
  },

  canvasGetProject(id: string): ResultAsync<CanvasProject, Error> {
    return callResult<CanvasProject>(
      async () => requireNonNull(await CanvasService.GetProject(id), 'CanvasGetProject'),
      'CanvasGetProject',
      () => CANVAS_CORE_MOCK_HANDLERS.CanvasGetProject([id]),
    );
  },

  canvasCreateProject(title: string, repoPath: string): ResultAsync<CanvasProject, Error> {
    return callResult<CanvasProject>(
      async () =>
        requireNonNull(await CanvasService.CreateProject(title, repoPath), 'CanvasCreateProject'),
      'CanvasCreateProject',
      () => CANVAS_CORE_MOCK_HANDLERS.CanvasCreateProject([title, repoPath]),
    );
  },

  canvasTouchProject(id: string): ResultAsync<CanvasProject, Error> {
    return callResult<CanvasProject>(
      async () => requireNonNull(await CanvasService.TouchProject(id), 'CanvasTouchProject'),
      'CanvasTouchProject',
      () => CANVAS_CORE_MOCK_HANDLERS.CanvasTouchProject([id]),
    );
  },

  canvasLinkRepo(id: string, repoPath: string): ResultAsync<CanvasProject, Error> {
    return callResult<CanvasProject>(
      async () => requireNonNull(await CanvasService.LinkRepo(id, repoPath), 'CanvasLinkRepo'),
      'CanvasLinkRepo',
      () => CANVAS_CORE_MOCK_HANDLERS.CanvasLinkRepo([id, repoPath]),
    );
  },

  canvasRenameProject(id: string, title: string): ResultAsync<CanvasProject, Error> {
    return callResult<CanvasProject>(
      async () =>
        requireNonNull(await CanvasService.RenameProject(id, title), 'CanvasRenameProject'),
      'CanvasRenameProject',
      () => CANVAS_CORE_MOCK_HANDLERS.CanvasRenameProject([id, title]),
    );
  },

  canvasDeleteProject(id: string): ResultAsync<void, Error> {
    return callResult<void>(() => CanvasService.DeleteProject(id), 'CanvasDeleteProject', voidMock);
  },

  canvasUnlinkRepo(id: string): ResultAsync<CanvasProject, Error> {
    return callResult<CanvasProject>(
      async () => requireNonNull(await CanvasService.UnlinkRepo(id), 'CanvasUnlinkRepo'),
      'CanvasUnlinkRepo',
      () => CANVAS_CORE_MOCK_HANDLERS.CanvasUnlinkRepo([id]),
    );
  },

  canvasListBoards(projectID: string): ResultAsync<readonly CanvasBoard[], Error> {
    return callResult<readonly CanvasBoard[]>(
      async () => (await CanvasService.ListBoards(projectID)) ?? [],
      'CanvasListBoards',
      CANVAS_CORE_MOCK_HANDLERS.CanvasListBoards,
    );
  },

  canvasCreateBoard(projectID: string, title: string): ResultAsync<CanvasBoard, Error> {
    return callResult<CanvasBoard>(
      async () =>
        requireNonNull(await CanvasService.CreateBoard(projectID, title), 'CanvasCreateBoard'),
      'CanvasCreateBoard',
      () => CANVAS_CORE_MOCK_HANDLERS.CanvasCreateBoard([projectID, title]),
    );
  },

  canvasRenameBoard(id: string, title: string): ResultAsync<CanvasBoard, Error> {
    return callResult<CanvasBoard>(
      async () => requireNonNull(await CanvasService.RenameBoard(id, title), 'CanvasRenameBoard'),
      'CanvasRenameBoard',
      () => CANVAS_CORE_MOCK_HANDLERS.CanvasRenameBoard([id, title]),
    );
  },

  canvasDeleteBoard(id: string): ResultAsync<void, Error> {
    return callResult<void>(() => CanvasService.DeleteBoard(id), 'CanvasDeleteBoard', voidMock);
  },

  canvasListThoughts(boardID: string): ResultAsync<readonly CanvasThought[], Error> {
    return callResult<readonly CanvasThought[]>(
      async () => (await CanvasService.ListThoughts(boardID)) ?? [],
      'CanvasListThoughts',
      CANVAS_CORE_MOCK_HANDLERS.CanvasListThoughts,
    );
  },

  canvasListBranches(boardID: string): ResultAsync<readonly CanvasBranch[], Error> {
    return callResult<readonly CanvasBranch[]>(
      async () => (await CanvasService.ListBranches(boardID)) ?? [],
      'CanvasListBranches',
      CANVAS_CORE_MOCK_HANDLERS.CanvasListBranches,
    );
  },

  canvasDeleteBranch(id: string): ResultAsync<void, Error> {
    return callResult<void>(() => CanvasService.DeleteBranch(id), 'CanvasDeleteBranch', voidMock);
  },

  canvasUpdateBranch(
    id: string,
    name: string,
    status: string,
    commitRationale: string,
  ): ResultAsync<CanvasBranch, Error> {
    return callResult<CanvasBranch>(
      async () =>
        requireNonNull(
          await CanvasService.UpdateBranch(id, name, status, commitRationale),
          'CanvasUpdateBranch',
        ),
      'CanvasUpdateBranch',
      () => CANVAS_CORE_MOCK_HANDLERS.CanvasUpdateBranch([id, name, status, commitRationale]),
    );
  },

  canvasSetBranchStatus(id: string, status: string): ResultAsync<CanvasBranch, Error> {
    return callResult<CanvasBranch>(
      async () =>
        requireNonNull(await CanvasService.SetBranchStatus(id, status), 'CanvasSetBranchStatus'),
      'CanvasSetBranchStatus',
      () => CANVAS_CORE_MOCK_HANDLERS.CanvasSetBranchStatus([id, status]),
    );
  },

  canvasListEdges(boardID: string): ResultAsync<readonly CanvasEdge[], Error> {
    return callResult<readonly CanvasEdge[]>(
      async () => (await CanvasService.ListEdges(boardID)) ?? [],
      'CanvasListEdges',
      CANVAS_CORE_MOCK_HANDLERS.CanvasListEdges,
    );
  },

  canvasListLayout(boardID: string): ResultAsync<readonly CanvasPosition[], Error> {
    return callResult<readonly CanvasPosition[]>(
      async () => (await CanvasService.ListLayout(boardID)) ?? [],
      'CanvasListLayout',
      CANVAS_CORE_MOCK_HANDLERS.CanvasListLayout,
    );
  },

  canvasSetPosition(thoughtID: string, x: number, y: number): ResultAsync<CanvasPosition, Error> {
    return callResult<CanvasPosition>(
      async () =>
        requireNonNull(await CanvasService.SetPosition(thoughtID, x, y), 'CanvasSetPosition'),
      'CanvasSetPosition',
      () => CANVAS_CORE_MOCK_HANDLERS.CanvasSetPosition([thoughtID, x, y]),
    );
  },

  canvasSetPositions(
    positions: readonly CanvasPosition[],
  ): ResultAsync<readonly CanvasPosition[], Error> {
    const payload = positions.map((pos) => ({
      thought_id: pos.thought_id,
      x: pos.x,
      y: pos.y,
    }));
    return callResult<readonly CanvasPosition[]>(
      async () => (await CanvasService.SetPositions(payload)) ?? [],
      'CanvasSetPositions',
      () => CANVAS_CORE_MOCK_HANDLERS.CanvasSetPositions([payload]),
    );
  },

  canvasCreateThought(
    boardID: string,
    input: CanvasThoughtInput,
  ): ResultAsync<CanvasThought, Error> {
    return callResult<CanvasThought>(
      async () =>
        requireNonNull(await CanvasService.CreateThought(boardID, input), 'CanvasCreateThought'),
      'CanvasCreateThought',
    );
  },

  canvasCreateEdge(
    boardID: string,
    fromID: string,
    toID: string,
    opts: { readonly kind: string; readonly autoLinked?: boolean; readonly confidence?: number },
  ): ResultAsync<CanvasEdge, Error> {
    const autoLinked = opts.autoLinked ?? false;
    const confidence = opts.confidence ?? 1;
    return callResult<CanvasEdge>(
      async () =>
        requireNonNull(
          await CanvasService.CreateEdge(boardID, fromID, toID, opts.kind, autoLinked, confidence),
          'CanvasCreateEdge',
        ),
      'CanvasCreateEdge',
    );
  },

  canvasGetThought(thoughtID: string): ResultAsync<CanvasThought, Error> {
    return callResult<CanvasThought>(
      async () => requireNonNull(await CanvasService.GetThought(thoughtID), 'CanvasGetThought'),
      'CanvasGetThought',
    );
  },

  canvasGetBoard(boardID: string): ResultAsync<CanvasBoard, Error> {
    return callResult<CanvasBoard>(
      async () => requireNonNull(await CanvasService.GetBoard(boardID), 'CanvasGetBoard'),
      'CanvasGetBoard',
      () => CANVAS_CORE_MOCK_HANDLERS.CanvasGetBoard([boardID]),
    );
  },

  canvasUpdateThought(id: string, input: CanvasThoughtInput): ResultAsync<CanvasThought, Error> {
    return callResult<CanvasThought>(
      async () =>
        requireNonNull(await CanvasService.UpdateThought(id, input), 'CanvasUpdateThought'),
      'CanvasUpdateThought',
      () => CANVAS_CORE_MOCK_HANDLERS.CanvasUpdateThought([id, input]),
    );
  },

  canvasDeleteThought(id: string): ResultAsync<void, Error> {
    return callResult<void>(() => CanvasService.DeleteThought(id), 'CanvasDeleteThought', voidMock);
  },

  canvasArchiveThought(
    input: CanvasArchiveThoughtInput,
  ): ResultAsync<CanvasArchiveThoughtResult, Error> {
    return callResult<CanvasArchiveThoughtResult>(
      async () => requireNonNull(await CanvasService.ArchiveThought(input), 'CanvasArchiveThought'),
      'CanvasArchiveThought',
      () => CANVAS_CORE_MOCK_HANDLERS.CanvasArchiveThought([input]),
    );
  },

  canvasMoveThoughtsToBoard(
    ids: readonly string[],
    destBoardID: string,
  ): ResultAsync<readonly CanvasThought[], Error> {
    return callResult<readonly CanvasThought[]>(
      async () => (await CanvasService.MoveThoughtsToBoard([...ids], destBoardID)) ?? [],
      'CanvasMoveThoughtsToBoard',
      () => CANVAS_CORE_MOCK_HANDLERS.CanvasMoveThoughtsToBoard([[...ids], destBoardID]),
    );
  },

  canvasDeleteEdge(id: string): ResultAsync<void, Error> {
    return callResult<void>(() => CanvasService.DeleteEdge(id), 'CanvasDeleteEdge', voidMock);
  },

  canvasAutoLink(boardID: string, dryRun: boolean): ResultAsync<CanvasAutoLinkResult, Error> {
    return callResult<CanvasAutoLinkResult>(
      async () => requireNonNull(await CanvasService.AutoLink(boardID, dryRun), 'CanvasAutoLink'),
      'CanvasAutoLink',
      () => CANVAS_CORE_MOCK_HANDLERS.CanvasAutoLink([boardID, dryRun]),
    );
  },

  canvasListProjectFiles(
    boardID: string,
    repoPath: string,
    query: string,
    limit = 40,
  ): ResultAsync<readonly CanvasProjectFile[], Error> {
    return callResult<readonly CanvasProjectFile[]>(
      async () => (await CanvasService.ListProjectFiles(boardID, repoPath, query, limit)) ?? [],
      'CanvasListProjectFiles',
      () => CANVAS_CORE_MOCK_HANDLERS.CanvasListProjectFiles([boardID, repoPath, query, limit]),
    );
  },

  canvasGetConfig(): ResultAsync<CanvasConfigPublic, Error> {
    return callResult<CanvasConfigPublic>(
      async () => requireNonNull(await CanvasService.GetConfig(), 'CanvasGetConfig'),
      'CanvasGetConfig',
      CANVAS_CHAT_MOCK_HANDLERS.CanvasGetConfig,
    );
  },

  canvasSaveConfig(req: CanvasSaveConfigRequest): ResultAsync<CanvasConfigPublic, Error> {
    return callResult<CanvasConfigPublic>(
      async () => requireNonNull(await CanvasService.SaveConfig(req), 'CanvasSaveConfig'),
      'CanvasSaveConfig',
      CANVAS_CHAT_MOCK_HANDLERS.CanvasSaveConfig,
    );
  },

  canvasResetConfig(): ResultAsync<CanvasConfigPublic, Error> {
    return callResult<CanvasConfigPublic>(
      async () => requireNonNull(await CanvasService.ResetConfig(), 'CanvasResetConfig'),
      'CanvasResetConfig',
      CANVAS_CHAT_MOCK_HANDLERS.CanvasResetConfig,
    );
  },

  canvasTestDecisionModel(modelKey: string): ResultAsync<CanvasDecisionModelTest, Error> {
    return callResult<CanvasDecisionModelTest>(
      async () =>
        (await CanvasService.TestDecisionModel(modelKey)) ?? {
          model_key: modelKey,
          ok: false,
          latency_ms: 0,
        },
      'CanvasTestDecisionModel',
      () => CANVAS_CHAT_MOCK_HANDLERS.CanvasTestDecisionModel([modelKey]),
    );
  },
};
