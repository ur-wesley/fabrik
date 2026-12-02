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
import {
  appendActivity,
  applyPageEvent,
  hasCounts,
  nonEmpty,
  stateFromEvent,
  stateFromSnapshot,
} from './wiki-build-state';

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

const RETENTION_MS = 10_000;
const TICK_MS = 1000;
const TERMINAL_STAGES: ReadonlySet<WikiBuildStage> = new Set(['done', 'error', 'cancelled']);

const [builds, setBuilds] = createSignal<ReadonlyMap<string, WikiBuildState>>(new Map());
const [clock, setClock] = createSignal(Date.now());

const runtime = {
  unsubscribe: null as (() => void) | null,
  // Set once per store life: the first useWikiBuild subscribes and restores the engine's running builds.
  started: false,
  ticker: null as ReturnType<typeof setInterval> | null,
  retention: new Map<string, ReturnType<typeof setTimeout>>(),
  listeners: new Set<FinishListener>(),
  // The most recent runs that reached a terminal stage here (bounded), so a stale snapshot cannot resurrect them.
  finishedRuns: new Set<string>(),
  // Repos whose synchronous quick build is in flight. Its own terminal event does not finish it: its call does,
  // so the result is attached to the finished state.
  syncKeys: new Set<string>(),
  // Logical clock: the sequence at which this window first learned each run id. A snapshot request can only
  // report a run as ended if it was known before the request was sent.
  seq: 0,
  runKnownSeq: new Map<string, number>(),
};

const FINISHED_RUN_CAP = 200;

function rememberFinished(runId: string): void {
  if (runId === '') {
    return;
  }
  runtime.finishedRuns.delete(runId);
  runtime.finishedRuns.add(runId);
  while (runtime.finishedRuns.size > FINISHED_RUN_CAP) {
    const oldest = runtime.finishedRuns.values().next().value;
    if (oldest === undefined) {
      break;
    }
    runtime.finishedRuns.delete(oldest);
  }
}

function markRunKnown(runId: string): void {
  if (runId === '') {
    return;
  }
  runtime.seq += 1;
  runtime.runKnownSeq.set(runId, runtime.seq);
}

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

function scheduleRetention(key: string, done: WikiBuildState): void {
  clearRetention(key);
  runtime.retention.set(
    key,
    setTimeout(() => {
      runtime.retention.delete(key);
      if (currentState(key) === done) {
        commit(key, null);
      }
    }, RETENTION_MS),
  );
}

function finish(key: string, state: WikiBuildState): void {
  clearRetention(key);
  rememberFinished(state.runId);
  runtime.runKnownSeq.delete(state.runId);
  const done: WikiBuildState = { ...state, finishedAt: Date.now() };
  commit(key, done);
  scheduleRetention(key, done);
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
    const offProgress = Events.On(
      WIKI_EVENT_BUILD_PROGRESS,
      (payload: { readonly data?: unknown }) => {
        if (isWikiBuildProgressEvent(payload?.data)) {
          handleProgress(payload.data);
        }
      },
    );
    // A resync means events may have been missed, so the engine's running builds are read again.
    const offResync = Events.On('env:resync', () => {
      void hydrateWikiBuilds();
    });
    runtime.unsubscribe = () => {
      offProgress();
      offResync();
    };
  } catch {
    /* vite dev / test: no Wails event bus */
  }
}

// Runs once per store life, when the first consumer mounts: subscribes to progress and restores the builds
// that are already running in the engine, so a window that opens mid-run shows them.
function ensureStarted(): void {
  ensureSubscribed();
  if (!runtime.started) {
    runtime.started = true;
    void hydrateWikiBuilds();
  }
}

// Reconciles this window with the snapshot. A live local run with a run id that the snapshot no longer lists has
// ended: it is cleared quietly, with no finish listeners and no error. A local build that has no run id yet is
// left alone, and so is a run this window learned about after the request was sent.
export async function hydrateWikiBuilds(): Promise<void> {
  runtime.seq += 1;
  const sentSeq = runtime.seq;
  const res = await api.wikiActiveBuilds();
  if (res.isErr()) {
    return;
  }
  const liveRuns = new Set(res.value.map((snap) => snap.run_id));
  for (const [key, s] of builds()) {
    if (!isActive(s) || s.runId === '' || liveRuns.has(s.runId)) {
      continue;
    }
    if ((runtime.runKnownSeq.get(s.runId) ?? Infinity) >= sentSeq) {
      continue;
    }
    rememberFinished(s.runId);
    runtime.runKnownSeq.delete(s.runId);
    clearRetention(key);
    commit(key, null);
  }
  // A repo with a live entry keeps it, so a snapshot run only fills a repo that is idle or was just cleared.
  for (const snap of res.value) {
    const key = repoPathKey(snap.repo_path);
    if (isActive(currentState(key)) || runtime.finishedRuns.has(snap.run_id)) {
      continue;
    }
    clearRetention(key);
    markRunKnown(snap.run_id);
    commit(key, stateFromSnapshot(snap));
  }
}

function handleProgress(ev: WikiBuildProgressEvent): void {
  const key = repoPathKey(ev.repo_path);
  const s = currentState(key);
  if (isActive(s)) {
    // The key already matches the event's repo, so only the run id can reject it here.
    if (!matchesWikiBuild(ev, ev.repo_path, s.runId)) {
      return;
    }
    // A local build waiting for its run id adopts the first event that carries one. An AI build adopts any
    // stage. A deterministic build ignores terminal events, since its own call finishes it.
    if (
      s.runId === '' &&
      (ev.run_id === '' || (s.mode !== 'ai' && TERMINAL_STAGES.has(ev.stage)))
    ) {
      return;
    }
    applyProgress(key, s, ev);
    return;
  }
  // No live build for this repo: the run was started elsewhere (another window or a remote host). Only a
  // run id makes an event attributable, and a terminal event for a run never seen here is ignored.
  if (ev.run_id === '' || TERMINAL_STAGES.has(ev.stage) || runtime.finishedRuns.has(ev.run_id)) {
    return;
  }
  applyProgress(key, stateFromEvent(ev), ev);
}

function applyProgress(key: string, s: WikiBuildState, ev: WikiBuildProgressEvent): void {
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
  if (next.runId !== '' && !runtime.runKnownSeq.has(next.runId)) {
    markRunKnown(next.runId);
  }
  // A local quick build is finished by its own call, which carries the result; its terminal event only updates.
  if (TERMINAL_STAGES.has(ev.stage) && !runtime.syncKeys.has(key)) {
    finish(key, next);
  } else {
    commit(key, next);
  }
}

async function startAI(key: string, repo: string, opts: WikiStartAIOptions): Promise<void> {
  if (isActive(currentState(key))) {
    return;
  }
  ensureStarted();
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
  if (s.runId === '') {
    markRunKnown(res.value);
  }
  commit(key, { ...s, runId: s.runId === '' ? res.value : s.runId });
}

async function startQuick(key: string, repo: string, opts: WikiStartQuickOptions): Promise<void> {
  if (isActive(currentState(key))) {
    return;
  }
  ensureStarted();
  const startedAt = begin(key, {
    mode: 'deterministic',
    stage: 'writing',
    provider: '',
    model: '',
    activity: ['Building deterministic wiki…'],
  });
  runtime.syncKeys.add(key);
  let res: Awaited<ReturnType<typeof api.wikiBuild>>;
  try {
    res = await api.wikiBuild(repo, { mode: 'deterministic', fresh: opts.fresh });
  } finally {
    runtime.syncKeys.delete(key);
  }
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
  ensureStarted();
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
  runtime.started = false;
  runtime.finishedRuns.clear();
  runtime.syncKeys.clear();
  runtime.runKnownSeq.clear();
  runtime.listeners.clear();
  setBuilds(new Map());
}
