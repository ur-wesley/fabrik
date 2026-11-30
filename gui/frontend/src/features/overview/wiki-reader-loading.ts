import type { WikiPageContent } from '../../lib/api/workspace';
import { api } from '../../lib/api';
import { createWikiPageCache } from './wiki-page-cache';

// A load shows the thin progress bar only when it takes longer than this.
export const LOADING_BAR_DELAY_MS = 150;
// Hovering or focusing a nav item prefetches its page after this pause.
export const PREFETCH_DEBOUNCE_MS = 120;

// Pages already read, shared by every reader instance; cleared on repo switch, build end and regeneration.
export const wikiPageCache = createWikiPageCache<WikiPageContent>();

// One shared promise per repo + slug; only successful reads are cached.
export function fetchWikiPage(repo: string, slug: string): Promise<WikiPageContent> {
  return wikiPageCache.load(repo, slug, async () => {
    const res = await api.wikiRead(repo, slug);
    if (res.isErr()) {
      throw res.error;
    }
    return res.value;
  });
}

export interface LoadingBar {
  // Starts tracking one load and returns its end function.
  readonly begin: () => () => void;
  // Forgets every running load (repo switch); their end functions become no-ops.
  readonly reset: () => void;
  readonly dispose: () => void;
}

// Shows the bar only when loads run longer than the delay, so quick loads never flash it.
export function createLoadingBar(
  setVisible: (visible: boolean) => void,
  delayMs: number = LOADING_BAR_DELAY_MS,
): LoadingBar {
  let count = 0;
  let epoch = 0;
  let timer: ReturnType<typeof setTimeout> | undefined;

  const reset = (): void => {
    epoch += 1;
    count = 0;
    clearTimeout(timer);
    setVisible(false);
  };

  const begin = (): (() => void) => {
    const startedIn = epoch;
    count += 1;
    if (count === 1) {
      timer = setTimeout(() => setVisible(true), delayMs);
    }
    let finished = false;
    return () => {
      if (finished || startedIn !== epoch) {
        return;
      }
      finished = true;
      count -= 1;
      if (count === 0) {
        clearTimeout(timer);
        setVisible(false);
      }
    };
  };

  return { begin, reset, dispose: () => clearTimeout(timer) };
}
