import { afterEach, describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import type { Idea } from '../../types/ideas';
import { IdeaDetails } from './idea-details';
import type { IdeaNeighbour } from './idea-chat';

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

const neighbour: IdeaNeighbour = {
  idea: makeIdea({ id: 'b', body: 'Diktiergerät', label: 'Diktiergerät' }),
  state: 'suggested',
  relation: 'same_problem',
  reason: 'Beide wollen Sprache schnell in Text verwandeln.',
};

function buttonsNamed(root: ParentNode, text: string): HTMLButtonElement[] {
  return [...root.querySelectorAll<HTMLButtonElement>('button')].filter(
    (button) => button.textContent?.trim() === text,
  );
}

describe('IdeaDetails', () => {
  let host: HTMLDivElement;
  let dispose: (() => void) | undefined;

  afterEach(() => {
    dispose?.();
    dispose = undefined;
    host.remove();
  });

  test('shows full text, tags, connections with reasons and the open question', () => {
    host = document.createElement('div');
    document.body.appendChild(host);
    dispose = render(
      () => (
        <IdeaDetails
          idea={makeIdea({ question: 'Was wäre die kleinste Version?' })}
          neighbours={[neighbour]}
          nudges={null}
          onAskNudges={() => undefined}
          onAnswer={() => undefined}
          onUseDirection={() => undefined}
          onOpenSheet={() => {}}
          onThinkFurther={() => {}}
          onTurnIntoTask={() => {}}
          onAddToCanvas={() => {}}
          onLink={() => {}}
          onUnlink={() => {}}
          onAddTag={() => {}}
          onRemoveTag={() => {}}
          onDismissQuestion={() => {}}
          onDelete={() => {}}
        />
      ),
      host,
    );
    const text = host.textContent ?? '';
    expect(text).toContain('Beim Joggen kommen mir die besten Ideen.');
    expect(text).toContain('eingabe');
    expect(text).toContain('Diktiergerät');
    expect(text).toContain('same problem');
    expect(text).toContain('Beide wollen Sprache schnell in Text verwandeln.');
    expect(text).toContain('Was wäre die kleinste Version?');
  });

  test('forwards actions and adds a trimmed tag', () => {
    host = document.createElement('div');
    document.body.appendChild(host);
    const calls: string[] = [];
    dispose = render(
      () => (
        <IdeaDetails
          idea={makeIdea()}
          neighbours={[neighbour]}
          nudges={null}
          onAskNudges={() => undefined}
          onAnswer={() => undefined}
          onUseDirection={() => undefined}
          onOpenSheet={(id) => calls.push(`open:${id}`)}
          onThinkFurther={(id) => calls.push(`think:${id}`)}
          onTurnIntoTask={(id) => calls.push(`task:${id}`)}
          onAddToCanvas={(id) => calls.push(`canvas:${id}`)}
          onLink={() => {}}
          onUnlink={() => {}}
          onAddTag={(id, name) => calls.push(`tag:${id}:${name}`)}
          onRemoveTag={(id, name) => calls.push(`untag:${id}:${name}`)}
          onDismissQuestion={(id) => calls.push(`dismiss:${id}`)}
          onDelete={(id) => calls.push(`delete:${id}`)}
        />
      ),
      host,
    );
    buttonsNamed(host, 'Open sheet')[0]?.click();
    buttonsNamed(host, 'Think further')[0]?.click();
    buttonsNamed(host, 'Turn into task')[0]?.click();
    buttonsNamed(host, 'Add to canvas')[0]?.click();
    buttonsNamed(host, 'Delete')[0]?.click();
    buttonsNamed(host, 'Add tag')[0]?.click();
    const input = host.querySelector<HTMLInputElement>('input[aria-label="Add tag"]');
    if (input !== null) {
      input.value = '  #Neu  ';
      input.dispatchEvent(new Event('input', { bubbles: true }));
    }
    buttonsNamed(host, 'Add tag')[0]?.click();
    host.querySelector<HTMLButtonElement>('button[aria-label="Remove tag eingabe"]')?.click();

    expect(calls).toContain('open:a');
    expect(calls).toContain('think:a');
    expect(calls).toContain('task:a');
    expect(calls).toContain('canvas:a');
    expect(calls).toContain('delete:a');
    expect(calls).toContain('tag:a:#Neu');
    expect(calls).toContain('untag:a:eingabe');
  });

  test('asks before starting a chat with a private idea', () => {
    host = document.createElement('div');
    document.body.appendChild(host);
    const calls: string[] = [];
    dispose = render(
      () => (
        <IdeaDetails
          idea={makeIdea({ private: true })}
          neighbours={[]}
          nudges={null}
          onAskNudges={() => undefined}
          onAnswer={() => undefined}
          onUseDirection={() => undefined}
          onOpenSheet={() => {}}
          onThinkFurther={(id) => calls.push(`think:${id}`)}
          onTurnIntoTask={() => {}}
          onAddToCanvas={() => {}}
          onLink={() => {}}
          onUnlink={() => {}}
          onAddTag={() => {}}
          onRemoveTag={() => {}}
          onDismissQuestion={() => {}}
          onDelete={() => {}}
        />
      ),
      host,
    );
    buttonsNamed(host, 'Think further')[0]?.click();
    expect(calls).toEqual([]);
    expect(document.body.textContent).toContain('Start a chat with this private idea?');
    const start = [...document.body.querySelectorAll<HTMLButtonElement>('button')].find(
      (button) => button.textContent?.trim() === 'Start chat',
    );
    start?.click();
    expect(calls).toEqual(['think:a']);
  });
});
