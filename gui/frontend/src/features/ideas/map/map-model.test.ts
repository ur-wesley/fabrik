import { describe, expect, test } from 'bun:test';
import type { Idea, IdeaLink } from '../../../types/ideas';
import {
  DORMANT_AFTER_MS,
  filterIdeasByTags,
  firstTagName,
  ideaDegrees,
  ideaNeighbours,
  ideaNodeDimensions,
  ideaTitle,
  isDormantIdea,
  relationLabel,
  searchIdeas,
  zoomLevel,
} from './map-model';

function makeIdea(overrides: Partial<Idea> = {}): Idea {
  return {
    id: 'id-1',
    sheet_id: 'is-1',
    position: 0,
    body: '',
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

function makeLink(a: string, b: string, state: IdeaLink['state'] = 'own'): IdeaLink {
  return { a_id: a, b_id: b, state, relation: '', reason: '' };
}

describe('ideaTitle', () => {
  test('prefers the label when it is set', () => {
    const idea = makeIdea({ label: '  Ruhe beim Joggen ', body: 'Ein langer Gedanke' });
    expect(ideaTitle(idea)).toBe('Ruhe beim Joggen');
  });

  test('falls back to the first six words of the body', () => {
    const idea = makeIdea({
      body: 'Beim Joggen kommen mir die besten Ideen für neue Werkzeuge',
    });
    expect(ideaTitle(idea)).toBe('Beim Joggen kommen mir die besten…');
  });

  test('collapses whitespace and leaves short bodies untouched', () => {
    const idea = makeIdea({ body: '  Zwei\n Worte  ' });
    expect(ideaTitle(idea)).toBe('Zwei Worte');
  });

  test('returns an empty title for an empty body', () => {
    expect(ideaTitle(makeIdea({ body: '   ' }))).toBe('');
  });
});

describe('searchIdeas', () => {
  const ideas: readonly Idea[] = [
    makeIdea({
      id: 'a',
      body: 'Grüne Wiese am Morgen',
      tags: [{ name: 'natur', source: 'user' }],
    }),
    makeIdea({
      id: 'b',
      body: 'Über den Dingen stehen',
      tags: [{ name: 'gedanken', source: 'ai' }],
    }),
    makeIdea({
      id: 'c',
      body: 'Strassenlaternen',
      tags: [{ name: 'licht', source: 'user' }],
    }),
  ];

  test('matches case- and umlaut-insensitively in the body', () => {
    expect(searchIdeas(ideas, 'GRUNE').map((idea) => idea.id)).toEqual(['a']);
    expect(searchIdeas(ideas, 'uber').map((idea) => idea.id)).toEqual(['b']);
  });

  test('matches tags as well as body text', () => {
    expect(searchIdeas(ideas, 'licht').map((idea) => idea.id)).toEqual(['c']);
    expect(searchIdeas(ideas, 'gedanken').map((idea) => idea.id)).toEqual(['b']);
  });

  test('requires every term of a multi-word query', () => {
    expect(searchIdeas(ideas, 'grune morgen').map((idea) => idea.id)).toEqual(['a']);
    expect(searchIdeas(ideas, 'grune licht')).toEqual([]);
  });

  test('returns all ideas for a blank query', () => {
    expect(searchIdeas(ideas, '   ').length).toBe(3);
  });

  test('folds sharp s and its upper-case form', () => {
    expect(searchIdeas(ideas, 'strassen').map((idea) => idea.id)).toEqual(['c']);
    expect(searchIdeas(ideas, 'STRAẞEN').map((idea) => idea.id)).toEqual(['c']);
  });
});

describe('filterIdeasByTags', () => {
  const ideas: readonly Idea[] = [
    makeIdea({
      id: 'a',
      tags: [
        { name: 'fokus', source: 'user' },
        { name: 'arbeit', source: 'user' },
      ],
    }),
    makeIdea({ id: 'b', tags: [{ name: 'fokus', source: 'ai' }] }),
  ];

  test('returns all ideas when no tag is active', () => {
    expect(filterIdeasByTags(ideas, []).length).toBe(2);
  });

  test('requires every active tag and ignores case and hash prefixes', () => {
    expect(filterIdeasByTags(ideas, ['Fokus', '#ARBEIT']).map((idea) => idea.id)).toEqual(['a']);
  });

  test('filters by a tag that only one idea has', () => {
    expect(filterIdeasByTags(ideas, ['arbeit']).map((idea) => idea.id)).toEqual(['a']);
  });
});

describe('ideaNeighbours', () => {
  const links: readonly IdeaLink[] = [
    makeLink('a', 'b'),
    makeLink('b', 'c', 'suggested'),
    makeLink('a', 'c'),
    makeLink('a', 'b'),
  ];

  test('lists unique neighbours on either end', () => {
    expect(ideaNeighbours('b', links)).toEqual(['a', 'c']);
    expect(ideaNeighbours('c', links)).toEqual(['b', 'a']);
  });

  test('ignores unrelated links', () => {
    expect(ideaNeighbours('b', [makeLink('c', 'd')])).toEqual([]);
  });
});

describe('zoomLevel', () => {
  test('shows themes when zoomed far out and ideas up close', () => {
    expect(zoomLevel(0.25)).toBe('themes');
    expect(zoomLevel(0.55)).toBe('themes');
    expect(zoomLevel(0.56)).toBe('ideas');
    expect(zoomLevel(1)).toBe('ideas');
  });
});

describe('relationLabel', () => {
  test('renders every relation in words', () => {
    expect(relationLabel('builds_on')).toBe('builds on');
    expect(relationLabel('same_problem')).toBe('same problem');
    expect(relationLabel('contradicts')).toBe('contradicts');
    expect(relationLabel('')).toBe('');
  });
});

describe('ideaNodeDimensions', () => {
  test('grows slightly with link count and is bounded', () => {
    const lone = ideaNodeDimensions(0);
    const busy = ideaNodeDimensions(3);
    const huge = ideaNodeDimensions(40);
    expect(busy.width).toBeGreaterThan(lone.width);
    expect(busy.height).toBeGreaterThanOrEqual(lone.height);
    expect(huge.width).toBeLessThanOrEqual(lone.width + 40);
    expect(ideaNodeDimensions(-2)).toEqual(lone);
  });
});

describe('isDormantIdea', () => {
  const now = Date.parse('2026-12-23T12:00:00Z');

  test('marks ideas not visited for 60 days as dormant', () => {
    const old = makeIdea({
      visited_at: new Date(now - DORMANT_AFTER_MS - 1000).toISOString(),
    });
    const recent = makeIdea({
      visited_at: new Date(now - DORMANT_AFTER_MS + 1000).toISOString(),
    });
    expect(isDormantIdea(old, now)).toBe(true);
    expect(isDormantIdea(recent, now)).toBe(false);
  });

  test('falls back to updated_at and ignores unparseable stamps', () => {
    const old = makeIdea({ updated_at: new Date(now - DORMANT_AFTER_MS - 1000).toISOString() });
    expect(isDormantIdea(old, now)).toBe(true);
    expect(isDormantIdea(makeIdea({ visited_at: 'not-a-date' }), now)).toBe(false);
  });
});

describe('ideaDegrees and firstTagName', () => {
  test('counts links per endpoint', () => {
    const degrees = ideaDegrees([makeLink('a', 'b'), makeLink('a', 'c'), makeLink('b', 'c')]);
    expect(degrees.get('a')).toBe(2);
    expect(degrees.get('b')).toBe(2);
    expect(degrees.get('c')).toBe(2);
  });

  test('uses the first non-empty tag', () => {
    const idea = makeIdea({
      tags: [
        { name: ' ', source: 'user' },
        { name: 'fokus', source: 'user' },
        { name: 'arbeit', source: 'ai' },
      ],
    });
    expect(firstTagName(idea)).toBe('fokus');
    expect(firstTagName(makeIdea())).toBe('');
  });
});
