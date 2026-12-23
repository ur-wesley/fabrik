import { afterEach, describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import type { Idea } from '../../types/ideas';
import { IdeaReview } from './idea-review';

function makeIdea(id: string, label: string): Idea {
  return {
    id,
    sheet_id: 'is-1',
    position: 0,
    body: `${label} Text`,
    label,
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
    tags: [],
    revision: 1,
    private: false,
    pinned: false,
  };
}

describe('IdeaReview', () => {
  let host: HTMLDivElement;
  let dispose: (() => void) | undefined;

  afterEach(() => {
    dispose?.();
    dispose = undefined;
    host.remove();
  });

  test('shows the three ideas and forwards Keep, Think further, Let go and close', () => {
    host = document.createElement('div');
    document.body.appendChild(host);
    const calls: string[] = [];
    dispose = render(
      () => (
        <IdeaReview
          open={true}
          ideas={[makeIdea('a', 'Alt eins'), makeIdea('b', 'Alt zwei'), makeIdea('c', 'Alt drei')]}
          onClose={() => calls.push('close')}
          onKeep={(id) => calls.push(`keep:${id}`)}
          onThinkFurther={(id) => calls.push(`think:${id}`)}
          onLetGo={(id) => calls.push(`letgo:${id}`)}
        />
      ),
      host,
    );
    expect(document.body.textContent).toContain('Alt eins');
    expect(document.body.textContent).toContain('Alt zwei');
    expect(document.body.textContent).toContain('Alt drei');
    const buttons = [...document.body.querySelectorAll<HTMLButtonElement>('button')];
    buttons.find((button) => button.textContent?.trim() === 'Keep')?.click();
    buttons.find((button) => button.textContent?.trim() === 'Let go')?.click();
    buttons.filter((button) => button.textContent?.trim() === 'Think further')[0]?.click();
    expect(calls).toEqual(['keep:a', 'letgo:a', 'think:a']);
  });
});
