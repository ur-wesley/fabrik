import { createEffect, createMemo, createSignal, on, onCleanup } from 'solid-js';
import { Events } from '@wailsio/runtime';
import { api } from '../../../lib/api';
import {
  CANVAS_EVENT_CHAT_BOARD_CHANGED,
  CANVAS_EVENT_QUEUE_UPDATED,
  type CanvasEdge,
  type CanvasThought,
} from '../../../types/canvas';
import type { CanvasQueueJob } from '../../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import {
  deriveThreadBuildState,
  resolveThreadRootId,
  type ThreadBuildState,
} from './build-flow-model';

const REFRESH_DEBOUNCE_MS = 250;

export interface UseThreadBuildFlowOptions {
  readonly boardId: () => string | null;
  readonly sessionId: () => string | null;
  // Optional override; undefined falls back to loading scope_json via api.canvasGetACPSession.
  readonly scopeJson?: () => string | null | undefined;
  readonly pendingPatchCount: () => number;
}

export interface ThreadBuildFlow {
  readonly state: () => ThreadBuildState;
  readonly thoughts: () => readonly CanvasThought[];
  readonly edges: () => readonly CanvasEdge[];
  readonly loading: () => boolean;
  readonly refresh: () => void;
}

/**
 * Loads a chat thread's canvas data (thoughts, edges, queue jobs, session scope)
 * and derives its build state. Must be called inside a reactive owner.
 */
export function useThreadBuildFlow(opts: UseThreadBuildFlowOptions): ThreadBuildFlow {
  const [thoughts, setThoughts] = createSignal<readonly CanvasThought[]>([]);
  const [edges, setEdges] = createSignal<readonly CanvasEdge[]>([]);
  const [jobs, setJobs] = createSignal<readonly CanvasQueueJob[]>([]);
  const [loadedScope, setLoadedScope] = createSignal<string | null>(null);
  const [loading, setLoading] = createSignal(false);

  let seq = 0;
  let timer: ReturnType<typeof setTimeout> | undefined;
  // Session id seen by the last load; the loaded scope is dropped only when it changes.
  let lastSession: string | null | undefined;

  const load = async (): Promise<void> => {
    const board = opts.boardId();
    const session = opts.sessionId();
    const mine = ++seq;
    const sessionChanged = session !== lastSession;
    lastSession = session;

    if (board === null) {
      setThoughts([]);
      setEdges([]);
      setJobs([]);
      setLoadedScope(null);
      setLoading(false);
      return;
    }

    setLoading(true);
    const override = opts.scopeJson?.();
    const needsScope = override === undefined && session !== null;
    if (override === undefined && sessionChanged) {
      // A switch or clear drops the previous session's scope; plain refreshes keep it until the new one arrives.
      setLoadedScope(null);
    }
    const [thoughtsRes, edgesRes, jobsRes, sessionRes] = await Promise.all([
      api.canvasListThoughts(board),
      api.canvasListEdges(board),
      api.canvasListQueueJobs(board),
      needsScope && session !== null ? api.canvasGetACPSession(session) : null,
    ]);
    if (mine !== seq) {
      return;
    }

    if (thoughtsRes.isOk()) {
      setThoughts(thoughtsRes.value);
    }
    if (edgesRes.isOk()) {
      setEdges(edgesRes.value);
    }
    if (jobsRes.isOk()) {
      setJobs(jobsRes.value);
    }
    if (needsScope) {
      setLoadedScope(sessionRes?.isOk() ? (sessionRes.value.scope_json ?? null) : null);
    }
    setLoading(false);
  };

  const refresh = (): void => {
    if (timer !== undefined) {
      clearTimeout(timer);
    }
    timer = setTimeout(() => {
      timer = undefined;
      void load();
    }, REFRESH_DEBOUNCE_MS);
  };

  createEffect(
    on([() => opts.boardId(), () => opts.sessionId(), () => opts.scopeJson?.()], () => {
      void load();
    }),
  );

  const onGraphChanged = (): void => {
    refresh();
  };
  window.addEventListener('fabrik:graph-changed', onGraphChanged);

  const offEvents: Array<() => void> = [];
  for (const name of [CANVAS_EVENT_QUEUE_UPDATED, CANVAS_EVENT_CHAT_BOARD_CHANGED]) {
    try {
      offEvents.push(Events.On(name, () => refresh()));
    } catch {
      /* vite dev */
    }
  }

  onCleanup(() => {
    window.removeEventListener('fabrik:graph-changed', onGraphChanged);
    for (const off of offEvents) {
      try {
        off();
      } catch {
        /* vite dev */
      }
    }
    if (timer !== undefined) {
      clearTimeout(timer);
      timer = undefined;
    }
  });

  const rootId = createMemo<string | null>(() => {
    const override = opts.scopeJson?.();
    return resolveThreadRootId(override !== undefined ? override : loadedScope());
  });

  const state = createMemo<ThreadBuildState>(() => {
    if (opts.boardId() === null) {
      return deriveThreadBuildState({
        rootId: null,
        thoughts: [],
        edges: [],
        jobs: [],
        pendingPatchCount: 0,
      });
    }
    return deriveThreadBuildState({
      rootId: rootId(),
      thoughts: thoughts(),
      edges: edges(),
      jobs: jobs(),
      pendingPatchCount: opts.pendingPatchCount(),
    });
  });

  return { state, thoughts, edges, loading, refresh };
}
