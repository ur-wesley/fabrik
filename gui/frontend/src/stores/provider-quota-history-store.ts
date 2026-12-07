import { createRoot, createSignal, untrack } from 'solid-js';
import { createStore } from 'solid-js/store';
import { api } from '../lib/api';
import type { CanvasQuotaSnapshot } from '../types/canvas';

/** How far back the popup asks for quota snapshots. */
export const QUOTA_HISTORY_SINCE_HOURS = 168;
/** A cached provider history younger than this is reused without refetching. */
export const QUOTA_HISTORY_TTL_MS = 60_000;

export interface ProviderQuotaHistoryStore {
  /**
   * Snapshots cached for a provider and window length, ascending by time. Empty while
   * unknown. Reactive. `sinceHours` defaults to the popup window.
   */
  readonly snapshotsFor: (
    providerId: string,
    sinceHours?: number,
  ) => readonly CanvasQuotaSnapshot[];
  /**
   * Fetches history for a provider when there is no fresh cache entry. Does not track
   * reactive reads, so it is safe to call inside an effect that depends on generation().
   * `sinceHours` defaults to the popup window.
   */
  readonly ensure: (providerId: string, sinceHours?: number) => void;
  /** Marks every cached provider stale and bumps generation(), so mounted cards refetch. */
  readonly invalidate: () => void;
  /** Bumps on invalidate(). Effects read it to re-run ensure(). */
  readonly generation: () => number;
}

export interface ProviderQuotaHistoryStoreDeps {
  readonly fetchHistory?: (
    providerId: string,
    sinceHours: number,
  ) => Promise<readonly CanvasQuotaSnapshot[]>;
  readonly now?: () => number;
}

interface HistoryEntry {
  snapshots: CanvasQuotaSnapshot[];
  fetchedAt: number;
}

export function createIsolatedProviderQuotaHistoryStore(
  deps?: ProviderQuotaHistoryStoreDeps,
): ProviderQuotaHistoryStore {
  const fetchHistoryFn =
    deps?.fetchHistory ??
    (async (providerId: string, sinceHours: number): Promise<readonly CanvasQuotaSnapshot[]> => {
      const res = await api.canvasQuotaHistory(providerId, sinceHours);
      if (!res.isOk()) {
        throw new Error(res.error.message);
      }
      return res.value;
    });
  const now = deps?.now ?? Date.now;

  // fetchedAt 0 means "stale": it was never fetched or was invalidated.
  // Keyed by provider and window length so the usage pane can cache a longer range
  // without evicting the popup's default window.
  const [entries, setEntries] = createStore<Record<string, HistoryEntry>>({});
  const [generation, setGeneration] = createSignal(0);
  const inflight = new Set<string>();

  const snapshotsFor = (
    providerId: string,
    sinceHours: number = QUOTA_HISTORY_SINCE_HOURS,
  ): readonly CanvasQuotaSnapshot[] => entries[keyFor(providerId, sinceHours)]?.snapshots ?? [];

  const ensure = (providerId: string, sinceHours: number = QUOTA_HISTORY_SINCE_HOURS): void => {
    const key = keyFor(providerId, sinceHours);
    if (inflight.has(key)) {
      return;
    }
    const current = untrack(() => entries[key]);
    if (
      current !== undefined &&
      current.fetchedAt > 0 &&
      now() - current.fetchedAt < QUOTA_HISTORY_TTL_MS
    ) {
      return;
    }
    inflight.add(key);
    void fetchHistoryFn(providerId, sinceHours)
      .then((snapshots) => {
        setEntries(key, { snapshots: [...snapshots], fetchedAt: now() });
      })
      .catch(() => {
        // Keep the previous snapshots; fetchedAt stays stale so the next ensure retries.
      })
      .finally(() => {
        inflight.delete(key);
      });
  };

  const invalidate = (): void => {
    for (const providerId of Object.keys(untrack(() => entries))) {
      setEntries(providerId, 'fetchedAt', 0);
    }
    setGeneration((g) => g + 1);
  };

  return { snapshotsFor, ensure, invalidate, generation };
}

function keyFor(providerId: string, sinceHours: number): string {
  return `${providerId}|${sinceHours}`;
}

let cachedStore: ProviderQuotaHistoryStore | null = null;

export function useProviderQuotaHistoryStore(): ProviderQuotaHistoryStore {
  if (cachedStore === null) {
    cachedStore = createRoot(() => createIsolatedProviderQuotaHistoryStore());
  }
  return cachedStore;
}
