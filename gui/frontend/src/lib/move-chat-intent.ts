let pendingMoveChat = false;

/** Asks the mounted Chats view to open the Move chat dialog, now or when it next mounts. */
export function requestMoveChatToProject(): void {
  pendingMoveChat = true;
}

/** Returns whether a move-chat dialog was requested, clearing the request. */
export function consumeMoveChatRequest(): boolean {
  const pending = pendingMoveChat;
  pendingMoveChat = false;
  return pending;
}

/** Peeks at the pending request without clearing it. */
export function peekMoveChatRequest(): boolean {
  return pendingMoveChat;
}

export function resetMoveChatIntentForTest(): void {
  pendingMoveChat = false;
}
