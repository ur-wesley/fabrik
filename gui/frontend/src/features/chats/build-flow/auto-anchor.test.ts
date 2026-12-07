import { describe, expect, it } from 'bun:test';
import type { AgentStreamEvent } from '../../../components/agent-stream/agent-stream-console';
import {
  createdThoughtIds,
  pickAutoAnchorRoot,
  threadWroteCanvas,
  type AnchorCandidateThought,
} from './auto-anchor';

function card(
  id: string,
  kind: string,
  createdAt: string,
  extra: { readonly meta?: string; readonly archivedAt?: string } = {},
): AnchorCandidateThought {
  return {
    id,
    kind,
    meta_json: extra.meta ?? '{}',
    created_at: createdAt,
    archived_at: extra.archivedAt ?? '',
  };
}

function tool(name: string): AgentStreamEvent {
  return { id: name, kind: 'tool_end', body: '', tool: name };
}

const SESSION_START = '2026-11-29T16:00:00Z';

// The reported case: an agent wrote a spec plus 9 tasks straight to the board via MCP.
const board: readonly AnchorCandidateThought[] = [
  card('ct-old', 'feature', '2026-11-27T21:02:41Z'),
  card('ct-7c0a0133', 'spec', '2026-11-29T16:10:42.9433866Z'),
  card('ct-3ebcc422', 'task', '2026-11-29T16:10:42.9672159Z'),
  card('ct-45c64994', 'task', '2026-11-29T16:10:42.9902968Z'),
];

describe('pickAutoAnchorRoot', () => {
  it('anchors to the root-kind card the thread reported creating', () => {
    expect(
      pickAutoAnchorRoot({
        sessionId: 'cas-1',
        createdIds: ['ct-3ebcc422', 'ct-7c0a0133'],
        thoughts: board,
        sessionCreatedAt: SESSION_START,
        wroteCanvas: true,
      }),
    ).toBe('ct-7c0a0133');
  });

  it('falls back to root-kind cards created since the session started when tool output had no ids', () => {
    expect(
      pickAutoAnchorRoot({
        sessionId: 'cas-1',
        createdIds: [],
        thoughts: board,
        sessionCreatedAt: SESSION_START,
        wroteCanvas: true,
      }),
    ).toBe('ct-7c0a0133');
  });

  it('does not use the time fallback when the thread never wrote to the canvas', () => {
    expect(
      pickAutoAnchorRoot({
        sessionId: 'cas-1',
        createdIds: [],
        thoughts: board,
        sessionCreatedAt: SESSION_START,
        wroteCanvas: false,
      }),
    ).toBeNull();
  });

  it('skips cards another thread owns and archived cards', () => {
    const owned = [
      card('ct-a', 'feature', '2026-11-29T16:05:00Z', { meta: '{"origin_session_id":"cas-2"}' }),
      card('ct-b', 'feature', '2026-11-29T16:06:00Z', { archivedAt: '2026-11-29T16:07:00Z' }),
      card('ct-c', 'spec', '2026-11-29T16:08:00Z', { meta: '{"origin_session_id":"cas-1"}' }),
    ];
    expect(
      pickAutoAnchorRoot({
        sessionId: 'cas-1',
        createdIds: [],
        thoughts: owned,
        sessionCreatedAt: SESSION_START,
        wroteCanvas: true,
      }),
    ).toBe('ct-c');
  });

  it('picks a new feature card created after an archived old root (Ship & archive then a new plan)', () => {
    const afterShip = [
      card('ct-shipped', 'feature', '2026-11-29T16:02:00Z', { archivedAt: '2026-11-29T16:20:00Z' }),
      card('ct-next', 'feature', '2026-11-29T17:00:00Z'),
    ];
    expect(
      pickAutoAnchorRoot({
        sessionId: 'cas-1',
        createdIds: [],
        thoughts: afterShip,
        sessionCreatedAt: SESSION_START,
        wroteCanvas: true,
      }),
    ).toBe('ct-next');
  });

  it('ignores stale root-kind cards created before since, even when reported in createdIds', () => {
    const stale = [
      card('ct-idea', 'idea', '2026-11-29T16:30:00Z'),
      card('ct-shipped', 'feature', '2026-11-29T16:02:00Z', { archivedAt: '2026-11-29T16:40:00Z' }),
    ];
    expect(
      pickAutoAnchorRoot({
        sessionId: 'cas-1',
        createdIds: ['ct-idea'],
        thoughts: stale,
        sessionCreatedAt: SESSION_START,
        wroteCanvas: true,
        since: '2026-11-29T16:40:00Z',
      }),
    ).toBeNull();
  });

  it('ignores stale cards in the time fallback and picks a feature created after since', () => {
    const mixed = [
      card('ct-idea', 'idea', '2026-11-29T16:30:00Z'),
      card('ct-next', 'feature', '2026-11-29T17:00:00Z'),
    ];
    expect(
      pickAutoAnchorRoot({
        sessionId: 'cas-1',
        createdIds: [],
        thoughts: mixed,
        sessionCreatedAt: SESSION_START,
        wroteCanvas: true,
        since: '2026-11-29T16:40:00Z',
      }),
    ).toBe('ct-next');
  });

  it('anchors to a standalone task card when it is the only created root-kind card', () => {
    expect(
      pickAutoAnchorRoot({
        sessionId: 'cas-1',
        createdIds: ['ct-3ebcc422'],
        thoughts: board.filter((t) => t.kind === 'task'),
        sessionCreatedAt: null,
        wroteCanvas: true,
      }),
    ).toBe('ct-3ebcc422');
  });
});

describe('threadWroteCanvas', () => {
  it('detects canvas writes under any provider naming', () => {
    expect(threadWroteCanvas([tool('mcp__fabrik__canvas_patch')])).toBe(true);
    expect(threadWroteCanvas([tool('fabrik_canvas_think')])).toBe(true);
    expect(threadWroteCanvas([tool('mcp__fabrik__canvas_queue')])).toBe(true);
    expect(threadWroteCanvas([tool('mcp__fabrik__canvas_state')])).toBe(false);
    expect(threadWroteCanvas([])).toBe(false);
  });

  it('detects an OpenCode Code Mode execute that calls a canvas write tool', () => {
    const execute: AgentStreamEvent = {
      id: 'exec-1',
      kind: 'tool_end',
      tool: 'execute',
      body: 'await tools.fabrik.canvas_patch({ thoughts: [] })',
    };
    expect(threadWroteCanvas([execute])).toBe(true);
    const readOnly: AgentStreamEvent = {
      id: 'exec-2',
      kind: 'tool_end',
      tool: 'execute',
      body: 'await tools.fabrik.canvas_state({ board: "cb-1" })',
    };
    expect(threadWroteCanvas([readOnly])).toBe(false);
  });

  it('treats a board_dirty event as a canvas write', () => {
    expect(
      threadWroteCanvas([{ id: 'dirty-1', kind: 'board_dirty', body: '', board_dirty: true }]),
    ).toBe(true);
    expect(
      threadWroteCanvas([{ id: 'dirty-2', kind: 'activity', body: '', board_dirty: true }]),
    ).toBe(true);
  });
});

describe('createdThoughtIds', () => {
  it('ignores a canvas_state read whose body mentions canvas_patch and lists existing cards', () => {
    const read: AgentStreamEvent = {
      id: 'state-1',
      kind: 'tool_end',
      tool: 'mcp__fabrik__canvas_state',
      body: '{"canvas_patch":"hint","thoughts":[{"id":"ct-old1","kind":"feature"}]}',
    };
    expect(createdThoughtIds([read])).toEqual([]);
  });

  it('reads ids from a canvas_patch tool_end', () => {
    const write: AgentStreamEvent = {
      id: 'patch-1',
      kind: 'tool_end',
      tool: 'mcp__fabrik__canvas_patch',
      body: '{"applied":[{"id":"ct-new1","op":"create"}]}',
    };
    expect(createdThoughtIds([write])).toEqual(['ct-new1']);
  });

  it('reads ids from an OpenCode Code Mode execute that ran canvas_patch', () => {
    const applied: AgentStreamEvent = {
      id: 'exec-1',
      kind: 'tool_end',
      tool: 'execute',
      body: '{"canvas_patch":true,"applied":[{"id":"ct-c0de1234","op":"create"}]}',
    };
    expect(createdThoughtIds([applied])).toEqual(['ct-c0de1234']);
    const refs: AgentStreamEvent = {
      id: 'exec-2',
      kind: 'tool_end',
      tool: 'execute',
      body: 'canvas_patch created {"thought_id":"ct-c0de5678"}',
    };
    expect(createdThoughtIds([refs])).toEqual(['ct-c0de5678']);
  });
});
