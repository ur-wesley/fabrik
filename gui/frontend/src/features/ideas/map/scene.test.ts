import { describe, expect, test } from 'bun:test';
import type { Idea, IdeaLink, IdeaSnapshot } from '../../../types/ideas';
import { buildIdeaLayout, visibleScene } from './scene';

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

const LINK: IdeaLink = {
  a_id: 'a',
  b_id: 'b',
  state: 'own',
  relation: '',
  reason: '',
};

describe('idea scene', () => {
  test('culls off-screen nodes but keeps the island over all placed ideas', () => {
    const snapshot: IdeaSnapshot = {
      ideas: [
        makeIdea({ id: 'a', x: 0, y: 0, tags: [{ name: 'fokus', source: 'user' }] }),
        makeIdea({ id: 'b', x: 300, y: 0, tags: [{ name: 'fokus', source: 'user' }] }),
        makeIdea({ id: 'far', x: 90000, y: 90000 }),
      ],
      links: [LINK],
    };
    const positions = new Map(
      snapshot.ideas.map((idea) => [idea.id, { x: idea.x ?? 0, y: idea.y ?? 0 }] as const),
    );
    const layout = buildIdeaLayout({
      snapshot,
      positions,
      activeTags: [],
      query: '',
      nowMs: Date.now(),
    });
    const scene = visibleScene(layout, { x: 0, y: 0, width: 500, height: 400 });
    expect(scene.nodeIds).toEqual(['a', 'b']);
    expect(scene.edges.length).toBe(1);
    expect(layout.islands.length).toBe(1);
    expect(layout.boxes.has('far')).toBe(true);
  });

  test('applies query and tag filters before culling and islands', () => {
    const snapshot: IdeaSnapshot = {
      ideas: [
        makeIdea({
          id: 'a',
          x: 0,
          y: 0,
          body: 'Grüne Wiese',
          tags: [{ name: 'fokus', source: 'user' }],
        }),
        makeIdea({
          id: 'b',
          x: 300,
          y: 0,
          body: 'Etwas anderes',
          tags: [{ name: 'fokus', source: 'user' }],
        }),
      ],
      links: [LINK],
    };
    const positions = new Map([
      ['a', { x: 0, y: 0 }],
      ['b', { x: 300, y: 0 }],
    ]);
    const layout = buildIdeaLayout({
      snapshot,
      positions,
      activeTags: ['fokus'],
      query: 'grune',
      nowMs: Date.now(),
    });
    const scene = visibleScene(layout, { x: 0, y: 0, width: 900, height: 600 });
    expect(scene.nodeIds).toEqual(['a']);
    expect(scene.edges).toEqual([]);
    expect(layout.islands).toEqual([]);
  });
});
