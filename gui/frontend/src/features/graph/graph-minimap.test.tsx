import { describe, expect, test } from 'bun:test';
import { createSignal } from 'solid-js';
import { render } from 'solid-js/web';
import { GraphMinimap } from './graph-minimap';

const NODES = [
  { id: 'a', x: 0, y: 0, w: 100, h: 40, kind: 'task' },
  { id: 'b', x: 200, y: 120, w: 100, h: 40, kind: 'spec' },
] as const;

const VIEWPORT = { x: 0, y: 0, width: 800, height: 600 };

describe('GraphMinimap quick actions', () => {
  test('renders layout + fit buttons with aria labels and triggers handlers', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    let layouts = 0;
    let fits = 0;
    let navigations = 0;
    const dispose = render(
      () => (
        <GraphMinimap
          nodes={[...NODES]}
          edges={[]}
          viewport={VIEWPORT}
          onNavigate={() => {
            navigations += 1;
          }}
          onAutoLayout={() => {
            layouts += 1;
          }}
          onCenterFit={() => {
            fits += 1;
          }}
        />
      ),
      host,
    );
    try {
      const layoutBtn = host.querySelector('button[aria-label="Minimap auto layout"]');
      const fitBtn = host.querySelector('button[aria-label="Minimap center and fit"]');
      expect(layoutBtn).not.toBeNull();
      expect(fitBtn).not.toBeNull();

      layoutBtn?.dispatchEvent(new MouseEvent('click', { bubbles: true }));
      fitBtn?.dispatchEvent(new MouseEvent('click', { bubbles: true }));
      expect(layouts).toBe(1);
      expect(fits).toBe(1);
      // Action clicks stop propagation; navigation fires only via SVG clicks.
      expect(navigations).toBe(0);

      const group = host.querySelector('[aria-label="Minimap quick actions"]');
      expect(group).not.toBeNull();
    } finally {
      dispose();
      host.remove();
    }
  });

  test('omits quick actions when handlers are absent and disables layout while layouting', () => {
    const bare = document.createElement('div');
    document.body.appendChild(bare);
    const disposeBare = render(
      () => <GraphMinimap nodes={[...NODES]} edges={[]} viewport={VIEWPORT} />,
      bare,
    );
    try {
      expect(bare.querySelector('[aria-label="Minimap quick actions"]')).toBeNull();
    } finally {
      disposeBare();
      bare.remove();
    }

    const busy = document.createElement('div');
    document.body.appendChild(busy);
    const disposeBusy = render(
      () => (
        <GraphMinimap
          nodes={[...NODES]}
          edges={[]}
          viewport={VIEWPORT}
          layouting
          onAutoLayout={() => {}}
        />
      ),
      busy,
    );
    try {
      const layoutBtn = busy.querySelector('button[aria-label="Minimap auto layout"]');
      expect(layoutBtn?.hasAttribute('disabled')).toBe(true);
    } finally {
      disposeBusy();
      busy.remove();
    }
  });
});

describe('GraphMinimap collapse chrome', () => {
  test('minimize collapses to expand pill and restores; navigate never fires', async () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    let navigations = 0;
    const dispose = render(
      () => (
        <GraphMinimap
          nodes={[...NODES]}
          edges={[]}
          viewport={VIEWPORT}
          onNavigate={() => {
            navigations += 1;
          }}
        />
      ),
      host,
    );
    try {
      const minimizeBtn = host.querySelector('button[aria-label="Minimize minimap"]');
      expect(minimizeBtn).not.toBeNull();
      expect(minimizeBtn?.getAttribute('aria-expanded')).toBe('true');

      minimizeBtn?.dispatchEvent(new MouseEvent('click', { bubbles: true }));
      expect(navigations).toBe(0);
      expect(host.querySelector('svg')).toBeNull();
      await new Promise((resolve) => setTimeout(resolve, 10));

      const expandBtn = host.querySelector('button[aria-label="Expand minimap"]');
      expect(expandBtn).not.toBeNull();
      expect(expandBtn?.getAttribute('aria-expanded')).toBe('false');
      expect(document.activeElement).toBe(expandBtn);

      expandBtn?.dispatchEvent(new MouseEvent('click', { bubbles: true }));
      expect(navigations).toBe(0);
      await new Promise((resolve) => setTimeout(resolve, 10));
      const restored = host.querySelector('button[aria-label="Minimize minimap"]');
      expect(restored).not.toBeNull();
      expect(restored?.getAttribute('aria-expanded')).toBe('true');
      expect(document.activeElement).toBe(restored);
      expect(host.querySelector('svg')).not.toBeNull();
    } finally {
      dispose();
      host.remove();
    }
  });

  test('minimize affordance is visible with zero nodes', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <GraphMinimap nodes={[]} edges={[]} viewport={VIEWPORT} />, host);
    try {
      const minimizeBtn = host.querySelector('button[aria-label="Minimize minimap"]');
      expect(minimizeBtn).not.toBeNull();
      minimizeBtn?.dispatchEvent(new MouseEvent('click', { bubbles: true }));
      const expandBtn = host.querySelector('button[aria-label="Expand minimap"]');
      expect(expandBtn).not.toBeNull();
      expect(host.querySelector('svg')).toBeNull();
    } finally {
      dispose();
      host.remove();
    }
  });

  test('controlled minimized prop collapses and onMinimizedChange fires on minimize', async () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    let navigations = 0;
    const changes: boolean[] = [];
    const [minimized, setMinimized] = createSignal(false);
    const dispose = render(
      () => (
        <GraphMinimap
          nodes={[...NODES]}
          edges={[]}
          viewport={VIEWPORT}
          minimized={minimized()}
          onMinimizedChange={(next) => {
            changes.push(next);
            setMinimized(next);
          }}
          onNavigate={() => {
            navigations += 1;
          }}
        />
      ),
      host,
    );
    try {
      const minimizeBtn = host.querySelector('button[aria-label="Minimize minimap"]');
      expect(minimizeBtn).not.toBeNull();
      expect(minimizeBtn?.getAttribute('aria-expanded')).toBe('true');

      minimizeBtn?.dispatchEvent(new MouseEvent('click', { bubbles: true }));
      expect(changes).toEqual([true]);
      expect(navigations).toBe(0);
      await new Promise((resolve) => setTimeout(resolve, 10));

      const expandBtn = host.querySelector('button[aria-label="Expand minimap"]');
      expect(expandBtn).not.toBeNull();
      expect(expandBtn?.getAttribute('aria-expanded')).toBe('false');
      expect(host.querySelector('svg')).toBeNull();
      expect(document.activeElement).toBe(expandBtn);

      expandBtn?.dispatchEvent(new MouseEvent('click', { bubbles: true }));
      expect(changes).toEqual([true, false]);
      expect(navigations).toBe(0);
      await new Promise((resolve) => setTimeout(resolve, 10));
      const restored = host.querySelector('button[aria-label="Minimize minimap"]');
      expect(restored).not.toBeNull();
      expect(host.querySelector('svg')).not.toBeNull();
      expect(document.activeElement).toBe(restored);
    } finally {
      dispose();
      host.remove();
    }
  });
});
