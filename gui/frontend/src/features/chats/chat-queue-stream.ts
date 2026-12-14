import { invalidateChatHistoryQueries } from '../../lib/queries';
import { useChatQueue, type ChatQueueView } from './use-chat-queue';
import { useChatStream, type UseChatStreamOptions } from './use-chat-stream';

export type ChatStreamWithQueue = ReturnType<typeof useChatStream> & {
  readonly queue: ChatQueueView;
};

/**
 * The chat stream plus the open session's message queue, wired together: a send that arrives while a turn runs is
 * queued for after it instead of being dropped, and a drained message reloads history exactly as the done handler does.
 * Kept out of the pane so `chat-center-pane.tsx` stays under the repo's file-length limit.
 */
export function useChatStreamWithQueue(opts: UseChatStreamOptions): ChatStreamWithQueue {
  // Late-bound both ways: the queue reports starts to the stream, the stream takes its queue option from the hook.
  let reloadHistory: ((sessionId: string) => void) | undefined;
  const queue = useChatQueue({
    sessionId: opts.sessionId,
    onStarted: (started) => {
      // Only the session on screen may reload: a queue event for a thread the user left must not touch the open pane.
      if (opts.sessionId() !== started) {
        return;
      }
      invalidateChatHistoryQueries(started);
      reloadHistory?.(started);
    },
  });
  const stream = useChatStream({
    ...opts,
    onQueueWhileSending: queue.enqueue,
    onSteerWhileSending: queue.steerDirect,
  });
  reloadHistory = (sessionId: string): void => void stream.loadHistory(sessionId);
  return { ...stream, queue };
}
