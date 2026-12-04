import { preloadScreenModule } from '../app-screen-outlet';
import { fetchChatThreadsCached } from '../features/chats/chats-loader';
import {
  getOverviewCache,
  isOverviewFresh,
  patchOverviewCache,
} from '../features/overview/overview-cache';
import { loadOverviewMeta } from '../features/overview/overview-loaders';
import { useSettingsConfigStore } from '../features/settings/settings-config-store';
import { ensureFlowsLoaded } from '../stores/flow-store';
import type { Screen } from '../types/workspace';
import { api } from './api';
import {
  fetchCanvasACPSessions,
  fetchCanvasBranches,
  fetchCanvasEdges,
  fetchCanvasLayout,
  fetchCanvasOutcomes,
  fetchCanvasThoughts,
  fetchDropItems,
  fetchGraphSnapshot,
  fetchGraphStatus,
  fetchImproveItems,
  fetchIssues,
  fetchMemoryPage,
  fetchQueueJobs,
  fetchReadyIssueIds,
} from './queries';

export interface RoutePrefetchContext {
  readonly repo: string | null;
  readonly boardId: string | null;
  readonly projectId: string | null;
  readonly repoInitialized: boolean;
  readonly memFilterProject: boolean;
}

const PREFETCH_COOLDOWN_MS = 10_000;
const recentPrefetchAt = new Map<string, number>();

function isTestEnvironment(): boolean {
  if (typeof navigator !== 'undefined' && /happy-dom|jsdom/iu.test(navigator.userAgent)) {
    return true;
  }
  return import.meta.env?.MODE === 'test';
}

function prefetchKey(screen: Screen, ctx: RoutePrefetchContext): string {
  return `${screen}|${ctx.repo ?? ''}|${ctx.boardId ?? ''}|${ctx.projectId ?? ''}`;
}

function shouldSkipPrefetch(screen: Screen, ctx: RoutePrefetchContext): boolean {
  const key = prefetchKey(screen, ctx);
  const now = Date.now();
  const prev = recentPrefetchAt.get(key);
  if (prev !== undefined && now - prev < PREFETCH_COOLDOWN_MS) {
    return true;
  }
  recentPrefetchAt.set(key, now);
  return false;
}

function prefetchOverviewData(repo: string): void {
  if (repo === '') {
    return;
  }
  const cached = getOverviewCache(repo);
  if (cached === null || cached.overview === null || !isOverviewFresh(cached.overviewUpdatedAt)) {
    void api.projectOverview(repo).then((res) => {
      if (res.isOk()) {
        patchOverviewCache(repo, { overview: res.value, overviewUpdatedAt: Date.now() });
      }
    });
  }
  if (cached === null || cached.meta === null || !isOverviewFresh(cached.metaUpdatedAt)) {
    void loadOverviewMeta(repo)
      .then((meta) => {
        patchOverviewCache(repo, { meta, metaUpdatedAt: Date.now() });
      })
      .catch(() => undefined);
  }
}

function prefetchScreenData(screen: Screen, ctx: RoutePrefetchContext): void {
  const repo = (ctx.repo ?? '').trim();
  const boardId = (ctx.boardId ?? '').trim();
  const projectId = (ctx.projectId ?? '').trim();

  switch (screen) {
    case 'overview':
      prefetchOverviewData(repo);
      return;
    case 'tasks':
      if (repo !== '' && ctx.repoInitialized) {
        void fetchIssues(repo).catch(() => undefined);
        void fetchReadyIssueIds(repo).catch(() => undefined);
      }
      if (boardId !== '') {
        void fetchQueueJobs(boardId).catch(() => undefined);
        void fetchCanvasThoughts(boardId).catch(() => undefined);
      }
      return;
    case 'next':
      if (repo !== '' && ctx.repoInitialized) {
        void fetchIssues(repo).catch(() => undefined);
        void fetchReadyIssueIds(repo).catch(() => undefined);
      }
      if (boardId !== '') {
        void fetchCanvasOutcomes(boardId).catch(() => undefined);
        void fetchCanvasThoughts(boardId).catch(() => undefined);
        void fetchQueueJobs(boardId).catch(() => undefined);
        void fetchImproveItems(boardId).catch(() => undefined);
      }
      if (projectId !== '') {
        void fetchDropItems(projectId).catch(() => undefined);
      }
      return;
    case 'chats':
      if (projectId !== '' || boardId !== '' || repo !== '') {
        void fetchChatThreadsCached({
          wantProject: projectId,
          wantRepo: repo,
          wantBoard: boardId,
        }).catch(() => undefined);
      }
      return;
    case 'graph':
      if (boardId !== '') {
        void fetchCanvasThoughts(boardId).catch(() => undefined);
        void fetchCanvasEdges(boardId).catch(() => undefined);
        void fetchCanvasLayout(boardId).catch(() => undefined);
        void fetchCanvasBranches(boardId).catch(() => undefined);
        void fetchCanvasACPSessions(boardId).catch(() => undefined);
        void fetchQueueJobs(boardId).catch(() => undefined);
        void fetchCanvasOutcomes(boardId).catch(() => undefined);
      }
      if (repo !== '') {
        void fetchIssues(repo).catch(() => undefined);
      }
      return;
    case 'flows':
      void ensureFlowsLoaded(repo).catch(() => undefined);
      return;
    case 'tracker':
      if (boardId !== '') {
        void fetchQueueJobs(boardId).catch(() => undefined);
      }
      return;
    case 'improve':
      if (boardId !== '') {
        void fetchImproveItems(boardId).catch(() => undefined);
      }
      return;
    case 'lookup':
      if (repo !== '') {
        void fetchGraphStatus(repo)
          .then((status) => {
            if (status.indexed) {
              void fetchGraphSnapshot(repo, false).catch(() => undefined);
            }
          })
          .catch(() => undefined);
      }
      return;
    case 'memory':
      if (repo !== '') {
        const projectScope = ctx.memFilterProject && ctx.repoInitialized ? repo : '';
        void fetchMemoryPage(repo, {
          limit: 40,
          offset: 0,
          project: projectScope,
          kind: '',
        }).catch(() => undefined);
      }
      return;
    case 'settings':
      useSettingsConfigStore().ensureLoaded();
      return;
  }
}

/**
 * Preloads a route's JS module and warms its primary queries into the shared cache.
 */
export function prefetchScreen(screen: Screen, ctx: RoutePrefetchContext): void {
  void preloadScreenModule(screen);
  if (isTestEnvironment()) {
    return;
  }
  if (shouldSkipPrefetch(screen, ctx)) {
    return;
  }
  prefetchScreenData(screen, ctx);
}

const IDLE_PREFETCH_ORDER: readonly Screen[] = [
  'tasks',
  'next',
  'chats',
  'graph',
  'improve',
  'flows',
  'memory',
  'overview',
  'lookup',
  'settings',
];

/**
 * Schedules background data warmup for adjacent routes after initial board sync settles.
 */
export function scheduleIdleRoutePrefetch(
  activeScreen: Screen,
  getCtx: () => RoutePrefetchContext,
): () => void {
  if (isTestEnvironment() || typeof window === 'undefined') {
    return () => undefined;
  }
  let cancelled = false;
  const targets = IDLE_PREFETCH_ORDER.filter((screen) => screen !== activeScreen);
  let idx = 0;
  let timer: number | undefined;
  let idleHandle: number | undefined;

  const win = window as Window & {
    readonly requestIdleCallback?: (cb: () => void, opts?: { readonly timeout: number }) => number;
    readonly cancelIdleCallback?: (handle: number) => void;
  };

  const step = (): void => {
    if (cancelled || idx >= targets.length) {
      return;
    }
    const target = targets[idx];
    idx += 1;
    if (target !== undefined) {
      prefetchScreen(target, getCtx());
    }
    if (!cancelled && idx < targets.length) {
      timer = window.setTimeout(scheduleNext, 40);
    }
  };

  const scheduleNext = (): void => {
    if (cancelled) {
      return;
    }
    if (typeof win.requestIdleCallback === 'function') {
      idleHandle = win.requestIdleCallback(step, { timeout: 250 });
      return;
    }
    timer = window.setTimeout(step, 40);
  };

  timer = window.setTimeout(scheduleNext, 120);

  return () => {
    cancelled = true;
    if (timer !== undefined) {
      window.clearTimeout(timer);
    }
    if (idleHandle !== undefined) {
      win.cancelIdleCallback?.(idleHandle);
    }
  };
}

export function resetRoutePrefetchForTest(): void {
  recentPrefetchAt.clear();
}
