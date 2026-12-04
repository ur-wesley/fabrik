import { describe, expect, mock, test } from 'bun:test';
import { render } from 'solid-js/web';
import { ChatTurnRail, type ConversationTurn } from './chat-turn-rail';

const SAMPLE_TURNS: readonly ConversationTurn[] = [
  {
    index: 1,
    total: 2,
    anchorId: 'turn-1',
    prompt: 'check the deployment state of this app',
    preview: 'Thinking · Checking deployment state and logs.',
    timeLabel: '18:47',
  },
  {
    index: 2,
    total: 2,
    anchorId: 'turn-2',
    prompt: 'summarize the latest error',
    preview: 'Found one warning in container startup.',
    timeLabel: '18:49',
  },
];

describe('ChatTurnRail', () => {
  test('renders only the turn preview card on hover without a redundant tooltip wrapper', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const onJumpToTurn = mock((_anchorId: string) => {});

    const dispose = render(
      () => <ChatTurnRail turns={SAMPLE_TURNS} activeIndex={1} onJumpToTurn={onJumpToTurn} />,
      host,
    );

    try {
      const nav = host.querySelector('nav[aria-label="Conversation turns"]');
      expect(nav).not.toBeNull();

      const btn = nav?.querySelector<HTMLButtonElement>('[data-turn-dot="1"]');
      expect(btn).not.toBeNull();
      expect(btn?.tagName).toBe('BUTTON');
      expect(btn?.parentElement === nav).toBe(true);
      expect(btn?.getAttribute('aria-label')).toBe('Jump to turn 1 of 2');
      expect(btn?.getAttribute('title')).toBeNull();

      btn?.dispatchEvent(new window.MouseEvent('mouseenter', { bubbles: true }));

      const preview = host.querySelector('[data-turn-preview="true"]');
      expect(preview).not.toBeNull();
      expect(preview?.textContent).toContain('check the deployment state of this app');
      expect(preview?.textContent).toContain('Thinking · Checking deployment state and logs.');
      expect(preview?.textContent).toContain('1 of 2');
      expect(preview?.textContent).toContain('18:47');
      expect(document.body.querySelector('[role="tooltip"]')).toBeNull();

      btn?.dispatchEvent(new window.MouseEvent('mouseleave', { bubbles: true }));
      expect(host.querySelector('[data-turn-preview="true"]')).toBeNull();

      btn?.click();
      expect(onJumpToTurn).toHaveBeenCalledTimes(1);
      expect(onJumpToTurn).toHaveBeenCalledWith('turn-1');
    } finally {
      dispose();
      host.remove();
    }
  });
});
