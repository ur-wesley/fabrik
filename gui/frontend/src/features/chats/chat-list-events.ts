import { Events } from '@wailsio/runtime';
import { eventDataRecord, eventString } from '../../lib/event-payload';
import {
  CANVAS_EVENT_CHAT_BOARD_CHANGED,
  CANVAS_EVENT_CHAT_SESSION_CREATED,
  CANVAS_EVENT_CHAT_SESSION_MOVED,
} from '../../types/canvas';
import type { ChatSessionMovedEvent } from '../../types/workspace';

function parseMoved(payload: unknown): ChatSessionMovedEvent {
  const data = eventDataRecord(payload);
  return {
    board_id: eventString(data, 'board_id'),
    session_id: eventString(data, 'session_id'),
    project_id: eventString(data, 'project_id'),
    project_title: eventString(data, 'project_title'),
    repo_path: eventString(data, 'repo_path'),
    switch_to: data['switch_to'] === true,
    old_board_id: eventString(data, 'old_board_id'),
  };
}

/**
 * Subscribes to the events that change the chat list: a board change, a session created in any window or on a
 * paired device, and a session moved between boards/projects, so both source and target thread lists refresh.
 * The optional onMoved handler receives the parsed moved-session payload after the refresh is requested.
 */
export function subscribeChatListRefresh(
  onRefresh: () => void,
  onMoved?: (event: ChatSessionMovedEvent) => void,
): () => void {
  const offs: (() => void)[] = [];
  try {
    offs.push(Events.On(CANVAS_EVENT_CHAT_BOARD_CHANGED, onRefresh));
    offs.push(Events.On(CANVAS_EVENT_CHAT_SESSION_CREATED, onRefresh));
    offs.push(
      Events.On(CANVAS_EVENT_CHAT_SESSION_MOVED, (payload: unknown) => {
        onMoved?.(parseMoved(payload));
        onRefresh();
      }),
    );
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
