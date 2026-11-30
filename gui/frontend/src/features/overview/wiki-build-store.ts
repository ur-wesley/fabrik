import { Events } from '@wailsio/runtime';
import { createSignal } from 'solid-js';
import { api } from '../../lib/api';
import {
  isWikiBuildProgressEvent,
  matchesWikiBuild,
  WIKI_EVENT_BUILD_PROGRESS,
  type WikiBuildProgressEvent,
  type WikiBuildResult,
  type WikiBuildStage,
  type WikiPageStatus,
} from '../../lib/api/wiki';
import { repoPathKey } from '../../lib/repo';

export type { WikiPageStatus } from '../../lib/api/wiki';

export interface WikiBuildPageState {
  readonly slug: string;
  readonly title: string;
  readonly status: WikiPageStatus;
  readonly error?: string;
  // Planner parent of the page, used to draw the numbered page tree. Empty or absent for top-level pages.
  readonly parentSlug?: string;
}

export interface WikiBuildState {
  readonly runId: string;
  readonly mode: 'ai' | 'deterministic';
  readonly stage: WikiBuildStage;
  readonly provider: string;
  readonly model: string;
  readonly startedAt: number; // Date.now() at start
  readonly finishedAt: number; // Date.now() when terminal; 0 while running
  readonly pages: readonly WikiBuildPageState[];
  readonly activity: readonly string[]; // newest last, capped at ACTIVITY_CAP
  readonly currentSlug: string;
  readonly currentTitle: string;
  readonly totalPages: number;
  readonly completedPages: number;
  readonly error: string;
  readonly warnings: readonly string[];
  readonly result?: WikiBuildResult; // set by a finished deterministic build
  readonly counts: WikiBuildCounts | null; // set by the AI done event, for the summary line
}

export interface WikiBuildCounts {
  readonly written: number;
  readonly cached: number;
  readonly failed: number;
  readonly updated: number;
  readonly reanchored: number;
  readonly kept: number;
}

export interface WikiStartAIOptions {
  readonly provider: string;
  readonly model: string;
  readonly fresh: boolean;
  readonly replan?: boolean;
}

export interface WikiStartQuickOptions {
  readonly fresh: boolean;
}

export interface UseWikiBuild {
  readonly state: () => WikiBuildState | null;
  readonly active: () => boolean;
  readonly elapsedMs: () => number;
  readonly startAI: (opts: WikiStartAIOptions) => Promise<void>;
  readonly startQuick: (opts: WikiStartQuickOptions) => Promise<void>;
  readonly cancel: () => Promise<void>;
  readonly onFinished: (cb: (s: WikiBuildState) => void) => () => void;
}

type FinishListener = (key: string, state: WikiBuildState) => void;

const ACTIVITY_CAP = 50;
const RETENTION_MS = 10_000;
const TICK_MS = 1000;
const TERMINAL_STAGES: ReadonlySet<WikiBuildStage> = new Set(['done', 'error', 'cancelled']);

const [builds, setBuilds] = createSignal<ReadonlyMap<string, WikiBuildState>>(new Map());
const [clock, setClock] = createSignal(Date.now());

const runtime = {
  unsubscribe: null as (() => void) | null,
  ticker: null as ReturnType<typeof setInterval> | null,
  retention: new Map<string, ReturnType<typeof setTimeout>>(),
  listeners: new Set<FinishListener>(),
};

function currentState(key: string): WikiBuildState | null {
  return builds().get(key) ?? null;
}

function isActive(s: WikiBuildState | null): s is WikiBuildState {
  return s !== null && s.finishedAt === 0;
}

function syncTicker(map: ReadonlyMap<string, WikiBuildState>): void {
  const anyActive = [...map.values()].some((s) => !TERMINAL_STAGES.has(s.stage));
  if (anyActive && runtime.ticker === null) {
    setClock(Date.now());
    runtime.ticker = setInterval(() => setClock(Date.now()), TICK_MS);
  } else if (!anyActive && runtime.ticker !== null) {
    clearInterval(runtime.ticker);
    runtime.ticker = null;
  }
}

function commit(key: string, next: WikiBuildState | null): void {
  const map = new Map(builds());
  if (next === null) {
    map.delete(key);
  } else {
    map.set(key, next);
  }
  setBuilds(map);
  syncTicker(map);
}

function clearRetention(key: string): void {
  const timer = runtime.retention.get(key);
  if (timer !== undefined) {
    clearTimeout(timer);
    runtime.retention.delete(key);
  }
}

function finish(key: string, state: WikiBuildState): void {
  clearRetention(key);
  const done: WikiBuildState = { ...state, finishedAt: Date.now() };
  commit(key, done);
  runtime.retention.set(
    key,
    setTimeout(() => {
      runtime.retention.delete(key);
      if (currentState(key) === done) {
        commit(key, null);
      }
    }, RETENTION_MS),
  );
  for (const listener of runtime.listeners) {
    listener(key, done);
  }
}

function begin(
  key: string,
  init: Pick<WikiBuildState, 'mode' | 'stage' | 'provider' | 'model' | 'activity'>,
): number {
  clearRetention(key);
  const startedAt = Date.now();
  commit(key, {
    runId: '',
    finishedAt: 0,
    pages: [],
    currentSlug: '',
    currentTitle: '',
    totalPages: 0,
    completedPages: 0,
    error: '',
    warnings: [],
    counts: null,
    startedAt,
    ...init,
  });
  return startedAt;
}

function ensureSubscribed(): void {
  if (runtime.unsubscribe !== null) {
    return;
  }
  try {
    runtime.unsubscribe = Events.On(
      WIKI_EVENT_BUILD_PROGRESS,
      (payload: { readonly data?: unknown }) => {
        if (isWikiBuildProgressEvent(payload?.data)) {
          handleProgress(payload.data);
        }
      },
    );
  } catch {
    /* vite dev / test: no Wails event bus */
  }
}

function nonEmpty(value: string | undefined): value is string {
  return value !== undefined && value !== '';
}

function appendActivity(list: readonly string[], line: string | undefined): readonly string[] {
  if (!nonEmpty(line) || list[list.length - 1] === line) {
    return list;
  }
  return [...list, line].slice(-ACTIVITY_CAP);
}

function applyPageEvent(
  pages: readonly WikiBuildPageState[],
  ev: WikiBuildProgressEvent,
): readonly WikiBuildPageState[] {
  if (ev.stage === 'outline') {
    return (ev.pages ?? []).map((p) => ({
      slug: p.slug,
      title: p.title,
      status: 'queued',
      ...(nonEmpty(p.parent_slug) ? { parentSlug: p.parent_slug } : {}),
    }));
  }
  if (!nonEmpty(ev.current_slug) || ev.page_status === undefined) {
    return pages;
  }
  const slug = ev.current_slug;
  const status = ev.page_status;
  // A failed AI page carries its reason in the warning; the error field is the fallback.
  const reason = [ev.warning, ev.error].find(nonEmpty);
  const error = status === 'failed' ? reason : undefined;
  if (!pages.some((p) => p.slug === slug)) {
    return [...pages, { slug, title: ev.current_title ?? slug, status, error }];
  }
  return pages.map((p) => (p.slug === slug ? { ...p, status, error } : p));
}

// Go omits zero counters, so any one present marks a done event that carries the summary.
function hasCounts(ev: WikiBuildProgressEvent): boolean {
  return [
    ev.pages_written,
    ev.pages_cached,
    ev.pages_failed,
    ev.pages_updated,
    ev.pages_reanchored,
    ev.pages_kept,
  ].some((n) => n !== undefined);
}

function handleProgress(ev: WikiBuildProgressEvent): void {
  const key = repoPathKey(ev.repo_path);
  const s = currentState(key);
  // The key already matches the event's repo, so only the run id can reject it here.
  if (!isActive(s) || !matchesWikiBuild(ev, ev.repo_path, s.runId)) {
    return;
  }
  // Only an AI build waits for a run id; a deterministic build never adopts a foreign run.
  if (s.runId === '' && s.mode !== 'ai') {
    return;
  }
  const next: WikiBuildState = {
    ...s,
    runId: s.runId === '' ? ev.run_id : s.runId,
    stage: ev.stage,
    provider: nonEmpty(ev.provider) ? ev.provider : s.provider,
    model: nonEmpty(ev.model) ? ev.model : s.model,
    totalPages: ev.total_pages,
    completedPages: ev.completed_pages,
    currentSlug: nonEmpty(ev.current_slug) ? ev.current_slug : s.currentSlug,
    currentTitle: nonEmpty(ev.current_title) ? ev.current_title : s.currentTitle,
    activity: appendActivity(s.activity, ev.activity),
    pages: applyPageEvent(s.pages, ev),
    error: nonEmpty(ev.error) ? ev.error : s.error,
    warnings: nonEmpty(ev.warning) ? [...s.warnings, ev.warning] : s.warnings,
    counts: hasCounts(ev)
      ? {
          written: ev.pages_written ?? 0,
          cached: ev.pages_cached ?? 0,
          failed: ev.pages_failed ?? 0,
          updated: ev.pages_updated ?? 0,
          reanchored: ev.pages_reanchored ?? 0,
          kept: ev.pages_kept ?? 0,
        }
      : s.counts,
  };
  if (TERMINAL_STAGES.has(ev.stage)) {
    finish(key, next);
  } else {
    commit(key, next);
  }
}

async function startAI(key: string, repo: string, opts: WikiStartAIOptions): Promise<void> {
  if (isActive(currentState(key))) {
    return;
  }
  ensureSubscribed();
  const startedAt = begin(key, {
    mode: 'ai',
    stage: 'graph',
    provider: opts.provider,
    model: opts.model,
    activity: ['Starting wiki build…'],
  });
  const res = await api.wikiStartBuild(repo, {
    provider: opts.provider,
    model: opts.model,
    mode: 'ai',
    fresh: opts.fresh,
    ...(opts.replan === true ? { replan: true } : {}),
  });
  const s = currentState(key);
  if (!isActive(s) || s.startedAt !== startedAt) {
    return;
  }
  if (res.isErr()) {
    finish(key, { ...s, stage: 'error', error: res.error.message });
    return;
  }
  commit(key, { ...s, runId: s.runId === '' ? res.value : s.runId });
}

async function startQuick(key: string, repo: string, opts: WikiStartQuickOptions): Promise<void> {
  if (isActive(currentState(key))) {
    return;
  }
  ensureSubscribed();
  const startedAt = begin(key, {
    mode: 'deterministic',
    stage: 'writing',
    provider: '',
    model: '',
    activity: ['Building deterministic wiki…'],
  });
  const res = await api.wikiBuild(repo, { mode: 'deterministic', fresh: opts.fresh });
  const s = currentState(key);
  if (!isActive(s) || s.startedAt !== startedAt) {
    return;
  }
  if (res.isErr()) {
    finish(key, { ...s, stage: 'error', error: res.error.message });
    return;
  }
  finish(key, {
    ...s,
    stage: 'done',
    totalPages: res.value.pages_total,
    completedPages: res.value.pages_total,
    result: res.value,
  });
}

async function cancelBuild(key: string): Promise<void> {
  const s = currentState(key);
  if (!isActive(s) || s.runId === '') {
    return;
  }
  const res = await api.wikiCancelBuild(s.runId);
  if (res.isErr()) {
    throw res.error;
  }
}

// Module-level build state keyed by repoPathKey. Survives component unmounts; components
// read it and register finish callbacks (returning an unsubscribe) instead of owning it.
export function useWikiBuild(repo: () => string): UseWikiBuild {
  const key = (): string => repoPathKey(repo());
  return {
    state: () => currentState(key()),
    active: () => isActive(currentState(key())),
    elapsedMs: () => {
      const s = currentState(key());
      if (s === null) {
        return 0;
      }
      // Reading the ticker signal keeps callers reactive; the value itself is wall-clock.
      clock();
      const end = s.finishedAt > 0 ? s.finishedAt : Date.now();
      return Math.max(0, end - s.startedAt);
    },
    startAI: (opts) => startAI(key(), repo(), opts),
    startQuick: (opts) => startQuick(key(), repo(), opts),
    cancel: () => cancelBuild(key()),
    onFinished: (cb) => {
      const listener: FinishListener = (finishedKey, state) => {
        if (finishedKey === key()) {
          cb(state);
        }
      };
      runtime.listeners.add(listener);
      return () => {
        runtime.listeners.delete(listener);
      };
    },
  };
}

// Clears all store state, timers and the progress subscription between tests.
export function resetWikiBuildStoreForTest(): void {
  for (const timer of runtime.retention.values()) {
    clearTimeout(timer);
  }
  runtime.retention.clear();
  if (runtime.ticker !== null) {
    clearInterval(runtime.ticker);
    runtime.ticker = null;
  }
  runtime.unsubscribe?.();
  runtime.unsubscribe = null;
  runtime.listeners.clear();
  setBuilds(new Map());
}
