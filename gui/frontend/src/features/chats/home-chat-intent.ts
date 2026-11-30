import { dispatchPaletteCommand } from '../../lib/palette-events';

let pendingHomeChat = false;

/** Asks the mounted Chats view to create a Home chat, now or when it next mounts. */
export function requestNewHomeChat(): void {
  pendingHomeChat = true;
  dispatchPaletteCommand({ type: 'chats-new-home-thread' });
}

/** Returns whether a Home chat was requested, clearing the request. */
export function consumeNewHomeChatRequest(): boolean {
  const pending = pendingHomeChat;
  pendingHomeChat = false;
  return pending;
}

export function resetHomeChatIntentForTest(): void {
  pendingHomeChat = false;
}

let creatingHomeChat = false;

/** Runs a Home chat creation unless one is already in flight; a second trigger is dropped. */
export async function runHomeChatCreation(task: () => Promise<void>): Promise<void> {
  if (creatingHomeChat) {
    return;
  }
  creatingHomeChat = true;
  try {
    await task();
  } finally {
    creatingHomeChat = false;
  }
}

/** Consumes any pending Home chat request, then runs the creation (unless one is in flight). */
export function startNewHomeChat(create: () => Promise<void>): Promise<void> {
  consumeNewHomeChatRequest();
  return runHomeChatCreation(create);
}
