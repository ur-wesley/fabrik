import { describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import { RowButton } from './row-button';

describe('RowButton', () => {
  test('renders native button when draggable is omitted or false', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <RowButton>Plain Row</RowButton>, host);
    try {
      const btn = host.querySelector('button');
      expect(btn).not.toBeNull();
      expect(btn?.getAttribute('type')).toBe('button');
      expect(host.querySelector('[role="button"]')).toBeNull();
    } finally {
      dispose();
      host.remove();
    }
  });

  test('renders accessible div[role="button"] when draggable is true and supports keyboard activation', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    let clicks = 0;
    const dispose = render(
      () => (
        <RowButton
          draggable={true}
          onClick={() => {
            clicks += 1;
          }}
        >
          Draggable Row
        </RowButton>
      ),
      host,
    );
    try {
      expect(host.querySelector('button')).toBeNull();
      const row = host.querySelector<HTMLElement>('[role="button"]');
      expect(row).not.toBeNull();
      expect(row?.getAttribute('draggable')).toBe('true');
      expect(row?.getAttribute('tabindex')).toBe('0');

      row?.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }));
      row?.dispatchEvent(new KeyboardEvent('keydown', { key: ' ', bubbles: true }));
      expect(clicks).toBe(2);
    } finally {
      dispose();
      host.remove();
    }
  });
});
