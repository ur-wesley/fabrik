import { describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import { AgentPickerPopover } from './agent-picker-popover';

async function waitFor<T>(find: () => T | null, timeoutMs = 3000): Promise<T> {
  const started = Date.now();
  for (;;) {
    const found = find();
    if (found !== null) {
      return found;
    }
    if (Date.now() - started > timeoutMs) {
      throw new Error('Timed out waiting for the agent picker');
    }
    await new Promise((resolve) => setTimeout(resolve, 10));
  }
}

describe('AgentPickerPopover', () => {
  test('opens a cmdk list and reports the picked agent', async () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const picked: string[] = [];
    const dispose = render(
      () => (
        <AgentPickerPopover
          agent="canvas"
          onAgentChange={(value) => {
            picked.push(value);
          }}
        />
      ),
      host,
    );
    try {
      const trigger = await waitFor(() =>
        host.querySelector<HTMLButtonElement>('button[aria-label="Select primary agent"]'),
      );
      trigger.click();
      const list = await waitFor(() => document.body.querySelector('[cmdk-root]'));
      expect(list.querySelector('[role="listbox"]')).not.toBeNull();
      expect(host.querySelector('[data-agent-glyph="canvas"]')).not.toBeNull();
      expect(list.querySelector('[data-agent-glyph="discuss"]')).not.toBeNull();
      const items = list.querySelectorAll<HTMLElement>('[cmdk-item]');
      expect(items.length).toBeGreaterThan(1);
      const discuss = await waitFor(() =>
        document.body.querySelector<HTMLElement>('[cmdk-item][data-value="discuss"]'),
      );
      discuss.click();
      expect(picked).toEqual(['discuss']);
      // Let Kobalte finish its close/presence cycle before tearing the tree down.
      await new Promise((resolve) => setTimeout(resolve, 100));
    } finally {
      dispose();
      host.remove();
    }
  });
});
