import {
  createEffect,
  createMemo,
  createSignal,
  on,
  onCleanup,
  onMount,
  type Accessor,
} from 'solid-js';
import { useAppContext } from '../../context/app-context';
import { repoPathKey } from '../../lib/repo';
import { chatGateApi } from '../../lib/t3-chat/api';
import { T3ChatBridge } from '../../lib/t3-chat/bridge';
import type { T3ChatChildSelection } from '../../lib/t3-chat/bridge-messages';
import { ensureT3ProjectForUserOpen } from '../../lib/t3-chat/projects';
import {
  nextFramePhase,
  resolveT3ChatScreenView,
  type FrameLoadPhase,
  type T3ChatScreenView,
} from '../../lib/t3-chat/screen-state';
import {
  isT3ChatEligible,
  lastT3ThreadProject,
  type ChatGateState,
} from '../../lib/t3-chat/settings';
import {
  pendingT3Request,
  refreshT3GateStatus,
  registerT3ChatBridge,
  rememberT3ProjectSelection,
  rememberT3ThreadSelection,
  t3GateError,
  t3GateLoading,
  t3GateStatus,
  t3RequestGeneration,
  t3SelectedThreadId,
} from '../../lib/t3-chat/store';
import { resolvedTheme } from '../../lib/theme';

export interface T3ChatFrame {
  readonly view: Accessor<T3ChatScreenView>;
  /** Carries a one-time login secret: never log, store or show it. */
  readonly frameUrl: Accessor<string | null>;
  readonly setFrameEl: (el: HTMLIFrameElement) => void;
  readonly start: () => void;
  readonly retry: () => void;
}

function canLoadFrame(state: ChatGateState): boolean {
  return state === 'ready' || state === 'version-mismatch' || state === 't3-stopped';
}

/**
 * Loads the T3 chat iframe from ChatGateService.FrameURL(), tracks its readiness and
 * keeps Fabrik's theme, project and selected thread in step with it.
 */
export function useT3ChatFrame(readyTimeoutMs = 10_000): T3ChatFrame {
  const [state, actions] = useAppContext();
  // FrameURL carries a one-time login secret: keep it in memory only, never log/store it.
  const [frameUrl, setFrameUrl] = createSignal<string | null>(null);
  const [frameEl, setFrameEl] = createSignal<HTMLIFrameElement | null>(null);
  const [frameLoadNonce, setFrameLoadNonce] = createSignal(0);
  const [framePhase, setFramePhase] = createSignal<FrameLoadPhase>('idle');
  const [frameRequested, setFrameRequested] = createSignal(false);
  const [frameRequestPending, setFrameRequestPending] = createSignal(false);
  let frameSeq = 0;
  let readyTimer: ReturnType<typeof setTimeout> | undefined;
  let restoreAttempted = false;
  let requestGenerationAtMount = 0;
  let hadPendingAtMount = false;

  const clearReadyTimer = (): void => {
    if (readyTimer !== undefined) {
      clearTimeout(readyTimer);
      readyTimer = undefined;
    }
  };

  const startReadyTimer = (): void => {
    clearReadyTimer();
    const timeoutMs = readyTimeoutMs;
    readyTimer = setTimeout(() => {
      readyTimer = undefined;
      if (framePhase() !== 'ready') {
        setFramePhase((prev) => nextFramePhase(prev, 'timeout'));
      }
    }, timeoutMs);
  };

  const handleSelection = (selection: T3ChatChildSelection): void => {
    rememberT3ThreadSelection(selection.threadId, selection.projectPath);
    if (selection.cause !== 'user') {
      // Cause "host": only the remembered thread changes; never switch project or answer.
      return;
    }
    const projectPath = selection.projectPath;
    if (projectPath === null) {
      return;
    }
    rememberT3ProjectSelection(projectPath);
    const current = state.currentRepo ?? '';
    if (repoPathKey(current) !== repoPathKey(projectPath)) {
      // T3 note: EnsureT3Project is for Fabrik-side user picks, not host selections.
      actions.setCurrentRepo(projectPath, { ensureT3: false });
    }
  };

  // Restore the remembered thread once on a clean start. A request issued before or
  // after mount already opened its own thread, so it is not overridden. A thread of
  // another project would leave Fabrik and T3 on different projects.
  const restoreRememberedThread = (): void => {
    if (restoreAttempted) {
      return;
    }
    restoreAttempted = true;
    const cleanStart = !hadPendingAtMount && t3RequestGeneration() === requestGenerationAtMount;
    const remembered = t3SelectedThreadId();
    const sameProject =
      repoPathKey(lastT3ThreadProject() ?? '') === repoPathKey(state.currentRepo ?? '');
    if (cleanStart && remembered !== null && sameProject) {
      bridge.requestOpenThread(remembered);
    }
  };

  const bridge = new T3ChatBridge({
    onReady: () => {
      clearReadyTimer();
      setFramePhase((prev) => nextFramePhase(prev, 'ready'));
      // T3 can only follow Fabrik's project once it knows it.
      void ensureT3ProjectForUserOpen(state.currentRepo ?? '', 'chat-open');
      restoreRememberedThread();
    },
    onSelection: handleSelection,
  });

  const attachFrame = (): void => {
    const url = frameUrl();
    const el = frameEl();
    if (url === null || el === null) {
      return;
    }
    if (el.getAttribute('src') !== url) {
      el.setAttribute('src', url);
    }
    const target = el.contentWindow;
    if (target === null) {
      return;
    }
    if (!bridge.attach(target, url)) {
      setFramePhase('error');
      return;
    }
    setFramePhase((prev) => nextFramePhase(prev, 'url-set'));
    startReadyTimer();
  };

  const requestFrame = async (): Promise<void> => {
    frameSeq += 1;
    const seq = frameSeq;
    setFrameRequested(true);
    setFrameRequestPending(true);
    setFramePhase('loading');
    const url = await chatGateApi.frameURL();
    if (seq !== frameSeq) {
      return;
    }
    setFrameRequestPending(false);
    // Starting T3 changes the status (running, version, or why it failed).
    void refreshT3GateStatus();
    if (url === null) {
      setFramePhase((prev) => nextFramePhase(prev, 'error'));
      return;
    }
    const mounted = frameEl();
    if (mounted !== null && frameUrl() === url) {
      // Same URL on Retry: only assigning src again reloads the frame.
      mounted.src = url;
    }
    setFrameUrl(url);
    setFrameLoadNonce((n) => n + 1);
  };

  createEffect(
    on([frameLoadNonce, frameEl], () => {
      // Re-attach whenever a new frame URL/nonce lands or the iframe element mounts.
      attachFrame();
    }),
  );

  createEffect(() => {
    const status = t3GateStatus();
    if (status === null || frameRequested()) {
      return;
    }
    // Opening Chats is the request to start T3; Start stays for a failed attempt.
    if (canLoadFrame(status.state)) {
      void requestFrame();
    }
  });

  createEffect(() => {
    const theme = resolvedTheme();
    const projectPath = state.currentRepo ?? null;
    bridge.setContext(theme, projectPath);
    if (projectPath !== null && projectPath !== '') {
      rememberT3ProjectSelection(projectPath);
    }
  });

  const onWindowMessage = (event: MessageEvent): void => {
    bridge.handleMessage({
      data: event.data,
      origin: event.origin,
      source: event.source,
    });
  };

  onMount(() => {
    requestGenerationAtMount = t3RequestGeneration();
    hadPendingAtMount = pendingT3Request() !== null;
    registerT3ChatBridge(bridge);
    window.addEventListener('message', onWindowMessage);
    if (isT3ChatEligible()) {
      void refreshT3GateStatus();
    }
  });

  onCleanup(() => {
    clearReadyTimer();
    frameSeq += 1;
    window.removeEventListener('message', onWindowMessage);
    bridge.detach();
    registerT3ChatBridge(null);
  });

  const view = createMemo(() =>
    resolveT3ChatScreenView({
      statusLoading: t3GateLoading(),
      status: t3GateStatus(),
      statusError: t3GateError(),
      frameStarted: frameUrl() !== null || frameRequestPending(),
      framePhase: framePhase(),
    }),
  );

  const reload = (): void => {
    clearReadyTimer();
    setFramePhase('idle');
    setFrameRequested(false);
    bridge.resetForReload();
    const status = t3GateStatus();
    if (status !== null && canLoadFrame(status.state)) {
      void requestFrame();
      return;
    }
    void refreshT3GateStatus();
  };

  const startOver = (): void => {
    clearReadyTimer();
    frameSeq += 1;
    setFrameUrl(null);
    setFramePhase('idle');
    setFrameRequested(false);
    setFrameRequestPending(false);
    bridge.detach();
    void refreshT3GateStatus();
  };

  return {
    view,
    frameUrl,
    setFrameEl,
    start: () => void requestFrame(),
    retry: () => (frameUrl() === null ? startOver() : reload()),
  };
}
