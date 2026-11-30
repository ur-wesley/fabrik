import type { CanvasACPSession, CanvasEdge, CanvasThought } from '../../types/canvas';
import { DEFAULT_CARD_H, DEFAULT_CARD_W } from './edge-geometry';

export interface GraphViewProps {
  readonly boardId?: string;
  readonly initialNodeId?: string | null;
  readonly repoPath?: string;
  readonly class?: string;
}

export interface PlacedNode {
  readonly thought: CanvasThought;
  readonly x: number;
  readonly y: number;
}

export interface ThoughtSnapshot {
  readonly thought: CanvasThought;
  readonly x: number;
  readonly y: number;
  readonly incident: readonly CanvasEdge[];
}

export interface EdgeSnapshot {
  readonly edge: CanvasEdge;
}

export const CARD_W = DEFAULT_CARD_W;
export const CARD_H = DEFAULT_CARD_H;
export const MIN_ZOOM = 0.25;
export const MAX_ZOOM = 2;

export function clampZoom(value: number): number {
  return Math.min(MAX_ZOOM, Math.max(MIN_ZOOM, value));
}

export function titleOf(thought: CanvasThought): string {
  return thought.title !== '' ? thought.title : thought.id;
}

export function parseDropPayload(
  raw: string,
): { readonly id: string | null; readonly body: string; readonly kind: string } | null {
  try {
    const parsed: unknown = JSON.parse(raw);
    if (typeof parsed !== 'object' || parsed === null) {
      return null;
    }
    const rawId: unknown = Reflect.get(parsed, 'id');
    const rawBody: unknown = Reflect.get(parsed, 'body');
    const rawKind: unknown = Reflect.get(parsed, 'kind');
    const id = typeof rawId === 'string' && rawId !== '' ? rawId : null;
    const body = typeof rawBody === 'string' ? rawBody : '';
    const kind = typeof rawKind === 'string' ? rawKind : 'note';
    if (body.trim() === '') {
      return null;
    }
    return { id, body, kind };
  } catch {
    return null;
  }
}

export function emitGraphChanged(): void {
  window.dispatchEvent(new CustomEvent('fabrik:graph-changed'));
}

export function scopeIncludes(scope: string, thoughtId: string): boolean {
  if (scope === '' || thoughtId === '') {
    return false;
  }
  return scope.includes(thoughtId);
}

export function findSessionFor(
  sessions: readonly CanvasACPSession[],
  thoughtId: string,
): string | null {
  for (const session of sessions) {
    if (scopeIncludes(session.scope_json, thoughtId)) {
      return session.id;
    }
  }
  return null;
}
