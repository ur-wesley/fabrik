import type {
  IdeaParagraph,
  IdeaSheet as IdeaSheetData,
  SaveIdeaSheetInput,
} from '../../../types/ideas';
import { alignPrivacy, joinParagraphs, paragraphIndexAt, splitParagraphs } from './paragraphs';

export type IdeaSaveOutcome =
  | { readonly kind: 'saved'; readonly sheet: IdeaSheetData }
  | { readonly kind: 'conflict' }
  | { readonly kind: 'failed' };

/** Autosave waits this long after the last keystroke. */
export const AUTOSAVE_DELAY_MS = 500;
/** While the user keeps typing, the sheet is still saved at least this often. */
export const MAX_AUTOSAVE_WAIT_MS = 2000;
export const RETRY_BASE_MS = 500;
export const RETRY_MAX_MS = 10_000;
/** Reloads allowed in a row for one conflict before the session reports a failure. */
const MAX_CONFLICT_RELOADS = 2;

export interface SheetTimers {
  readonly schedule: (run: () => void, delayMs: number) => () => void;
}

export const systemSheetTimers: SheetTimers = {
  schedule: (run, delayMs) => {
    const handle = globalThis.setTimeout(run, delayMs);
    return () => {
      globalThis.clearTimeout(handle);
    };
  },
};

export interface SheetSessionDeps {
  readonly sheet: IdeaSheetData | null;
  /** First typed character on a new sheet. Ignored when the sheet already exists. */
  readonly initialText?: string;
  readonly save: (input: SaveIdeaSheetInput) => Promise<IdeaSaveOutcome>;
  readonly reload: (sheetId: string) => Promise<IdeaSheetData | null>;
  readonly timers?: SheetTimers;
}

export type SheetSaveKind = 'idle' | 'saving' | 'failed';

interface SheetSessionValues {
  readonly sheetId: string;
  readonly revision: number;
  readonly text: string;
  readonly paragraphs: readonly IdeaParagraph[];
  readonly ideaIds: readonly string[];
}

export type SheetSessionState =
  | ({ readonly kind: 'idle' } & SheetSessionValues)
  | ({ readonly kind: 'saving' } & SheetSessionValues)
  | ({ readonly kind: 'failed' } & SheetSessionValues);

export interface PrivateToggleOutcome {
  readonly index: number;
  readonly isPrivate: boolean;
}

export interface SheetSession {
  state(): SheetSessionState;
  subscribe(listener: (state: SheetSessionState) => void): () => void;
  setText(text: string): void;
  /** Toggles the paragraph at the caret and returns its new state, or null when there is no paragraph. */
  togglePrivate(caret: number): PrivateToggleOutcome | null;
  /** Saves the current text now. Resolves true when the local text is stored (or nothing needed saving). */
  flush(): Promise<boolean>;
  /**
   * Detaches the UI. Text that was flushed but not stored yet keeps retrying in the background,
   * but no longer overwrites a sheet that someone else has saved since.
   */
  dispose(): void;
}

export function retryDelayMs(attempt: number): number {
  return Math.min(RETRY_BASE_MS * 2 ** (attempt - 1), RETRY_MAX_MS);
}

function sheetValues(sheet: IdeaSheetData): {
  sheetId: string;
  revision: number;
  paragraphs: readonly IdeaParagraph[];
  ideaIds: readonly string[];
} {
  return {
    sheetId: sheet.id,
    revision: sheet.revision,
    paragraphs: sheet.ideas.map((idea) => ({ body: idea.body, private: idea.private })),
    ideaIds: sheet.ideas.map((idea) => idea.id),
  };
}

export function createSheetSession(deps: SheetSessionDeps): SheetSession {
  const timers = deps.timers ?? systemSheetTimers;
  const loaded = deps.sheet === null ? null : sheetValues(deps.sheet);
  let sheetId = loaded?.sheetId ?? '';
  let revision = loaded?.revision ?? 0;
  let ideaIds: readonly string[] = loaded?.ideaIds ?? [];
  let text =
    loaded === null
      ? (deps.initialText ?? '')
      : joinParagraphs(loaded.paragraphs.map((p) => p.body));
  let paragraphs: readonly IdeaParagraph[] =
    loaded === null ? alignPrivacy([], splitParagraphs(text)) : loaded.paragraphs;
  let status: SheetSaveKind = 'idle';
  let changeVersion = loaded === null && paragraphs.length > 0 ? 1 : 0;
  let savedVersion = 0;
  let retryAttempt = 0;
  let saving = false;
  let pendingSave = false;
  let disposed = false;
  let debounceCancel: (() => void) | null = null;
  let maxWaitCancel: (() => void) | null = null;
  let retryCancel: (() => void) | null = null;
  let waiters: ((saved: boolean) => void)[] = [];
  const listeners = new Set<(state: SheetSessionState) => void>();

  const buildState = (): SheetSessionState => {
    const values: SheetSessionValues = { sheetId, revision, text, paragraphs, ideaIds };
    if (status === 'saving') {
      return { kind: 'saving', ...values };
    }
    if (status === 'failed') {
      return { kind: 'failed', ...values };
    }
    return { kind: 'idle', ...values };
  };
  let current = buildState();

  const emit = (): void => {
    if (disposed) {
      return;
    }
    current = buildState();
    for (const listener of listeners) {
      listener(current);
    }
  };

  const setStatus = (next: SheetSaveKind): void => {
    if (status === next) {
      return;
    }
    status = next;
    emit();
  };

  const clearDebounce = (): void => {
    if (debounceCancel !== null) {
      debounceCancel();
      debounceCancel = null;
    }
  };
  const clearMaxWait = (): void => {
    if (maxWaitCancel !== null) {
      maxWaitCancel();
      maxWaitCancel = null;
    }
  };
  const clearRetry = (): void => {
    if (retryCancel !== null) {
      retryCancel();
      retryCancel = null;
    }
  };
  const clearAutosaveTimers = (): void => {
    clearDebounce();
    clearMaxWait();
  };

  const hasUnsavedText = (): boolean => {
    if (changeVersion === savedVersion) {
      return false;
    }
    return sheetId !== '' || paragraphs.length > 0;
  };

  const resolveWaiters = (saved: boolean): void => {
    if (waiters.length === 0) {
      return;
    }
    const pending = waiters;
    waiters = [];
    for (const resolve of pending) {
      resolve(saved);
    }
  };

  const markFailed = (): void => {
    retryAttempt += 1;
    setStatus('failed');
    if (retryCancel !== null) {
      return;
    }
    retryCancel = timers.schedule(() => {
      retryCancel = null;
      requestSave();
    }, retryDelayMs(retryAttempt));
  };

  const callSave = async (input: SaveIdeaSheetInput): Promise<IdeaSaveOutcome> => {
    try {
      return await deps.save(input);
    } catch {
      // A rejected RPC is the same as a failed save: the text stays and the retry backoff runs.
      return { kind: 'failed' };
    }
  };

  const callReload = async (id: string): Promise<IdeaSheetData | null> => {
    if (id === '') {
      return null;
    }
    try {
      return await deps.reload(id);
    } catch {
      // Reloading is part of recovering from a conflict; a rejected reload turns into a retry.
      return null;
    }
  };

  const applySaved = (sheet: IdeaSheetData, sentVersion: number): void => {
    if (sheet.id !== '') {
      sheetId = sheet.id;
    }
    revision = sheet.revision;
    ideaIds = sheet.ideas.map((idea) => idea.id);
    savedVersion = sentVersion;
    retryAttempt = 0;
    clearRetry();
    setStatus('idle');
  };

  const saveOnce = async (): Promise<boolean> => {
    let conflicts = 0;
    while (hasUnsavedText()) {
      // A retry stays 'failed' until it succeeds, so the save line does not flicker.
      if (status !== 'failed') {
        setStatus('saving');
      }
      const input: SaveIdeaSheetInput = {
        sheet_id: sheetId,
        base_revision: revision,
        paragraphs: paragraphs.map((paragraph) => ({
          body: paragraph.body,
          private: paragraph.private,
        })),
      };
      const sentVersion = changeVersion;
      const outcome = await callSave(input);
      if (outcome.kind === 'saved') {
        applySaved(outcome.sheet, sentVersion);
        return true;
      }
      if (outcome.kind === 'failed') {
        markFailed();
        return false;
      }
      if (disposed) {
        // The sheet was saved elsewhere after this one closed; that newer text wins.
        savedVersion = changeVersion;
        setStatus('failed');
        return false;
      }
      conflicts += 1;
      if (conflicts > MAX_CONFLICT_RELOADS) {
        markFailed();
        return false;
      }
      const reloaded = await callReload(input.sheet_id);
      if (reloaded === null) {
        markFailed();
        return false;
      }
      const values = sheetValues(reloaded);
      sheetId = values.sheetId !== '' ? values.sheetId : sheetId;
      revision = values.revision;
      ideaIds = values.ideaIds;
      emit();
    }
    setStatus('idle');
    return true;
  };

  const runPump = async (): Promise<void> => {
    pendingSave = false;
    let saved = await saveOnce();
    while (saved && pendingSave && hasUnsavedText()) {
      clearAutosaveTimers();
      pendingSave = false;
      saved = await saveOnce();
    }
  };

  const afterPump = (): void => {
    if (status === 'failed') {
      resolveWaiters(false);
      return;
    }
    if (!hasUnsavedText()) {
      resolveWaiters(true);
      return;
    }
    if (pendingSave) {
      startPump();
      return;
    }
    // Still dirty: a debounce or retry timer owns the next attempt; flush waiters stay pending.
  };

  const startPump = (): void => {
    if (saving) {
      pendingSave = true;
      return;
    }
    if (!hasUnsavedText()) {
      return;
    }
    clearAutosaveTimers();
    pendingSave = false;
    saving = true;
    const cycle = runPump();
    void cycle.then(() => {
      saving = false;
      afterPump();
    });
  };

  const requestSave = (): void => {
    if (!hasUnsavedText()) {
      return;
    }
    if (saving) {
      pendingSave = true;
      return;
    }
    startPump();
  };

  const scheduleAutosave = (): void => {
    clearDebounce();
    if (maxWaitCancel === null) {
      maxWaitCancel = timers.schedule(() => {
        maxWaitCancel = null;
        requestSave();
      }, MAX_AUTOSAVE_WAIT_MS);
    }
    debounceCancel = timers.schedule(() => {
      debounceCancel = null;
      requestSave();
    }, AUTOSAVE_DELAY_MS);
  };

  const handleInput = (): void => {
    if (!hasUnsavedText()) {
      clearAutosaveTimers();
      return;
    }
    // After a failure the retry backoff owns the next attempt; typing must not hammer the backend.
    if (status === 'failed') {
      pendingSave = saving;
      return;
    }
    scheduleAutosave();
  };

  const setText = (nextText: string): void => {
    if (disposed || nextText === text) {
      return;
    }
    text = nextText;
    paragraphs = alignPrivacy(paragraphs, splitParagraphs(nextText));
    changeVersion += 1;
    emit();
    handleInput();
  };

  const togglePrivate = (caret: number): PrivateToggleOutcome | null => {
    if (disposed || paragraphs.length === 0) {
      return null;
    }
    const index = paragraphIndexAt(text, caret);
    const target = paragraphs[index];
    if (target === undefined) {
      return null;
    }
    const isPrivate = !target.private;
    paragraphs = paragraphs.map((paragraph, i) =>
      i === index ? { ...paragraph, private: isPrivate } : paragraph,
    );
    changeVersion += 1;
    emit();
    handleInput();
    return { index, isPrivate };
  };

  const flush = (): Promise<boolean> => {
    if (!hasUnsavedText()) {
      return Promise.resolve(true);
    }
    clearAutosaveTimers();
    clearRetry();
    const settled = new Promise<boolean>((resolve) => {
      waiters.push(resolve);
    });
    if (saving) {
      pendingSave = true;
      return settled;
    }
    startPump();
    return settled;
  };

  const dispose = (): void => {
    disposed = true;
    clearAutosaveTimers();
    listeners.clear();
  };

  const subscribe = (listener: (state: SheetSessionState) => void): (() => void) => {
    listeners.add(listener);
    return () => {
      listeners.delete(listener);
    };
  };

  if (hasUnsavedText()) {
    scheduleAutosave();
  }

  return {
    state: () => current,
    subscribe,
    setText,
    togglePrivate,
    flush,
    dispose,
  };
}
