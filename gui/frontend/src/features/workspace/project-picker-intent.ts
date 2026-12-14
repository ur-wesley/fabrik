import type { PickerMode } from './project-picker-mode';

/** One request to open the project picker on a specific surface and form state. */
export interface ProjectPickerIntent {
  readonly mode?: PickerMode;
  readonly projectName?: string;
  readonly moveCurrentChat?: boolean;
  readonly activeChatSessionId?: string | null;
}

let pendingIntent: ProjectPickerIntent | null = null;

/** Queues an intent for the next time the project picker opens. */
export function requestProjectPickerIntent(intent: ProjectPickerIntent): void {
  pendingIntent = intent;
}

/** Takes and clears the pending intent, if any. */
export function consumeProjectPickerIntent(): ProjectPickerIntent | null {
  const intent = pendingIntent;
  pendingIntent = null;
  return intent;
}

/** Peeks at the pending intent without clearing it (for opening the picker synchronously). */
export function peekProjectPickerIntent(): ProjectPickerIntent | null {
  return pendingIntent;
}

/** Clears the pending intent (tests and environment switches). */
export function resetProjectPickerIntentForTest(): void {
  pendingIntent = null;
}
