import { toast } from 'solid-sonner';
import { isChatAvailable, sendEmbedOpenThread } from './embed';
import { isT3ChatActive } from './t3-chat/settings';
import { goToT3ChatsScreen, newT3Thread, openT3Thread } from './t3-chat/store';

export interface ChatOpenRoute {
  /**
   * Fabrik chat session id. With the T3 engine a Fabrik session id IS the T3
   * thread id (`gui/internal/t3engine/backend_sessions.go` StartSession), so it
   * can be handed to the embedded host or the T3 frame as-is.
   */
  readonly threadId?: string | null;
  /** What the app does today when not embedded (desktop and headless browser). */
  readonly navigate: () => void;
  /** Embedded-only toast when there is no thread id to open in the host. */
  readonly stayMessage?: string;
}

export type ChatOpenOutcome = 'navigated' | 'opened-in-host' | 'opened-in-t3' | 'stayed';

export interface ChatNewRoute {
  /** Navigation for the classic chat; the T3 frame uses the registered chats screen. */
  readonly navigate: () => void;
  /** Fabrik project path for the new T3 thread. */
  readonly projectPath?: string | null;
}

export type ChatNewOutcome = 'navigated' | 'opened-in-t3' | 'stayed';

/**
 * One route for every "open chat after this action" call site.
 * - T3 chat active in the desktop app: go to Chats and send open-thread (queued until ready).
 * - Embedded (T3 Code): asks the host to open the thread when an id is known and stays put.
 * - Classic: runs today's navigation exactly as before.
 */
export function routeChatOpen(route: ChatOpenRoute): ChatOpenOutcome {
  if (isT3ChatActive()) {
    const id = (route.threadId ?? '').trim();
    if (id !== '') {
      openT3Thread(id);
    }
    goToT3ChatsScreen(route.navigate);
    return 'opened-in-t3';
  }
  if (isChatAvailable()) {
    route.navigate();
    return 'navigated';
  }
  const id = (route.threadId ?? '').trim();
  if (id !== '' && sendEmbedOpenThread(id)) {
    return 'opened-in-host';
  }
  const message = route.stayMessage ?? '';
  if (message !== '') {
    toast.message(message);
  }
  return 'stayed';
}

/**
 * One route for every "New chat" action. In T3 chat mode it sends new-thread with
 * the project path; classic chat navigates exactly as before.
 */
export function routeNewChat(route: ChatNewRoute): ChatNewOutcome {
  if (isT3ChatActive()) {
    newT3Thread(route.projectPath);
    goToT3ChatsScreen(route.navigate);
    return 'opened-in-t3';
  }
  if (isChatAvailable()) {
    route.navigate();
    return 'navigated';
  }
  return 'stayed';
}
