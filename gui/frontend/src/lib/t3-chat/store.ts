import { createSignal } from 'solid-js';
import { chatGateApi, type ChatGateStatusView, type T3ProjectView } from './api';
import type { T3ChatBridge, T3ChatRequest } from './bridge';
import {
  lastT3Project,
  lastT3Thread,
  rememberT3Project,
  rememberT3Thread,
  setT3GateState,
} from './settings';

const [selectedThreadSignal, setSelectedThreadSignal] = createSignal<string | null>(lastT3Thread());
const [selectedProjectSignal, setSelectedProjectSignal] = createSignal<string | null>(
  lastT3Project(),
);
const [pendingRequestSignal, setPendingRequestSignal] = createSignal<T3ChatRequest | null>(null);
const [gateStatusSignal, setGateStatusSignal] = createSignal<ChatGateStatusView | null>(null);
const [gateLoadingSignal, setGateLoadingSignal] = createSignal(false);
const [gateErrorSignal, setGateErrorSignal] = createSignal<string | null>(null);
const [t3ProjectsSignal, setT3ProjectsSignal] = createSignal<readonly T3ProjectView[]>([]);
const [shellRefreshNonceSignal, setShellRefreshNonceSignal] = createSignal(0);
const [requestGenerationSignal, setRequestGenerationSignal] = createSignal(0);

let activeBridge: T3ChatBridge | null = null;
let navigateToChats: (() => void) | null = null;
let gateRequestSeq = 0;

export function t3SelectedThreadId(): string | null {
  return selectedThreadSignal();
}

export function t3SelectedProjectPath(): string | null {
  return selectedProjectSignal();
}

/** Stores the selected thread in memory and gui_state; null clears it. */
export function rememberT3ThreadSelection(
  threadId: string | null,
  projectPath: string | null = null,
): void {
  const clean = threadId !== null && threadId.trim() !== '' ? threadId.trim() : null;
  setSelectedThreadSignal(clean);
  rememberT3Thread(clean, projectPath);
}

/** Stores the selected project in memory and gui_state; null clears it. */
export function rememberT3ProjectSelection(projectPath: string | null): void {
  const clean = projectPath !== null && projectPath.trim() !== '' ? projectPath.trim() : null;
  setSelectedProjectSignal(clean);
  rememberT3Project(clean);
}

/**
 * Asks the T3 chat to open a thread. Works before the screen or frame has mounted:
 * the latest request is kept and sent when the frame reports ready.
 */
export function openT3Thread(threadId: string): boolean {
  const clean = threadId.trim();
  if (clean === '') {
    return false;
  }
  rememberT3ThreadSelection(clean);
  setRequestGenerationSignal((n) => n + 1);
  if (activeBridge !== null) {
    return activeBridge.requestOpenThread(clean);
  }
  setPendingRequestSignal({ type: 'open-thread', threadId: clean });
  return true;
}

/** Asks the T3 chat to start a new thread. Latest pending request wins. */
export function newT3Thread(projectPath?: string | null): void {
  const path = (projectPath ?? selectedProjectSignal() ?? '').trim();
  setRequestGenerationSignal((n) => n + 1);
  if (activeBridge !== null) {
    activeBridge.requestNewThread(path);
    return;
  }
  setPendingRequestSignal({ type: 'new-thread', projectPath: path });
}

export function pendingT3Request(): T3ChatRequest | null {
  return pendingRequestSignal();
}

export function clearPendingT3Request(): void {
  setPendingRequestSignal(null);
}

/** The workspace registers its frame bridge here; pre-mount requests are flushed in order. */
export function registerT3ChatBridge(bridge: T3ChatBridge | null): void {
  activeBridge = bridge;
  if (bridge === null) {
    return;
  }
  const pending = pendingRequestSignal();
  if (pending === null) {
    return;
  }
  setPendingRequestSignal(null);
  if (pending.type === 'open-thread') {
    bridge.requestOpenThread(pending.threadId);
  } else {
    bridge.requestNewThread(pending.projectPath);
  }
}

/** Navigation seam used by routeChatOpen so every caller lands on the chats screen. */
export function registerT3ChatNavigation(navigate: (() => void) | null): void {
  navigateToChats = navigate;
}

export function goToT3ChatsScreen(fallback?: () => void): void {
  if (navigateToChats !== null) {
    navigateToChats();
    return;
  }
  fallback?.();
}

export function t3GateStatus(): ChatGateStatusView | null {
  return gateStatusSignal();
}

export function t3GateLoading(): boolean {
  return gateLoadingSignal();
}

export function t3GateError(): string | null {
  return gateErrorSignal();
}

export function setT3GateStatusForTest(status: ChatGateStatusView | null): void {
  setGateStatusSignal(status);
  syncGateModeState(status);
}

function syncGateModeState(status: ChatGateStatusView | null): void {
  setT3GateState(status === null ? null : status.state);
}

/** Loads the gate status; stale answers from an earlier refresh are dropped. */
export async function refreshT3GateStatus(): Promise<ChatGateStatusView | null> {
  gateRequestSeq += 1;
  const seq = gateRequestSeq;
  setGateLoadingSignal(true);
  setGateErrorSignal(null);
  const status = await chatGateApi.status();
  if (seq !== gateRequestSeq) {
    return null;
  }
  setGateLoadingSignal(false);
  setGateStatusSignal(status);
  syncGateModeState(status);
  if (status === null) {
    setGateErrorSignal('Could not check T3 chat.');
  }
  return status;
}

export function t3Projects(): readonly T3ProjectView[] {
  return t3ProjectsSignal();
}

export function setT3Projects(projects: readonly T3ProjectView[]): void {
  setT3ProjectsSignal(projects);
}

/** Bumped whenever a thread is opened or a new thread is requested. */
export function t3RequestGeneration(): number {
  return requestGenerationSignal();
}

export function t3ShellRefreshNonce(): number {
  return shellRefreshNonceSignal();
}

export function bumpT3ShellRefresh(): void {
  setShellRefreshNonceSignal((n) => n + 1);
}

/** Test seam: drops transient bridge/pending state without touching persisted gui_state. */
export function resetT3ChatStoreForTest(): void {
  activeBridge = null;
  navigateToChats = null;
  gateRequestSeq += 1;
  setPendingRequestSignal(null);
  setGateStatusSignal(null);
  setGateLoadingSignal(false);
  setGateErrorSignal(null);
  setT3ProjectsSignal([]);
  setShellRefreshNonceSignal(0);
  setRequestGenerationSignal(0);
  setSelectedThreadSignal(lastT3Thread());
  setSelectedProjectSignal(lastT3Project());
  setT3GateState(null);
}
