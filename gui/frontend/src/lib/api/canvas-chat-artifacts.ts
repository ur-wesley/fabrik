import type { ResultAsync } from '@ur-wesley/ts-prelude/result';
import type {
  RepoBinaryContent,
  RepoFileContent,
} from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import type { CanvasChatArtifact } from '../../types/canvas';
import { ChatService } from './services.gen';
import { CANVAS_CHAT_MOCK_HANDLERS } from './mock/mock-canvas-chat';
import { callResult, requireNonNull } from './runtime';

/**
 * Session-scoped chat artifacts: durable file deliverables (plans, docs, media)
 * recorded per chat session. Reads go through the backend allowlist so
 * provider-managed files outside the repo preview safely.
 */
export const canvasChatArtifactsApi = {
  canvasChatListArtifacts(sessionId: string): ResultAsync<readonly CanvasChatArtifact[], Error> {
    return callResult<readonly CanvasChatArtifact[]>(
      async () => (await ChatService.ListArtifacts(sessionId)) ?? [],
      'CanvasChatListArtifacts',
      CANVAS_CHAT_MOCK_HANDLERS.CanvasChatListArtifacts,
    );
  },

  canvasChatReadArtifact(
    sessionId: string,
    artifactId: string,
  ): ResultAsync<RepoFileContent, Error> {
    return callResult<RepoFileContent>(
      async () =>
        requireNonNull(
          await ChatService.ReadArtifact(sessionId, artifactId),
          'CanvasChatReadArtifact',
        ),
      'CanvasChatReadArtifact',
      () => CANVAS_CHAT_MOCK_HANDLERS.CanvasChatReadArtifact([sessionId, artifactId]),
    );
  },

  canvasChatReadArtifactBinary(
    sessionId: string,
    artifactId: string,
  ): ResultAsync<RepoBinaryContent, Error> {
    return callResult<RepoBinaryContent>(
      async () =>
        requireNonNull(
          await ChatService.ReadArtifactBinary(sessionId, artifactId),
          'CanvasChatReadArtifactBinary',
        ),
      'CanvasChatReadArtifactBinary',
      () => CANVAS_CHAT_MOCK_HANDLERS.CanvasChatReadArtifactBinary([sessionId, artifactId]),
    );
  },
};
