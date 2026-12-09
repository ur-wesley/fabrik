import type { ResultAsync } from '@ur-wesley/ts-prelude/result';
import { ChatService } from './services.gen';
import type {
  CanvasChangedFile,
  CanvasRewindPreview,
  CanvasTurnChanges,
  CanvasRewindResult,
} from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import type { CanvasACPSession } from '../../types/canvas';
import { CANVAS_CHAT_TURNS_MOCK_HANDLERS } from './mock/mock-canvas-chat-turns';
import { callResult, requireNonNull } from './runtime';

export type { CanvasChangedFile, CanvasTurnChanges, CanvasRewindPreview, CanvasRewindResult };

/**
 * One finished turn's checkpoint: its changed files and diff, undoing them, and the
 * rewind / fork / provider switch that replay the transcript afterwards.
 */
export const canvasChatTurnsApi = {
  canvasChatTurnChanges(
    sessionID: string,
    userMessageID: string,
  ): ResultAsync<CanvasTurnChanges, Error> {
    return callResult<CanvasTurnChanges>(
      async () =>
        requireNonNull(
          await ChatService.TurnChanges(sessionID, userMessageID),
          'CanvasChatTurnChanges',
        ),
      'CanvasChatTurnChanges',
      () => CANVAS_CHAT_TURNS_MOCK_HANDLERS.CanvasChatTurnChanges([sessionID, userMessageID]),
    );
  },

  canvasChatUndoTurn(
    sessionID: string,
    userMessageID: string,
    paths: readonly string[],
  ): ResultAsync<readonly string[], Error> {
    const pathsJSON = JSON.stringify(paths);
    return callResult<readonly string[]>(
      async () => (await ChatService.UndoTurn(sessionID, userMessageID, pathsJSON)) ?? [],
      'CanvasChatUndoTurn',
      () =>
        CANVAS_CHAT_TURNS_MOCK_HANDLERS.CanvasChatUndoTurn([sessionID, userMessageID, pathsJSON]),
    );
  },

  canvasChatRewind(
    sessionID: string,
    userMessageID: string,
    restoreFiles: boolean,
  ): ResultAsync<CanvasRewindResult, Error> {
    return callResult<CanvasRewindResult>(
      async () =>
        requireNonNull(
          await ChatService.Rewind(sessionID, userMessageID, restoreFiles),
          'CanvasChatRewind',
        ),
      'CanvasChatRewind',
      () =>
        CANVAS_CHAT_TURNS_MOCK_HANDLERS.CanvasChatRewind([sessionID, userMessageID, restoreFiles]),
    );
  },

  canvasChatRewindPreview(
    sessionID: string,
    userMessageID: string,
  ): ResultAsync<CanvasRewindPreview, Error> {
    return callResult<CanvasRewindPreview>(
      async () =>
        requireNonNull(
          await ChatService.RewindPreview(sessionID, userMessageID),
          'CanvasChatRewindPreview',
        ),
      'CanvasChatRewindPreview',
      () => CANVAS_CHAT_TURNS_MOCK_HANDLERS.CanvasChatRewindPreview([sessionID, userMessageID]),
    );
  },

  canvasChatRestoreFilesFrom(
    sessionID: string,
    userMessageID: string,
  ): ResultAsync<readonly string[], Error> {
    return callResult<readonly string[]>(
      async () => (await ChatService.RestoreFilesFrom(sessionID, userMessageID)) ?? [],
      'CanvasChatRestoreFilesFrom',
      () => CANVAS_CHAT_TURNS_MOCK_HANDLERS.CanvasChatRestoreFilesFrom([sessionID, userMessageID]),
    );
  },

  canvasChatFork(sessionID: string, messageID: string): ResultAsync<CanvasACPSession, Error> {
    return callResult<CanvasACPSession>(
      async () => requireNonNull(await ChatService.Fork(sessionID, messageID), 'CanvasChatFork'),
      'CanvasChatFork',
      () => CANVAS_CHAT_TURNS_MOCK_HANDLERS.CanvasChatFork([sessionID, messageID]),
    );
  },

  canvasChatSetProvider(
    sessionID: string,
    provider: string,
    model: string,
  ): ResultAsync<CanvasACPSession, Error> {
    return callResult<CanvasACPSession>(
      async () =>
        requireNonNull(
          await ChatService.SetProvider(sessionID, provider, model),
          'CanvasChatSetProvider',
        ),
      'CanvasChatSetProvider',
      () => CANVAS_CHAT_TURNS_MOCK_HANDLERS.CanvasChatSetProvider([sessionID, provider, model]),
    );
  },
};
