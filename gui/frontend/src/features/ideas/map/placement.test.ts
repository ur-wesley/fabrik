import { describe, expect, test } from 'bun:test';
import type { Idea, IdeaLink, IdeaSnapshot } from '../../../types/ideas';
import { boundsOf, ideaNodeDimensions, IDEA_NODE_HEIGHT, IDEA_NODE_WIDTH } from './map-model';
import { placeNewIdeas } from './placement';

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
    x: null,
    y: null,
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

interface Box {
  readonly x: number;
  readonly y: number;
  readonly width: number;
  readonly height: number;
}

function overlaps(a: Box, b: Box): boolean {
  return a.x < b.x + b.width && a.x + a.width > b.x && a.y < b.y + b.height && a.y + a.height > b.y;
}

function boxOf(x: number, y: number, degree: number): Box {
  return { x, y, ...ideaNodeDimensions(degree) };
}

describe('placeNewIdeas', () => {
  test('returns only ideas without x/y and never already placed ideas', () => {
    const snapshot: IdeaSnapshot = {
      ideas: [makeIdea({ id: 'placed', x: 10, y: 20 }), makeIdea({ id: 'fresh' })],
      links: [],
    };
    const placed = placeNewIdeas(snapshot);
    expect(placed.map((p) => p.id)).toEqual(['fresh']);
    expect(placed[0]?.pinned).toBe(false);
  });

  test('places a new idea near a linked placed idea', () => {
    const snapshot: IdeaSnapshot = {
      ideas: [makeIdea({ id: 'anchor', x: 100, y: 100 }), makeIdea({ id: 'new' })],
      links: [makeLink('anchor', 'new')],
    };
    const placed = placeNewIdeas(snapshot);
    const pos = placed[0];
    expect(pos).toBeDefined();
    if (pos === undefined) {
      return;
    }
    const anchorBox = boxOf(100, 100, 1);
    const newBox = boxOf(pos.x, pos.y, 1);
    expect(overlaps(newBox, anchorBox)).toBe(false);
    // Near: in the next grid cell on any side of the anchor.
    expect(Math.hypot(pos.x - 100, pos.y - 100)).toBeLessThanOrEqual(IDEA_NODE_WIDTH + 100);
  });

  test('falls back to ideas with the same first tag when there is no link', () => {
    const snapshot: IdeaSnapshot = {
      ideas: [
        makeIdea({
          id: 'tagged',
          x: 500,
          y: 300,
          tags: [{ name: 'fokus', source: 'user' }],
        }),
        makeIdea({
          id: 'new',
          tags: [{ name: 'FOKUS', source: 'user' }],
        }),
      ],
      links: [],
    };
    const placed = placeNewIdeas(snapshot);
    const first = placed[0];
    expect(first).toBeDefined();
    if (first === undefined) {
      return;
    }
    expect(Math.abs(first.x - 500)).toBeLessThan(400);
    expect(Math.abs(first.y - 300)).toBeLessThan(300);
  });

  test('places unlinked untagged ideas at the outer edge', () => {
    const snapshot: IdeaSnapshot = {
      ideas: [makeIdea({ id: 'existing', x: 200, y: 100 }), makeIdea({ id: 'new' })],
      links: [],
    };
    const placed = placeNewIdeas(snapshot);
    const pos = placed[0];
    expect(pos).toBeDefined();
    if (pos === undefined) {
      return;
    }
    const outsideX = pos.x > 200 + IDEA_NODE_WIDTH;
    const outsideY = pos.y > 100 + IDEA_NODE_HEIGHT;
    expect(outsideX || outsideY).toBe(true);
  });

  test('keeps a growing pile of unrelated ideas roughly screen-shaped', () => {
    const ideas = Array.from({ length: 40 }, (_, i) => makeIdea({ id: `n${String(i)}` }));
    const area = boundsOf(placeNewIdeas({ ideas, links: [] }).map((pos) => boxOf(pos.x, pos.y, 0)));
    const aspect = (area?.width ?? 0) / (area?.height ?? 1);
    expect(aspect).toBeGreaterThan(0.6);
    expect(aspect).toBeLessThan(3);
  });

  test('is deterministic', () => {
    const snapshot: IdeaSnapshot = {
      ideas: [
        makeIdea({ id: 'a', x: 0, y: 0, tags: [{ name: 'x', source: 'user' }] }),
        makeIdea({ id: 'b', tags: [{ name: 'x', source: 'user' }] }),
        makeIdea({ id: 'c', tags: [{ name: 'x', source: 'user' }] }),
        makeIdea({ id: 'd' }),
      ],
      links: [makeLink('a', 'd')],
    };
    expect(placeNewIdeas(snapshot)).toEqual(placeNewIdeas(snapshot));
  });

  test('never overlaps existing or newly placed ideas', () => {
    const ideas: Idea[] = [
      makeIdea({ id: 'base', x: 0, y: 0, tags: [{ name: 'alpha', source: 'user' }] }),
      makeIdea({ id: 'other', x: 300, y: 0 }),
    ];
    for (let i = 0; i < 30; i += 1) {
      ideas.push(
        makeIdea({
          id: `n-${String(i)}`,
          tags: i % 2 === 0 ? [{ name: 'alpha', source: 'user' }] : [],
        }),
      );
    }
    const snapshot: IdeaSnapshot = {
      ideas,
      links: [makeLink('base', 'n-0'), makeLink('base', 'n-1'), makeLink('other', 'n-2')],
    };
    const placed = placeNewIdeas(snapshot);
    expect(placed.length).toBe(30);
    const boxes: Box[] = [
      boxOf(0, 0, 2),
      boxOf(300, 0, 1),
      ...placed.map((p) => boxOf(p.x, p.y, 0)),
    ];
    for (let i = 0; i < boxes.length; i += 1) {
      for (let j = i + 1; j < boxes.length; j += 1) {
        const a = boxes[i];
        const b = boxes[j];
        if (a === undefined || b === undefined) {
          continue;
        }
        expect(overlaps(a, b)).toBe(false);
      }
    }
  });

  test('places a linked idea next to a newly placed idea that appeared earlier', () => {
    const snapshot: IdeaSnapshot = {
      ideas: [makeIdea({ id: 'first' }), makeIdea({ id: 'second' })],
      links: [makeLink('first', 'second')],
    };
    const placed = placeNewIdeas(snapshot);
    expect(placed.length).toBe(2);
    const second = placed[1];
    const first = placed[0];
    expect(second).toBeDefined();
    expect(first).toBeDefined();
    if (first === undefined || second === undefined) {
      return;
    }
    const firstBox = boxOf(first.x, first.y, 1);
    const secondBox = boxOf(second.x, second.y, 1);
    expect(overlaps(firstBox, secondBox)).toBe(false);
    expect(Math.hypot(second.x - first.x, second.y - first.y)).toBeLessThan(500);
  });
});
