import { createEffect, untrack } from 'solid-js';
import { toast } from 'solid-sonner';
import type { AgentStreamEvent } from '../../../components/agent-stream/agent-stream-console';
import { api } from '../../../lib/api';
import { extractCreatedEntities } from '../../../lib/entity-links/created';
import { anchorThread, parseMetaObject } from './anchor-thread';

/** Card kinds that can root a plan, in preference order. */
const ROOT_KINDS = ['feature', 'spec', 'root', 'idea', 'decision', 'task'] as const;

export interface AnchorCandidateThought {
  readonly id: string;
  readonly kind: string;
  readonly meta_json: string;
  readonly created_at: string;
  readonly archived_at?: string;
}

export interface PickAutoAnchorInput {
  readonly sessionId: string;
  /** Thought ids the thread's tool calls reported as created (canvas_patch output, patch events). */
  readonly createdIds: readonly string[];
  readonly thoughts: readonly AnchorCandidateThought[];
  /** The session's created_at; cards created after it are the fallback when tool output had no ids. */
  readonly sessionCreatedAt: string | null;
  /** Whether this thread called a canvas write tool; the time-based fallback needs it. */
  readonly wroteCanvas: boolean;
  /** Ignore candidates created before this time (set after Ship & archive so stale cards stay out). */
  readonly since?: string | null;
}

function timeOf(value: string): number {
  const t = Date.parse(value);
  return Number.isNaN(t) ? 0 : t;
}

function ownedByOtherSession(thought: AnchorCandidateThought, sessionId: string): boolean {
  const origin = parseMetaObject(thought.meta_json)['origin_session_id'];
  return typeof origin === 'string' && origin !== '' && origin !== sessionId;
}

/**
 * The card this thread's plan should anchor to, or null.
 * Agents that write the board directly (MCP `canvas_patch`) never go through Accept plan,
 * so the thread is anchored to the root-kind card it created. Prefer ids the thread's tool
 * calls reported; otherwise fall back to root-kind cards created on the board since the
 * session started. Cards another thread already owns, and archived cards, are skipped.
 */
export function pickAutoAnchorRoot(input: PickAutoAnchorInput): string | null {
  const sinceTime = input.since ? timeOf(input.since) : null;
  const usable = input.thoughts.filter(
    (t) =>
      (t.archived_at ?? '') === '' &&
      !ownedByOtherSession(t, input.sessionId) &&
      (sinceTime === null || timeOf(t.created_at) >= sinceTime),
  );
  const byId = new Map(usable.map((t) => [t.id, t]));
  const created = input.createdIds
    .map((id) => byId.get(id.trim()))
    .filter((t): t is AnchorCandidateThought => t !== undefined);
  let pool = created;
  if (
    pool.length === 0 &&
    input.wroteCanvas &&
    input.sessionCreatedAt !== null &&
    input.sessionCreatedAt !== ''
  ) {
    const sessionStart = timeOf(input.sessionCreatedAt);
    const since = sinceTime === null ? sessionStart : Math.max(sessionStart, sinceTime);
    pool = usable
      .filter((t) => timeOf(t.created_at) >= since)
      .toSorted((a, b) => timeOf(a.created_at) - timeOf(b.created_at));
  }
  for (const kind of ROOT_KINDS) {
    const match = pool.find((t) => t.kind === kind);
    if (match !== undefined) {
      return match.id;
    }
  }
  return null;
}

const CANVAS_WRITE_TOOLS = [
  'canvas_patch',
  'canvas_think',
  'canvas_promote',
  'canvas_queue',
] as const;

/** True when an event carries a direct board-mutation marker. */
function eventIsBoardDirty(event: AgentStreamEvent): boolean {
  return event.kind === 'board_dirty' || event.board_dirty === true;
}

/** True when `body` mentions any canvas write tool (OpenCode Code Mode wrappers hide it there). */
function bodyMentionsCanvasWrite(body: string): boolean {
  const hay = body.toLowerCase();
  return CANVAS_WRITE_TOOLS.some((tool) => hay.includes(tool));
}

/** True when the thread's tool calls include a canvas write (any provider's naming). */
export function threadWroteCanvas(events: readonly AgentStreamEvent[]): boolean {
  return events.some((event) => {
    if (eventIsBoardDirty(event)) {
      return true;
    }
    if (event.kind !== 'tool_start' && event.kind !== 'tool_end') {
      return false;
    }
    const name = `${event.tool ?? ''} ${event.label ?? ''}`.toLowerCase();
    if (CANVAS_WRITE_TOOLS.some((tool) => name.includes(tool))) {
      return true;
    }
    // OpenCode Code Mode: one `execute` tool runs the real canvas call inside its body.
    return name.includes('execute') && bodyMentionsCanvasWrite(event.body);
  });
}

/** Write tools only: a read such as `canvas_state` lists the whole board and must not count as creation. */
function isCanvasWriteEvent(event: AgentStreamEvent): boolean {
  if (eventIsBoardDirty(event)) {
    return true;
  }
  if (event.kind !== 'tool_end' && event.kind !== 'patch') {
    return false;
  }
  const name = (event.tool ?? '')
    .trim()
    .toLowerCase()
    .replace(/^mcp__fabrik__/u, '')
    .replace(/^fabrik_/u, '')
    .replace(/^tools\.fabrik\./u, '');
  if (CANVAS_WRITE_TOOLS.some((tool) => name.includes(tool))) {
    return true;
  }
  return name.includes('execute') && bodyMentionsCanvasWrite(event.body);
}

/** Ids of the cards a canvas_patch result reports as applied (`{"applied":[{"id":...}]}`). */
function appliedIdsFromBody(body: string): readonly string[] {
  try {
    const parsed: unknown = JSON.parse(body.trim());
    if (typeof parsed !== 'object' || parsed === null) {
      return [];
    }
    const applied: unknown = Reflect.get(parsed, 'applied');
    if (!Array.isArray(applied)) {
      return [];
    }
    return applied.flatMap((item: unknown) => {
      const id: unknown =
        typeof item === 'object' && item !== null ? Reflect.get(item, 'id') : undefined;
      return typeof id === 'string' && id.trim() !== '' ? [id.trim()] : [];
    });
  } catch {
    return [];
  }
}

export function createdThoughtIds(events: readonly AgentStreamEvent[]): readonly string[] {
  const writes = events.filter(isCanvasWriteEvent);
  const fromRefs = extractCreatedEntities(writes)
    .filter((ref) => ref.kind === 'thought')
    .map((ref) => ref.id);
  const fromApplied = writes.flatMap((event) =>
    event.kind === 'tool_end' ? appliedIdsFromBody(event.body) : [],
  );
  return [...new Set([...fromRefs, ...fromApplied])];
}

export interface UseAutoAnchorOptions {
  readonly sessionId: () => string | null;
  readonly boardId: () => string | null;
  /** True when the thread has no live plan root (none, or the old one was archived by Ship & archive). */
  readonly needsRoot: () => boolean;
  /** Candidates created before this time are ignored; null means no lower bound. */
  readonly anchorSince: () => string | null;
  readonly events: () => readonly AgentStreamEvent[];
  readonly sending: () => boolean;
  readonly loading: () => boolean;
  readonly onAnchored: () => void;
}

/**
 * Anchors an unanchored thread to the plan card its agent created, once the turn is over.
 * Runs at most once per (session, event count), so a thread with nothing to anchor stays quiet.
 */
export function useAutoAnchor(opts: UseAutoAnchorOptions): void {
  let lastKey = '';
  createEffect(() => {
    const sid = opts.sessionId();
    const board = opts.boardId();
    const needsRoot = opts.needsRoot();
    const busy = opts.sending() || opts.loading();
    const eventCount = opts.events().length;
    if (sid === null || board === null || !needsRoot || busy || eventCount === 0) {
      return;
    }
    const key = `${sid}:${eventCount}`;
    if (key === lastKey) {
      return;
    }
    lastKey = key;
    const events = untrack(opts.events);
    const createdIds = createdThoughtIds(events);
    const wroteCanvas = createdIds.length > 0 || threadWroteCanvas(events);
    if (!wroteCanvas) {
      return;
    }
    void (async () => {
      const isCurrent = (): boolean => opts.sessionId() === sid && opts.needsRoot();
      const [thoughts, session] = await Promise.all([
        api.canvasListThoughts(board),
        api.canvasGetACPSession(sid),
      ]);
      if (!isCurrent() || !thoughts.isOk()) {
        return;
      }
      const rootId = pickAutoAnchorRoot({
        sessionId: sid,
        createdIds,
        thoughts: thoughts.value,
        sessionCreatedAt: session.isOk() ? session.value.created_at : null,
        wroteCanvas,
        since: opts.anchorSince(),
      });
      if (rootId === null) {
        return;
      }
      // needsRoot() means the old root is missing or archived, so replacing the scope is safe.
      await anchorThread(sid, rootId, isCurrent, { replaceScope: true });
      const title = thoughts.value.find((t) => t.id === rootId)?.title ?? rootId;
      toast.message('Plan linked to this thread', { description: title });
      window.dispatchEvent(new CustomEvent('fabrik:graph-changed'));
      opts.onAnchored();
    })();
  });
}
