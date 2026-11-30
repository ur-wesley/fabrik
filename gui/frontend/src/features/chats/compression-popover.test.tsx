import { describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import { CompressionPopover } from './compression-popover';

async function waitFor<T>(find: () => T | null, timeoutMs = 3000): Promise<T> {
  const started = Date.now();
  for (;;) {
    const found = find();
    if (found !== null) {
      return found;
    }
    if (Date.now() - started > timeoutMs) {
      throw new Error('Timed out waiting for CompressionPopover element');
    }
    await new Promise((resolve) => setTimeout(resolve, 10));
  }
}

describe('CompressionPopover', () => {
  test('opens configuration popup and shows help info on hover/focus', async () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <CompressionPopover />, host);
    try {
      const trigger = await waitFor(() =>
        host.querySelector<HTMLButtonElement>('[data-testid="compression-popover-trigger"]'),
      );
      trigger.click();

      const panel = await waitFor(() =>
        document.body.querySelector<HTMLElement>('[data-testid="compression-popover-content"]'),
      );
      expect(panel.textContent).toContain('In: Trim-2 inputs');
      expect(panel.textContent).toContain('Out: Caveman replies');

      const helpTrigger = await waitFor(() =>
        document.body.querySelector<HTMLButtonElement>('[data-testid="compression-help-trigger"]'),
      );
      helpTrigger.dispatchEvent(new Event('pointerenter', { bubbles: true }));
      helpTrigger.dispatchEvent(new FocusEvent('focus', { bubbles: true }));

      const helpPanel = await waitFor(() =>
        document.body.querySelector<HTMLElement>('[data-testid="compression-help-content"]'),
      );
      expect(helpPanel.textContent).toContain('How Compression Works');
    } finally {
      dispose();
      host.remove();
    }
  });
});
