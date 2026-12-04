import type { Result } from '@ur-wesley/ts-prelude/result';
import { api } from '../../lib/api';
import type { CanvasTurnChanges } from '../../lib/api/canvas-chat-turns';
import { createKeyedMemoCache } from './keyed-memo-cache';

/**
 * Per-turn `TurnChanges` memo. Virtualized chat rows remount while scrolling and the card and
 * the review dialog read the same turn, so one successful read is reused until something
 * invalidates it. Concurrent reads of one turn share a single in-flight request.
 */
const cache = createKeyedMemoCache<CanvasTurnChanges>({
  // A turn without a checkpoint is never memoized: the checkpoint can appear later.
  shouldMemoize: (value) => value.available,
});

const turnKey = (sessionId: string, userMessageId: string): string =>
  `${sessionId}:${userMessageId}`;

/** Drop one turn's memo, or every turn of a session when `userMessageId` is omitted. */
export function invalidateTurnChanges(sessionId: string, userMessageId?: string): void {
  const prefix = `${sessionId}:`;
  if (userMessageId !== undefined) {
    cache.invalidate(`${prefix}${userMessageId}`);
    return;
  }
  cache.invalidateMatching((key) => key.startsWith(prefix));
}

/**
 * Re-read the turn whenever it is invalidated. Returns the unsubscribe function; call it on
 * unmount so a closed dialog does not keep reloading.
 */
export function subscribeTurnChanges(
  sessionId: string,
  userMessageId: string,
  listener: () => void,
): () => void {
  return cache.subscribe(turnKey(sessionId, userMessageId), listener);
}

/** The turn's changes, from the memo when it is warm. Only successful, checkpointed reads are memoized. */
export function loadTurnChanges(
  sessionId: string,
  userMessageId: string,
): Promise<Result<CanvasTurnChanges, Error>> {
  return cache.load(turnKey(sessionId, userMessageId), async () =>
    api.canvasChatTurnChanges(sessionId, userMessageId),
  );
}
