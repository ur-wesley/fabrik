import type {
  CanvasBoard,
  RepoFileContent,
} from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import { repoPathKey } from '../../lib/repo';
import type { GraphStatus } from '../../types/graph';
import type { Issue } from '../../types/issue';
import type { MemContext, MemStats, Observation } from '../../types/memory';
import type { ProjectOverview, RepoDirListing } from '../../types/workspace';
import type { CanvasOverviewSummary } from './overview-model';

export const OVERVIEW_STALE_MS = 15_000;
const MAX_CACHED_REPOS = 16;

export interface OverviewWorkspaceMeta {
  readonly issues: readonly Issue[];
  readonly readyIds: readonly string[];
  readonly graphStatus: GraphStatus | null;
  readonly memStats: MemStats | null;
  readonly memContext: MemContext | null;
  readonly recentObservations: readonly Observation[];
  readonly boards: readonly CanvasBoard[];
  readonly activeBoardId: string | null;
  readonly canvasSummary: CanvasOverviewSummary;
}

export interface RepoOverviewCacheEntry {
  readonly overview: ProjectOverview | null;
  readonly overviewUpdatedAt: number;
  readonly meta: OverviewWorkspaceMeta | null;
  readonly metaUpdatedAt: number;
  readonly rootDir: RepoDirListing | null;
  readonly readmePath: string | null;
  readonly readmeDoc: RepoFileContent | null;
}

const cache = new Map<string, RepoOverviewCacheEntry>();

function emptyEntry(): RepoOverviewCacheEntry {
  return {
    overview: null,
    overviewUpdatedAt: 0,
    meta: null,
    metaUpdatedAt: 0,
    rootDir: null,
    readmePath: null,
    readmeDoc: null,
  };
}

export function getOverviewCache(repo: string): RepoOverviewCacheEntry | null {
  const key = repoPathKey(repo);
  if (key === '') {
    return null;
  }
  return cache.get(key) ?? null;
}

export function patchOverviewCache(
  repo: string,
  patch: Partial<RepoOverviewCacheEntry>,
): RepoOverviewCacheEntry | null {
  const key = repoPathKey(repo);
  if (key === '') {
    return null;
  }
  const existing = cache.get(key) ?? emptyEntry();
  const next: RepoOverviewCacheEntry = { ...existing, ...patch };
  cache.delete(key);
  cache.set(key, next);
  while (cache.size > MAX_CACHED_REPOS) {
    const oldest = cache.keys().next().value;
    if (oldest === undefined) {
      break;
    }
    cache.delete(oldest);
  }
  return next;
}

export function isOverviewFresh(updatedAt: number, now = Date.now()): boolean {
  return updatedAt > 0 && now - updatedAt < OVERVIEW_STALE_MS;
}

export function invalidateOverviewCache(
  repo?: string,
  scope: 'all' | 'meta' | 'overview' = 'all',
): void {
  if (repo === undefined) {
    if (scope === 'all') {
      cache.clear();
      return;
    }
    for (const [key, entry] of cache.entries()) {
      cache.set(key, {
        ...entry,
        ...(scope === 'overview' ? { overviewUpdatedAt: 0, rootDir: null, readmeDoc: null } : {}),
        ...(scope === 'meta' ? { metaUpdatedAt: 0 } : {}),
      });
    }
    return;
  }
  const key = repoPathKey(repo);
  if (key === '') {
    return;
  }
  if (scope === 'all') {
    cache.delete(key);
    return;
  }
  const existing = cache.get(key);
  if (existing === undefined) {
    return;
  }
  cache.set(key, {
    ...existing,
    ...(scope === 'overview' ? { overviewUpdatedAt: 0, rootDir: null, readmeDoc: null } : {}),
    ...(scope === 'meta' ? { metaUpdatedAt: 0 } : {}),
  });
}

export function clearOverviewCache(): void {
  cache.clear();
}
