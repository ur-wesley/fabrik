import type { ResultAsync } from '@ur-wesley/ts-prelude/result';
import type { CanvasChatHTMLRender } from '../../types/canvas';
import { ChatService } from './services.gen';
import { CANVAS_CHAT_MOCK_HANDLERS } from './mock/mock-canvas-chat';
import { callResult, requireNonNull } from './runtime';

/**
 * Inline HTML pages published by the `chat_render_html` tool. Reads are
 * session-scoped: the backend only returns a page to the thread that published
 * it, so a render id can never open another chat's content.
 */
export const canvasChatHTMLRendersApi = {
  chatReadHtmlRender(
    sessionId: string,
    renderId: string,
  ): ResultAsync<CanvasChatHTMLRender, Error> {
    return callResult<CanvasChatHTMLRender>(
      async () =>
        requireNonNull(await ChatService.ReadHTMLRender(sessionId, renderId), 'ChatReadHtmlRender'),
      'ChatReadHtmlRender',
      () => CANVAS_CHAT_MOCK_HANDLERS.ChatReadHtmlRender([sessionId, renderId]),
    );
  },
};
