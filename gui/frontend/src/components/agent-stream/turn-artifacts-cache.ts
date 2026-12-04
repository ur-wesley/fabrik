import { Events } from '@wailsio/runtime';
import type { Result } from '@ur-wesley/ts-prelude/result';
import { api } from '../../lib/api';
import { isPlainRecord, recordString } from '../../lib/record-utils';
import type { CanvasChatArtifact } from '../../types/canvas';
import { CANVAS_EVENT_CHAT_ARTIFACTS_CHANGED } from '../../types/canvas';
import { createKeyedMemoCache } from './keyed-memo-cache';

/**
 * Per-session `ListArtifacts` memo. Virtualized chat rows remount while scrolling and every
 * turn card of one session reads the same list, so one successful read is reused until
 * something invalidates it. Concurrent reads of one session share a single in-flight request.
 */
const cache = createKeyedMemoCache<readonly CanvasChatArtifact[]>();

let bridgeSubscribed = false;

/** One process-wide Wails subscription: backend artifact writes invalidate that session. */
function ensureBridgeSubscribed(): void {
  if (bridgeSubscribed) {
    return;
  }
  bridgeSubscribed = true;
  try {
    Events.On(CANVAS_EVENT_CHAT_ARTIFACTS_CHANGED, (ev: { data?: unknown }) => {
      const sessionId = isPlainRecord(ev.data) ? recordString(ev.data, 'session_id') : '';
      if (sessionId !== '') {
        cache.invalidate(sessionId);
      }
    });
  } catch {
    // Outside the Wails runtime there is no event bridge; tests drive the cache directly.
    bridgeSubscribed = false;
  }
}

/** Drop one session's memo so the next load refetches it. */
export function invalidateSessionArtifacts(sessionId: string): void {
  ensureBridgeSubscribed();
  cache.invalidate(sessionId);
}

/**
 * Re-read the session whenever it is invalidated. Returns the unsubscribe function; call it on
 * unmount so a closed card does not keep reloading.
 */
export function subscribeSessionArtifacts(sessionId: string, listener: () => void): () => void {
  ensureBridgeSubscribed();
  return cache.subscribe(sessionId, listener);
}

/** The session's artifacts, from the memo when it is warm. Only successful reads are memoized. */
export function loadSessionArtifacts(
  sessionId: string,
): Promise<Result<readonly CanvasChatArtifact[], Error>> {
  ensureBridgeSubscribed();
  return cache.load(sessionId, async () => api.canvasChatListArtifacts(sessionId));
}
