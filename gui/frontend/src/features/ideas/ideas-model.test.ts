import { describe, expect, test } from 'bun:test';
import type { Idea, IdeaSnapshot } from '../../types/ideas';
import {
  addIdeaTag,
  applyPositions,
  dismissIdeaQuestion,
  linkIdeas,
  normalizeTagName,
  pruneActiveTags,
  removeIdea,
  removeIdeaTag,
  reviewIdeas,
  setIdeaPrivate,
  unlinkIdeas,
  visitIdea,
  visibleTagNames,
} from './ideas-model';

function makeIdea(overrides: Partial<Idea> = {}): Idea {
  return {
    id: 'a',
    sheet_id: 'is-1',
    position: 0,
    body: 'Ein Gedanke mit Umlauten: Über Mut und Größe.',
    label: 'Ein Label',
    question: '',
    promoted_kind: '',
    promoted_ref: '',
    ai_status: 'done',
    ai_provider: '',
    ai_model: '',
    visited_at: '2026-01-01T00:00:00.000Z',
    created_at: '2026-01-01T00:00:00.000Z',
    updated_at: '2026-01-01T00:00:00.000Z',
    x: null,
    y: null,
    tags: [],
    revision: 1,
    private: false,
    pinned: false,
    ...overrides,
  };
}

function snapshot(overrides: Partial<IdeaSnapshot> = {}): IdeaSnapshot {
  return {
    ideas: [
      makeIdea({ id: 'a', tags: [{ name: 'fokus', source: 'user' }] }),
      makeIdea({
        id: 'b',
        body: 'Zweiter Gedanke',
        tags: [
          { name: 'Fokus', source: 'ai' },
          { name: 'ruhe', source: 'user' },
        ],
      }),
    ],
    links: [{ a_id: 'a', b_id: 'b', state: 'suggested', relation: 'builds_on', reason: 'passt' }],
    ...overrides,
  };
}

describe('ideas-model', () => {
  test('normalizeTagName trims, strips #, collapses spaces and lower-cases umlauts', () => {
    expect(normalizeTagName('  #Größe   der  Karte ')).toBe('größe der karte');
    expect(normalizeTagName('###')).toBe('');
  });

  test('visibleTagNames deduplicates case-insensitively and keeps one display name per tag', () => {
    const names = visibleTagNames(snapshot().ideas);
    expect(names).toEqual(['fokus', 'ruhe']);
  });

  test('pruneActiveTags drops filters that no longer exist', () => {
    expect(pruneActiveTags(['FOKUS', 'weg'], ['fokus', 'ruhe'])).toEqual(['FOKUS']);
  });

  test('applyPositions updates only matching ideas and keeps the rest', () => {
    const next = applyPositions(snapshot(), [{ id: 'a', x: 10, y: 20, pinned: true }]);
    expect(next.ideas[0]?.x).toBe(10);
    expect(next.ideas[0]?.pinned).toBe(true);
    expect(next.ideas[1]?.x).toBeNull();
  });

  test('linkIdeas adds an own link once and promotes an existing suggestion keeping its reason', () => {
    const empty = snapshot({ links: [] });
    const added = linkIdeas(empty, 'b', 'a');
    expect(added.links).toEqual([{ a_id: 'a', b_id: 'b', state: 'own', relation: '', reason: '' }]);
    expect(linkIdeas(added, 'a', 'b')).toBe(added);

    const promoted = linkIdeas(snapshot(), 'a', 'b');
    expect(promoted.links[0]).toEqual({
      a_id: 'a',
      b_id: 'b',
      state: 'own',
      relation: 'builds_on',
      reason: 'passt',
    });
  });

  test('linkIdeas ignores self links and unknown ideas', () => {
    const base = snapshot();
    expect(linkIdeas(base, 'a', 'a')).toBe(base);
    expect(linkIdeas(base, 'a', 'missing')).toBe(base);
  });

  test('unlinkIdeas removes only the pair', () => {
    expect(unlinkIdeas(snapshot(), 'b', 'a').links).toEqual([]);
  });

  test('setIdeaPrivate clears labels, questions, AI tags and suggestions when making private', () => {
    const base = snapshot({
      ideas: [
        makeIdea({
          id: 'a',
          label: 'Label',
          question: 'Frage?',
          tags: [
            { name: 'eigen', source: 'user' },
            { name: 'ki', source: 'ai' },
          ],
        }),
        makeIdea({ id: 'b', body: 'Zweiter Gedanke' }),
      ],
    });
    const privateSnap = setIdeaPrivate(base, 'a', true);
    expect(privateSnap.ideas[0]?.private).toBe(true);
    expect(privateSnap.ideas[0]?.label).toBe('');
    expect(privateSnap.ideas[0]?.question).toBe('');
    expect(privateSnap.ideas[0]?.tags).toEqual([{ name: 'eigen', source: 'user' }]);
    expect(privateSnap.links).toEqual([]);

    const publicSnap = setIdeaPrivate(privateSnap, 'a', false);
    expect(publicSnap.ideas[0]?.private).toBe(false);
    expect(publicSnap.ideas[0]?.ai_status).toBe('pending');
  });

  test('removeIdea drops the idea and its links', () => {
    const next = removeIdea(snapshot(), 'a');
    expect(next.ideas.map((idea) => idea.id)).toEqual(['b']);
    expect(next.links).toEqual([]);
  });

  test('addIdeaTag and removeIdeaTag work case-insensitively', () => {
    const withTag = addIdeaTag(snapshot(), 'a', '#Neu  Tag');
    expect(withTag.ideas[0]?.tags).toContainEqual({ name: 'neu tag', source: 'user' });
    expect(addIdeaTag(withTag, 'a', 'NEU TAG')).toBe(withTag);
    const without = removeIdeaTag(withTag, 'a', 'FOKUS');
    expect(without.ideas[0]?.tags.map((tag) => tag.name)).toEqual(['neu tag']);
  });

  test('dismissIdeaQuestion clears the question and visitIdea updates visited_at', () => {
    const base = snapshot({
      ideas: [makeIdea({ id: 'a', question: 'Wie weiter?' }), makeIdea({ id: 'b' })],
    });
    expect(dismissIdeaQuestion(base, 'a').ideas[0]?.question).toBe('');
    const visited = visitIdea(base, 'a', '2026-05-05T00:00:00.000Z');
    expect(visited.ideas[0]?.visited_at).toBe('2026-05-05T00:00:00.000Z');
  });

  test('reviewIdeas picks the three ideas visited longest ago', () => {
    const ideas = [
      makeIdea({ id: 'new', visited_at: '2026-04-01T00:00:00.000Z' }),
      makeIdea({ id: 'old', visited_at: '2026-01-01T00:00:00.000Z' }),
      makeIdea({ id: 'never', visited_at: '', created_at: '2025-12-01T00:00:00.000Z' }),
      makeIdea({ id: 'mid', visited_at: '2026-03-01T00:00:00.000Z' }),
    ];
    expect(reviewIdeas(ideas).map((idea) => idea.id)).toEqual(['never', 'old', 'mid']);
  });
});
