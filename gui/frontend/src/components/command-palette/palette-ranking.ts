import { z } from 'zod';
import { STORAGE_PALETTE_RECENTS_KEY } from '../../core/constants';
import { scopedStorageKey } from '../../context/workspace-persistence';
import {
  loadZodPersistedOrLegacy,
  saveZodPersisted,
  type PersistenceConfig,
} from '../../lib/decision-machine';
import { scoreFuzzy } from '../../lib/fuzzy';

const MAX_RECENTS = 30;
const MRU_BASE_BONUS = 120;

// Resolved per call, not at module load: a remote environment keeps its own recents, so the MRU
// order of one machine never leaks into another.
function paletteRecentsConfig(): PersistenceConfig<'ready', readonly string[]> {
  return {
    storageKey: scopedStorageKey(STORAGE_PALETTE_RECENTS_KEY),
    version: 1,
    statusSchema: z.literal('ready'),
    contextSchema: z.array(z.string().min(1)).max(MAX_RECENTS),
  };
}

export function loadPaletteRecents(): readonly string[] {
  return loadZodPersistedOrLegacy<readonly string[]>({
    config: paletteRecentsConfig(),
    fallback: () => [],
    parseLegacy: (raw) => {
      if (!Array.isArray(raw)) {
        return null;
      }
      return raw
        .filter((entry): entry is string => typeof entry === 'string' && entry !== '')
        .slice(0, MAX_RECENTS);
    },
  });
}

export function recordPaletteRecent(itemKey: string): readonly string[] {
  const clean = itemKey.trim();
  if (clean === '') {
    return loadPaletteRecents();
  }
  const prev = loadPaletteRecents().filter((entry) => entry !== clean);
  const next = [clean, ...prev].slice(0, MAX_RECENTS);
  saveZodPersisted(paletteRecentsConfig(), next);
  return next;
}

export interface RankPaletteOptions<T> {
  readonly getText: (item: T) => string;
  readonly getId: (item: T) => string;
  readonly recents: readonly string[];
  readonly limit?: number;
}

export function rankPaletteItems<T>(
  items: readonly T[],
  query: string,
  opts: RankPaletteOptions<T>,
): readonly T[] {
  const limit = opts.limit ?? 10;
  const recentRank = new Map<string, number>();
  opts.recents.forEach((id, index) => {
    recentRank.set(id, MRU_BASE_BONUS - index * 3);
  });

  const q = query.trim();
  if (q === '') {
    if (recentRank.size === 0) {
      return items.slice(0, limit);
    }
    return items
      .toSorted((a, b) => {
        const ra = recentRank.get(opts.getId(a)) ?? -1;
        const rb = recentRank.get(opts.getId(b)) ?? -1;
        return rb - ra;
      })
      .slice(0, limit);
  }

  const scored: { readonly item: T; readonly score: number }[] = [];
  for (const item of items) {
    const base = scoreFuzzy(q, opts.getText(item));
    if (base === null) {
      continue;
    }
    const bonus = recentRank.get(opts.getId(item)) ?? 0;
    scored.push({ item, score: base + bonus });
  }
  return scored
    .toSorted((a, b) => b.score - a.score)
    .slice(0, limit)
    .map((entry) => entry.item);
}
