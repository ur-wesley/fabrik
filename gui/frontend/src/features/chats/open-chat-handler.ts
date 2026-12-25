import { createSignal } from 'solid-js';
import type { CanvasNavPatch } from '../../types/canvas';
import { routeChatOpen } from '../../lib/chat-open-route';
import { LOCAL_ENV_ID } from '../environments/env-status';

/** The Go event that carries a request to open a chat while the app is running. */
export const DESKTOP_OPEN_CHAT_EVENT = 'desktop:open-chat';

/** One-shot stash so a CLI open request survives a remote -> local reload. */
export const PENDING_OPEN_CHAT_KEY = 'fabrik.cli.pendingOpenChat.v1';

export interface OpenChatPayload {
  readonly repo_path: string;
  readonly board_id: string;
  readonly session_id?: string;
  readonly draft_prompt?: string;
  readonly draft_provider?: string;
  readonly draft_model?: string;
  readonly draft_agent?: string;
  readonly focus?: boolean;
}

/** Composer prefill from `fabrik ... --draft ...`, applied by the matching chat pane once. */
export interface CliDraftPrefill {
  readonly boardId: string;
  readonly sessionId: string | null;
  readonly prompt: string;
  readonly provider: string;
  readonly model: string;
  readonly agent: string;
}

export interface OpenChatListenerDeps {
  /** Returns the requests that arrived before the frontend was listening, and clears them. */
  readonly ready: () => Promise<readonly OpenChatPayload[] | null | undefined>;
  /** Subscribes to an event and returns the unsubscribe function. */
  readonly on: (name: string, cb: (data: unknown) => void) => () => void;
  readonly setCurrentRepo: (repo: string) => void;
  readonly navigateCanvas: (patch: CanvasNavPatch) => void;
  readonly setScreen: (screen: 'chats') => void;
  readonly getActiveEnv: () => string;
  readonly switchToLocalEnv: () => void | Promise<void>;
}

const [pendingCliDraft, setPendingCliDraft] = createSignal<CliDraftPrefill | null>(null);

/** The CLI draft waiting for the matching chat pane to show it. Null when there is none. */
export { pendingCliDraft };

/** Prefills the composer of a new thread on this board. */
export function prefillNewThread(boardId: string, prompt: string): void {
  setPendingCliDraft({ boardId, sessionId: null, prompt, provider: '', model: '', agent: '' });
}

/** Takes the pending CLI draft and clears it, so the pane applies a prefill once. */
export function consumeCliDraft(): CliDraftPrefill | null {
  const current = pendingCliDraft();
  setPendingCliDraft(null);
  return current;
}

function isRecord(value: unknown): value is Readonly<Record<string, unknown>> {
  return typeof value === 'object' && value !== null;
}

function optionalString(
  record: Readonly<Record<string, unknown>>,
  key: string,
): string | undefined {
  const field = record[key];
  return typeof field === 'string' ? field : undefined;
}

/** Narrows an event or stored value to a payload; returns null for anything malformed. */
function toOpenChatPayload(value: unknown): OpenChatPayload | null {
  if (!isRecord(value)) {
    return null;
  }
  const repoPath = optionalString(value, 'repo_path') ?? '';
  const boardId = optionalString(value, 'board_id') ?? '';
  const sessionId = optionalString(value, 'session_id');
  const draftPrompt = optionalString(value, 'draft_prompt');
  const draftProvider = optionalString(value, 'draft_provider');
  const draftModel = optionalString(value, 'draft_model');
  const draftAgent = optionalString(value, 'draft_agent');
  const focus = typeof value.focus === 'boolean' ? value.focus : undefined;
  if (
    repoPath === '' &&
    boardId === '' &&
    sessionId === undefined &&
    draftPrompt === undefined &&
    draftProvider === undefined &&
    draftModel === undefined &&
    draftAgent === undefined &&
    focus === undefined
  ) {
    return null;
  }
  return {
    repo_path: repoPath,
    board_id: boardId,
    session_id: sessionId,
    draft_prompt: draftPrompt,
    draft_provider: draftProvider,
    draft_model: draftModel,
    draft_agent: draftAgent,
    focus,
  };
}

function stashPendingOpenChat(payload: OpenChatPayload): void {
  try {
    window.sessionStorage.setItem(PENDING_OPEN_CHAT_KEY, JSON.stringify(payload));
  } catch {
    // Storage unavailable: the open request cannot survive the environment switch.
  }
}

function consumeStashedOpenChat(): OpenChatPayload | null {
  try {
    const raw = window.sessionStorage.getItem(PENDING_OPEN_CHAT_KEY);
    if (raw === null) {
      return null;
    }
    window.sessionStorage.removeItem(PENDING_OPEN_CHAT_KEY);
    const parsed: unknown = JSON.parse(raw);
    return toOpenChatPayload(parsed);
  } catch {
    return null;
  }
}

function switchBackToLocal(deps: OpenChatListenerDeps): void {
  try {
    void Promise.resolve(deps.switchToLocalEnv()).catch(() => {
      // Switching back is best effort; the payload stays stashed for the next start.
    });
  } catch {
    // A synchronous failure leaves the payload stashed for the next start.
  }
}

function applyOpenChatPayload(payload: OpenChatPayload, deps: OpenChatListenerDeps): void {
  if (deps.getActiveEnv() !== LOCAL_ENV_ID) {
    stashPendingOpenChat(payload);
    switchBackToLocal(deps);
    return;
  }
  if (payload.repo_path.trim() !== '') {
    deps.setCurrentRepo(payload.repo_path);
  }
  routeChatOpen({
    threadId: payload.session_id,
    navigate: () => {
      deps.navigateCanvas({
        boardId: payload.board_id || null,
        sessionId: payload.session_id || null,
      });
      deps.setScreen('chats');
    },
  });
  const prompt = payload.draft_prompt ?? '';
  const provider = payload.draft_provider ?? '';
  const model = payload.draft_model ?? '';
  const agent = payload.draft_agent ?? '';
  if (
    prompt.trim() !== '' ||
    provider.trim() !== '' ||
    model.trim() !== '' ||
    agent.trim() !== ''
  ) {
    setPendingCliDraft({
      boardId: payload.board_id,
      sessionId: payload.session_id ? payload.session_id : null,
      prompt,
      provider,
      model,
      agent,
    });
  }
}

/**
 * Handles CLI open-chat requests that arrive while the app runs, and the requests queued before
 * this listener started. Call once at startup. The returned function unsubscribes from live events.
 */
export function startOpenChatListener(deps: OpenChatListenerDeps): () => void {
  const apply = (payload: OpenChatPayload): void => {
    applyOpenChatPayload(payload, deps);
  };
  const unsubscribe = deps.on(DESKTOP_OPEN_CHAT_EVENT, (data) => {
    const payload = toOpenChatPayload(data);
    if (payload !== null) {
      apply(payload);
    }
  });
  if (deps.getActiveEnv() === LOCAL_ENV_ID) {
    const stashed = consumeStashedOpenChat();
    if (stashed !== null) {
      apply(stashed);
    }
  }
  void deps.ready().then(
    (payloads) => {
      for (const raw of payloads ?? []) {
        const payload = toOpenChatPayload(raw);
        if (payload !== null) {
          apply(payload);
        }
      }
    },
    () => {
      // The backend is unavailable: there is nothing queued to handle.
    },
  );
  return unsubscribe;
}
