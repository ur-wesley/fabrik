import type { AgentStreamEvent } from '../../../components/agent-stream/agent-stream-console';

export interface PendingPatch {
  readonly eventId: string;
  readonly rawPatchJSON: string;
}

const APPLIED_KEY_PREFIX = 'fabrik.chat.appliedPatches.';
const CREATED_ROOT_PREFIX = 'ct-';
const CONTENT_KEY_PREFIX = 'pc:';

/**
 * Stable identity of a patch payload: FNV-1a (32-bit) over the trimmed JSON, in hex.
 * Event ids change between live streaming and history reload; this key does not.
 */
export function patchContentKey(rawPatchJSON: string): string {
  const text = rawPatchJSON.trim();
  let hash = 0x811c9dc5;
  for (let i = 0; i < text.length; i += 1) {
    hash ^= text.charCodeAt(i);
    hash = Math.imul(hash, 0x01000193);
  }
  return `${CONTENT_KEY_PREFIX}${(hash >>> 0).toString(16)}`;
}

/** The keys recorded when a patch is applied: its event id and its content key. */
export function appliedKeysForPatch(eventId: string, rawPatchJSON: string): readonly string[] {
  return [eventId, patchContentKey(rawPatchJSON)];
}

/** A patch is applied when its event id or its content key is in the applied set. */
export function isPatchApplied(
  event: { readonly id: string; readonly rawPatchJSON?: string },
  applied: ReadonlySet<string>,
): boolean {
  if (applied.has(event.id)) {
    return true;
  }
  const raw = event.rawPatchJSON ?? '';
  return raw.trim() !== '' && applied.has(patchContentKey(raw));
}

/** Ids of the patch events (in this list) that count as applied. Used to mark patch cards. */
export function appliedEventIds(
  events: readonly AgentStreamEvent[],
  applied: ReadonlySet<string>,
): ReadonlySet<string> {
  const out = new Set<string>();
  for (const event of events) {
    if (event.kind === 'patch' && isPatchApplied(event, applied)) {
      out.add(event.id);
    }
  }
  return out;
}

/**
 * Patch events in stream order that carry a payload and have not been applied yet.
 * Each event id appears at most once.
 */
export function collectPendingPatches(
  events: readonly AgentStreamEvent[],
  applied: ReadonlySet<string>,
): readonly PendingPatch[] {
  const seen = new Set<string>();
  const out: PendingPatch[] = [];
  for (const event of events) {
    if (event.kind !== 'patch') {
      continue;
    }
    const raw = event.rawPatchJSON ?? '';
    if (raw.trim() === '') {
      continue;
    }
    if (seen.has(event.id)) {
      continue;
    }
    seen.add(event.id);
    if (isPatchApplied(event, applied)) {
      continue;
    }
    out.push({ eventId: event.id, rawPatchJSON: raw });
  }
  return out;
}

function isTurnBoundary(event: AgentStreamEvent): boolean {
  return event.role === 'user' || event.label === 'You';
}

/**
 * Unapplied patches of the most recent turn that contains a patch event. A turn runs from the
 * previous user message to the next one, as in collectTurnSuggestedActions. Older turns'
 * proposals are ignored, so a stale, never-applied proposal cannot hold the stage.
 */
export function collectLatestPendingPatches(
  events: readonly AgentStreamEvent[],
  applied: ReadonlySet<string>,
): readonly PendingPatch[] {
  let lastPatch = -1;
  for (let i = events.length - 1; i >= 0; i -= 1) {
    if (events[i]?.kind === 'patch') {
      lastPatch = i;
      break;
    }
  }
  if (lastPatch === -1) {
    return [];
  }
  let start = 0;
  for (let i = lastPatch - 1; i >= 0; i -= 1) {
    const prev = events[i];
    if (prev !== undefined && isTurnBoundary(prev)) {
      start = i + 1;
      break;
    }
  }
  let end = events.length;
  for (let i = lastPatch + 1; i < events.length; i += 1) {
    const next = events[i];
    if (next !== undefined && isTurnBoundary(next)) {
      end = i;
      break;
    }
  }
  return collectPendingPatches(events.slice(start, end), applied);
}

function appliedKey(sessionId: string): string {
  return `${APPLIED_KEY_PREFIX}${sessionId}`;
}

/** Reads the applied patch event ids remembered for a thread. Any failure yields an empty set. */
export function loadAppliedPatchIds(sessionId: string): ReadonlySet<string> {
  try {
    const raw = globalThis.localStorage.getItem(appliedKey(sessionId));
    if (raw === null) {
      return new Set<string>();
    }
    const parsed: unknown = JSON.parse(raw);
    if (!Array.isArray(parsed)) {
      return new Set<string>();
    }
    return new Set(parsed.filter((entry): entry is string => typeof entry === 'string'));
  } catch {
    return new Set<string>();
  }
}

/** Persists the applied patch event ids for a thread. Storage errors are ignored. */
export function saveAppliedPatchIds(sessionId: string, ids: ReadonlySet<string>): void {
  try {
    globalThis.localStorage.setItem(appliedKey(sessionId), JSON.stringify([...ids]));
  } catch {
    /* storage unavailable or full */
  }
}

/**
 * Records an applied patch under the given session, keeping that session's other ids. Both the
 * event id and the content key are stored.
 */
export function addAppliedPatchId(sessionId: string, eventId: string, rawPatchJSON: string): void {
  const next = new Set(loadAppliedPatchIds(sessionId));
  for (const key of appliedKeysForPatch(eventId, rawPatchJSON)) {
    next.add(key);
  }
  saveAppliedPatchIds(sessionId, next);
}

// Kinds that make a good thread root, most preferred first.
const PLAN_ROOT_KINDS: readonly string[] = ['feature', 'spec', 'root', 'idea', 'decision'];

/**
 * The created thought to anchor the thread to: the first created id of the most preferred kind
 * (feature, then spec, root, idea, decision). Falls back to the first created root candidate.
 */
export function pickPlanRoot(
  createdIds: readonly string[],
  thoughts: readonly { readonly id: string; readonly kind: string }[],
): string | null {
  const kindById = new Map(thoughts.map((thought) => [thought.id, thought.kind]));
  const created = createdIds.map((id) => id.trim()).filter((id) => id !== '');
  for (const kind of PLAN_ROOT_KINDS) {
    const match = created.find((id) => kindById.get(id) === kind);
    if (match !== undefined) {
      return match;
    }
  }
  return firstCreatedRootCandidate(created);
}

/** The first created id that is a canvas thought root (`ct-` prefix), or null. */
export function firstCreatedRootCandidate(createdIds: readonly string[]): string | null {
  for (const id of createdIds) {
    const trimmed = id.trim();
    if (trimmed.startsWith(CREATED_ROOT_PREFIX)) {
      return trimmed;
    }
  }
  return null;
}
