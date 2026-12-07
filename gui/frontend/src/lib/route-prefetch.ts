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
  'settings',
];

const IDLE_STEP_GAP_MS = 120;
const IDLE_MIN_TIME_REMAINING_MS = 8;
const IDLE_TIMEOUT_MS = 2000;
const IDLE_RESUME_SLACK_MS = 50;

let pausedUntil = 0;

interface IdleDeadlineLike {
  readonly didTimeout: boolean;
  readonly timeRemaining: () => number;
}

interface IdleCapableWindow {
  readonly requestIdleCallback?: (
    cb: (deadline: IdleDeadlineLike) => void,
    opts?: { readonly timeout: number },
  ) => number;
  readonly cancelIdleCallback?: (handle: number) => void;
}

/**
 * Defers idle prefetch steps for `ms` so background warmup never contends with a
 * route transition that is still settling.
 */
export function pauseIdlePrefetch(ms = 400): void {
  pausedUntil = Date.now() + ms;
}

/**
 * Schedules background warmup for adjacent routes after initial board sync settles.
 * One route per idle slice, module chunk before its data queries, `lookup` never
 * warmed automatically (Sigma/Graphology warmup belongs to hover or visit).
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

  const win = window as Window & IdleCapableWindow;

  const clearHandles = (): void => {
    if (timer !== undefined) {
      window.clearTimeout(timer);
      timer = undefined;
    }
    if (idleHandle !== undefined) {
      win.cancelIdleCallback?.(idleHandle);
      idleHandle = undefined;
    }
  };

  const step = (target: Screen): void => {
    void preloadScreenModule(target).then(() => {
      if (cancelled) {
        return;
      }
      const ctx = getCtx();
      if (shouldSkipPrefetch(target, ctx)) {
        return;
      }
      prefetchScreenData(target, ctx);
    });
  };

  const runNextStep = (): void => {
    if (cancelled || idx >= targets.length) {
      return;
    }
    const target = targets[idx];
    idx += 1;
    if (target === undefined) {
      return;
    }
    step(target);
    if (idx < targets.length) {
      timer = window.setTimeout(scheduleNext, IDLE_STEP_GAP_MS);
    }
  };

  function runIdleStep(deadline?: IdleDeadlineLike): void {
    idleHandle = undefined;
    if (cancelled) {
      return;
    }
    const remaining = typeof deadline?.timeRemaining === 'function' ? deadline.timeRemaining() : 0;
    if (remaining < IDLE_MIN_TIME_REMAINING_MS) {
      scheduleNext();
      return;
    }
    runNextStep();
  }

  function scheduleNext(): void {
    if (cancelled) {
      return;
    }
    const now = Date.now();
    if (now < pausedUntil) {
      timer = window.setTimeout(scheduleNext, pausedUntil - now + IDLE_RESUME_SLACK_MS);
      return;
    }
    if (typeof win.requestIdleCallback === 'function') {
      idleHandle = win.requestIdleCallback(runIdleStep, { timeout: IDLE_TIMEOUT_MS });
      return;
    }
    timer = window.setTimeout(runNextStep, IDLE_STEP_GAP_MS);
  }

  timer = window.setTimeout(scheduleNext, IDLE_STEP_GAP_MS);

  return () => {
    cancelled = true;
    clearHandles();
  };
}

export function resetRoutePrefetchForTest(): void {
  recentPrefetchAt.clear();
  pausedUntil = 0;
}
