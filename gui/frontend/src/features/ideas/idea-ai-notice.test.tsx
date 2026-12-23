import { afterEach, describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import { IdeaAINotice } from './idea-ai-notice';

function buttonsNamed(text: string): HTMLButtonElement[] {
  return [...document.body.querySelectorAll<HTMLButtonElement>('button')].filter(
    (button) => button.textContent?.trim() === text,
  );
}

describe('IdeaAINotice', () => {
  let host: HTMLDivElement;
  let dispose: (() => void) | undefined;

  afterEach(() => {
    dispose?.();
    dispose = undefined;
    host.remove();
  });

  test('names the provider and forwards OK and Turn off', () => {
    host = document.createElement('div');
    document.body.appendChild(host);
    const actions: string[] = [];
    dispose = render(
      () => (
        <IdeaAINotice
          notice={{ provider: 'opencode', unavailable: '' }}
          onAction={(action) => actions.push(action)}
        />
      ),
      host,
    );
    expect(document.body.textContent).toContain(
      'Fabrik can tag and connect your ideas in the background. Text goes to OpenCode.',
    );
    buttonsNamed('OK')[0]?.click();
    buttonsNamed('Turn off')[0]?.click();
    expect(actions).toEqual(['ok', 'off']);
  });

  test('only says so when no provider is available', () => {
    host = document.createElement('div');
    document.body.appendChild(host);
    const actions: string[] = [];
    dispose = render(
      () => (
        <IdeaAINotice
          notice={{ provider: '', unavailable: 'Provider is not installed' }}
          onAction={(action) => actions.push(action)}
        />
      ),
      host,
    );
    expect(document.body.textContent).toContain('Background AI is not available right now.');
    expect(document.body.textContent).toContain('Provider is not installed');
    expect(buttonsNamed('Turn off')).toEqual([]);
    buttonsNamed('OK')[0]?.click();
    expect(actions).toEqual(['ok']);
  });
});
