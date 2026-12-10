import { toast } from 'solid-sonner';
import type { ChatAttachment } from './chat-attachments';
import { hasErrorSinceLastUser, makeInlineErrorEvent } from './chat-stream-helpers';
import type { ChatCenterStateStore } from './use-chat-center-state';

/** A send that lost the turn to a drain is refused by the backend with this message. */
export function isTurnInFlightMessage(message: string): boolean {
  const lower = message.toLowerCase();
  return lower.includes('[turn_in_flight]') || lower.includes('session already has an active turn');
}

/** One rejected send: the text the user typed, the bubble it added, and the backend's complaint. */
export interface RejectedSend {
  readonly text: string;
  readonly attachments: readonly ChatAttachment[];
  readonly userEventId: string;
  readonly message: string;
}

/**
 * Turns a rejected send into a queued message when the backend refused it because a turn is already running: the drain
 * started a queued item between the user pressing Enter and the send arriving, so the typed text belongs behind that
 * item instead of in an error toast. Resolves true when the message really was queued and the caller must stay quiet;
 * otherwise the typed text goes back into a still-empty composer and the caller shows the error as before.
 *
 * Kept out of `use-chat-stream.ts` so that file stays under the repo's file-length limit.
 */
export function createBusySendQueueing(
  state: ChatCenterStateStore,
  queueWhileSending:
    | ((text: string, attachments: readonly ChatAttachment[]) => Promise<boolean>)
    | undefined,
): (send: RejectedSend) => Promise<boolean> {
  return async (send) => {
    if (!isTurnInFlightMessage(send.message)) {
      return false;
    }
    const queued =
      queueWhileSending !== undefined && (await queueWhileSending(send.text, send.attachments));
    if (queued) {
      // The queued message takes the place of the bubble of a send that never ran.
      state.setEvents((prev) => prev.filter((ev) => ev.id !== send.userEventId));
      return true;
    }
    if (state.draft() === '') {
      state.setDraft(send.text);
    }
    if (state.attachments().length === 0 && send.attachments.length > 0) {
      state.setAttachments([...send.attachments]);
    }
    return false;
  };
}

/** Reports a failed send the way the pane always has: a toast, plus one inline error when the turn shows none yet. */
export function reportSendFailure(
  state: ChatCenterStateStore,
  sessionId: string | null,
  target: string,
  message: string,
): void {
  toast.error(`Send failed: ${message}`);
  if (sessionId === target && !hasErrorSinceLastUser(state.events())) {
    state.setEvents((prev) => [...prev, makeInlineErrorEvent(message)]);
  }
}

/**
 * Queues a message typed while a turn runs. Only what was queued is cleared: text or attachments the user changed while
 * the enqueue was in flight belong to the next message, and a second Enter while the first enqueue is still pending is
 * ignored. Without a queue callback the send is dropped and the composer stays untouched, as it always has.
 *
 * Kept out of `use-chat-stream.ts` so that file stays under the repo's file-length limit.
 */
export function createComposerQueueing(
  state: ChatCenterStateStore,
  queueWhileSending:
    | ((text: string, attachments: readonly ChatAttachment[]) => Promise<boolean>)
    | undefined,
): (text: string, attachments: readonly ChatAttachment[], keepDraft: boolean) => Promise<void> {
  let inFlight = false;
  return async (text, attachments, keepDraft) => {
    if (queueWhileSending === undefined || inFlight) {
      return;
    }
    inFlight = true;
    const draftWhileQueueing = state.draft();
    const attachmentsWhileQueueing = state.attachments();
    try {
      const queued = await queueWhileSending(text, attachments);
      if (queued && !keepDraft) {
        if (state.draft() === draftWhileQueueing) {
          state.setDraft('');
        }
        if (state.attachments() === attachmentsWhileQueueing) {
          state.setAttachments([]);
        }
      }
    } finally {
      inFlight = false;
    }
  };
}
