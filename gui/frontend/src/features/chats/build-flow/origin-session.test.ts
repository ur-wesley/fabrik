import { describe, expect, it } from 'bun:test';
import type { CanvasACPSession, CanvasEdge, CanvasThought } from '../../../types/canvas';
import { findOriginSessionId } from './origin-session';

function thought(id: string, meta: Record<string, unknown> = {}): CanvasThought {
  return {
    id,
    board_id: 'b1',
    kind: 'task',
    title: id,
    body: '',
    meta_json: JSON.stringify(meta),
    created_at: '',
    updated_at: '',
  } as unknown as CanvasThought;
}

function edge(from: string, to: string, kind = 'child'): CanvasEdge {
  return { id: `${from}-${to}`, from_id: from, to_id: to, kind } as unknown as CanvasEdge;
}

function session(id: string, scope: readonly string[], lastMessageAt: string): CanvasACPSession {
  return {
    id,
    board_id: 'b1',
    scope_json: JSON.stringify(scope),
    created_at: '2026-01-01T00:00:00Z',
    last_message_at: lastMessageAt,
  } as unknown as CanvasACPSession;
}

describe('findOriginSessionId', () => {
  it('matches origin_session_id in the meta of an ancestor', () => {
    const thoughts = [thought('root', { origin_session_id: 's-meta' }), thought('child')];
    const edges = [edge('root', 'child')];
    const sessions = [session('s-meta', [], '2026-01-01T00:00:00Z')];

    expect(findOriginSessionId('child', thoughts, edges, sessions)).toBe('s-meta');
  });

  it('prefers the nearest ancestor and ignores rollup and context edges', () => {
    const thoughts = [
      thought('root', { origin_session_id: 's-far' }),
      thought('mid', { origin_session_id: 's-near' }),
      thought('child'),
      thought('rolled'),
    ];
    const edges = [edge('root', 'mid'), edge('mid', 'child'), edge('rolled', 'child', 'rollup')];
    const sessions = [
      session('s-far', [], '2026-01-01T00:00:00Z'),
      session('s-near', [], '2026-01-01T00:00:00Z'),
    ];

    expect(findOriginSessionId('child', thoughts, edges, sessions)).toBe('s-near');
    expect(
      findOriginSessionId('rolled', thoughts, [edge('rolled', 'child', 'rollup')], sessions),
    ).toBeNull();
  });

  it('falls back to the most recent session whose scope holds a visited thought', () => {
    const thoughts = [thought('root'), thought('child')];
    const edges = [edge('root', 'child')];
    const sessions = [
      session('s-old', ['root'], '2026-01-01T00:00:00Z'),
      session('s-new', ['root'], '2026-03-01T00:00:00Z'),
      session('s-other', ['unrelated'], '2026-04-01T00:00:00Z'),
    ];

    expect(findOriginSessionId('child', thoughts, edges, sessions)).toBe('s-new');
  });

  it('returns null when nothing links the thought to a session', () => {
    const thoughts = [thought('root'), thought('child')];
    const edges = [edge('root', 'child')];
    const sessions = [session('s-other', ['unrelated'], '2026-01-01T00:00:00Z')];

    expect(findOriginSessionId('child', thoughts, edges, sessions)).toBeNull();
    expect(findOriginSessionId('child', thoughts, edges, [])).toBeNull();
  });

  it('stays finite on cyclic structural edges', () => {
    const thoughts = [thought('a'), thought('b')];
    const edges = [edge('a', 'b'), edge('b', 'a')];
    const sessions = [session('s1', ['a'], '2026-01-01T00:00:00Z')];

    expect(findOriginSessionId('b', thoughts, edges, sessions)).toBe('s1');
  });
});
