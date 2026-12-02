/**
 * One-shot request to open Settings → Environments on the next start. Forget & re-pair reloads the
 * window, so the request has to survive the reload in sessionStorage. Storage can be unavailable,
 * so every access is guarded.
 */
export const ENVIRONMENTS_PANE_FLAG_KEY = 'fabrik.env.openPane.v1';

const ENVIRONMENTS_PANE = 'environments';

export function requestEnvironmentsPaneOnStart(): void {
  try {
    window.sessionStorage.setItem(ENVIRONMENTS_PANE_FLAG_KEY, ENVIRONMENTS_PANE);
  } catch {
    // Storage unavailable: the user lands on the default pane after the reload.
  }
}

/** Returns true once when a start was requested for the environments pane, and clears the flag. */
export function consumeEnvironmentsPaneRequest(): boolean {
  try {
    const raw = window.sessionStorage.getItem(ENVIRONMENTS_PANE_FLAG_KEY);
    if (raw === null) {
      return false;
    }
    window.sessionStorage.removeItem(ENVIRONMENTS_PANE_FLAG_KEY);
    return raw === ENVIRONMENTS_PANE;
  } catch {
    return false;
  }
}
