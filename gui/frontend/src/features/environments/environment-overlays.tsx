import { Events, Window } from '@wailsio/runtime';
import { onCleanup, onMount, type JSX } from 'solid-js';
import { useAppContext } from '../../context/app-context';
import { EnvironmentService } from '../../lib/api/services.gen';
import { EngineLockNotice } from './engine-lock-notice';
import { startDeepLinkListener } from './deeplink-handler';
import { consumeEnvironmentsPaneRequest } from './env-pending-pane';
import { EnvBlockingPanel } from './env-status-banner';
import { PairRequestModal } from './pair-request-modal';

/** Closes the window. Outside Wails, or if the call throws or rejects, there is nothing to close. */
export function closeWindowSafely(): void {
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
    onCleanup(stopDeepLinks);
  });

  return (
    <>
      <EnvBlockingPanel />
      <EngineLockNotice onQuit={closeWindowSafely} />
      <PairRequestModal />
    </>
  );
}
