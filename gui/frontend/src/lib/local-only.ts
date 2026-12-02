import { isLocalEnv } from './api/env-runtime';

// Shown as the tooltip of controls that act on the machine running the GUI, not the remote.
export const LOCAL_ONLY_TOOLTIP = 'Only available on this machine';

// Toast shown when files are dropped on the GUI while a remote environment is active.
export const REMOTE_DROP_MESSAGE = 'Drag & drop files works only on this machine';

// Returns the handler while the local environment is active, otherwise undefined so the
// consuming component hides the control.
export function localOnly<F extends (...args: never[]) => unknown>(handler: F): F | undefined {
  return isLocalEnv() ? handler : undefined;
}
