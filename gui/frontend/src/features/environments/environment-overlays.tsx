import { Events, Window } from '@wailsio/runtime';
import { onCleanup, onMount, type JSX } from 'solid-js';
import { useAppContext } from '../../context/app-context';
import { hasNativeWindow } from '../../lib/api';
import { getActiveEnv } from '../../lib/api/env-runtime';
import { DesktopService, EnvironmentService } from '../../lib/api/services.gen';
import { startOpenChatListener } from '../chats/open-chat-handler';
import { EngineLockNotice } from './engine-lock-notice';
import { startDeepLinkListener } from './deeplink-handler';
import { consumeEnvironmentsPaneRequest } from './env-pending-pane';
import { EnvBlockingPanel } from './env-status-banner';
import { LOCAL_ENV_ID } from './env-status';
import { PairRequestModal } from './pair-request-modal';

/** Closes the window. Outside Wails, or if the call throws or rejects, there is nothing to close. */
export function closeWindowSafely(): void {
  if (!hasNativeWindow()) {
    return;
  }
  try {
    Window.Close().catch(() => {
      // Not running under Wails (browser preview): nothing to close.
    });
  } catch {
    // Synchronous failure from the runtime bridge: nothing more to do.
  }
}

/** App-level environment notices: the blocking panel for a broken remote, and the engine-lock check. */
export function EnvironmentOverlays(): JSX.Element {
  const [, actions] = useAppContext();

  onMount(() => {
    if (consumeEnvironmentsPaneRequest()) {
      actions.openSettings('environments');
    }
    const stopDeepLinks = startDeepLinkListener({
      parsePairLink: (raw) => EnvironmentService.ParsePairLink(raw),
      openSettings: () => actions.openSettings('environments'),
      ready: () => EnvironmentService.DeepLinkReady(),
      on: (name, cb) => Events.On(name, (ev: { data?: unknown }) => cb(ev?.data)),
    });
    const stopOpenChats = startOpenChatListener({
      ready: () => DesktopService.PendingOpenChats(),
      on: (name, cb) => Events.On(name, (ev: { data?: unknown }) => cb(ev?.data)),
      setCurrentRepo: (repo) => actions.setCurrentRepo(repo),
      navigateCanvas: (patch) => actions.navigateCanvas(patch),
      setScreen: (screen) => actions.setScreen(screen),
      getActiveEnv,
      switchToLocalEnv: () => EnvironmentService.SetActive(LOCAL_ENV_ID),
    });
    onCleanup(() => {
      stopDeepLinks();
      stopOpenChats();
    });
  });

  return (
    <>
      <EnvBlockingPanel />
      <EngineLockNotice onQuit={closeWindowSafely} />
      <PairRequestModal />
    </>
  );
}
