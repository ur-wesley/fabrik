import { Events } from '@wailsio/runtime';
import {
  CANVAS_EVENT_CHAT_BOARD_CHANGED,
  CANVAS_EVENT_CHAT_SESSION_CREATED,
} from '../../types/canvas';

/**
 * Subscribes to the events that change the chat list: a board change, and a session created in any window or on a
 * paired device, so a chat started elsewhere shows up without a manual refresh. Returns the unsubscribe.
 */
export function subscribeChatListRefresh(onRefresh: () => void): () => void {
  const offs: (() => void)[] = [];
  try {
    for (const name of [CANVAS_EVENT_CHAT_BOARD_CHANGED, CANVAS_EVENT_CHAT_SESSION_CREATED]) {
      offs.push(Events.On(name, onRefresh));
    }
  } catch {
    /* vite dev: no Wails event bus */
  }
  return () => {
    for (const off of offs) {
      try {
        off();
      } catch {
        /* already unsubscribed */
      }
    }
  };
}
