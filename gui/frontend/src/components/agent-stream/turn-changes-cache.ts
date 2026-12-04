import { ok, type Result } from '@ur-wesley/ts-prelude/result';
import { api } from '../../lib/api';
import type { CanvasTurnChanges } from '../../lib/api/canvas-chat-turns';

/**
 * Per-turn `TurnChanges` memo. Virtualized chat rows remount while scrolling and the card and
 * the review dialog read the same turn, so one successful read is reused until something
 * invalidates it. Concurrent reads of one turn share a single in-flight request.
 *
 * Every key carries a generation: an invalidate bumps it, drops the memo and the in-flight
 * entry, and notifies the subscribers of that key, so a mounted card or dialog re-reads the
 * turn and a read that started before the invalidate can no longer write stale data back.
 */
const results = new Map<string, CanvasTurnChanges>();
const inflight = new Map<string, { readonly generation: number; readonly request: Request }>();
const generations = new Map<string, number>();
const listeners = new Map<string, Set<() => void>>();

type Request = Promise<Result<CanvasTurnChanges, Error>>;

const turnKey = (sessionId: string, userMessageId: string): string =>
  `${sessionId}:${userMessageId}`;

const generationOf = (key: string): number => generations.get(key) ?? 0;

/** Drop the key's memo and in-flight entry, bump its generation, tell its subscribers. */
function bump(key: string): void {
  generations.set(key, generationOf(key) + 1);
  results.delete(key);
  inflight.delete(key);
  // A listener may unsubscribe while it runs; deleting from a Set mid-iteration is safe.
  for (const listener of listeners.get(key) ?? []) {
    listener();
  }
}

/** Drop one turn's memo, or every turn of a session when `userMessageId` is omitted. */
export function invalidateTurnChanges(sessionId: string, userMessageId?: string): void {
  const prefix = `${sessionId}:`;
  if (userMessageId !== undefined) {
    bump(`${prefix}${userMessageId}`);
    return;
  }
  const keys = new Set([
    ...results.keys(),
    ...inflight.keys(),
    ...generations.keys(),
    ...listeners.keys(),
  ]);
  for (const key of keys) {
    if (key.startsWith(prefix)) {
      bump(key);
    }
  }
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
  const key = turnKey(sessionId, userMessageId);
  const set = listeners.get(key) ?? new Set<() => void>();
  set.add(listener);
  listeners.set(key, set);
  return () => {
    set.delete(listener);
    if (set.size === 0 && listeners.get(key) === set) {
      listeners.delete(key);
    }
  };
}

/** The turn's changes, from the memo when it is warm. Only successful, checkpointed reads are memoized. */
export function loadTurnChanges(
  sessionId: string,
  userMessageId: string,
): Promise<Result<CanvasTurnChanges, Error>> {
  const key = turnKey(sessionId, userMessageId);
  const cached = results.get(key);
  if (cached !== undefined) {
    return Promise.resolve(ok<CanvasTurnChanges, Error>(cached));
  }
  const pending = inflight.get(key);
  if (pending !== undefined) {
    return pending.request;
  }
  const generation = generationOf(key);
  const request: Request = (async (): Promise<Result<CanvasTurnChanges, Error>> => {
    try {
      const res = await api.canvasChatTurnChanges(sessionId, userMessageId);
      // A read that an invalidate superseded settles for its caller but is not memoized.
      // A turn without a checkpoint is never memoized either: the checkpoint can appear later.
      if (res.isOk() && res.value.available && generationOf(key) === generation) {
        results.set(key, res.value);
      }
      return res;
    } finally {
      // ...and it leaves the newer in-flight entry alone.
      if (generationOf(key) === generation) {
        inflight.delete(key);
      }
    }
  })();
  inflight.set(key, { generation, request });
  return request;
}
