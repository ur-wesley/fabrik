import { describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import { FlowSuggestChip, type FlowSuggestChipProps } from './flow-suggest-chip';

function mount(props: FlowSuggestChipProps): { host: HTMLDivElement; dispose: () => void } {
  const host = document.createElement('div');
  document.body.appendChild(host);
  const dispose = render(() => <FlowSuggestChip {...props} />, host);
  return {
    host,
    dispose: () => {
      dispose();
      host.remove();
    },
  };
}

describe('FlowSuggestChip', () => {
  test('renders the start label and calls onStart', () => {
    let started = 0;
    const { host, dispose } = mount({
      onStart: () => {
        started += 1;
      },
      onDismiss: () => {},
    });
    try {
      const start = Array.from(host.querySelectorAll('button')).find(
        (b) => b.textContent === 'Start build flow',
      );
      expect(start).toBeDefined();
      start?.click();
      expect(started).toBe(1);
    } finally {
      dispose();
    }
  });

  test('Not now calls onDismiss', () => {
    let dismissed = 0;
    const { host, dispose } = mount({
      onStart: () => {},
      onDismiss: () => {
        dismissed += 1;
      },
    });
    try {
      host.querySelector<HTMLButtonElement>('[aria-label="Not now"]')?.click();
      expect(dismissed).toBe(1);
    } finally {
      dispose();
    }
  });
});
