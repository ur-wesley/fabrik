import type {
  CanvasBoard,
  RepoFileContent,
} from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import { repoPathKey } from '../../lib/repo';
import type { GraphStatus } from '../../types/graph';
import type { Issue } from '../../types/issue';
import type { MemContext, MemStats, Observation } from '../../types/memory';
import type { ProjectOverview, RepoDirListing } from '../../types/workspace';
import type { OverviewBundle } from './overview-loaders';
import type { CanvasOverviewSummary } from './overview-model';

export const OVERVIEW_STALE_MS = 15_000;
const MAX_CACHED_REPOS = 16;
/** Per-repo cap for cached directory listings and documents so memory stays bounded. */
const MAX_CACHED_REPO_ITEMS = 64;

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
  readonly dirs: Readonly<Record<string, RepoDirListing>>;
  readonly dirsUpdatedAt: Readonly<Record<string, number>>;
  readonly docs: Readonly<Record<string, RepoFileContent>>;
  readonly docsUpdatedAt: Readonly<Record<string, number>>;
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
    dirs: {},
    dirsUpdatedAt: {},
    docs: {},
    docsUpdatedAt: {},
  };
}

/** Insert/refresh an entry, keeping only the most recent `MAX_CACHED_REPO_ITEMS` keys. */
function withBoundedEntry<T>(
  current: Readonly<Record<string, T>>,
  key: string,
  value: T,
): Readonly<Record<string, T>> {
  const keys = Object.keys(current).filter((entryKey) => entryKey !== key);
  keys.push(key);
  const retained = keys.slice(Math.max(0, keys.length - MAX_CACHED_REPO_ITEMS));
  const next: Record<string, T> = {};
  for (const entryKey of retained) {
    if (entryKey === key) {
      next[entryKey] = value;
      continue;
    }
    const existing = current[entryKey];
    if (existing !== undefined) {
      next[entryKey] = existing;
    }
  }
  return next;
}

/** Fields cleared when the overview-derived data is invalidated. */
function clearedOverviewFields(): Partial<RepoOverviewCacheEntry> {
  return {
    overviewUpdatedAt: 0,
    rootDir: null,
    readmeDoc: null,
    dirs: {},
    dirsUpdatedAt: {},
    docs: {},
    docsUpdatedAt: {},
  };
}

/** Write an entry and evict the least-recently-used repo when over the cap. */
function storeEntry(key: string, entry: RepoOverviewCacheEntry): void {
  cache.delete(key);
  cache.set(key, entry);
  while (cache.size > MAX_CACHED_REPOS) {
    const oldest = cache.keys().next().value;
    if (oldest === undefined) {
      break;
    }
    cache.delete(oldest);
  }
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
  storeEntry(key, next);
  return next;
}

export function patchOverviewDirCache(
  repo: string,
  relDir: string,
  listing: RepoDirListing,
  now = Date.now(),
): RepoOverviewCacheEntry | null {
  const key = repoPathKey(repo);
  if (key === '') {
    return null;
  }
  const existing = cache.get(key) ?? emptyEntry();
  const next: RepoOverviewCacheEntry = {
    ...existing,
    dirs: withBoundedEntry(existing.dirs, relDir, listing),
    dirsUpdatedAt: withBoundedEntry(existing.dirsUpdatedAt, relDir, now),
    ...(relDir === '' ? { rootDir: listing } : {}),
  };
  storeEntry(key, next);
  return next;
}

export function patchOverviewDocCache(
  repo: string,
  path: string,
  doc: RepoFileContent,
  isReadme: boolean,
): RepoOverviewCacheEntry | null {
  const key = repoPathKey(repo);
  if (key === '') {
    return null;
  }
  const now = Date.now();
  const existing = cache.get(key) ?? emptyEntry();
  const next: RepoOverviewCacheEntry = {
    ...existing,
    docs: withBoundedEntry(existing.docs, path, doc),
    docsUpdatedAt: withBoundedEntry(existing.docsUpdatedAt, path, now),
    ...(isReadme ? { readmePath: path, readmeDoc: doc } : {}),
  };
  storeEntry(key, next);
  return next;
}

export function isOverviewFresh(updatedAt: number, now = Date.now()): boolean {
  return updatedAt > 0 && now - updatedAt < OVERVIEW_STALE_MS;
}

export function isDirCacheFresh(
  cached: RepoOverviewCacheEntry | null,
  relDir: string,
  now = Date.now(),
): boolean {
  return (
    cached?.dirs[relDir] !== undefined && isOverviewFresh(cached.dirsUpdatedAt[relDir] ?? 0, now)
  );
}

export function isDocCacheFresh(
  cached: RepoOverviewCacheEntry | null,
  mdPath: string,
  now = Date.now(),
): boolean {
  return (
    cached?.docs[mdPath] !== undefined && isOverviewFresh(cached.docsUpdatedAt[mdPath] ?? 0, now)
  );
}

export function isPendingStatus(status: string): boolean {
  return status === 'loading' || status === 'revalidating';
}

export function isRequestInFlight<TInput>(
  status: string,
  input: TInput | null,
  matches: (input: TInput) => boolean,
): boolean {
  return (status === 'loading' || status === 'revalidating') && input !== null && matches(input);
}

export function resolveCachedOverview(
  repo: string,
  data: { readonly repo: string; readonly overview: ProjectOverview | null } | null,
): ProjectOverview | null {
  if (repo === '') {
    return null;
  }
  const key = repoPathKey(repo);
  if (data !== null && repoPathKey(data.repo) === key && data.overview !== null) {
    return data.overview;
  }
  return getOverviewCache(repo)?.overview ?? null;
}

export function resolveCachedMeta(
  repo: string,
  data: { readonly repo: string; readonly meta: OverviewWorkspaceMeta } | null,
): OverviewWorkspaceMeta | null {
  if (repo === '') {
    return null;
  }
  const key = repoPathKey(repo);
  if (data !== null && repoPathKey(data.repo) === key) {
    return data.meta;
  }
  return getOverviewCache(repo)?.meta ?? null;
}

export function buildOverviewBundle(input: {
  readonly repo: string;
  readonly overview: ProjectOverview | null;
  readonly meta: OverviewWorkspaceMeta | null;
  readonly emptySummary: CanvasOverviewSummary;
}): OverviewBundle | null {
  const { repo, overview, meta, emptySummary } = input;
  if (repo === '' || (overview === null && meta === null)) {
    return null;
  }
  return {
    repo,
    overview,
    issues: meta?.issues ?? [],
    readyIds: meta?.readyIds ?? [],
    graphStatus: meta?.graphStatus ?? null,
    memStats: meta?.memStats ?? null,
    memContext: meta?.memContext ?? null,
    recentObservations: meta?.recentObservations ?? [],
    boards: meta?.boards ?? [],
    activeBoardId: meta?.activeBoardId ?? null,
    canvasSummary: meta?.canvasSummary ?? emptySummary,
  };
}

export function resolveDirListing(input: {
  readonly cached: RepoOverviewCacheEntry | null;
  readonly repoKey: string;
  readonly relDir: string;
  readonly data: { readonly repo: string; readonly listing: RepoDirListing } | null;
  readonly loading: boolean;
}): RepoDirListing | null {
  const { cached, repoKey, relDir, data, loading } = input;
  if (data !== null && repoPathKey(data.repo) === repoKey && data.listing.rel_dir === relDir) {
    return data.listing;
  }
  const cachedListing = cached?.dirs[relDir] ?? (relDir === '' ? (cached?.rootDir ?? null) : null);
  if (cachedListing !== null) {
    return cachedListing;
  }
  if (!loading) {
    return null;
  }
  if (data !== null && repoPathKey(data.repo) === repoKey) {
    return data.listing;
  }
  return cached?.rootDir ?? null;
}

export interface MarkdownDocState {
  readonly doc: RepoFileContent | null;
  readonly path: string;
}

export function resolveMarkdownDoc(input: {
  readonly cached: RepoOverviewCacheEntry | null;
  readonly repoKey: string;
  readonly mdPath: string;
  readonly data: {
    readonly repo: string;
    readonly path: string;
    readonly doc: RepoFileContent;
  } | null;
  readonly loading: boolean;
}): MarkdownDocState {
  const { cached, repoKey, mdPath, data, loading } = input;
  if (data !== null && repoPathKey(data.repo) === repoKey && data.path === mdPath) {
    return { doc: data.doc, path: mdPath };
  }
  const cachedDoc = cached?.docs[mdPath];
  if (cachedDoc !== undefined) {
    return { doc: cachedDoc, path: mdPath };
  }
  if (cached !== null && cached.readmePath === mdPath && cached.readmeDoc !== null) {
    return { doc: cached.readmeDoc, path: mdPath };
  }
  if (!loading) {
    return { doc: null, path: '' };
  }
  if (data !== null && repoPathKey(data.repo) === repoKey) {
    return { doc: data.doc, path: data.path };
  }
  if (cached !== null && cached.readmeDoc !== null && cached.readmePath !== null) {
    return { doc: cached.readmeDoc, path: cached.readmePath };
  }
  return { doc: null, path: '' };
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
        ...(scope === 'overview' ? clearedOverviewFields() : {}),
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
    ...(scope === 'overview' ? clearedOverviewFields() : {}),
    ...(scope === 'meta' ? { metaUpdatedAt: 0 } : {}),
  });
}

export function clearOverviewCache(): void {
  cache.clear();
}
