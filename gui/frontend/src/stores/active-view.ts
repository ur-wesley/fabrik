/**
 * Reactive ids for the view currently on screen that other shell layers need to
 * know about (alert auto-read, notification viewed checks).
 *
 * `graphChatSessionId` is only set while a Graph side-panel chat tab is the
 * active panel tab inside the mounted Graph view; it is cleared when the tab is
 * not a chat tab or the Graph view unmounts.
 */

import { createRoot, createSignal } from 'solid-js';

export interface ActiveViewStore {
  readonly graphChatSessionId: () => string | null;
  readonly setGraphChatSessionId: (sessionId: string | null) => void;
}

function createActiveViewRoot(): ActiveViewStore {
  const [graphChatSessionId, setGraphChatSessionIdSignal] = createSignal<string | null>(null);
  const setGraphChatSessionId = (sessionId: string | null): void => {
    const next = (sessionId ?? '').trim();
    setGraphChatSessionIdSignal(next === '' ? null : next);
  };
  return { graphChatSessionId, setGraphChatSessionId };
}

let sharedActiveView: ActiveViewStore | null = null;

export function useActiveView(): ActiveViewStore {
  if (sharedActiveView === null) {
    sharedActiveView = createRoot(createActiveViewRoot);
  }
  return sharedActiveView;
}
