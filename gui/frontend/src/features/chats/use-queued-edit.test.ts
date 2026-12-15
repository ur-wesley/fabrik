import { afterEach, describe, expect, it, spyOn } from 'bun:test';
import { createRoot, createSignal } from 'solid-js';
import { toast } from 'solid-sonner';
import type { CanvasChatQueueItem } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import type { ChatAttachment } from './chat-attachments';
import type { ChatQueueView } from './use-chat-queue';
import { useQueuedEdit, type QueuedEditView } from './use-queued-edit';

const activeSpies: { mockRestore: () => void }[] = [];
const activeDisposers: (() => void)[] = [];

afterEach(() => {
  for (const dispose of activeDisposers.splice(0)) {
    dispose();
  }
  for (const spy of activeSpies.splice(0)) {
    spy.mockRestore();
  }
});

async function flushMicrotasks(): Promise<void> {
  await Promise.resolve();
  await new Promise((resolve) => setTimeout(resolve, 10));
}

function item(
  id: string,
  body: string,
  options: { source?: string; attachmentsJSON?: string } = {},
): CanvasChatQueueItem {
  return {
    id,
    session_id: 's-1',
    body,
    attachments_json: options.attachmentsJSON ?? '',
    source: options.source ?? 'user',
    position: 1,
    created_at: '2026-01-01T00:00:00Z',
  };
}

function attachment(id: string): ChatAttachment {
  return {
    id,
    name: `${id}.txt`,
    mime_type: 'text/plain',
    size: 4,
    kind: 'pasted',
    text_content: 'body',
  };
}

interface HarnessOptions {
  readonly draft?: string;
  readonly attachments?: readonly ChatAttachment[];
  readonly items?: readonly CanvasChatQueueItem[];
}

const defaultEditImpl = async (): Promise<boolean> => true;

function mountHarness(options: HarnessOptions = {}) {
  const [sessionId, setSessionId] = createSignal<string | null>('s-1');
  const [draft, setDraft] = createSignal(options.draft ?? '');
  const [attachments, setAttachments] = createSignal<readonly ChatAttachment[]>(
    options.attachments ?? [],
  );
  const [items, setItems] = createSignal<readonly CanvasChatQueueItem[]>(options.items ?? []);
  const [blockedReason, setBlockedReason] = createSignal<string | null>(null);
  const editCalls: { queueID: string; text: string }[] = [];
  const steerCalls: string[] = [];
  let focusCalls = 0;
  let editImpl: (queueID: string, text: string) => Promise<boolean> = defaultEditImpl;
  const queue: ChatQueueView = {
    items,
    paused: () => false,
    canSteer: () => true,
    enqueue: async () => true,
    edit: async (queueID, text) => {
      editCalls.push({ queueID, text });
      return editImpl(queueID, text);
    },
    remove: async () => undefined,
    steer: async (queueID) => {
      steerCalls.push(queueID);
      return true;
    },
    steerDirect: async () => true,
    reorder: async () => undefined,
    steerNext: async () => false,
    latestEditable: () => null,
    resume: async () => undefined,
  };
  let view!: QueuedEditView;
  activeDisposers.push(
    createRoot((dispose) => {
      view = useQueuedEdit({
        sessionId,
        queue,
        draft,
        setDraft,
        attachments,
        setAttachments,
        blockedReason,
        focusInput: () => {
          focusCalls += 1;
        },
      });
      return dispose;
    }),
  );
  return {
    view,
    draft,
    setDraft,
    attachments,
    setAttachments,
    items,
    setItems,
    setSessionId,
    setBlockedReason,
    editCalls,
    steerCalls,
    setEditImpl: (impl: (queueID: string, text: string) => Promise<boolean>) => {
      editImpl = impl;
    },
    focusCalls: () => focusCalls,
  };
}

describe('useQueuedEdit beginEdit/cancelEdit', () => {
  it('refuses non-user queued items', () => {
    const h = mountHarness();
    const auto = item('q-auto', 'agent note', { source: 'agent' });

    expect(h.view.beginEdit(auto)).toBe(false);
    expect(h.view.editingItem()).toBeNull();
    expect(h.view.stashedDraft()).toBeNull();
    expect(h.draft()).toBe('');
    expect(h.focusCalls()).toBe(0);
  });

  it('warns and refuses when a blocked reason is set', () => {
    const toastWarning = spyOn(toast, 'warning').mockImplementation(() => '');
    activeSpies.push(toastWarning);
    const h = mountHarness();
    h.setBlockedReason('Finish the current step first');

    expect(h.view.beginEdit(item('q-1', 'queued'))).toBe(false);
    expect(toastWarning).toHaveBeenCalledWith('Finish the current step first');
    expect(h.view.editingItem()).toBeNull();
    expect(h.draft()).toBe('');
  });

  it('stashes the composer and loads the queued item for editing', () => {
    const originalAttachment = attachment('att-1');
    const queued = item('q-1', 'queued body');
    const h = mountHarness({
      draft: 'still typing',
      attachments: [originalAttachment],
      items: [queued],
    });

    expect(h.view.beginEdit(queued)).toBe(true);
    expect(h.view.editingItem()?.id).toBe('q-1');
    expect(h.view.editingId()).toBe('q-1');
    expect(h.draft()).toBe('queued body');
    expect(h.attachments()).toEqual([]);
    expect(h.view.stashedDraft()).toEqual({
      draft: 'still typing',
      attachments: [originalAttachment],
    });
    expect(h.focusCalls()).toBe(1);
  });

  it('keeps the first stash when switching to another queued item', () => {
    const first = item('q-1', 'first');
    const second = item('q-2', 'second');
    const h = mountHarness({ draft: 'original composer', items: [first, second] });

    expect(h.view.beginEdit(first)).toBe(true);
    expect(h.view.beginEdit(second)).toBe(true);
    expect(h.view.editingId()).toBe('q-2');
    expect(h.draft()).toBe('second');
    expect(h.view.stashedDraft()?.draft).toBe('original composer');
  });

  it('cancelEdit restores the stashed draft and attachments', () => {
    const originalAttachment = attachment('att-1');
    const queued = item('q-1', 'queued body');
    const h = mountHarness({
      draft: 'still typing',
      attachments: [originalAttachment],
      items: [queued],
    });
    h.view.beginEdit(queued);
    h.setDraft('changed');

    h.view.cancelEdit();

    expect(h.view.editingItem()).toBeNull();
    expect(h.view.editingId()).toBeNull();
    expect(h.view.stashedDraft()).toBeNull();
    expect(h.draft()).toBe('still typing');
    expect(h.attachments()).toEqual([originalAttachment]);
    expect(h.focusCalls()).toBe(2);
  });

  it('cancelEdit is a no-op when nothing is being edited', () => {
    const h = mountHarness({ draft: 'keep' });

    h.view.cancelEdit();

    expect(h.draft()).toBe('keep');
    expect(h.focusCalls()).toBe(0);
  });
});

describe('useQueuedEdit saveEdit', () => {
  it('refuses an empty message with no existing attachments', async () => {
    const toastWarning = spyOn(toast, 'warning').mockImplementation(() => '');
    activeSpies.push(toastWarning);
    const h = mountHarness({ items: [item('q-1', 'original')] });
    h.view.beginEdit(item('q-1', 'original'));
    h.setDraft('   ');

    expect(await h.view.saveEdit()).toBe(false);
    expect(toastWarning).toHaveBeenCalledWith('Queued message cannot be empty.');
    expect(h.editCalls).toEqual([]);
    expect(h.view.editingId()).toBe('q-1');
  });

  it('allows an empty body when the queued item has attachments', async () => {
    const queued = item('q-1', 'original', { attachmentsJSON: '[{"id":"a"}]' });
    const h = mountHarness({ items: [queued] });
    h.view.beginEdit(queued);
    h.setDraft('   ');

    expect(await h.view.saveEdit()).toBe(true);
    expect(h.editCalls).toEqual([{ queueID: 'q-1', text: '' }]);
  });

  it('rejects an empty body when attachments_json is an empty JSON array', async () => {
    const toastWarning = spyOn(toast, 'warning').mockImplementation(() => '');
    activeSpies.push(toastWarning);
    const queued = item('q-1', 'original', { attachmentsJSON: '[]' });
    const h = mountHarness({ items: [queued] });
    h.view.beginEdit(queued);
    h.setDraft('   ');

    expect(await h.view.saveEdit()).toBe(false);
    expect(toastWarning).toHaveBeenCalledWith('Queued message cannot be empty.');
    expect(h.editCalls).toEqual([]);
  });

  it('saves the trimmed draft, restores the stash and focuses the input', async () => {
    const originalAttachment = attachment('att-1');
    const queued = item('q-1', 'original');
    const h = mountHarness({
      draft: 'composer draft',
      attachments: [originalAttachment],
      items: [queued],
    });
    h.view.beginEdit(queued);
    h.setDraft('  edited message  ');

    expect(await h.view.saveEdit()).toBe(true);

    expect(h.editCalls).toEqual([{ queueID: 'q-1', text: 'edited message' }]);
    expect(h.view.editingItem()).toBeNull();
    expect(h.view.stashedDraft()).toBeNull();
    expect(h.draft()).toBe('composer draft');
    expect(h.attachments()).toEqual([originalAttachment]);
    expect(h.focusCalls()).toBe(2);
    expect(h.steerCalls).toEqual([]);
  });

  it('steers the edited item after saving when steerAfter is true', async () => {
    const queued = item('q-1', 'original');
    const h = mountHarness({ items: [queued] });
    h.view.beginEdit(queued);
    h.setDraft('edited');

    expect(await h.view.saveEdit(true)).toBe(true);
    await flushMicrotasks();

    expect(h.editCalls).toEqual([{ queueID: 'q-1', text: 'edited' }]);
    expect(h.steerCalls).toEqual(['q-1']);
  });

  it('stays in edit mode on failure while the item is still queued', async () => {
    const queued = item('q-1', 'original');
    const h = mountHarness({ items: [queued] });
    h.setEditImpl(async () => false);
    h.view.beginEdit(queued);
    h.setDraft('edited');

    expect(await h.view.saveEdit()).toBe(false);
    expect(h.view.editingId()).toBe('q-1');
    expect(h.draft()).toBe('edited');
    expect(h.view.stashedDraft()).toEqual({ draft: '', attachments: [] });
    expect(h.view.saving()).toBe(false);
  });

  it('exits edit mode and keeps the edited draft when the item disappeared on failure', async () => {
    const queued = item('q-1', 'original');
    const h = mountHarness({ items: [queued] });
    h.view.beginEdit(queued);
    h.setDraft('edited draft');
    h.setItems([]);
    h.setEditImpl(async () => false);

    expect(await h.view.saveEdit()).toBe(false);
    expect(h.view.editingItem()).toBeNull();
    expect(h.view.stashedDraft()).toBeNull();
    expect(h.draft()).toBe('edited draft');
  });

  it('ignores a second save while the first is pending', async () => {
    const queued = item('q-1', 'original');
    const h = mountHarness({ items: [queued] });
    const { promise, resolve } = Promise.withResolvers<boolean>();
    h.setEditImpl(async () => promise);
    h.view.beginEdit(queued);
    h.setDraft('edited');

    const first = h.view.saveEdit();
    expect(h.view.saving()).toBe(true);
    expect(await h.view.saveEdit()).toBe(false);
    resolve(true);

    expect(await first).toBe(true);
    expect(h.editCalls).toEqual([{ queueID: 'q-1', text: 'edited' }]);
    expect(h.view.saving()).toBe(false);
  });
});

describe('useQueuedEdit queue-exit watcher', () => {
  it('restores the stash silently when the item starts and the draft was unchanged', () => {
    const h = mountHarness({ draft: 'composer draft', items: [item('q-1', 'original')] });
    h.view.beginEdit(item('q-1', 'original'));

    h.setItems([]);

    expect(h.view.editingItem()).toBeNull();
    expect(h.view.stashedDraft()).toBeNull();
    expect(h.draft()).toBe('composer draft');
  });

  it('keeps the edited draft when the stash is empty and the message starts', () => {
    const toastMessage = spyOn(toast, 'message').mockImplementation(() => '');
    activeSpies.push(toastMessage);
    const h = mountHarness({ items: [item('q-1', 'original')] });
    h.view.beginEdit(item('q-1', 'original'));
    h.setDraft('changed before start');

    h.setItems([]);

    expect(h.view.editingItem()).toBeNull();
    expect(h.view.stashedDraft()).toBeNull();
    expect(h.draft()).toBe('changed before start');
    expect(toastMessage).toHaveBeenCalledWith(
      'That queued message started — your edits are kept in the composer.',
    );
  });

  it('restores a non-empty stash and warns when the message starts before saving', () => {
    const toastWarning = spyOn(toast, 'warning').mockImplementation(() => '');
    activeSpies.push(toastWarning);
    const stashedAttachment = attachment('att-1');
    const h = mountHarness({
      draft: 'composer draft',
      attachments: [stashedAttachment],
      items: [item('q-1', 'original')],
    });
    h.view.beginEdit(item('q-1', 'original'));
    h.setDraft('changed before start');

    h.setItems([]);

    expect(h.view.editingItem()).toBeNull();
    expect(h.view.stashedDraft()).toBeNull();
    expect(h.draft()).toBe('composer draft');
    expect(h.attachments()).toEqual([stashedAttachment]);
    expect(toastWarning).toHaveBeenCalledWith(
      'That queued message started before your edit was saved.',
    );
  });

  it('does not run the watcher while a save is in flight', async () => {
    const toastWarning = spyOn(toast, 'warning').mockImplementation(() => '');
    activeSpies.push(toastWarning);
    const queued = item('q-1', 'original');
    const h = mountHarness({ draft: 'composer draft', items: [queued] });
    const { promise, resolve } = Promise.withResolvers<boolean>();
    h.setEditImpl(async () => promise);
    h.view.beginEdit(queued);
    h.setDraft('edited');
    const saving = h.view.saveEdit();

    h.setItems([]);
    expect(h.view.editingId()).toBe('q-1');
    resolve(true);

    expect(await saving).toBe(true);
    expect(h.draft()).toBe('composer draft');
    expect(toastWarning).not.toHaveBeenCalled();
  });
});

describe('useQueuedEdit session changes', () => {
  it('restores the stashed draft and resets edit state when the session changes', () => {
    const stashedAttachment = attachment('att-1');
    const h = mountHarness({
      draft: 'composer draft',
      attachments: [stashedAttachment],
      items: [item('q-1', 'original')],
    });
    h.view.beginEdit(item('q-1', 'original'));
    expect(h.draft()).toBe('original');

    h.setSessionId('s-2');

    expect(h.view.editingItem()).toBeNull();
    expect(h.view.stashedDraft()).toBeNull();
    expect(h.view.saving()).toBe(false);
    // The new session sees the outgoing draft, not the queued body being edited.
    expect(h.draft()).toBe('composer draft');
    expect(h.attachments()).toEqual([stashedAttachment]);
  });

  it('does not touch the composer on a session change when nothing is being edited', () => {
    const h = mountHarness({ draft: 'keep me', items: [item('q-1', 'original')] });

    h.setSessionId('s-2');

    expect(h.draft()).toBe('keep me');
  });
});

describe('useQueuedEdit in-flight save race', () => {
  it('ignores a save that resolves after the session switched', async () => {
    const queued = item('q-1', 'original');
    const h = mountHarness({ draft: 'composer draft', items: [queued] });
    const { promise, resolve } = Promise.withResolvers<boolean>();
    h.setEditImpl(async () => promise);
    h.view.beginEdit(queued);
    h.setDraft('edited in old session');

    const saving = h.view.saveEdit(true);
    expect(h.view.saving()).toBe(true);
    h.setSessionId('s-2');
    h.setDraft('fresh draft in new session');

    resolve(true);
    expect(await saving).toBe(false);
    await flushMicrotasks();

    expect(h.draft()).toBe('fresh draft in new session');
    expect(h.attachments()).toEqual([]);
    expect(h.steerCalls).toEqual([]);
    expect(h.view.saving()).toBe(false);
  });

  it('does not clear the restored draft when a stale save fails', async () => {
    const queued = item('q-1', 'original');
    const h = mountHarness({ draft: 'composer draft', items: [queued] });
    const { promise, resolve } = Promise.withResolvers<boolean>();
    h.setEditImpl(async () => promise);
    h.view.beginEdit(queued);
    h.setDraft('edited in old session');

    const saving = h.view.saveEdit();
    h.setSessionId('s-2');

    resolve(false);
    expect(await saving).toBe(false);
    expect(h.draft()).toBe('composer draft');
    expect(h.view.saving()).toBe(false);
  });
});
