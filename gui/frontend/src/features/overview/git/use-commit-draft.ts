import { createEffect, createMemo, createSignal, on, onCleanup, type Accessor } from 'solid-js';
import { toast } from 'solid-sonner';
import { STORAGE_GIT_AUTO_COMMIT_KEY } from '../../../core/constants';
import { readString, writeString } from '../../../core/storage';
import { api } from '../../../lib/api';
import { stagedSignature } from './git-change-entries';
import type { GitWorkbench } from './use-git-workbench';

/** Who wrote the current message: nobody, the user, or the AI. */
export type CommitMessageOrigin = 'empty' | 'user' | 'ai';

export interface CommitDraft {
  readonly message: Accessor<string>;
  readonly origin: Accessor<CommitMessageOrigin>;
  /** Text typed by the user. Typing stops any running AI draft. */
  readonly setUserMessage: (value: string) => void;
  readonly amend: Accessor<boolean>;
  readonly setAmend: (next: boolean) => Promise<void>;
  readonly generating: Accessor<boolean>;
  readonly aiError: Accessor<string | null>;
  readonly autoGenerate: Accessor<boolean>;
  readonly setAutoGenerate: (next: boolean) => void;
  /** Drafts a message now, replacing the current text. */
  readonly generate: () => void;
  readonly cancelGeneration: () => void;
  readonly canCommit: Accessor<boolean>;
  readonly stagedCount: Accessor<number>;
  readonly submit: () => Promise<void>;
}

/** Provider and model that write the draft; empty strings use the canvas defaults. */
export interface CommitModelChoice {
  readonly provider: string;
  readonly model: string;
}

export interface CommitDraftOptions {
  /** Delay between a selection change and the automatic draft. */
  readonly debounceMs?: Accessor<number | undefined>;
  /** Model picked in the commit box. Changing it redrafts an AI message. */
  readonly model?: Accessor<CommitModelChoice>;
  /** False while the workbench is mounted but hidden. No draft is generated while hidden. */
  readonly active?: Accessor<boolean>;
}

function readAutoPref(): boolean {
  return readString(STORAGE_GIT_AUTO_COMMIT_KEY, 'true') !== 'false';
}

function writeAutoPref(value: boolean): void {
  writeString(STORAGE_GIT_AUTO_COMMIT_KEY, value ? 'true' : 'false');
}

/**
 * Commit box state with AI drafting. With auto-generate on, a message is
 * drafted whenever the selected (staged) changes settle, unless the user has
 * typed their own message. A newer draft cancels the older provider run.
 */
export function createCommitDraft(
  getWb: Accessor<GitWorkbench>,
  opts: CommitDraftOptions = {},
): CommitDraft {
  const debounceMs = (): number => opts.debounceMs?.() ?? 900;
  const wb = (): GitWorkbench => getWb();
  const [message, setMessage] = createSignal('');
  const [origin, setOrigin] = createSignal<CommitMessageOrigin>('empty');
  const [amend, setAmendSignal] = createSignal(false);
  const [generating, setGenerating] = createSignal(false);
  const [aiError, setAiError] = createSignal<string | null>(null);
  const [autoGenerate, setAutoSignal] = createSignal(readAutoPref());

  let token = 0;
  let cancelRun: (() => void) | null = null;
  let timer: ReturnType<typeof setTimeout> | null = null;

  // Memoized so the draft effect only fires when the staged set really changes.
  const signature = createMemo(() => stagedSignature(wb().stagedDiff()));
  const stagedCount = (): number => wb().status()?.staged.length ?? 0;

  const clearTimer = (): void => {
    if (timer !== null) {
      clearTimeout(timer);
      timer = null;
    }
  };

  const cancelGeneration = (): void => {
    clearTimer();
    token++;
    cancelRun?.();
    cancelRun = null;
    setGenerating(false);
  };

  const runGeneration = async (manual: boolean): Promise<void> => {
    const repo = wb().repo();
    if (repo === '') {
      return;
    }
    cancelGeneration();
    const mine = ++token;
    setGenerating(true);
    setAiError(null);
    const choice = opts.model?.() ?? { provider: '', model: '' };
    const call = api.gitGenerateCommitMessage(repo, choice.provider, choice.model);
    cancelRun = call.cancel;
    const res = await call.result;
    if (mine !== token) {
      return;
    }
    cancelRun = null;
    setGenerating(false);
    if (res.isErr()) {
      setAiError(res.error.message);
      if (manual) {
        toast.error(res.error.message);
      }
      return;
    }
    if (!manual && origin() === 'user') {
      return;
    }
    setMessage(res.value);
    setOrigin(res.value.trim() === '' ? 'empty' : 'ai');
  };

  const autoAllowed = (): boolean =>
    autoGenerate() &&
    !amend() &&
    origin() !== 'user' &&
    signature() !== '' &&
    (opts.active?.() ?? true);

  /** Restarts the debounce; the draft runs once selection and model settle. */
  const scheduleAuto = (): void => {
    clearTimer();
    if (!autoAllowed()) {
      return;
    }
    timer = setTimeout(() => {
      timer = null;
      if (autoAllowed()) {
        void runGeneration(false);
      }
    }, debounceMs());
  };

  createEffect(
    on(signature, (sig) => {
      clearTimer();
      if (sig === '') {
        // Nothing selected any more: an AI draft no longer describes anything.
        if (generating()) {
          cancelGeneration();
        }
        if (origin() === 'ai') {
          setMessage('');
          setOrigin('empty');
        }
        setAiError(null);
        return;
      }
      scheduleAuto();
    }),
  );

  // A different model should write the draft again (never touches user text).
  createEffect(
    on(
      () => {
        const c = opts.model?.();
        return c === undefined ? '' : `${c.provider}/${c.model}`;
      },
      () => {
        if (generating() || origin() === 'ai') {
          cancelGeneration();
          scheduleAuto();
        } else if (origin() === 'empty') {
          scheduleAuto();
        }
      },
      { defer: true },
    ),
  );

  createEffect(
    on(
      () => wb().repo(),
      () => {
        cancelGeneration();
        setMessage('');
        setOrigin('empty');
        setAmendSignal(false);
        setAiError(null);
      },
      { defer: true },
    ),
  );

  // Becoming visible again drafts the selection that settled while the workbench was hidden.
  createEffect(
    on(
      () => opts.active?.() ?? true,
      (isActive, wasActive) => {
        if (isActive && wasActive === false) {
          scheduleAuto();
        }
      },
      { defer: true },
    ),
  );

  onCleanup(cancelGeneration);

  const canCommit = (): boolean =>
    wb().busy() === null &&
    !generating() &&
    (amend() || (stagedCount() > 0 && message().trim() !== ''));

  return {
    message,
    origin,
    setUserMessage: (value) => {
      if (generating()) {
        cancelGeneration();
      }
      clearTimer();
      setMessage(value);
      setOrigin(value.trim() === '' ? 'empty' : 'user');
    },
    amend,
    setAmend: async (next) => {
      setAmendSignal(next);
      if (next) {
        cancelGeneration();
        if (message().trim() === '' || origin() === 'ai') {
          const last = await wb().lastCommitMessage();
          setMessage(last);
          setOrigin(last.trim() === '' ? 'empty' : 'user');
        }
      }
    },
    generating,
    aiError,
    autoGenerate,
    setAutoGenerate: (next) => {
      setAutoSignal(next);
      writeAutoPref(next);
      if (next && autoAllowed() && !generating()) {
        void runGeneration(false);
      }
    },
    generate: () => {
      void runGeneration(true);
    },
    cancelGeneration,
    canCommit,
    stagedCount,
    submit: async () => {
      if (!canCommit()) {
        return;
      }
      const ok = await wb().commit(message(), amend());
      if (ok) {
        setMessage('');
        setOrigin('empty');
        setAmendSignal(false);
        setAiError(null);
      }
    },
  };
}
