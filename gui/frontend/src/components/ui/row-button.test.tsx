import { describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import { RowButton } from './row-button';

describe('RowButton', () => {
  test('renders a full-width type=button row with the row hover and caller classes', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <RowButton class="px-2 py-1 text-fg" data-testid="row">
          Row
        </RowButton>
      ),
      host,
    );
    try {
      const btn = host.querySelector('button');
      expect(btn?.getAttribute('type')).toBe('button');
      expect(btn?.getAttribute('data-testid')).toBe('row');
      for (const token of [
        'w-full',
        'flex',
        'items-center',
        'rounded-control',
        'hover:bg-fg/6',
        'px-2',
      ]) {
        expect(btn?.classList.contains(token)).toBe(true);
      }
      expect(btn?.textContent).toBe('Row');
    } finally {
      dispose();
      host.remove();
    }
  });

  test('caller class overrides the default radius', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <RowButton class="rounded-card">Card</RowButton>, host);
    try {
      const btn = host.querySelector('button');
      expect(btn?.classList.contains('rounded-card')).toBe(true);
      expect(btn?.classList.contains('rounded-control')).toBe(false);
    } finally {
      dispose();
      host.remove();
    }
  });
});
