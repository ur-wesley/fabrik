import { describe, expect, test } from 'bun:test';
import type { Idea } from '../../../types/ideas';
import { convexHull, ideaIslands } from './islands';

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

describe('convexHull', () => {
  test('wraps four corners without repeating the first point', () => {
    const hull = convexHull([
      { x: 0, y: 0 },
      { x: 10, y: 0 },
      { x: 10, y: 10 },
      { x: 0, y: 10 },
      { x: 5, y: 5 },
    ]);
    expect(hull.length).toBe(4);
    expect(hull.some((p) => p.x === 5 && p.y === 5)).toBe(false);
  });

  test('removes duplicates and keeps two-point sets', () => {
    expect(convexHull([])).toEqual([]);
    expect(
      convexHull([
        { x: 1, y: 1 },
        { x: 1, y: 1 },
      ]).length,
    ).toBe(1);
    expect(
      convexHull([
        { x: 0, y: 0 },
        { x: 5, y: 5 },
      ]).length,
    ).toBe(2);
  });
});

function focusIdeaAt(id: string, x: number): Idea {
  return makeIdea({ id, x, y: 0, tags: [{ name: 'fokus', source: 'user' }] });
}

describe('ideaIslands', () => {
  test('builds one hull per first tag with at least two placed ideas', () => {
    const ideas: readonly Idea[] = [
      makeIdea({
        id: 'a',
        x: 0,
        y: 0,
        tags: [{ name: 'fokus', source: 'user' }],
      }),
      makeIdea({
        id: 'b',
        x: 300,
        y: 100,
        tags: [
          { name: 'fokus', source: 'user' },
          { name: 'arbeit', source: 'user' },
        ],
      }),
      makeIdea({
        id: 'c',
        x: 1000,
        y: 1000,
        tags: [{ name: 'single', source: 'user' }],
      }),
    ];
    const islands = ideaIslands(ideas);
    expect(islands.length).toBe(1);
    const island = islands[0];
    expect(island?.tag).toBe('fokus');
    expect(island?.count).toBe(2);
    expect((island?.hull.length ?? 0) >= 4).toBe(true);
    expect(island?.center.x).toBeGreaterThan(0);
  });

  test('distant ideas with one tag do not form an island across the map', () => {
    const islands = ideaIslands([
      focusIdeaAt('a', 0),
      focusIdeaAt('far', 3000),
      focusIdeaAt('b', 250),
      focusIdeaAt('c', 500),
    ]);
    expect(islands.map((island) => island.count)).toEqual([3]);
  });

  test('only looks at the first tag and skips unplaced or untagged ideas', () => {
    const ideas: readonly Idea[] = [
      makeIdea({
        id: 'a',
        x: 0,
        y: 0,
        tags: [{ name: 'alpha', source: 'user' }],
      }),
      makeIdea({
        id: 'b',
        x: 100,
        y: 0,
        tags: [{ name: 'beta', source: 'user' }],
      }),
      makeIdea({
        id: 'c',
        x: null,
        y: null,
        tags: [{ name: 'alpha', source: 'user' }],
      }),
      makeIdea({ id: 'd', x: 50, y: 50, tags: [] }),
    ];
    expect(ideaIslands(ideas)).toEqual([]);
  });

  test('is deterministic and sorted by tag', () => {
    const ideas: readonly Idea[] = [
      makeIdea({ id: '1', x: 0, y: 0, tags: [{ name: 'zeta', source: 'user' }] }),
      makeIdea({ id: '2', x: 100, y: 0, tags: [{ name: 'zeta', source: 'user' }] }),
      makeIdea({ id: '3', x: 0, y: 200, tags: [{ name: 'alpha', source: 'user' }] }),
      makeIdea({ id: '4', x: 100, y: 200, tags: [{ name: 'alpha', source: 'user' }] }),
    ];
    const first = ideaIslands(ideas);
    expect(first.map((island) => island.tag)).toEqual(['alpha', 'zeta']);
    expect(ideaIslands(ideas)).toEqual(first);
  });
});
