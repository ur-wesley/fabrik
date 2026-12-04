import { createEffect, createSignal, type JSX } from 'solid-js';
import { toast } from 'solid-sonner';
import {
  invalidateTurnChanges,
  loadTurnChanges,
} from '../../components/agent-stream/turn-changes-cache';
import type { TurnActions } from '../../components/agent-stream/turn-actions';
import { api } from '../../lib/api';
import type { CanvasRewindResult } from '../../lib/api/canvas-chat-turns';
import { type ChatAttachment, parseAttachmentsJSON } from '../../lib/chat-attachments';
import { invalidateChatHistoryQueries } from '../../lib/queries';
import type { CanvasACPSession } from '../../types/canvas';
import { focusComposerInput } from './chat-center-helpers';
import { RewindDialog, type RewindMode } from './rewind-dialog';
import type { ChatCenterStateStore } from './use-chat-center-state';

/** One requested rewind: which turn, why, and the text the dialog shows. */
export interface RewindRequest {
  readonly sessionId: string;
  readonly userMessageId: string;
  readonly mode: RewindMode;
  readonly initialText: string;
}

export interface RewindActionsOptions {
  readonly state: ChatCenterStateStore;
  readonly sessionId: () => string | null;
  readonly sendMessage: (overrideText?: string) => Promise<void>;
  /** Reload the thread after a rewind, the same way a finished turn reloads it. */
  readonly reloadHistory?: (sessionId: string) => void;
  /** Select the session a fork just created. */
  readonly onForkSelected?: (session: CanvasACPSession) => void;
  readonly onSessionUpdated?: (session: CanvasACPSession) => void;
}

export interface RewindActions {
  /** The open dialog's target, or null when none is open. */
  readonly request: () => RewindRequest | null;
  /** True while a rewind, fork or provider switch holds the thread. */
  readonly busy: () => boolean;
  readonly beginEdit: (userMessageId: string, text: string) => void;
  readonly beginRewind: (userMessageId: string, text: string) => void;
  readonly beginRetry: (userMessageId: string) => void;
  readonly close: () => void;
  readonly confirm: (text: string, restoreFiles: boolean) => void;
  /** Sends through the draft; refuses while a rewind, fork or provider switch holds the thread. */
  readonly sendMessage: (overrideText?: string) => Promise<void>;
  readonly handleEditMessage: (
    userMessageId: string,
    text: string,
    restoreFiles: boolean,
  ) => Promise<void>;
  readonly handleRewind: (userMessageId: string, restoreFiles: boolean) => Promise<void>;
  /** `previewText` is the body the dialog showed, checked before the thread is rolled back. */
  readonly handleRetry: (
    userMessageId: string,
    restoreFiles: boolean,
    previewText?: string,
  ) => Promise<void>;
  readonly handleFork: (messageId: string) => Promise<void>;
  /** Runs one thread mutation with the chat locked, so no turn can start under it. */
  readonly track: <T>(run: () => Promise<T>) => Promise<T>;
  readonly turnActions: () => TurnActions;
  /** Mount once; renders the confirm dialog for the request the rows opened. */
  readonly Host: () => JSX.Element;
}

/**
 * Edit, rewind, retry and fork for one chat thread: rolls the session back to an earlier user
 * message, reloads its history, and hands the rolled-back text to the composer or the stream.
 * Kept out of `chat-center-pane.tsx` and `use-chat-pane-actions.ts` to stay under the line limit.
 */
export function createRewindActions(opts: RewindActionsOptions): RewindActions {
  const { state } = opts;
  const [request, setRequest] = createSignal<RewindRequest | null>(null);

  const [busy, setBusy] = createSignal(false);

  /** Runs one thread mutation with the chat locked: no turn may start while it runs. */
  const track = async <T,>(run: () => Promise<T>): Promise<T> => {
    setBusy(true);
    try {
      return await run();
    } finally {
      setBusy(false);
    }
  };

  /** Text already in the composer belongs to the user: append after a blank line, never drop it. */
  const appendDraft = (text: string): void => {
    if (text.trim() === '') {
      return;
    }
    const current = state.draft();
    state.setDraft(current.trim() === '' ? text : `${current.trimEnd()}\n\n${text}`);
  };

  const appendAttachments = (next: readonly ChatAttachment[]): void => {
    if (next.length === 0) {
      return;
    }
    state.setAttachments((prev) => [...prev, ...next]);
  };

  const rewindTo = async (
    userMessageId: string,
    restoreFiles: boolean,
  ): Promise<CanvasRewindResult | null> => {
    const sessionId = opts.sessionId();
    if (sessionId === null || userMessageId === '') {
      return null;
    }
    return track(async () => {
      const res = await api.canvasChatRewind(sessionId, userMessageId, restoreFiles);
      if (!res.isOk()) {
        toast.error(`Rewind failed: ${res.error.message}`);
        return null;
      }
      // Every turn of the session can have moved: drop the memo and re-read the thread.
      invalidateTurnChanges(sessionId);
      invalidateChatHistoryQueries(sessionId);
      opts.onSessionUpdated?.(res.value.session);
      opts.reloadHistory?.(sessionId);
      return res.value;
    });
  };

  const handleEditMessage = async (
    userMessageId: string,
    text: string,
    restoreFiles: boolean,
  ): Promise<void> => {
    const rewound = await rewindTo(userMessageId, restoreFiles);
    if (rewound === null) {
      // The rewind failed, so the edit was not sent: keep it in the composer instead of losing it.
      appendDraft(text);
      focusComposerInput();
      return;
    }
    // Send through the draft path so the message keeps the attachments it was sent with.
    state.setDraft(text);
    state.setAttachments(parseAttachmentsJSON(rewound.attachments_json));
    await opts.sendMessage();
  };

  const handleRewind = async (userMessageId: string, restoreFiles: boolean): Promise<void> => {
    const rewound = await rewindTo(userMessageId, restoreFiles);
    if (rewound === null) {
      return;
    }
    appendDraft(rewound.body);
    appendAttachments(parseAttachmentsJSON(rewound.attachments_json));
    focusComposerInput();
  };

  const handleRetry = async (
    userMessageId: string,
    restoreFiles: boolean,
    previewText?: string,
  ): Promise<void> => {
    // Nothing to resend: refusing before the rewind keeps a no-op from rolling the thread back.
    const source = state.events().find((event) => event.messageId === userMessageId);
    const knownText = (previewText ?? source?.body ?? '').trim();
    if (knownText === '' && (source?.attachments?.length ?? 0) === 0) {
      toast.message('Nothing to retry yet');
      return;
    }
    const rewound = await rewindTo(userMessageId, restoreFiles);
    if (rewound === null) {
      return;
    }
    const text = rewound.body.trim();
    const attachments = parseAttachmentsJSON(rewound.attachments_json);
    if (text === '' && attachments.length === 0) {
      toast.message('Nothing to retry yet');
      return;
    }
    // Resend the way an edit does, so the message keeps the files it was sent with.
    state.setDraft(text);
    state.setAttachments(attachments);
    await opts.sendMessage();
  };

  const handleFork = async (messageId: string): Promise<void> => {
    const sessionId = opts.sessionId();
    if (sessionId === null || messageId === '') {
      return;
    }
    await track(async () => {
      const res = await api.canvasChatFork(sessionId, messageId);
      if (!res.isOk()) {
        toast.error(`Fork failed: ${res.error.message}`);
        return;
      }
      toast.success('Forked into a new thread');
      opts.onForkSelected?.(res.value);
    });
  };

  /** Pane-level send: refuses while this module holds the thread busy. */
  const sendMessage = async (overrideText?: string): Promise<void> => {
    if (busy()) {
      return;
    }
    await opts.sendMessage(overrideText);
  };

  const open = (mode: RewindMode, userMessageId: string, text: string): void => {
    const sessionId = opts.sessionId();
    // A rewind, fork or provider switch owns the thread: do not stack another dialog on it.
    if (busy() || sessionId === null || userMessageId === '') {
      return;
    }
    setRequest({ sessionId, userMessageId, mode, initialText: text });
  };

  const beginEdit = (userMessageId: string, text: string): void =>
    open('edit', userMessageId, text);

  const beginRewind = (userMessageId: string, text: string): void =>
    open('rewind', userMessageId, text);

  /** Retry previews the user message that started the turn, when the loaded history has it. */
  const beginRetry = (userMessageId: string): void => {
    const source = state.events().find((event) => event.messageId === userMessageId);
    open('retry', userMessageId, source?.body ?? '');
  };

  const close = (): void => {
    setRequest(null);
  };

  const confirm = (text: string, restoreFiles: boolean): void => {
    const current = request();
    // A click that beats the checkpoint probe would silently skip the file restore: wait for it.
    if (current === null || checking() || busy()) {
      return;
    }
    close();
    if (current.mode === 'edit') {
      void handleEditMessage(current.userMessageId, text, restoreFiles);
      return;
    }
    if (current.mode === 'retry') {
      void handleRetry(current.userMessageId, restoreFiles, current.initialText);
      return;
    }
    void handleRewind(current.userMessageId, restoreFiles);
  };

  const turnActions = (): TurnActions => ({
    onEdit: beginEdit,
    onRewind: beginRewind,
    onRetry: beginRetry,
    onFork: (messageId) => {
      void handleFork(messageId);
    },
  });

  const [hasCheckpoint, setHasCheckpoint] = createSignal(false);
  // The request whose checkpoint probe has answered: a fresh request starts out unanswered.
  const [settled, setSettled] = createSignal<RewindRequest | null>(null);
  /** True from the moment a request opens until its probe answers; derived, so there is no gap. */
  const checking = (): boolean => {
    const current = request();
    return current !== null && settled() !== current;
  };
  createEffect(() => {
    const current = request();
    setHasCheckpoint(false);
    if (current === null) {
      return;
    }
    // Only a turn with a checkpoint can offer file restore; read it through the shared memo.
    void loadTurnChanges(current.sessionId, current.userMessageId)
      .then((res) => {
        if (request() !== current) {
          return;
        }
        setHasCheckpoint(res.isOk() && res.value.available);
        setSettled(current);
      })
      .catch(() => {
        if (request() === current) {
          setSettled(current);
        }
      });
  });

  const Host = (): JSX.Element => (
    <RewindDialog
      open={request() !== null}
      mode={request()?.mode ?? 'rewind'}
      initialText={request()?.initialText ?? ''}
      hasCheckpoint={hasCheckpoint()}
      checking={checking()}
      onConfirm={confirm}
      onClose={close}
    />
  );

  return {
    request,
    busy,
    beginEdit,
    beginRewind,
    beginRetry,
    close,
    confirm,
    sendMessage,
    handleEditMessage,
    handleRewind,
    handleRetry,
    handleFork,
    track,
    turnActions,
    Host,
  };
}
