import type { ResultAsync } from '@ur-wesley/ts-prelude/result';
import type {
  DelegatedTask,
  DelegateTranscriptResult,
  ForwardedPrompt,
  SessionDiffStat,
  ShipCapabilities,
  ShipCommitResult,
  ShipMergeResult,
  ShipPRResult,
  ShipPushResult,
  SpawnBuildChatInput,
  SpawnBuildChatResult,
  StartDelegatedTaskInput,
  ThreadWorktreeInfo,
  ThreadWorktreeStatus,
} from '../../types/canvas';
import type { CanvasACPSession } from '../../types/canvas/bindings';
import { CANVAS_CHAT_MOCK_HANDLERS } from './mock/mock-canvas-chat';
import { ChatService } from './services.gen';
import { callResult, requireNonNull } from './runtime';

/** Input for opening a GitHub PR from a chat thread (one object, not six params). */
export interface ShipChatCreatePRInput {
  readonly boardID: string;
  readonly sessionID: string;
  readonly title: string;
  readonly body: string;
  readonly base: string;
  readonly draft: boolean;
}

/**
 * Typed Wave 3/4 control-plane RPCs: auto-continue, worktrees, ship, async
 * delegation and forwarded prompts. Each call routes through `ChatService`
 * (local Wails binding or remote invoke) and falls back to an inert mock
 * outside a live backend, mirroring `canvasChatApi`.
 */
export const canvasChatControlPlaneApi = {
  setChatAutoContinue(
    boardID: string,
    sessionID: string,
    enabled: boolean,
  ): ResultAsync<CanvasACPSession, Error> {
    return callResult<CanvasACPSession>(
      async () =>
        requireNonNull(
          await ChatService.SetAutoContinue(boardID, sessionID, enabled),
          'CanvasSetAutoContinue',
        ),
      'CanvasSetAutoContinue',
      () => CANVAS_CHAT_MOCK_HANDLERS.CanvasSetAutoContinue([boardID, sessionID, enabled]),
    );
  },

  createChatWorktree(
    boardID: string,
    sessionID: string,
    branchSlug: string,
  ): ResultAsync<ThreadWorktreeInfo, Error> {
    return callResult<ThreadWorktreeInfo>(
      async () =>
        requireNonNull(
          await ChatService.CreateWorktree(boardID, sessionID, branchSlug),
          'CanvasCreateWorktree',
        ),
      'CanvasCreateWorktree',
      () => CANVAS_CHAT_MOCK_HANDLERS.CanvasCreateWorktree([boardID, sessionID, branchSlug]),
    );
  },

  getChatWorktreeStatus(
    boardID: string,
    sessionID: string,
  ): ResultAsync<ThreadWorktreeStatus, Error> {
    return callResult<ThreadWorktreeStatus>(
      async () =>
        requireNonNull(
          await ChatService.GetWorktreeStatus(boardID, sessionID),
          'CanvasGetWorktreeStatus',
        ),
      'CanvasGetWorktreeStatus',
      () => CANVAS_CHAT_MOCK_HANDLERS.CanvasGetWorktreeStatus([boardID, sessionID]),
    );
  },

  removeChatWorktree(boardID: string, sessionID: string, force = false): ResultAsync<void, Error> {
    return callResult<void>(
      () => ChatService.RemoveWorktree(boardID, sessionID, force),
      'CanvasRemoveWorktree',
      () => CANVAS_CHAT_MOCK_HANDLERS.CanvasRemoveWorktree([boardID, sessionID, force]),
    );
  },

  getChatShipCapabilities(
    boardID: string,
    sessionID: string,
  ): ResultAsync<ShipCapabilities, Error> {
    return callResult<ShipCapabilities>(
      async () =>
        requireNonNull(
          await ChatService.ShipCapabilities(boardID, sessionID),
          'CanvasShipCapabilities',
        ),
      'CanvasShipCapabilities',
      () => CANVAS_CHAT_MOCK_HANDLERS.CanvasShipCapabilities([boardID, sessionID]),
    );
  },

  shipChatCommit(
    boardID: string,
    sessionID: string,
    message: string,
    stageAll: boolean,
  ): ResultAsync<ShipCommitResult, Error> {
    return callResult<ShipCommitResult>(
      async () =>
        requireNonNull(
          await ChatService.ShipCommit(boardID, sessionID, message, stageAll),
          'CanvasShipCommit',
        ),
      'CanvasShipCommit',
      () => CANVAS_CHAT_MOCK_HANDLERS.CanvasShipCommit([boardID, sessionID, message, stageAll]),
    );
  },

  shipChatPush(
    boardID: string,
    sessionID: string,
    setUpstream: boolean,
  ): ResultAsync<ShipPushResult, Error> {
    return callResult<ShipPushResult>(
      async () =>
        requireNonNull(
          await ChatService.ShipPush(boardID, sessionID, setUpstream),
          'CanvasShipPush',
        ),
      'CanvasShipPush',
      () => CANVAS_CHAT_MOCK_HANDLERS.CanvasShipPush([boardID, sessionID, setUpstream]),
    );
  },

  shipChatCreatePR(input: ShipChatCreatePRInput): ResultAsync<ShipPRResult, Error> {
    return callResult<ShipPRResult>(
      async () =>
        requireNonNull(
          await ChatService.ShipCreatePR(
            input.boardID,
            input.sessionID,
            input.title,
            input.body,
            input.base,
            input.draft,
          ),
          'CanvasShipCreatePR',
        ),
      'CanvasShipCreatePR',
      () =>
        CANVAS_CHAT_MOCK_HANDLERS.CanvasShipCreatePR([
          input.boardID,
          input.sessionID,
          input.title,
          input.body,
          input.base,
          input.draft,
        ]),
    );
  },

  shipChatMergeWorktree(
    boardID: string,
    sessionID: string,
    removeAfter: boolean,
  ): ResultAsync<ShipMergeResult, Error> {
    return callResult<ShipMergeResult>(
      async () =>
        requireNonNull(
          await ChatService.ShipMergeWorktree(boardID, sessionID, removeAfter),
          'CanvasShipMergeWorktree',
        ),
      'CanvasShipMergeWorktree',
      () => CANVAS_CHAT_MOCK_HANDLERS.CanvasShipMergeWorktree([boardID, sessionID, removeAfter]),
    );
  },

  startChatDelegate(input: StartDelegatedTaskInput): ResultAsync<DelegatedTask, Error> {
    return callResult<DelegatedTask>(
      async () => requireNonNull(await ChatService.StartDelegate(input), 'CanvasStartDelegate'),
      'CanvasStartDelegate',
      () => CANVAS_CHAT_MOCK_HANDLERS.CanvasStartDelegate([input]),
    );
  },

  listChatDelegates(
    boardID: string,
    parentSessionID: string,
  ): ResultAsync<readonly DelegatedTask[], Error> {
    return callResult<readonly DelegatedTask[]>(
      async () => (await ChatService.ListDelegates(boardID, parentSessionID)) ?? [],
      'CanvasListDelegates',
      () => CANVAS_CHAT_MOCK_HANDLERS.CanvasListDelegates([boardID, parentSessionID]),
    );
  },

  canvasChatListBoardDelegates(boardID: string): ResultAsync<readonly DelegatedTask[], Error> {
    return callResult<readonly DelegatedTask[]>(
      async () => (await ChatService.ListBoardDelegates(boardID)) ?? [],
      'CanvasListBoardDelegates',
      () => CANVAS_CHAT_MOCK_HANDLERS.CanvasListBoardDelegates([boardID]),
    );
  },

  getChatDelegate(boardID: string, taskID: string): ResultAsync<DelegatedTask, Error> {
    return callResult<DelegatedTask>(
      async () =>
        requireNonNull(await ChatService.GetDelegate(boardID, taskID), 'CanvasGetDelegate'),
      'CanvasGetDelegate',
      () => CANVAS_CHAT_MOCK_HANDLERS.CanvasGetDelegate([boardID, taskID]),
    );
  },

  cancelChatDelegate(boardID: string, taskID: string): ResultAsync<void, Error> {
    return callResult<void>(
      () => ChatService.CancelDelegate(boardID, taskID),
      'CanvasCancelDelegate',
      () => CANVAS_CHAT_MOCK_HANDLERS.CanvasCancelDelegate([boardID, taskID]),
    );
  },

  readChatDelegateTranscript(
    boardID: string,
    taskID: string,
    limit = 50,
  ): ResultAsync<DelegateTranscriptResult, Error> {
    return callResult<DelegateTranscriptResult>(
      async () =>
        requireNonNull(
          await ChatService.ReadDelegateTranscript(boardID, taskID, limit),
          'CanvasReadDelegateTranscript',
        ),
      'CanvasReadDelegateTranscript',
      () => CANVAS_CHAT_MOCK_HANDLERS.CanvasReadDelegateTranscript([boardID, taskID, limit]),
    );
  },

  listChatForwardedPrompts(
    boardID: string,
    sessionID: string,
  ): ResultAsync<readonly ForwardedPrompt[], Error> {
    return callResult<readonly ForwardedPrompt[]>(
      async () => (await ChatService.ListForwardedPrompts(boardID, sessionID)) ?? [],
      'CanvasListForwardedPrompts',
      () => CANVAS_CHAT_MOCK_HANDLERS.CanvasListForwardedPrompts([boardID, sessionID]),
    );
  },

  replyChatForwardedQuestion(
    boardID: string,
    sessionID: string,
    requestID: string,
    answers: (string[] | null)[] | null,
  ): ResultAsync<void, Error> {
    return callResult<void>(
      () => ChatService.ReplyForwardedQuestion(boardID, sessionID, requestID, answers),
      'CanvasReplyForwardedQuestion',
      () => CANVAS_CHAT_MOCK_HANDLERS.CanvasReplyForwardedQuestion([boardID, sessionID, requestID]),
    );
  },

  replyChatForwardedPermission(
    boardID: string,
    sessionID: string,
    requestID: string,
    outcome: string,
  ): ResultAsync<void, Error> {
    return callResult<void>(
      () => ChatService.ReplyForwardedPermission(boardID, sessionID, requestID, outcome),
      'CanvasReplyForwardedPermission',
      () =>
        CANVAS_CHAT_MOCK_HANDLERS.CanvasReplyForwardedPermission([boardID, sessionID, requestID]),
    );
  },

  canvasChatSpawnBuild(input: SpawnBuildChatInput): ResultAsync<SpawnBuildChatResult, Error> {
    return callResult<SpawnBuildChatResult>(
      async () => requireNonNull(await ChatService.SpawnBuildChat(input), 'CanvasSpawnBuildChat'),
      'CanvasSpawnBuildChat',
      () => CANVAS_CHAT_MOCK_HANDLERS.CanvasSpawnBuildChat([input]),
    );
  },

  canvasChatSessionDiffStats(boardID: string): ResultAsync<readonly SessionDiffStat[], Error> {
    return callResult<readonly SessionDiffStat[]>(
      async () => (await ChatService.SessionDiffStats(boardID)) ?? [],
      'CanvasSessionDiffStats',
      () => CANVAS_CHAT_MOCK_HANDLERS.CanvasSessionDiffStats([boardID]),
    );
  },
};
