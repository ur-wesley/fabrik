import type { ResultAsync } from '@ur-wesley/ts-prelude/result';
import { Events } from '@wailsio/runtime';
import { createSignal, onCleanup, onMount, type Accessor } from 'solid-js';
import { toast } from 'solid-sonner';
import { api } from '../../lib/api';
import { HOME_EVENT_CHANGED, type HomeChangeSet } from '../../types/home';

const RECENT_WINDOW_MS = 10 * 60 * 1000;
// Sets staged outside the in-app chat (Claude Code, Cursor, fabrik home exec)
// emit no event here, so the panel also re-reads on focus and on this interval.
const RELOAD_INTERVAL_MS = 15 * 1000;

export interface HomeChangesState {
  readonly pending: Accessor<readonly HomeChangeSet[]>;
  readonly recent: Accessor<readonly HomeChangeSet[]>;
  readonly apply: (id: string) => Promise<void>;
  readonly discard: (id: string) => Promise<void>;
  readonly undo: (id: string) => Promise<void>;
}

export function isRecentlyApplied(cs: HomeChangeSet, nowMs: number): boolean {
  if (
    (cs.status !== 'applied' && cs.status !== 'partial') ||
    !cs.changes.some((c) => c.status === 'applied' && c.undo != null)
  ) {
    return false;
  }
  const created = Date.parse(cs.created_at);
  return Number.isFinite(created) && nowMs - created <= RECENT_WINDOW_MS;
}

/** One human-readable line per change that failed or carries an error. */
export function failedChangeLines(cs: HomeChangeSet): readonly string[] {
  return cs.changes
    .filter((c) => c.status === 'failed' || (c.error ?? '') !== '')
    .map((c) => (c.error ? `${c.summary}: ${c.error}` : c.summary));
}

/** Splits one unfiltered change-set list into the pending and recent panels. */
export function splitChangeSets(
  all: readonly HomeChangeSet[],
  nowMs: number,
): { readonly pending: readonly HomeChangeSet[]; readonly recent: readonly HomeChangeSet[] } {
  return {
    pending: all.filter((cs) => cs.status === 'pending'),
    recent: all.filter((cs) => isRecentlyApplied(cs, nowMs)),
  };
}

export function useHomeChanges(): HomeChangesState {
  const [pending, setPending] = createSignal<readonly HomeChangeSet[]>([]);
  const [recent, setRecent] = createSignal<readonly HomeChangeSet[]>([]);

  const reload = async (): Promise<void> => {
    const res = await api.homeListChangeSets('');
    if (res.isOk()) {
      const split = splitChangeSets(res.value, Date.now());
      setPending([...split.pending]);
      setRecent([...split.recent]);
    }
  };

  const act = async (
    label: string,
    call: () => ResultAsync<HomeChangeSet, Error>,
  ): Promise<void> => {
    const res = await call();
    if (res.isErr()) {
      toast.error(`${label} failed: ${res.error.message}`);
      // A failed undo can still have saved partial progress; show it.
      await reload();
      return;
    }
    const failures = failedChangeLines(res.value);
    if (failures.length > 0) {
      toast.error(`${label} left ${failures.length} change(s) failed: ${failures.join('; ')}`);
    }
    await reload();
  };

  onMount(() => {
    void reload();
    let offChanged: (() => void) | undefined;
    try {
      offChanged = Events.On(HOME_EVENT_CHANGED, () => {
        void reload();
      });
    } catch {
      /* vite dev */
    }
    const onFocus = (): void => {
      void reload();
    };
    window.addEventListener('focus', onFocus);
    const timer = setInterval(onFocus, RELOAD_INTERVAL_MS);
    onCleanup(() => {
      clearInterval(timer);
      window.removeEventListener('focus', onFocus);
      try {
        offChanged?.();
      } catch {
        /* vite dev */
      }
    });
  });

  return {
    pending,
    recent,
    apply: (id) => act('Apply', () => api.homeApplyChangeSet(id)),
    discard: (id) => act('Discard', () => api.homeDiscardChangeSet(id)),
    undo: (id) => act('Undo', () => api.homeUndoChangeSet(id)),
  };
}
