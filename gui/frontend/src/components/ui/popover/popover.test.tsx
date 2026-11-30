import { describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import {
  PopoverBody,
  PopoverContent,
  PopoverFooter,
  PopoverHeader,
  PopoverRoot,
  PopoverTrigger,
} from './index';

async function waitFor<T>(find: () => T | null, timeoutMs = 3000): Promise<T> {
  const started = Date.now();
  for (;;) {
    const found = find();
    if (found !== null) {
      return found;
    }
    if (Date.now() - started > timeoutMs) {
      throw new Error('Timed out waiting for the popover to open');
    }
    await new Promise((resolve) => setTimeout(resolve, 10));
  }
}

describe('themed popover primitives', () => {
  test('header renders title and close button with shared classes', async () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <PopoverRoot open>
          <PopoverTrigger data-testid="pop-trigger">Open</PopoverTrigger>
          <PopoverContent size="sm">
            <PopoverHeader title="Quick filters" description="Narrow the list" showClose />
            <PopoverBody>
              <p>Body text</p>
            </PopoverBody>
            <PopoverFooter>
              <button type="button">Apply</button>
            </PopoverFooter>
          </PopoverContent>
        </PopoverRoot>
      ),
      host,
    );
    try {
      const title = await waitFor(() => document.body.querySelector<HTMLElement>('p.text-title'));
      expect(title.textContent).toBe('Quick filters');
      expect(title.className.split(/\s+/)).toContain('text-title');
      expect(title.className.split(/\s+/)).toContain('text-fg');

      const content = title.closest('[role="dialog"]');
      expect(content).not.toBeNull();
      const contentClasses = (content as Element).className.split(/\s+/);
      expect(contentClasses).toContain('surface-floating');
      expect(contentClasses).toContain('rounded-floating');
      expect(contentClasses).toContain('w-72');
      expect(contentClasses).toContain('text-pop-fg');

      const close = document.body.querySelector('button[aria-label="Close"]');
      expect(close).not.toBeNull();
      expect(close?.querySelector('.i-mdi-close')).not.toBeNull();
      expect(document.body.textContent).toContain('Body text');
      expect(document.body.textContent).toContain('Apply');
    } finally {
      dispose();
      host.remove();
    }
  });

  test('header hides close button unless requested', async () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <PopoverRoot open>
          <PopoverTrigger>Open</PopoverTrigger>
          <PopoverContent>
            <PopoverHeader title="No close" />
          </PopoverContent>
        </PopoverRoot>
      ),
      host,
    );
    try {
      await waitFor(() => document.body.querySelector('p.text-title'));
      expect(document.body.querySelector('button[aria-label="Close"]')).toBeNull();
    } finally {
      dispose();
      host.remove();
    }
  });
});
