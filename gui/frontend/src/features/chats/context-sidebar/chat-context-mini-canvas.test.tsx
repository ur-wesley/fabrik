import { describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import type { CanvasEdge, CanvasThought } from '../../../types/canvas';
import { ChatContextMiniCanvas } from './chat-context-mini-canvas';
import { filterMiniCanvasGraph } from './chat-context-mini-canvas-model';

function thought(id: string, kind: string, title: string, archived = false): CanvasThought {
  return {
    id,
    board_id: 'b1',
    kind,
    title,
    body: '',
    file_refs_json: '[]',
    meta_json: '{}',
    archived_at: archived ? '2026-01-01T00:00:00Z' : '',
    created_at: '2026-01-01T00:00:00Z',
    updated_at: '2026-01-01T00:00:00Z',
  } as CanvasThought;
}

function edge(id: string, from: string, to: string): CanvasEdge {
  return {
    id,
    board_id: 'b1',
    from_id: from,
    to_id: to,
    kind: 'contains',
    created_at: '2026-01-01T00:00:00Z',
    confidence: 1,
    auto_linked: false,
  } as CanvasEdge;
}

const THOUGHTS = [
  thought('root', 'feature', 'Checkout flow'),
  thought('t1', 'task', 'Cart page'),
  thought('t2', 'task', 'Payment form'),
  thought('other', 'idea', 'Unrelated idea'),
];
const EDGES = [edge('e1', 'root', 't1'), edge('e2', 'root', 't2')];

function renderCanvas(
  overrides: {
    readonly scoped?: readonly string[];
    readonly rootId?: string | null;
    readonly thoughts?: readonly CanvasThought[];
  } = {},
) {
  const host = document.createElement('div');
  document.body.appendChild(host);
  const opened: (string | null)[] = [];
  const mentioned: string[] = [];
  const dispose = render(
    () => (
      <ChatContextMiniCanvas
        boardId="b1"
        thoughts={overrides.thoughts ?? THOUGHTS}
        edges={EDGES}
        scopedThoughtIds={overrides.scoped}
        rootThoughtId={overrides.rootId ?? null}
        drafts={[{ id: 'draft-1', title: 'Draft task', kind: 'task', parentId: 't1' }]}
        onOpenCanvas={(id) => opened.push(id)}
        onMentionNode={(node) => mentioned.push(node.id)}
      />
    ),
    host,
  );
  return { host, dispose, opened, mentioned };
}

describe('filterMiniCanvasGraph', () => {
  test('narrows to the explicit scope and marks drafts dashed', () => {
    const graph = filterMiniCanvasGraph({
      thoughts: THOUGHTS,
      edges: EDGES,
      scopedIds: ['root', 't1'],
      drafts: [{ id: 'draft-1', title: 'Draft task', parentId: 't1' }],
    });
    expect(graph.scoped).toBe(true);
    expect(graph.nodes.map((n) => n.id).toSorted()).toEqual(['draft-1', 'root', 't1']);
    expect(graph.nodes.find((n) => n.id === 'draft-1')?.draft).toBe(true);
    expect(graph.links.some((l) => l.from === 't1' && l.to === 'draft-1')).toBe(true);
    expect(graph.nodes.some((n) => n.id === 'other')).toBe(false);
  });

  test('falls back to the root subtree when unscoped', () => {
    const graph = filterMiniCanvasGraph({
      thoughts: THOUGHTS,
      edges: EDGES,
      scopedIds: [],
      rootId: 'root',
    });
    expect(graph.scoped).toBe(true);
    expect(graph.nodes.map((n) => n.id).toSorted()).toEqual(['root', 't1', 't2']);
  });

  test('falls back to board roots when fully unscoped', () => {
    const graph = filterMiniCanvasGraph({ thoughts: THOUGHTS, edges: EDGES, scopedIds: [] });
    expect(graph.scoped).toBe(false);
    expect(graph.nodes.map((n) => n.id).toSorted()).toEqual(['other', 'root']);
  });
});

describe('ChatContextMiniCanvas', () => {
  test('renders scoped nodes with dashed drafts, inspect, and open-canvas', () => {
    const { host, dispose, opened, mentioned } = renderCanvas({ scoped: ['root', 't1'] });
    try {
      const stage = host.querySelector('[data-testid="mini-canvas-stage"]');
      expect(stage).not.toBeNull();
      const text = host.textContent ?? '';
      expect(text).toContain('Scoped subtree');
      expect(text).toContain('Cart page');
      expect(text).not.toContain('Unrelated idea');

      const draft = host.querySelector('[data-testid="mini-canvas-node:draft-1"]');
      expect(draft).not.toBeNull();
      expect(draft?.className).toContain('border-dashed');

      (host.querySelector('[data-testid="mini-canvas-node:t1"]') as HTMLElement).click();
      const inspector = host.querySelector('[data-testid="mini-canvas-inspector"]');
      expect(inspector).not.toBeNull();
      expect(inspector?.textContent).toContain('Cart page');
      expect(inspector?.textContent).toContain('task');
      expect(inspector?.textContent).toContain('Active');

      (
        Array.from(host.querySelectorAll('button')).find((b) =>
          (b.textContent ?? '').includes('Mention'),
        ) as HTMLElement
      ).click();
      expect(mentioned).toEqual(['t1']);

      (
        Array.from(host.querySelectorAll('button')).find((b) =>
          (b.textContent ?? '').includes('Open Full Canvas'),
        ) as HTMLElement
      ).click();
      expect(opened).toEqual(['t1']);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('focus action keeps the inspected node selected', () => {
    const { host, dispose } = renderCanvas({ scoped: ['root', 't1', 't2'] });
    try {
      (host.querySelector('[data-testid="mini-canvas-node:t2"]') as HTMLElement).click();
      (
        Array.from(host.querySelectorAll('button')).find((b) =>
          (b.textContent ?? '').includes('Focus'),
        ) as HTMLElement
      ).click();
      const inspector = host.querySelector('[data-testid="mini-canvas-inspector"]');
      expect(inspector?.textContent).toContain('Payment form');
    } finally {
      dispose();
      host.remove();
    }
  });
});
