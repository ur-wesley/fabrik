import { Events } from '@wailsio/runtime';

/**
 * Runs cb on every env:resync, the signal that events may have been missed (for example after a reconnect).
 * Returns the unsubscribe. Outside the Wails runtime the subscription is a no-op.
 */
export function subscribeEnvResync(cb: () => void): () => void {
  try {
    return Events.On('env:resync', () => {
      cb();
    });
  } catch {
    /* vite dev: no Wails event bus */
    return () => undefined;
  }
}
