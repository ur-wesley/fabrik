import { describe, expect, test } from 'bun:test';
import { createSignal } from 'solid-js';
import { render } from 'solid-js/web';
import type { ChatOutlineTurn } from '../../../components/agent-stream/chat-outline';
import { ChatContextOutline } from './chat-context-outline';

const SAMPLE_TURNS: readonly ChatOutlineTurn[] = [
  {
    index: 1,
    anchorId: 'u-1',
    prompt: 'Design outline view',
    timeLabel: '10:00',
    isLive: false,
    headings: [
      { anchorId: 'a-1:h:0', level: 1, text: 'Architecture' },
      { anchorId: 'a-1:h:1', level: 2, text: 'Scroll Spy' },
    ],
  },
  {
    index: 2,
    anchorId: 'u-2',
    prompt: 'Verify gates',
    timeLabel: '10:05',
    isLive: true,
    headings: [{ anchorId: 'a-2:h:0', level: 2, text: 'Test Plan' }],
  },
];

describe('ChatContextOutline', () => {
  test('renders turns and headings, filters by query, and invokes onJump', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const [activeId, setActiveId] = createSignal<string | null>('a-1:h:1');
    const jumped: string[] = [];

    const dispose = render(
      () => (
        <ChatContextOutline
          turns={SAMPLE_TURNS}
          activeAnchorId={activeId()}
          onJump={(id) => jumped.push(id)}
        />
      ),
      host,
    );
    try {
      expect(host.textContent).toContain('Design outline view');
      expect(host.textContent).toContain('Architecture');
      expect(host.textContent).toContain('Scroll Spy');
      expect(host.textContent).toContain('Test Plan');

      const activeBtn = host.querySelector('button[aria-current="location"]');
      expect(activeBtn?.textContent).toContain('Scroll Spy');

      const headingBtn = [...host.querySelectorAll('button')].find((b) =>
        b.textContent?.includes('Test Plan'),
      );
      headingBtn?.click();
      expect(jumped).toEqual(['a-2:h:0']);

      const input = host.querySelector<HTMLInputElement>('#chat-outline-filter');
      if (input !== null) {
        input.value = 'architecture';
        input.dispatchEvent(new window.Event('input', { bubbles: true }));
      }
      expect(host.textContent).toContain('Architecture');
      expect(host.textContent).not.toContain('Test Plan');

      setActiveId('u-1');
    } finally {
      dispose();
      host.remove();
    }
  });

  test('starts collapsed when there are no turns and reveals the empty state on expand', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <ChatContextOutline turns={[]} onJump={() => {}} />, host);
    try {
      const trigger = host.querySelector('button[aria-expanded]');
      expect(trigger?.getAttribute('aria-expanded')).toBe('false');
      expect(host.textContent).toContain('Outline');
      expect(host.textContent).toContain('0');
      expect(host.textContent).not.toContain('No messages yet');

      (trigger as HTMLButtonElement).click();
      expect(trigger?.getAttribute('aria-expanded')).toBe('true');
      expect(host.textContent).toContain('No messages yet');
      expect(host.querySelector('#chat-outline-filter')).toBeNull();
    } finally {
      dispose();
      host.remove();
    }
  });
});
