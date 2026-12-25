import { afterEach, describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import type { Idea, IdeaLink } from '../../types/ideas';
import { IdeaList } from './idea-list';

function makeIdea(overrides: Partial<Idea> = {}): Idea {
  return {
    id: 'a',
    sheet_id: 'is-1',
    position: 0,
    body: 'Beim Joggen kommen mir die besten Ideen.',
    label: 'Ideen beim Joggen',
    question: '',
    promoted_kind: '',
    promoted_ref: '',
    ai_status: 'done',
    ai_provider: '',
    ai_model: '',
    visited_at: '',
    created_at: '',
    updated_at: '',
    x: 0,
    y: 0,
    tags: [{ name: 'eingabe', source: 'user' }],
    revision: 1,
    private: false,
    pinned: false,
    ...overrides,
  };
}

describe('IdeaList', () => {
  let host: HTMLDivElement;
  let dispose: (() => void) | undefined;

  afterEach(() => {
    dispose?.();
    dispose = undefined;
    host.remove();
  });

  test('shows the same ideas, tags and links and reports selection and open sheet', () => {
    host = document.createElement('div');
    document.body.appendChild(host);
    const ideas = [makeIdea(), makeIdea({ id: 'b', body: 'Diktiergerät', label: 'Diktiergerät' })];
    const links: IdeaLink[] = [
      {
        a_id: 'a',
        b_id: 'b',
        state: 'suggested',
        relation: 'contradicts',
        reason: 'Die beiden widersprechen sich.',
      },
    ];
    const calls: string[] = [];
    dispose = render(
      () => (
        <IdeaList
          ideas={ideas}
          allIdeas={ideas}
          links={links}
          selectedId="a"
          onSelect={(id) => calls.push(`select:${id}`)}
          onOpenSheet={(id) => calls.push(`open:${id}`)}
        />
      ),
      host,
    );
    const text = host.textContent ?? '';
    expect(text).toContain('Beim Joggen kommen mir die besten Ideen.');
    expect(text).toContain('Diktiergerät');
    expect(text).toContain('eingabe');
    expect(text).toContain('contradicts');
    expect(text).toContain('Die beiden widersprechen sich.');
    expect(host.querySelector('[aria-current="true"]')).not.toBeNull();

    host
      .querySelector<HTMLButtonElement>('button[aria-label="Select idea: Diktiergerät"]')
      ?.click();
    host
      .querySelector<HTMLButtonElement>('button[aria-label="Open sheet for Diktiergerät"]')
      ?.click();
    expect(calls).toEqual(['select:b', 'open:b']);
  });
});
