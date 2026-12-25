import { describe, expect, test } from 'bun:test';
import type { Idea, IdeaSnapshot } from '../../types/ideas';
import { buildThinkFurtherPrompt, ideaConnections, thinkFurtherNeighbours } from './idea-chat';

function makeIdea(overrides: Partial<Idea> = {}): Idea {
  return {
    id: 'a',
    sheet_id: 'is-1',
    position: 0,
    body: 'Erster Gedanke',
    label: '',
    question: '',
    promoted_kind: '',
    promoted_ref: '',
    ai_status: 'done',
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

const snapshot: IdeaSnapshot = {
  ideas: [
    makeIdea({ id: 'a', body: 'Ideen beim Joggen festhalten.' }),
    makeIdea({ id: 'b', body: 'Diktiergerät für unterwegs.' }),
    makeIdea({ id: 'c', body: 'Geheimer Gedanke.', private: true }),
  ],
  links: [
    { a_id: 'a', b_id: 'b', state: 'own', relation: '', reason: '' },
    {
      a_id: 'a',
      b_id: 'c',
      state: 'suggested',
      relation: 'builds_on',
      reason: 'Private Verbindung',
    },
  ],
};

describe('idea-chat', () => {
  test('ideaConnections lists every connection with relation and reason', () => {
    expect(ideaConnections('a', snapshot).map((entry) => entry.idea.id)).toEqual(['b', 'c']);
  });

  test('thinkFurtherNeighbours leaves out private neighbours', () => {
    const neighbours = thinkFurtherNeighbours('a', snapshot);
    expect(neighbours.map((entry) => entry.idea.id)).toEqual(['b']);
    expect(neighbours[0]?.idea.body).not.toContain('Geheimer');
  });

  test('buildThinkFurtherPrompt names the idea and its non-private connections', () => {
    const prompt = buildThinkFurtherPrompt(snapshot.ideas[0] as Idea, [
      {
        idea: snapshot.ideas[1] as Idea,
        state: 'own',
        relation: 'same_problem',
        reason: 'Beide wollen Sprache festhalten.',
      },
    ]);
    expect(prompt).toContain('Ideen beim Joggen festhalten.');
    expect(prompt).toContain('Diktiergerät für unterwegs.');
    expect(prompt).toContain('(same problem)');
    expect(prompt).toContain('Beide wollen Sprache festhalten.');
    expect(prompt).not.toContain('Geheimer Gedanke.');
  });
});
