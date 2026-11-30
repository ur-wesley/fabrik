import { toast } from 'solid-sonner';
import { api } from '../../../lib/api';
import type { AppActions } from '../../../context/app-context/types';
import type { CanvasQueueJob } from '../../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import {
  isRollupEdgeKind,
  type CanvasACPSession,
  type CanvasEdge,
  type CanvasThought,
} from '../../../types/canvas';
import { activeTimeForSession, parseScopeIds } from '../chats-types';

function originSessionIdFromMeta(raw: string | null | undefined): string | null {
  if (raw === null || raw === undefined || raw.trim() === '') {
    return null;
  }
  try {
    const value: unknown = JSON.parse(raw);
    if (typeof value !== 'object' || value === null || Array.isArray(value)) {
      return null;
    }
    const candidate = new Map<string, unknown>(Object.entries(value)).get('origin_session_id');
    return typeof candidate === 'string' ? candidate : null;
  } catch {
    return null;
  }
}

/** Ancestors of `thoughtId` in BFS order, starting with `thoughtId` itself. Cycle-safe. */
function ancestorsInBfsOrder(thoughtId: string, edges: readonly CanvasEdge[]): string[] {
  const parentsById = new Map<string, string[]>();
  for (const edge of edges) {
    if (isRollupEdgeKind(edge.kind)) {
      continue;
    }
    const parents = parentsById.get(edge.to_id) ?? [];
    parents.push(edge.from_id);
    parentsById.set(edge.to_id, parents);
  }

  const visited: string[] = [thoughtId];
  const seen = new Set<string>([thoughtId]);
  // for-of on an array visits entries pushed during iteration, which gives BFS order.
  for (const current of visited) {
    for (const parent of parentsById.get(current) ?? []) {
      if (!seen.has(parent)) {
        seen.add(parent);
        visited.push(parent);
      }
    }
  }
  return visited;
}

/**
 * Finds the chat session that planned `thoughtId`: first by `origin_session_id` in the
 * meta of the thought or one of its structural ancestors, then by the most recent session
 * whose scope contains any of those thoughts.
 */
export function findOriginSessionId(
  thoughtId: string,
  thoughts: readonly CanvasThought[],
  edges: readonly CanvasEdge[],
  sessions: readonly CanvasACPSession[],
): string | null {
  const visited = ancestorsInBfsOrder(thoughtId, edges);
  const sessionIds = new Set(sessions.map((session) => session.id));
  const thoughtsById = new Map(thoughts.map((thought) => [thought.id, thought]));

  for (const id of visited) {
    const sessionId = originSessionIdFromMeta(thoughtsById.get(id)?.meta_json);
    if (sessionId !== null && sessionIds.has(sessionId)) {
      return sessionId;
    }
  }

  const visitedSet = new Set(visited);
  const newestFirst = sessions.toSorted(
    (a, b) => Date.parse(activeTimeForSession(b)) - Date.parse(activeTimeForSession(a)),
  );
  for (const session of newestFirst) {
    if (parseScopeIds(session.scope_json).some((id) => visitedSet.has(id))) {
      return session.id;
    }
  }
  return null;
}

/** Opens the chat thread that planned a Tracker job. Reports a toast when none is linked. */
export async function openOriginChatForJob(
  job: Pick<CanvasQueueJob, 'board_id' | 'thought_id'>,
  appActions: Pick<AppActions, 'openEntity'>,
): Promise<void> {
  const thoughtId = job.thought_id ?? '';
  if (thoughtId === '') {
    toast.info('No chat linked to this job');
    return;
  }

  const [thoughtsRes, edgesRes, sessionsRes] = await Promise.all([
    api.canvasListThoughts(job.board_id),
    api.canvasListEdges(job.board_id),
    api.canvasListACPSessions(job.board_id),
  ]);
  if (!thoughtsRes.isOk() || !edgesRes.isOk() || !sessionsRes.isOk()) {
    toast.error('Could not load the chat for this job');
    return;
  }

  const sessionId = findOriginSessionId(
    thoughtId,
    thoughtsRes.value,
    edgesRes.value,
    sessionsRes.value,
  );
  if (sessionId === null) {
    toast.info('No chat linked to this job');
    return;
  }
  await appActions.openEntity({ kind: 'chat', id: sessionId });
}
