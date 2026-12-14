import { describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import { installNativeContextMenuSuppression } from '../../lib/native-context-menu';
import type { CanvasEdge, CanvasThought } from '../../types/canvas';
import { DEFAULT_GRAPH_PREFS } from './graph-background';
import { GraphCard } from './graph-card';
import { getGraphNodeMenuItems } from './graph-node-context-menu';
import { collectSubtreeIds } from './graph-tree-ops';
import { createNodeGeometryStore } from './node-geometry-store';
import { useGraphViewport } from './use-graph-viewport';

function makeThought(kind: string): CanvasThought {
  return {
    id: `th-${kind}`,
    board_id: 'b-1',
    kind,
    title: `${kind} thought`,
    body: '',
    file_refs_json: '[]',
    meta_json: '{}',
    issue_id: null,
    created_at: '',
    updated_at: '',
  };
}

async function waitForMenuItem(timeoutMs = 3000): Promise<Element> {
  const started = Date.now();
  for (;;) {
    const item = document.body.querySelector('[role="menuitem"]');
    if (item !== null) {
      return item;
    }
    if (Date.now() - started > timeoutMs) {
      throw new Error('Timed out waiting for the graph node context menu to open');
    }
    await new Promise((resolve) => setTimeout(resolve, 10));
  }
}

function fireContextMenu(target: EventTarget): MouseEvent {
  const event = new MouseEvent('contextmenu', {
    bubbles: true,
    cancelable: true,
    clientX: 60,
    clientY: 80,
  });
  target.dispatchEvent(event);
  return event;
}

function menuLabels(): readonly string[] {
  return Array.from(document.body.querySelectorAll('[role="menuitem"]')).map(
    (item) => item.textContent ?? '',
  );
}

function menuItemByLabel(label: string): Element {
  const item = Array.from(document.body.querySelectorAll('[role="menuitem"]')).find((candidate) =>
    (candidate.textContent ?? '').includes(label),
  );
  if (item === undefined) {
    throw new Error(`Menu item not found: ${label}`);
  }
  return item;
}

/**
 * Kobalte commits a menu item on `pointerup` (button 0) or Enter/Space keydown,
 * not on `click`, so dispatch the real commit event the menu listens for.
 */
function activateMenuItem(item: Element): void {
  item.dispatchEvent(new PointerEvent('pointerup', { bubbles: true, button: 0 }));
}

function makeEdge(from: string, to: string, kind: string): CanvasEdge {
  return {
    id: `edge-${from}-${to}-${kind}`,
    board_id: 'b-1',
    from_id: from,
    to_id: to,
    kind,
    created_at: '',
    confidence: 1,
    auto_linked: false,
  };
}

async function waitForText(items: readonly string[], timeoutMs = 3000): Promise<void> {
  const started = Date.now();
  for (;;) {
    if (items.length > 0) {
      return;
    }
    if (Date.now() - started > timeoutMs) {
      throw new Error('Timed out waiting for the copied clipboard text');
    }
    await new Promise((resolve) => setTimeout(resolve, 10));
  }
}

function cleanup(host: HTMLElement, dispose: () => void, uninstall: () => void): void {
  dispose();
  host.remove();
  for (const portal of Array.from(document.body.querySelectorAll('[role="menu"]'))) {
    portal.remove();
  }
  uninstall();
}

describe('getGraphNodeMenuItems kind gates', () => {
  test('feature shows Split and hides Form Feature', () => {
    const items = getGraphNodeMenuItems('feature', {
      onMakeFeature: () => {},
      onSplit: () => {},
    });
    const labels = items.map((item) => item.label);
    expect(labels).toContain('Split into Tasks');
    expect(labels.some((label) => label.includes('Form'))).toBe(false);
  });

  test('note shows Form Feature and hides Split', () => {
    const items = getGraphNodeMenuItems('note', {
      onMakeFeature: () => {},
      onSplit: () => {},
    });
    const labels = items.map((item) => item.label);
    expect(labels).toContain('Form Feature');
    expect(labels.some((label) => label.includes('Split'))).toBe(false);
  });

  test('discuss shows Roll up', () => {
    const items = getGraphNodeMenuItems('discuss', { onRollup: () => {} });
    expect(items.map((item) => item.label)).toContain('Roll up Outcome');
  });

  test('missing callback omits its item', () => {
    const items = getGraphNodeMenuItems('feature', {});
    expect(items).toEqual([]);
  });
});

describe('GraphCard node context menu', () => {
  test('right-click opens the menu with a kind-gated item and changes no selection', async () => {
    const selections: string[] = [];
    let splits = 0;
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <GraphCard
          thought={makeThought('feature')}
          onSelect={(id) => selections.push(id)}
          onToggleSelect={(id) => selections.push(`toggle:${id}`)}
          onSplit={() => {
            splits += 1;
          }}
        />
      ),
      host,
    );
    // Production order: render first, then install suppression.
    const uninstallSuppression = installNativeContextMenuSuppression();
    try {
      const card = host.querySelector('[data-thought-id="th-feature"]');
      expect(card).not.toBeNull();
      const event = fireContextMenu(card as Element);
      expect(event.defaultPrevented).toBe(true);

      const firstItem = await waitForMenuItem();
      expect(firstItem.textContent).toContain('Split into Tasks');

      const labels = menuLabels();
      expect(labels.some((label) => label.includes('Split into Tasks'))).toBe(true);
      expect(labels.some((label) => label.includes('Form'))).toBe(false);

      // Right-click must not change selection (no select, no toggle).
      expect(selections).toEqual([]);
    } finally {
      cleanup(host, dispose, uninstallSuppression);
    }
    expect(splits).toBe(0);
  });

  test('keyboard contextmenu on the focused card opens the same menu', async () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => <GraphCard thought={makeThought('discuss')} onRollup={() => {}} />,
      host,
    );
    const uninstallSuppression = installNativeContextMenuSuppression();
    try {
      const card = host.querySelector('[data-thought-id="th-discuss"]') as HTMLElement;
      expect(card).not.toBeNull();
      card.focus();
      expect(document.activeElement).toBe(card);
      // Browsers fire `contextmenu` on the focused element for the
      // ContextMenu key / Shift+F10; Kobalte opens from that event.
      fireContextMenu(card);
      const firstItem = await waitForMenuItem();
      expect(firstItem.textContent).toContain('Roll up');
      expect(menuLabels().some((label) => label.includes('Roll up'))).toBe(true);
    } finally {
      cleanup(host, dispose, uninstallSuppression);
    }
  });

  test('clicking a menu item runs its bound callback with the thought id', async () => {
    const splitIds: string[] = [];
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => <GraphCard thought={makeThought('feature')} onSplit={(id) => splitIds.push(id)} />,
      host,
    );
    const uninstallSuppression = installNativeContextMenuSuppression();
    try {
      fireContextMenu(host.querySelector('[data-thought-id="th-feature"]') as Element);
      await waitForMenuItem();
      activateMenuItem(menuItemByLabel('Split into Tasks'));
      expect(splitIds).toEqual(['th-feature']);
    } finally {
      cleanup(host, dispose, uninstallSuppression);
    }
  });

  test('Select Subtree sends collectSubtreeIds output, skipping rollup and context edges', async () => {
    const subtrees: Array<readonly string[]> = [];
    const thought = makeThought('feature');
    const edges: readonly CanvasEdge[] = [
      makeEdge(thought.id, 'th-child', 'leads_to'),
      makeEdge(thought.id, 'th-rolled', 'rollup'),
      makeEdge(thought.id, 'th-context', 'context'),
    ];
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <GraphCard thought={thought} edges={edges} onSelectSubtree={(ids) => subtrees.push(ids)} />
      ),
      host,
    );
    const uninstallSuppression = installNativeContextMenuSuppression();
    try {
      fireContextMenu(host.querySelector(`[data-thought-id="${thought.id}"]`) as Element);
      await waitForMenuItem();
      activateMenuItem(menuItemByLabel('Select Subtree'));
      const expected = collectSubtreeIds(edges, thought.id);
      expect(expected).toEqual([thought.id, 'th-child']);
      expect(subtrees).toEqual([expected]);
    } finally {
      cleanup(host, dispose, uninstallSuppression);
    }
  });

  test('Copy Node ID writes the thought id through the clipboard', async () => {
    const copied: string[] = [];
    const ownClipboard = Object.getOwnPropertyDescriptor(navigator, 'clipboard');
    Object.defineProperty(navigator, 'clipboard', {
      configurable: true,
      value: {
        writeText: async (text: string) => {
          copied.push(text);
        },
      },
    });
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <GraphCard thought={makeThought('feature')} copyFeedback={() => {}} onSplit={() => {}} />
      ),
      host,
    );
    const uninstallSuppression = installNativeContextMenuSuppression();
    try {
      fireContextMenu(host.querySelector('[data-thought-id="th-feature"]') as Element);
      await waitForMenuItem();
      activateMenuItem(menuItemByLabel('Copy Node ID'));
      await waitForText(copied);
      expect(copied).toEqual(['th-feature']);
    } finally {
      cleanup(host, dispose, uninstallSuppression);
      if (ownClipboard !== undefined) {
        Object.defineProperty(navigator, 'clipboard', ownClipboard);
      } else {
        Reflect.deleteProperty(navigator, 'clipboard');
      }
    }
  });

  test('Run with Squad / Agent submenu lists squads and agents and forwards the ref', async () => {
    const calls: string[] = [];
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <GraphCard
          thought={makeThought('feature')}
          swarmTargets={[
            { ref: 'squad:delivery', label: 'Delivery Squad', kind: 'squad' },
            { ref: 'agent:builder', label: 'Builder', kind: 'agent' },
          ]}
          onRunWithSwarm={(ref) => calls.push(ref)}
        />
      ),
      host,
    );
    const uninstallSuppression = installNativeContextMenuSuppression();
    try {
      fireContextMenu(host.querySelector('[data-thought-id="th-feature"]') as Element);
      await waitForMenuItem();
      const trigger = menuItemByLabel('Run with Squad / Agent') as HTMLElement;
      expect(trigger.getAttribute('aria-haspopup')).toBe('true');
      trigger.focus();
      trigger.dispatchEvent(
        new KeyboardEvent('keydown', { key: 'ArrowRight', bubbles: true, cancelable: true }),
      );
      const started = Date.now();
      while (
        !menuLabels().some((label) => label.includes('Delivery Squad')) &&
        Date.now() - started < 400
      ) {
        await new Promise((resolve) => setTimeout(resolve, 10));
      }
      if (!menuLabels().some((label) => label.includes('Delivery Squad'))) {
        trigger.dispatchEvent(new PointerEvent('pointermove', { bubbles: true }));
        trigger.dispatchEvent(new PointerEvent('pointerenter', { bubbles: true }));
      }
      while (
        !menuLabels().some((label) => label.includes('Delivery Squad')) &&
        Date.now() - started < 3000
      ) {
        await new Promise((resolve) => setTimeout(resolve, 10));
      }
      expect(menuLabels().some((label) => label.includes('Delivery Squad'))).toBe(true);
      expect(menuLabels().some((label) => label.includes('Builder'))).toBe(true);
      activateMenuItem(menuItemByLabel('Delivery Squad'));
      const callStarted = Date.now();
      while (calls.length === 0 && Date.now() - callStarted < 1000) {
        await new Promise((resolve) => setTimeout(resolve, 10));
      }
      expect(calls).toEqual(['squad:delivery']);
    } finally {
      cleanup(host, dispose, uninstallSuppression);
    }
  });

  test('quick-handle Open Chat on the card still forwards the thought id', () => {
    const chatIds: string[] = [];
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => <GraphCard thought={makeThought('feature')} onOpenChat={(id) => chatIds.push(id)} />,
      host,
    );
    try {
      const card = host.querySelector('[data-thought-id="th-feature"]') as HTMLElement;
      const quickHandle = card.querySelector('[aria-label="Open Chat"]');
      expect(quickHandle).not.toBeNull();
      (quickHandle as Element).dispatchEvent(new MouseEvent('click', { bubbles: true }));
      expect(chatIds).toEqual(['th-feature']);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('activating a context menu item inside a viewport-drag-wrapped card does not open node details', async () => {
    const selections: Array<string | null> = [];
    const toggles: string[] = [];
    const selectedIdCalls: Array<string | null> = [];
    const formedFeatures: string[] = [];
    const thought = makeThought('note');
    let cleanupViewport: (() => void) | undefined;
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => {
      const nodeGeo = createNodeGeometryStore();
      const viewport = useGraphViewport({
        prefs: () => DEFAULT_GRAPH_PREFS,
        nodeGeo,
        visibleThoughtIds: () => new Set([thought.id]),
        nodePosFor: () => ({ x: 100, y: 100 }),
        setSelectedId: (id) => selectedIdCalls.push(id),
        selectSingle: (id) => selections.push(id),
        toggleSelect: (id) => toggles.push(id),
        setNewRootPos: () => {},
        setRootOpen: () => {},
      });
      cleanupViewport = viewport.cleanupViewport;
      return (
        <div
          onPointerDown={(event: PointerEvent) => {
            if (event.button === 2) {
              return;
            }
            viewport.startNodeDrag(thought.id, event);
          }}
        >
          <GraphCard
            thought={thought}
            onSelect={(id) => selections.push(id)}
            onToggleSelect={(id) => toggles.push(id)}
            onMakeFeature={(id) => formedFeatures.push(id)}
          />
        </div>
      );
    }, host);
    const uninstallSuppression = installNativeContextMenuSuppression();
    try {
      const card = host.querySelector(`[data-thought-id="${thought.id}"]`) as HTMLElement;
      expect(card).not.toBeNull();

      fireContextMenu(card);
      await waitForMenuItem();

      const item = menuItemByLabel('Form Feature');
      item.dispatchEvent(new PointerEvent('pointerdown', { bubbles: true, button: 0 }));
      item.dispatchEvent(new PointerEvent('pointerup', { bubbles: true, button: 0 }));
      item.dispatchEvent(new MouseEvent('click', { bubbles: true, button: 0 }));
      await new Promise((resolve) => setTimeout(resolve, 30));

      expect(formedFeatures).toEqual([thought.id]);
      expect(selections).toEqual([]);
      expect(toggles).toEqual([]);
      expect(selectedIdCalls).toEqual([]);

      // Normal left-click directly on the card still selects it and opens details.
      card.dispatchEvent(new PointerEvent('pointerdown', { bubbles: true, button: 0 }));
      card.dispatchEvent(new PointerEvent('pointerup', { bubbles: true, button: 0 }));
      expect(selections).toEqual([thought.id]);
    } finally {
      cleanupViewport?.();
      cleanup(host, dispose, uninstallSuppression);
    }
  });
});
