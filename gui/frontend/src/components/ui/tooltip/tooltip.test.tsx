import { describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import {
  TOOLTIP_CONTENT_CLASS,
  Tooltip,
  TOOLTIP_OPEN_DELAY_MS,
  TOOLTIP_SKIP_DELAY_MS,
} from './tooltip';

// NOTE: content is not opened in these tests. Kobalte's focus-restore timer fires after
// unmount and trips happy-dom's Event realm check, which leaks into other test files.
describe('Tooltip', () => {
  test('uses one open delay with a short skip delay between tooltips', () => {
    expect(TOOLTIP_OPEN_DELAY_MS).toBe(400);
    expect(TOOLTIP_SKIP_DELAY_MS).toBeLessThan(TOOLTIP_OPEN_DELAY_MS);
  });

  test('content uses the floating surface, floating radius and meta text', () => {
    for (const token of [
      'surface-floating',
      'rounded-floating',
      'text-meta',
      'text-fg',
      'max-w-xs',
    ]) {
      expect(TOOLTIP_CONTENT_CLASS).toContain(token);
    }
  });

  test('wraps children in a span trigger without a native title', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);

    const dispose = render(
      () => (
        <Tooltip content="Open file">
          <button type="button">Open</button>
        </Tooltip>
      ),
      host,
    );

    try {
      const trigger = host.firstElementChild;
      expect(trigger?.tagName).toBe('SPAN');
      expect(trigger?.querySelector('button')).not.toBeNull();
      expect(host.querySelector('[title]')).toBeNull();
    } finally {
      dispose();
      host.remove();
    }
  });

  test('button triggers take the button element and its attributes', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);

    const dispose = render(
      () => (
        <Tooltip content="Save" triggerAs="button" triggerProps={{ 'aria-label': 'Save draft' }}>
          <span>S</span>
        </Tooltip>
      ),
      host,
    );

    try {
      const trigger = host.querySelector('button');
      expect(trigger).not.toBeNull();
      expect(trigger?.getAttribute('aria-label')).toBe('Save draft');
      expect(trigger?.getAttribute('title')).toBeNull();
    } finally {
      dispose();
      host.remove();
    }
  });
});
