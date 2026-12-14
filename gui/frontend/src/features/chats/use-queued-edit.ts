import { createEffect, createSignal, on } from 'solid-js';
import { toast } from 'solid-sonner';
import type { CanvasChatQueueItem } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import type { ChatAttachment } from './chat-attachments';
import { parseQueuedAttachmentsCount } from './chat-queue-dispatch';
import type { ChatQueueView } from './use-chat-queue';

/** The composer contents saved while one queued message is being edited. */
export interface StashedDraft {
  readonly draft: string;
  readonly attachments: readonly ChatAttachment[];
}

export interface UseQueuedEditOptions {
  readonly sessionId: () => string | null;
  readonly queue: ChatQueueView;
  readonly draft: () => string;
  readonly setDraft: (value: string) => void;
  readonly attachments: () => readonly ChatAttachment[];
  readonly setAttachments: (items: readonly ChatAttachment[]) => void;
  readonly blockedReason: () => string | null;
  readonly focusInput: () => void;
}

export interface QueuedEditView {
  readonly editingItem: () => CanvasChatQueueItem | null;
  readonly editingId: () => string | null;
  readonly saving: () => boolean;
  readonly stashedDraft: () => StashedDraft | null;
  readonly beginEdit: (item: CanvasChatQueueItem) => boolean;
  readonly cancelEdit: () => void;
  readonly saveEdit: (steerAfter?: boolean) => Promise<boolean>;
}

/**
 * Moves one queued user message into the composer for editing, stashing whatever the composer held so cancelling or
 * saving gives it back. If the queue starts the message while it is open, the edit exits: an unchanged draft restores
 * the stash silently, a changed draft is kept for an empty stash or replaced by a warning when the stash had content.
 */
export function useQueuedEdit(opts: UseQueuedEditOptions): QueuedEditView {
  const [editingItem, setEditingItem] = createSignal<CanvasChatQueueItem | null>(null);
  const [saving, setSaving] = createSignal(false);
  const [stashedDraft, setStashedDraft] = createSignal<StashedDraft | null>(null);
  let editGeneration = 0;

  const editingId = (): string | null => editingItem()?.id ?? null;

  createEffect(
    on(
      () => opts.sessionId(),
      () => {
        const wasEditing = editingItem() !== null;
        const stash = stashedDraft();
        editGeneration += 1;
        setEditingItem(null);
        setStashedDraft(null);
        setSaving(false);
        // Put the outgoing composer back before the new session renders, so the queued body
        // does not leak into the new session's composer and the typed draft is not lost.
        if (wasEditing) {
          opts.setDraft(stash?.draft ?? '');
          opts.setAttachments(stash?.attachments ?? []);
        }
      },
      { defer: true },
    ),
  );

  const beginEdit = (item: CanvasChatQueueItem): boolean => {
    if (item.source !== 'user') {
      return false;
    }
    const reason = opts.blockedReason();
    if (reason !== null) {
      toast.warning(reason);
      return false;
    }
    if (editingItem() === null) {
      setStashedDraft({ draft: opts.draft(), attachments: [...opts.attachments()] });
    }
    editGeneration += 1;
    setSaving(false);
    setEditingItem(item);
    opts.setDraft(item.body);
    opts.setAttachments([]);
    opts.focusInput();
    return true;
  };

  const cancelEdit = (): void => {
    if (editingItem() === null) {
      return;
    }
    const stash = stashedDraft();
    editGeneration += 1;
    setEditingItem(null);
    setStashedDraft(null);
    setSaving(false);
    opts.setDraft(stash?.draft ?? '');
    opts.setAttachments(stash?.attachments ?? []);
    opts.focusInput();
  };

  const saveEdit = async (steerAfter = false): Promise<boolean> => {
    const item = editingItem();
    if (item === null || saving()) {
      return false;
    }
    const next = opts.draft().trim();
    if (next === '' && parseQueuedAttachmentsCount(item.attachments_json) === 0) {
      toast.warning('Queued message cannot be empty.');
      return false;
    }
    const generation = editGeneration;
    const originSessionId = opts.sessionId();
    const isStale = (): boolean =>
      editGeneration !== generation || opts.sessionId() !== originSessionId;
    setSaving(true);
    try {
      const edited = await opts.queue.edit(item.id, next);
      if (isStale()) {
        return false;
      }
      if (edited) {
        const stash = stashedDraft();
        setEditingItem(null);
        setStashedDraft(null);
        opts.setDraft(stash?.draft ?? '');
        opts.setAttachments(stash?.attachments ?? []);
        opts.focusInput();
        if (steerAfter) {
          void opts.queue.steer(item.id);
        }
        return true;
      }
      const stillQueued = opts.queue.items().some((entry) => entry.id === item.id);
      if (!stillQueued) {
        setEditingItem(null);
        setStashedDraft(null);
      }
      return false;
    } finally {
      if (!isStale()) {
        setSaving(false);
      }
    }
  };

  createEffect(() => {
    const items = opts.queue.items();
    const item = editingItem();
    if (item === null || saving()) {
      return;
    }
    if (items.some((entry) => entry.id === item.id)) {
      return;
    }
    const editChanged = opts.draft().trim() !== item.body.trim();
    const stash = stashedDraft();
    setEditingItem(null);
    setStashedDraft(null);
    const stashEmpty = (stash?.draft.trim() ?? '') === '' && (stash?.attachments.length ?? 0) === 0;
    if (!editChanged) {
      opts.setDraft(stash?.draft ?? '');
      opts.setAttachments(stash?.attachments ?? []);
      return;
    }
    if (stashEmpty) {
      toast.message('That queued message started — your edits are kept in the composer.');
      return;
    }
    if (stash !== null) {
      opts.setDraft(stash.draft);
      opts.setAttachments(stash.attachments);
    }
    toast.warning('That queued message started before your edit was saved.');
  });

  return {
    editingItem,
    editingId,
    saving,
    stashedDraft,
    beginEdit,
    cancelEdit,
    saveEdit,
  };
}
