import { Events } from '@wailsio/runtime';
import { CANVAS_EVENT_QUEUE_STREAM, CANVAS_EVENT_QUEUE_UPDATED } from '../types/canvas';
import { parseQueueStreamEnvelope, parseQueueUpdatedPayload } from './queue-live-events';
import type { QueueCanvasListenersOptions, QueueStore } from './queue-store-types';

export function bindQueueCanvasListeners(
  store: QueueStore,
  options: QueueCanvasListenersOptions,
): (() => void) | undefined {
  let offUpdated: (() => void) | undefined;
  let offStream: (() => void) | undefined;
  const resolveBid = (): string | null => {
    const explicit = options.getActiveBoardId();
    if (explicit !== null && explicit.trim() !== '') {
      return explicit.trim();
    }
    return store.state.boardId();
  };

  try {
    offUpdated = Events.On(CANVAS_EVENT_QUEUE_UPDATED, (payload) => {
      const data = parseQueueUpdatedPayload(payload.data);
      const bid = resolveBid();
      const matched = store.actions.handleQueueUpdatedEvent(data, bid);
      if (!matched || bid === null || bid === '') {
        return;
      }
      if (data.event !== 'diff' && data.event !== 'board_state') {
        store.actions.scheduleRefresh(bid);
      }
      options.onQueueUpdated?.(bid);
    });
    offStream = Events.On(CANVAS_EVENT_QUEUE_STREAM, (payload) => {
      const data = parseQueueStreamEnvelope(payload.data);
      if (data === undefined) {
        return;
      }
      store.actions.handleQueueStreamEvent(data, resolveBid());
    });
  } catch {
    return undefined;
  }
  return () => {
    try {
      offUpdated?.();
      offStream?.();
    } catch {
      /* vite dev */
    }
  };
}
