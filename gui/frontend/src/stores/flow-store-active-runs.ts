import { Events } from '@wailsio/runtime';
import { createSignal, untrack } from 'solid-js';
import { api } from '../lib/api';
import { ENV_RESYNC_EVENT } from '../lib/env-events';
import {
  FLOW_EVENT_STEP_LOG,
  FLOW_EVENT_STEP_STREAM,
  FLOW_EVENT_TRIGGER_FIRED,
  FLOW_EVENT_TRIGGER_STATUS,
  FLOW_EVENT_UPDATED,
  type FlowTriggerStatusInfo,
  type WorkflowEventPayload,
  type WorkflowLogChunkPayload,
} from '../types/flow';
import {
  isFlowTriggerStatusPayload,
  isFlowUpdatedPayload,
  isWorkflowEventPayload,
  isWorkflowLogChunkPayload,
} from './flow-store-helpers';
import { normalizeTerminalRepoKey } from './terminal-prefs';

export interface ActiveFlowRunEntry {
  readonly repoKey: string;
  readonly status: string;
}

// Statuses that keep a run counted as active: queued, running, or waiting for a human.
const ACTIVE_STATUSES: ReadonlySet<string> = new Set(['queued', 'running', 'waiting_human']);
const TERMINAL_STATUSES: ReadonlySet<string> = new Set(['passed', 'failed', 'cancelled']);

const [activeRunsById, setActiveRunsById] = createSignal<
  Readonly<Record<string, ActiveFlowRunEntry>>
>({});

// Logical clock over every change this window makes to a run: an add, an update, or a removal. Each run keeps the
// sequence of its last change, so a snapshot can tell whether it is older than what this window already knows.
// The map is capped at TOUCH_CAP, but an entry is evicted only when it is older than the in-flight snapshot's sent
// sequence: a removal touch that an in-flight snapshot could resurrect is never dropped. Map insertion order is the
// touch order, so the oldest entry is always first.
const TOUCH_CAP = 500;
const activeRunRuntime = {
  seq: 0,
  touchedSeq: new Map<string, number>(),
  // Sent sequence of the snapshot read in flight, or null when none is.
  inFlightSentSeq: null as number | null,
};

function touchRun(id: string): void {
  activeRunRuntime.seq += 1;
  activeRunRuntime.touchedSeq.delete(id);
  activeRunRuntime.touchedSeq.set(id, activeRunRuntime.seq);
  // With no read in flight every entry may go; otherwise only entries older than the read's sent sequence.
  const floor = activeRunRuntime.inFlightSentSeq ?? Infinity;
  while (activeRunRuntime.touchedSeq.size > TOUCH_CAP) {
    const [oldestId, oldestSeq] = activeRunRuntime.touchedSeq.entries().next().value ?? [];
    if (oldestId === undefined || oldestSeq === undefined || oldestSeq >= floor) {
      break;
    }
    activeRunRuntime.touchedSeq.delete(oldestId);
  }
}

export function removeActiveRun(runId: string): void {
  const id = runId.trim();
  if (id === '') {
    return;
  }
  touchRun(id);
  setActiveRunsById((prev) => {
    if (!(id in prev)) {
      return prev;
    }
    const next = { ...prev };
    delete next[id];
    return next;
  });
}

export function upsertActiveRun(runId: string, repoPath: string | undefined, status: string): void {
  const id = runId.trim();
  if (id === '') {
    return;
  }
  const cleanStatus = status.trim().toLowerCase();
  if (TERMINAL_STATUSES.has(cleanStatus)) {
    removeActiveRun(id);
    return;
  }
  if (!ACTIVE_STATUSES.has(cleanStatus)) {
    return;
  }
  touchRun(id);
  const nextRepoKey = normalizeTerminalRepoKey(repoPath);
  setActiveRunsById((prev) => {
    const existing = prev[id];
    const repoKey = nextRepoKey !== '' ? nextRepoKey : (existing?.repoKey ?? '');
    if (repoKey === '') {
      return prev;
    }
    if (existing !== undefined && existing.repoKey === repoKey && existing.status === cleanStatus) {
      return prev;
    }
    return { ...prev, [id]: { repoKey, status: cleanStatus } };
  });
}

// The read in flight, and the one follow-up read queued behind it. Reads never overlap: a request made during a
// read shares the queued follow-up, so the last read sees every event that arrived before it started.
let readInFlight: Promise<void> | null = null;
let queuedRead: Promise<void> | null = null;

// Reads the engine's active runs and reconciles this window with them. The returned promise settles after the read
// that carries this request has finished, so a caller that awaits it sees the state the follow-up read produced.
export function hydrateActiveFlowRuns(): Promise<void> {
  if (readInFlight === null) {
    return startActiveFlowRead();
  }
  if (queuedRead === null) {
    queuedRead = readInFlight.catch(() => undefined).then(() => startActiveFlowRead());
  }
  return queuedRead;
}

function startActiveFlowRead(): Promise<void> {
  queuedRead = null;
  const read: Promise<void> = readActiveFlowRuns().finally(() => {
    if (readInFlight === read) {
      readInFlight = null;
    }
  });
  readInFlight = read;
  return read;
}

// A snapshot is a read taken at one point in time. A run this window changed at or after that point (added,
// updated, or removed) is newer than the snapshot's row for it, so the snapshot's view of that run is skipped.
function changedSince(id: string, sentSeq: number): boolean {
  return (activeRunRuntime.touchedSeq.get(id) ?? 0) >= sentSeq;
}

async function readActiveFlowRuns(): Promise<void> {
  activeRunRuntime.seq += 1;
  const sentSeq = activeRunRuntime.seq;
  activeRunRuntime.inFlightSentSeq = sentSeq;
  try {
    const res = await api.canvasListActiveWorkflowRuns();
    if (res.isErr()) {
      // Best effort: a failed read leaves the event-driven state as it is. The next mount, resync or run event
      // reads again, so nothing here needs to retry or surface the error.
      return;
    }
    const live = new Set(res.value.map((r) => r.id));
    for (const id of Object.keys(activeRunsById())) {
      if (live.has(id) || changedSince(id, sentSeq)) {
        continue;
      }
      removeActiveRun(id);
    }
    for (const r of res.value) {
      if (changedSince(r.id, sentSeq)) {
        continue;
      }
      upsertActiveRun(r.id, r.repo_path, r.status);
    }
  } finally {
    activeRunRuntime.inFlightSentSeq = null;
  }
}

export function activeFlowsByRepo(): Readonly<Record<string, number>> {
  const counts: Record<string, number> = {};
  for (const entry of Object.values(activeRunsById())) {
    if (entry.repoKey !== '' && ACTIVE_STATUSES.has(entry.status)) {
      counts[entry.repoKey] = (counts[entry.repoKey] ?? 0) + 1;
    }
  }
  return counts;
}

export function activeFlowCountForRepo(repoPath: string | null | undefined): number {
  const key = normalizeTerminalRepoKey(repoPath);
  if (key === '') {
    return 0;
  }
  return activeFlowsByRepo()[key] ?? 0;
}

let eventSubscriberCount = 0;
let offStepSub: (() => void) | undefined;
let offUpdatedSub: (() => void) | undefined;
let offLogSub: (() => void) | undefined;
let offTrigStatusSub: (() => void) | undefined;
let offTrigFiredSub: (() => void) | undefined;
let offResyncSub: (() => void) | undefined;

// Bumped by every test reset. A release handle created before a reset is stale and must leave the counters alone,
// otherwise a lingering unsubscribe could tear down the next mount.
let subscriptionGeneration = 0;

// Other store modules that hold their own flow subscription register a cleanup here. This keeps a test reset able
// to drop their handles without this module importing them back (flow-store-runs imports this module).
const subscriptionResetHooks: (() => void)[] = [];

export function registerFlowSubscriptionReset(hook: () => void): void {
  subscriptionResetHooks.push(hook);
}

function releaseEventSubscriptions(): void {
  try {
    offStepSub?.();
    offUpdatedSub?.();
    offLogSub?.();
    offTrigStatusSub?.();
    offTrigFiredSub?.();
    offResyncSub?.();
  } catch {
    /* noop */
  }
  offStepSub = undefined;
  offUpdatedSub = undefined;
  offLogSub = undefined;
  offTrigStatusSub = undefined;
  offTrigFiredSub = undefined;
  offResyncSub = undefined;
}

export function resetActiveRunsForTest(): void {
  activeRunRuntime.seq = 0;
  activeRunRuntime.touchedSeq.clear();
  activeRunRuntime.inFlightSentSeq = null;
  readInFlight = null;
  queuedRead = null;
  for (const hook of subscriptionResetHooks) {
    try {
      hook();
    } catch {
      /* test cleanup must not throw */
    }
  }
  subscriptionGeneration += 1;
  eventSubscriberCount = 0;
  releaseEventSubscriptions();
  setActiveRunsById({});
}

function hasActiveRun(runId: string): boolean {
  return untrack(activeRunsById)[runId] !== undefined;
}

// A run this window has no record of and no repo for cannot be placed; the engine's list places it.
function adoptUnplacedRun(runId: string, repoPath: string | undefined): void {
  if (normalizeTerminalRepoKey(repoPath) === '' && !hasActiveRun(runId)) {
    void hydrateActiveFlowRuns();
  }
}

function onResync(): void {
  void hydrateActiveFlowRuns();
}

export function mountRefCountedFlowEvents(handlers: {
  readonly onStep: (ev: WorkflowEventPayload) => void;
  readonly onUpdated: (raw: {
    readonly status?: string;
    readonly id?: string;
    readonly repo_path?: string;
  }) => void;
  readonly onLog?: (chunk: WorkflowLogChunkPayload) => void;
  readonly onTriggerStatus?: (st: FlowTriggerStatusInfo) => void;
  readonly onTriggerFired?: (raw: unknown) => void;
}): () => void {
  const generation = subscriptionGeneration;
  eventSubscriberCount += 1;
  if (eventSubscriberCount === 1) {
    try {
      offStepSub = Events.On(FLOW_EVENT_STEP_STREAM, (payload) => {
        const raw: unknown = payload.data;
        if (!isWorkflowEventPayload(raw) || !raw.node_id) {
          return;
        }
        if (raw.run_id) {
          untrack(() => adoptUnplacedRun(raw.run_id, raw.repo_path));
          upsertActiveRun(
            raw.run_id,
            raw.repo_path,
            raw.status === 'waiting_human' ? 'waiting_human' : 'running',
          );
        }
        handlers.onStep(raw);
      });
      offUpdatedSub = Events.On(FLOW_EVENT_UPDATED, (payload) => {
        const raw: unknown = payload.data;
        if (!isFlowUpdatedPayload(raw)) {
          return;
        }
        if (raw.id && raw.status) {
          upsertActiveRun(raw.id, raw.repo_path, raw.status);
        }
        handlers.onUpdated(raw);
      });
      offLogSub = Events.On(FLOW_EVENT_STEP_LOG, (payload) => {
        const raw: unknown = payload.data;
        if (isWorkflowLogChunkPayload(raw)) {
          handlers.onLog?.(raw);
        }
      });
      offTrigStatusSub = Events.On(FLOW_EVENT_TRIGGER_STATUS, (payload) => {
        const raw: unknown = payload.data;
        if (isFlowTriggerStatusPayload(raw)) {
          handlers.onTriggerStatus?.(raw);
        }
      });
      offTrigFiredSub = Events.On(FLOW_EVENT_TRIGGER_FIRED, (payload) => {
        handlers.onTriggerFired?.(payload.data);
      });
      // A resync means events may have been missed, so the engine's active runs are read again.
      offResyncSub = Events.On(ENV_RESYNC_EVENT, onResync);
    } catch {
      /* vite dev: no Wails event bus */
    }
    // A window that opens mid-run catches up with the runs already in flight.
    void hydrateActiveFlowRuns();
  }
  let released = false;
  return () => {
    if (released) {
      return;
    }
    released = true;
    if (generation !== subscriptionGeneration) {
      return;
    }
    eventSubscriberCount = Math.max(0, eventSubscriberCount - 1);
    if (eventSubscriberCount === 0) {
      releaseEventSubscriptions();
    }
  };
}
