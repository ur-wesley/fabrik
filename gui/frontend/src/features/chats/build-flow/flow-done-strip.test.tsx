import { describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import { FlowDoneStrip, type FlowDoneStripProps } from './flow-done-strip';

function mount(props: FlowDoneStripProps): { host: HTMLDivElement; dispose: () => void } {
  const host = document.createElement('div');
  document.body.appendChild(host);
  const dispose = render(() => <FlowDoneStrip {...props} />, host);
  return {
    host,
    dispose: () => {
      dispose();
      host.remove();
    },
  };
}

describe('FlowDoneStrip', () => {
  test('shows the shipped text and the canvas button only when there is a root', () => {
    const without = mount({ hasRoot: false, onOpenCanvas: () => {}, onDismiss: () => {} });
    try {
      expect(without.host.textContent).toContain('Shipped');
      expect(without.host.querySelector('[aria-label="Show on Canvas"]')).toBeNull();
    } finally {
      without.dispose();
    }

    const withRoot = mount({ hasRoot: true, onOpenCanvas: () => {}, onDismiss: () => {} });
    try {
      expect(withRoot.host.querySelector('[aria-label="Show on Canvas"]')).not.toBeNull();
    } finally {
      withRoot.dispose();
    }
  });

  test('Dismiss calls onDismiss and Show on Canvas calls onOpenCanvas', () => {
    let opened = 0;
    let dismissed = 0;
    const { host, dispose } = mount({
      hasRoot: true,
      onOpenCanvas: () => {
        opened += 1;
      },
      onDismiss: () => {
        dismissed += 1;
      },
    });
    try {
      host.querySelector<HTMLButtonElement>('[aria-label="Show on Canvas"]')?.click();
      host.querySelector<HTMLButtonElement>('[aria-label="Dismiss"]')?.click();
      expect(opened).toBe(1);
      expect(dismissed).toBe(1);
    } finally {
      dispose();
    }
  });
});
