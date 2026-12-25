/**
 * Chat surface preferences for "T3 chat inside Fabrik".
 *
 * All values live in the existing hydrated gui_state store via `core/storage`,
 * like the other UI preference stores. The web build folder lives in settings.toml,
 * where the Go gate reads it (see `chatGateApi.setWebDir`).
 */

import { createSignal } from 'solid-js';
import {
  STORAGE_T3_CHAT_HINT_KEY,
  STORAGE_T3_CHAT_LAST_PROJECT_KEY,
  STORAGE_T3_CHAT_LAST_THREAD_KEY,
  STORAGE_T3_CHAT_LAST_THREAD_PROJECT_KEY,
  STORAGE_T3_CHAT_MODE_KEY,
} from '../../core/constants';
import { readBoolean, readString, removeKey, writeBoolean, writeString } from '../../core/storage';
import { isLocalEnv } from '../api/env-runtime';
import { hasNativeWindow } from '../api/runtime';
import { isEmbedded } from '../embed';

export type ChatSurfacePref = 't3' | 'classic';
export type ChatSurfaceMode = 't3' | 'classic';
export type ChatGateState =
  | 'ready'
  | 'no-web-build'
  | 't3-not-installed'
  | 't3-stopped'
  | 'version-mismatch'
  | 'error';

const CHAT_GATE_STATES: readonly ChatGateState[] = [
  'ready',
  'no-web-build',
  't3-not-installed',
  't3-stopped',
  'version-mismatch',
  'error',
];

function readStoredPref(): ChatSurfacePref | null {
  const raw = readString(STORAGE_T3_CHAT_MODE_KEY, null);
  return raw === 't3' || raw === 'classic' ? raw : null;
}

const [prefSignal, setPrefSignal] = createSignal<ChatSurfacePref | null>(readStoredPref());
const [hintDismissedSignal, setHintDismissedSignal] = createSignal(
  readBoolean(STORAGE_T3_CHAT_HINT_KEY, false),
);
const [gateStateSignal, setGateStateSignal] = createSignal<ChatGateState | null>(null);
const [lastThreadSignal, setLastThreadSignal] = createSignal<string | null>(
  normalizeStoredId(readString(STORAGE_T3_CHAT_LAST_THREAD_KEY, null)),
);
const [lastProjectSignal, setLastProjectSignal] = createSignal<string | null>(
  normalizeStoredId(readString(STORAGE_T3_CHAT_LAST_PROJECT_KEY, null)),
);

function normalizeStoredId(raw: string | null): string | null {
  if (raw === null) {
    return null;
  }
  const trimmed = raw.trim();
  return trimmed === '' ? null : trimmed;
}

export function isChatGateState(value: string): value is ChatGateState {
  return (CHAT_GATE_STATES as readonly string[]).includes(value);
}

/** True when this window is inside any iframe (a Fabrik window nested in itself). */
export function isFramedWindow(): boolean {
  if (typeof window === 'undefined') {
    return false;
  }
  try {
    return window.parent !== undefined && window.parent !== null && window.parent !== window;
  } catch {
    return true;
  }
}

/**
 * T3 chat runs only in the real desktop app, not embedded, not nested in a frame,
 * and only for the local environment. Remote environments always use Classic chat.
 */
export function isT3ChatEligible(): boolean {
  return !isEmbedded() && !isFramedWindow() && isLocalEnv() && hasNativeWindow();
}

/**
 * Resolves the active chat surface. Explicit "classic" always wins; with no explicit
 * preference, T3 chat is the default unless the gate reported no web build.
 */
export function resolveChatSurfaceMode(input: {
  readonly pref: ChatSurfacePref | null;
  readonly eligible: boolean;
  readonly gateState: ChatGateState | null;
}): ChatSurfaceMode {
  if (!input.eligible) {
    return 'classic';
  }
  if (input.pref === 'classic') {
    return 'classic';
  }
  if (input.pref === 't3') {
    return 't3';
  }
  return input.gateState === 'no-web-build' ? 'classic' : 't3';
}

/** Reactive current chat surface; remote, embedded and non-desktop always resolve classic. */
export function activeChatSurfaceMode(): ChatSurfaceMode {
  return resolveChatSurfaceMode({
    pref: prefSignal(),
    eligible: isT3ChatEligible(),
    gateState: gateStateSignal(),
  });
}

export function isT3ChatActive(): boolean {
  return activeChatSurfaceMode() === 't3';
}

export function chatSurfacePref(): ChatSurfacePref | null {
  return prefSignal();
}

export function setChatSurfacePref(pref: ChatSurfacePref): void {
  setPrefSignal(pref);
  writeString(STORAGE_T3_CHAT_MODE_KEY, pref);
}

export function clearChatSurfacePrefForTest(): void {
  setPrefSignal(null);
  removeKey(STORAGE_T3_CHAT_MODE_KEY);
}

export function t3ChatDefaultHintDismissed(): boolean {
  return hintDismissedSignal();
}

export function dismissT3ChatDefaultHint(): void {
  setHintDismissedSignal(true);
  writeBoolean(STORAGE_T3_CHAT_HINT_KEY, true);
}

/** One dismissible hint when the default fell back to Classic because no web build exists. */
export function shouldShowT3ChatDefaultHint(): boolean {
  return (
    isT3ChatEligible() &&
    prefSignal() === null &&
    gateStateSignal() === 'no-web-build' &&
    !hintDismissedSignal()
  );
}

export function t3GateState(): ChatGateState | null {
  return gateStateSignal();
}

export function setT3GateState(state: ChatGateState | null): void {
  setGateStateSignal(state);
}

export function lastT3Thread(): string | null {
  return lastThreadSignal();
}

/** The project the remembered thread belongs to; null when unknown. */
export function lastT3ThreadProject(): string | null {
  return normalizeStoredId(readString(STORAGE_T3_CHAT_LAST_THREAD_PROJECT_KEY, null));
}

export function rememberT3Thread(threadId: string | null, projectPath: string | null = null): void {
  const clean = normalizeStoredId(threadId);
  const project = clean === null ? null : normalizeStoredId(projectPath);
  setLastThreadSignal(clean);
  if (project === null) {
    removeKey(STORAGE_T3_CHAT_LAST_THREAD_PROJECT_KEY);
  } else {
    writeString(STORAGE_T3_CHAT_LAST_THREAD_PROJECT_KEY, project);
  }
  if (clean === null) {
    removeKey(STORAGE_T3_CHAT_LAST_THREAD_KEY);
    return;
  }
  writeString(STORAGE_T3_CHAT_LAST_THREAD_KEY, clean);
}

export function lastT3Project(): string | null {
  return lastProjectSignal();
}

export function rememberT3Project(projectPath: string | null): void {
  const clean = normalizeStoredId(projectPath);
  setLastProjectSignal(clean);
  if (clean === null) {
    removeKey(STORAGE_T3_CHAT_LAST_PROJECT_KEY);
    return;
  }
  writeString(STORAGE_T3_CHAT_LAST_PROJECT_KEY, clean);
}

/** Test seam: reloads signals from storage and clears the transient gate state. */
export function reloadT3ChatSettingsForTest(): void {
  setPrefSignal(readStoredPref());
  setHintDismissedSignal(readBoolean(STORAGE_T3_CHAT_HINT_KEY, false));
  setGateStateSignal(null);
  setLastThreadSignal(normalizeStoredId(readString(STORAGE_T3_CHAT_LAST_THREAD_KEY, null)));
  setLastProjectSignal(normalizeStoredId(readString(STORAGE_T3_CHAT_LAST_PROJECT_KEY, null)));
}
