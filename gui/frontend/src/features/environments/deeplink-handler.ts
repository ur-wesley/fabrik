import { createSignal } from 'solid-js';
import { toast } from 'solid-sonner';

/** Shown for any fabrik:// link this app does not handle, including a malformed pair link. */
export const UNSUPPORTED_LINK_MESSAGE = 'Unsupported Fabrik link';

/** The Go event that carries a link received while the app is running. */
export const DEEP_LINK_OPEN_EVENT = 'deeplink:open';

/** An identical link inside this window is the same link arriving again (cold start can deliver it twice). */
const DEDUPE_WINDOW_MS = 2000;

/** What the pair form shows before the user clicks Pair. `raw` is the link itself; it is never logged. */
export interface PairPrefill {
  readonly raw: string;
  readonly host: string;
  readonly fingerprintShort: string;
}

export interface DeepLinkParse {
  readonly host: string;
  readonly fingerprint_short: string;
}

export interface DeepLinkDeps {
  /** Validates a fabrik:// link. Rejects for anything that is not a well-formed pair link. */
  readonly parsePairLink: (raw: string) => Promise<DeepLinkParse>;
  /** Shows Settings → Environments. The pair form reads the prefill from the store below. */
  readonly openSettings: () => void;
  /** Clock for the dedupe window. Defaults to Date.now. */
  readonly now?: () => number;
}

const [pendingPrefill, setPendingPrefill] = createSignal<PairPrefill | null>(null);

/** The pair link waiting for the add form to show it. Null when there is none. */
export const pairPrefill = pendingPrefill;

/** Replaces the pending prefill. Null clears it. */
export const setPairPrefill = setPendingPrefill;

/** Takes the pending prefill and clears it, so the form applies a link once. */
export function consumePairPrefill(): PairPrefill | null {
  const current = pendingPrefill();
  setPendingPrefill(null);
  return current;
}

/**
 * Returns the handler for one fabrik:// link. A pair link opens Settings → Environments with the add form
 * prefilled. Nothing pairs here: the user clicks Pair. Anything else shows an unsupported-link toast.
 */
export function createDeepLinkHandler(deps: DeepLinkDeps): (raw: string) => Promise<void> {
  const now = deps.now ?? Date.now;
  let lastRaw = '';
  let lastAt = Number.NEGATIVE_INFINITY;

  return async (raw: string): Promise<void> => {
    const at = now();
    if (raw === lastRaw && at - lastAt < DEDUPE_WINDOW_MS) {
      return;
    }
    lastRaw = raw;
    lastAt = at;

    let parsed: DeepLinkParse;
    try {
      parsed = await deps.parsePairLink(raw);
    } catch {
      toast.error(UNSUPPORTED_LINK_MESSAGE);
      return;
    }
    setPendingPrefill({ raw, host: parsed.host, fingerprintShort: parsed.fingerprint_short });
    deps.openSettings();
  };
}

export interface DeepLinkListenerDeps extends DeepLinkDeps {
  /** Returns the links that arrived before the frontend was listening, and clears them. */
  readonly ready: () => Promise<readonly string[] | null>;
  /** Subscribes to an event and returns the unsubscribe function. */
  readonly on: (name: string, cb: (data: unknown) => void) => () => void;
}

function urlOf(data: unknown): string {
  if (typeof data === 'object' && data !== null && 'url' in data && typeof data.url === 'string') {
    return data.url;
  }
  return '';
}

/**
 * Handles links that arrive while the app runs, and the links queued before this listener started. Call once at
 * startup. The returned function unsubscribes from live events.
 */
export function startDeepLinkListener(deps: DeepLinkListenerDeps): () => void {
  const handle = createDeepLinkHandler(deps);
  const unsubscribe = deps.on(DEEP_LINK_OPEN_EVENT, (data) => {
    const url = urlOf(data);
    if (url !== '') {
      void handle(url);
    }
  });
  deps.ready().then(
    (links) => {
      for (const link of links ?? []) {
        void handle(link);
      }
    },
    () => {
      // The backend is unavailable: there is nothing queued to handle.
    },
  );
  return unsubscribe;
}
