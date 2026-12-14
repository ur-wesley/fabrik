import type { CanvasChatQueueItem } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import type { FollowUpBehavior } from '../../stores/composer-prefs';

export type ComposerDispatchMode = 'send' | 'queue' | 'steer';

export interface ComposerDispatchInput {
  readonly running: boolean;
  readonly alternateModifier: boolean;
  readonly followUpBehavior: FollowUpBehavior;
  readonly canSteer: boolean;
  readonly isSlashCommand: boolean;
  readonly hasAttachments: boolean;
}

/** Slash commands are always dispatched by the composer itself, never queued or steered. */
export function isSlashCommandDraft(text: string): boolean {
  return text.trim().startsWith('/');
}

/**
 * Picks what Enter does with the current draft: send directly when idle, queue or steer while a
 * turn runs. Slash commands, attachments, and sessions that cannot steer always queue. Holding the
 * alternate modifier inverts the configured follow-up behavior for a single message.
 */
export function resolveComposerDispatchMode(input: ComposerDispatchInput): ComposerDispatchMode {
  if (!input.running) {
    return 'send';
  }
  if (input.isSlashCommand || input.hasAttachments || !input.canSteer) {
    return 'queue';
  }
  if (input.alternateModifier) {
    return input.followUpBehavior === 'queue' ? 'steer' : 'queue';
  }
  return input.followUpBehavior;
}

export interface QueuedMoveTargets {
  readonly canReorder: boolean;
  /** Queue item to place this item before when moving up; undefined when it is already first. */
  readonly moveUpBeforeId?: string;
  /**
   * Queue item to place this item before when moving down. An empty string `""` appends the item
   * to the end of the queue (the backend's `ReorderQueued` treats an empty `beforeQueueID` as
   * append); undefined when moving down is unavailable.
   */
  readonly moveDownBeforeId?: string | null;
}

/**
 * Computes the reorder anchors for one queued item. Only user-authored items can be reordered, and
 * only among themselves when at least two user items exist; automatic items keep their own order.
 */
export function queuedMoveTargets(
  items: readonly CanvasChatQueueItem[],
  index: number,
): QueuedMoveTargets {
  const item = items[index];
  if (item?.source !== 'user') {
    return { canReorder: false };
  }
  const userItems = items.filter((entry) => entry.source === 'user');
  if (userItems.length < 2) {
    return { canReorder: false };
  }
  const userIndex = userItems.findIndex((entry) => entry.id === item.id);
  if (userIndex < 0) {
    return { canReorder: false };
  }
  const previous = userIndex > 0 ? userItems[userIndex - 1] : undefined;
  return {
    canReorder: true,
    moveUpBeforeId: previous?.id,
    moveDownBeforeId:
      userIndex < userItems.length - 1 ? (userItems[userIndex + 2]?.id ?? '') : undefined,
  };
}

/** Number of attachments encoded in a queue item's `attachments_json`; 0 when empty or invalid. */
export function parseQueuedAttachmentsCount(attachmentsJSON: string): number {
  const trimmed = attachmentsJSON.trim();
  if (trimmed === '') {
    return 0;
  }
  try {
    const parsed: unknown = JSON.parse(trimmed);
    return Array.isArray(parsed) ? parsed.length : 0;
  } catch {
    return 0;
  }
}
