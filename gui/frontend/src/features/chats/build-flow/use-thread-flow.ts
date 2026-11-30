import { createEffect, createSignal, on, onCleanup } from 'solid-js';
import { Events } from '@wailsio/runtime';
import { toast } from 'solid-sonner';
import { api } from '../../../lib/api';
import { CANVAS_EVENT_QUEUE_UPDATED } from '../../../types/canvas';
import type { WorkflowPrefs } from '../../../stores/workflow-prefs';
import {
  EMPTY_THREAD_FLOW,
  parseThreadFlow,
  serializeThreadFlow,
  type GateId,
  type GateVerdict,
  type ThreadFlowPrefs,
} from './flow-gates';

const SAVE_DEBOUNCE_MS = 300;
const VERDICT_DEBOUNCE_MS = 400;

export interface ThreadFlowPrefsStore {
  readonly prefs: () => ThreadFlowPrefs;
  /**
   * True once the current thread's prefs have resolved: loaded, or failed to load. It is false from a
   * session change until then. With no session the prefs are in memory only, so it is true.
   */
  readonly loaded: () => boolean;
  readonly update: (fn: (p: ThreadFlowPrefs) => ThreadFlowPrefs) => void;
  /** Like `update`, but a no-op unless `sessionId` is still the current session. */
  readonly updateFor: (
    sessionId: string | null,
    fn: (p: ThreadFlowPrefs) => ThreadFlowPrefs,
  ) => void;
}

export interface UseThreadFlowPrefsOptions {
  readonly sessionId: () => string | null;
}

function saveFlow(sid: string, value: ThreadFlowPrefs): void {
  void (async () => {
    const res = await api.canvasChatSetFlow(sid, serializeThreadFlow(value));
    if (res.isErr()) {
      toast.error(`Could not save flow: ${res.error.message}`);
    }
  })();
}

/**
 * Per-thread flow prefs, stored with the chat session. Without a session the prefs live in
 * memory only. Edits made while the stored prefs are still loading are replayed on top of them.
 * Must be called inside a reactive owner.
 */
export function useThreadFlowPrefs(opts: UseThreadFlowPrefsOptions): ThreadFlowPrefsStore {
  const [prefs, setPrefs] = createSignal<ThreadFlowPrefs>(EMPTY_THREAD_FLOW);
  // Session whose load has resolved (success or error); reset on every session change.
  const [resolvedFor, setResolvedFor] = createSignal<string | null>(null);

  let seq = 0;
  // Session whose prefs are loaded and may be saved; null when there is no session or no load yet.
  let loadedSession: string | null = null;
  let queued: Array<(p: ThreadFlowPrefs) => ThreadFlowPrefs> = [];
  let dirtySession: string | null = null;
  let saveTimer: ReturnType<typeof setTimeout> | undefined;
  // Reads the latest value without tracking it, for the save path.
  const prefsNow = (): ThreadFlowPrefs => prefs();

  const flush = (): void => {
    if (saveTimer !== undefined) {
      clearTimeout(saveTimer);
      saveTimer = undefined;
    }
    const sid = dirtySession;
    dirtySession = null;
    if (sid !== null) {
      saveFlow(sid, prefsNow());
    }
  };

  const scheduleSave = (sid: string): void => {
    dirtySession = sid;
    if (saveTimer !== undefined) {
      clearTimeout(saveTimer);
    }
    saveTimer = setTimeout(() => {
      saveTimer = undefined;
      flush();
    }, SAVE_DEBOUNCE_MS);
  };

  createEffect(
    on(
      () => opts.sessionId(),
      (sid) => {
        flush();
        const mine = ++seq;
        queued = [];
        loadedSession = null;
        setResolvedFor(null);
        setPrefs(EMPTY_THREAD_FLOW);
        if (sid === null) {
          return;
        }
        void (async () => {
          const res = await api.canvasChatGetFlow(sid);
          if (mine !== seq) {
            return;
          }
          if (!res.isOk()) {
            // Saves stay off for this thread so an empty base never overwrites stored prefs.
            setResolvedFor(sid);
            toast.error(`Could not load flow: ${res.error.message}`);
            return;
          }
          const hadEdits = queued.length > 0;
          const replayed = queued.reduce((p, fn) => fn(p), parseThreadFlow(res.value));
          queued = [];
          setPrefs(replayed);
          loadedSession = sid;
          setResolvedFor(sid);
          if (hadEdits) {
            scheduleSave(sid);
          }
        })();
      },
    ),
  );

  onCleanup(flush);

  // Derived from the live session, so it is false in the same tick as a switch, before the effect above runs.
  const loaded = (): boolean => {
    const sid = opts.sessionId();
    return sid === null || resolvedFor() === sid;
  };

  const update = (fn: (p: ThreadFlowPrefs) => ThreadFlowPrefs): void => {
    setPrefs((prev) => fn(prev));
    const sid = opts.sessionId();
    if (sid === null) {
      return;
    }
    if (loadedSession !== sid) {
      queued = [...queued, fn];
      return;
    }
    scheduleSave(sid);
  };

  const updateFor = (
    sessionId: string | null,
    fn: (p: ThreadFlowPrefs) => ThreadFlowPrefs,
  ): void => {
    if (sessionId !== opts.sessionId()) {
      return;
    }
    update(fn);
  };

  return { prefs, loaded, update, updateFor };
}

export interface UseGateVerdictOptions {
  readonly boardId: () => string | null;
  readonly rootId: () => string | null;
  readonly sessionId: () => string | null;
  readonly gate: () => GateId | null;
  readonly pendingPatchCount: () => number;
  readonly verifySkipped: () => boolean;
  readonly workflow: () => WorkflowPrefs;
}

/**
 * The gate verdict for the given gate, refreshed on input changes and on graph or queue events.
 * Returns null when there is no gate, board or root, or when the verdict is for another gate.
 * Must be called inside a reactive owner.
 */
export function useGateVerdict(opts: UseGateVerdictOptions): () => GateVerdict | null {
  // The verdict is stored with the thread key it was fetched for.
  const [result, setResult] = createSignal<{
    readonly key: string;
    readonly verdict: GateVerdict;
  } | null>(null);

  let seq = 0;
  let timer: ReturnType<typeof setTimeout> | undefined;

  // Board, root and session together identify the thread a verdict belongs to.
  const threadKey = (): string =>
    [opts.boardId() ?? '', opts.rootId() ?? '', opts.sessionId() ?? ''].join('\u0000');

  const load = async (): Promise<void> => {
    const mine = ++seq;
    const key = threadKey();
    const board = opts.boardId();
    const root = opts.rootId();
    const gate = opts.gate();
    if (board === null || root === null || gate === null) {
      setResult(null);
      return;
    }
    const wf = opts.workflow();
    const res = await api.canvasFlowEvaluateGate({
      board_id: board,
      root_id: root,
      gate,
      pending_patches: opts.pendingPatchCount(),
      verify_skipped: opts.verifySkipped(),
      type2_threshold: wf.type2Threshold,
      auto_build_max_tasks: wf.autoBuildMaxTasks,
    });
    // Drop a response superseded by a newer request, or one that belongs to a thread since left.
    if (mine !== seq || key !== threadKey()) {
      return;
    }
    setResult(res.isOk() ? { key, verdict: res.value } : null);
  };

  const refresh = (): void => {
    if (timer !== undefined) {
      clearTimeout(timer);
    }
    timer = setTimeout(() => {
      timer = undefined;
      void load();
    }, VERDICT_DEBOUNCE_MS);
  };

  createEffect(
    on(
      [
        () => opts.boardId(),
        () => opts.rootId(),
        () => opts.gate(),
        () => opts.pendingPatchCount(),
        () => opts.verifySkipped(),
        () => opts.workflow().type2Threshold,
        () => opts.workflow().autoBuildMaxTasks,
      ],
      () => refresh(),
    ),
  );

  // A new thread drops the previous thread's verdict at once, before the refetch lands.
  createEffect(
    on(
      [() => opts.boardId(), () => opts.rootId(), () => opts.sessionId()],
      () => {
        setResult(null);
        refresh();
      },
      { defer: true },
    ),
  );

  const onGraphChanged = (): void => {
    refresh();
  };
  window.addEventListener('fabrik:graph-changed', onGraphChanged);

  const offEvents: Array<() => void> = [];
  try {
    offEvents.push(Events.On(CANVAS_EVENT_QUEUE_UPDATED, () => refresh()));
  } catch {
    /* vite dev */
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

  return () => {
    const stored = result();
    const gate = opts.gate();
    // Never a verdict for another thread, even in the tick before the reset effect runs.
    if (stored === null || gate === null || stored.key !== threadKey()) {
      return null;
    }
    return stored.verdict.gate === gate ? stored.verdict : null;
  };
}
