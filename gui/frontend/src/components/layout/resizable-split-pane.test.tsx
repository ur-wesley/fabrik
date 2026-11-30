import { describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import { ResizableSplitPane } from './resizable-split-pane';

function renderPanes(collapsedIndices: readonly number[]): {
  readonly host: HTMLElement;
  readonly dispose: () => void;
  readonly sizesSeen: Array<readonly number[]>;
} {
  const sizesSeen: Array<readonly number[]> = [];
  const host = document.createElement('div');
  document.body.appendChild(host);
  const dispose = render(
    () => (
      <ResizableSplitPane
        defaultSizes={[20, 56, 24]}
        collapsedIndices={collapsedIndices}
        onSizesChange={(sizes) => {
          sizesSeen.push([...sizes]);
        }}
      >
        <div>left</div>
        <div>center</div>
        <div>right</div>
      </ResizableSplitPane>
    ),
    host,
  );
  return { host, dispose, sizesSeen };
}

function paneEl(host: HTMLElement, index: number): HTMLElement | null {
  return host.querySelector<HTMLElement>(`[data-testid="split-pane-${index}"]`);
}

describe('ResizableSplitPane collapse animation', () => {
  test('collapsed side panes glide to the icon rail while sizes stay intact', async () => {
    const { host, dispose, sizesSeen } = renderPanes([0, 2]);
    try {
      const left = paneEl(host, 0);
      const center = paneEl(host, 1);
      const right = paneEl(host, 2);
      expect(left?.style.getPropertyValue('flex-grow')).toBe('0');
      expect(left?.style.getPropertyValue('min-width')).toBe('2.5rem');
      expect(right?.style.getPropertyValue('flex-grow')).toBe('0');
      expect(right?.style.getPropertyValue('min-width')).toBe('2.5rem');
      const centerGrow = Number(center?.style.getPropertyValue('flex-grow'));
      expect(centerGrow).toBeGreaterThan(0);
      for (const pane of [left, center, right]) {
        expect(pane?.className).toContain('transition-[flex-grow,min-width]');
        expect(pane?.className).toContain('motion-reduce:transition-none');
        expect(pane?.className).toContain('duration-200');
      }
      await new Promise((resolve) => setTimeout(resolve, 0));
      // Collapse never rewrites the persisted size distribution.
      expect(sizesSeen.length).toBeGreaterThan(0);
      const last = sizesSeen[sizesSeen.length - 1];
      expect(last?.[0]).toBeCloseTo(20, 5);
      expect(last?.[1]).toBeCloseTo(56, 5);
      expect(last?.[2]).toBeCloseTo(24, 5);
      // No resize handles touch a collapsed pane.
      expect(host.querySelectorAll('[role="separator"]').length).toBe(0);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('expanded panes keep proportional flex-grow and both handles', () => {
    const { host, dispose } = renderPanes([]);
    try {
      expect(paneEl(host, 0)?.style.getPropertyValue('flex-grow')).toBe('20');
      expect(paneEl(host, 1)?.style.getPropertyValue('flex-grow')).toBe('56');
      expect(paneEl(host, 2)?.style.getPropertyValue('flex-grow')).toBe('24');
      expect(host.querySelectorAll('[role="separator"]').length).toBe(2);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('supports custom collapsedSizes such as 0px for rail-less sidebars', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <ResizableSplitPane defaultSizes={[27, 73]} collapsedIndices={[0]} collapsedSizes={['0px']}>
          <div>tree</div>
          <div>viewport</div>
        </ResizableSplitPane>
      ),
      host,
    );
    try {
      expect(paneEl(host, 0)?.style.getPropertyValue('flex-grow')).toBe('0');
      expect(paneEl(host, 0)?.style.getPropertyValue('min-width')).toBe('0px');
      expect(host.querySelectorAll('[role="separator"]').length).toBe(0);
    } finally {
      dispose();
      host.remove();
    }
  });
});
