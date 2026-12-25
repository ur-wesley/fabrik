import { describe, expect, test } from 'bun:test';
import type { Idea, IdeaLink, IdeaSnapshot } from '../../../types/ideas';
import type { LayoutRequest } from '../../lookup/graph-layout.worker';
import { IDEA_NODE_HEIGHT, IDEA_NODE_WIDTH } from './map-model';
import { applyRearrangePositions, buildRearrangeRequest, rearrangeIdeas } from './rearrange';

function makeIdea(overrides: Partial<Idea> = {}): Idea {
  return {
    id: 'id-1',
    sheet_id: 'is-1',
    position: 0,
    body: 'Ein Gedanke',
    label: '',
    question: '',
    promoted_kind: '',
    promoted_ref: '',
    ai_status: 'pending',
    ai_provider: '',
    ai_model: '',
    visited_at: '',
    created_at: '',
    updated_at: '',
    x: 0,
    y: 0,
    tags: [],
    revision: 1,
    private: false,
    pinned: false,
    ...overrides,
  };
}

function makeLink(a: string, b: string): IdeaLink {
  return { a_id: a, b_id: b, state: 'own', relation: '', reason: '' };
}

const SNAPSHOT: IdeaSnapshot = {
  ideas: [
    makeIdea({ id: 'a', x: 10, y: 20, pinned: true }),
    makeIdea({ id: 'b', x: 100, y: 200 }),
    makeIdea({ id: 'c', x: 300, y: 400 }),
  ],
  links: [makeLink('a', 'b'), makeLink('b', 'c'), makeLink('a', 'missing')],
};

describe('buildRearrangeRequest', () => {
  test('marks pinned ideas as fixed and keeps only known edges', () => {
    const request = buildRearrangeRequest(SNAPSHOT);
    expect(request.nodes.length).toBe(3);
    expect(request.nodes.find((n) => n.id === 'a')?.fixed).toBe(true);
    expect(request.nodes.find((n) => n.id === 'b')?.fixed).toBe(false);
    expect(request.edges).toEqual([
      { src: 'a', dst: 'b' },
      { src: 'b', dst: 'c' },
    ]);
  });
});

describe('applyRearrangePositions', () => {
  test('moves unpinned ideas and leaves pinned ideas exactly where they were', () => {
    const positions = applyRearrangePositions(SNAPSHOT, {
      a: { x: 999, y: 999 },
      b: { x: 22.21, y: 33.34 },
      c: { x: 444, y: 555 },
    });
    expect(positions.find((p) => p.id === 'a')).toEqual({
      id: 'a',
      x: 10,
      y: 20,
      pinned: true,
    });
    expect(positions.find((p) => p.id === 'b')).toEqual({
      id: 'b',
      x: 200,
      y: 300,
      pinned: false,
    });
    expect(positions.find((p) => p.id === 'c')?.pinned).toBe(false);
  });

  test('never lets cards overlap, even when the layout puts them on one spot', () => {
    const ideas = Array.from({ length: 30 }, (_, i) =>
      makeIdea({ id: `n${String(i)}`, x: 0, y: 0, pinned: i === 0 }),
    );
    const spot = Object.fromEntries(ideas.map((idea) => [idea.id, { x: 0, y: 0 }]));
    const placed = applyRearrangePositions({ ideas, links: [] }, spot);
    for (const [i, a] of placed.entries()) {
      for (const b of placed.slice(i + 1)) {
        const apart =
          Math.abs(a.x - b.x) >= IDEA_NODE_WIDTH || Math.abs(a.y - b.y) >= IDEA_NODE_HEIGHT;
        expect(apart).toBe(true);
      }
    }
  });

  test('keeps the old position when a node is missing from the layout answer', () => {
    const positions = applyRearrangePositions(SNAPSHOT, { b: { x: 1, y: 2 } });
    expect(positions.find((p) => p.id === 'c')).toEqual({
      id: 'c',
      x: 300,
      y: 400,
      pinned: false,
    });
  });
});

describe('rearrangeIdeas', () => {
  test('passes the request to the injected runner and applies its positions', async () => {
    const seen: LayoutRequest[] = [];
    const result = await rearrangeIdeas(SNAPSHOT, async (request) => {
      seen.push(request);
      return { a: { x: 1, y: 1 }, b: { x: 70, y: 80 }, c: { x: 90, y: 100 } };
    });
    expect(seen.length).toBe(1);
    expect(seen[0]?.nodes.find((n) => n.id === 'a')?.fixed).toBe(true);
    expect(result.find((p) => p.id === 'b')).toEqual({ id: 'b', x: 630, y: 720, pinned: false });
    expect(result.find((p) => p.id === 'a')).toEqual({ id: 'a', x: 10, y: 20, pinned: true });
  });

  test('skips the worker for a single idea', async () => {
    let calls = 0;
    const result = await rearrangeIdeas(
      { ideas: [makeIdea({ id: 'only', x: 5, y: 6 })], links: [] },
      async () => {
        calls += 1;
        return {};
      },
    );
    expect(calls).toBe(0);
    expect(result).toEqual([{ id: 'only', x: 5, y: 6, pinned: false }]);
  });
});
