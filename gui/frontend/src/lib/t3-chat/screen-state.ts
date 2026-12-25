import type { ChatGateStatusView } from './api';
import type { ChatGateState } from './settings';

export type FrameLoadPhase = 'idle' | 'loading' | 'ready' | 'timed-out' | 'error';

export type FrameLoadEvent = 'url-set' | 'ready' | 'timeout' | 'error' | 'retry' | 'reset';

/**
 * Frame readiness phase machine. A late ready always recovers from timed-out/error;
 * Retry starts a fresh load.
 */
export function nextFramePhase(phase: FrameLoadPhase, event: FrameLoadEvent): FrameLoadPhase {
  if (event === 'ready') {
    return 'ready';
  }
  if (event === 'reset') {
    return 'idle';
  }
  if (event === 'url-set' || event === 'retry') {
    return 'loading';
  }
  if (event === 'timeout') {
    return phase === 'ready' ? 'ready' : 'timed-out';
  }
  if (event === 'error') {
    return phase === 'ready' ? 'ready' : 'error';
  }
  return phase;
}

export interface T3ChatViewInput {
  readonly statusLoading: boolean;
  readonly status: ChatGateStatusView | null;
  readonly statusError: string | null;
  readonly frameStarted: boolean;
  readonly framePhase: FrameLoadPhase;
}

export type T3ChatScreenView =
  | { readonly kind: 'loading' }
  | { readonly kind: 'no-web-build'; readonly message: string }
  | { readonly kind: 't3-not-installed'; readonly message: string }
  | { readonly kind: 't3-stopped'; readonly message: string }
  | { readonly kind: 'error'; readonly message: string }
  | {
      readonly kind: 'frame';
      readonly state: ChatGateState;
      readonly notice: string | null;
      readonly waitingForReady: boolean;
      readonly showRetry: boolean;
    };

const DEFAULT_MESSAGES: Readonly<Record<string, string>> = {
  'no-web-build':
    'T3 chat needs the T3 web build. Set the web build folder in Settings → Providers → T3 Engine.',
  't3-not-installed': 'T3 Code is not installed on this machine.',
  't3-stopped': 'T3 Code is stopped.',
  error: 'The T3 chat gate reported an error.',
};

function messageOr(status: ChatGateStatusView, fallback: string): string {
  return status.message.trim() !== '' ? status.message.trim() : fallback;
}

function versionNotice(status: ChatGateStatusView): string {
  const versions =
    status.t3Version !== '' || status.webVersion !== ''
      ? ` (T3 ${status.t3Version || '?'} · web ${status.webVersion || '?'})`
      : '';
  const message = status.message.trim();
  if (message !== '') {
    // The gate's own message usually names both versions already.
    const named = message.includes(status.t3Version) && message.includes(status.webVersion);
    return named ? message : `${message}${versions}`;
  }
  return `T3 version differs from the web build${versions}.`;
}

function frameView(
  state: ChatGateState,
  status: ChatGateStatusView,
  input: T3ChatViewInput,
): T3ChatScreenView {
  const notice = state === 'version-mismatch' ? versionNotice(status) : null;
  const failed = input.framePhase === 'timed-out' || input.framePhase === 'error';
  const ready = input.framePhase === 'ready';
  return {
    kind: 'frame',
    state,
    notice,
    waitingForReady: input.frameStarted && !ready && !failed,
    showRetry: failed,
  };
}

/** Maps the gate status snapshot and frame phase to what the chat screen renders. */
export function resolveT3ChatScreenView(input: T3ChatViewInput): T3ChatScreenView {
  if (input.status === null) {
    if (input.statusLoading) {
      return { kind: 'loading' };
    }
    return {
      kind: 'error',
      message: input.statusError ?? 'Could not check T3 chat.',
    };
  }
  const status = input.status;
  if (status.state === 'ready' || status.state === 'version-mismatch') {
    return frameView(status.state, status, input);
  }
  if (status.state === 't3-stopped' && input.frameStarted) {
    return frameView(status.state, status, input);
  }
  if (status.state === 'no-web-build') {
    return {
      kind: 'no-web-build',
      message: messageOr(status, DEFAULT_MESSAGES['no-web-build'] ?? ''),
    };
  }
  if (status.state === 't3-not-installed') {
    return {
      kind: 't3-not-installed',
      message: messageOr(status, DEFAULT_MESSAGES['t3-not-installed'] ?? ''),
    };
  }
  if (status.state === 't3-stopped') {
    return { kind: 't3-stopped', message: messageOr(status, DEFAULT_MESSAGES['t3-stopped'] ?? '') };
  }
  return { kind: 'error', message: messageOr(status, DEFAULT_MESSAGES['error'] ?? '') };
}
