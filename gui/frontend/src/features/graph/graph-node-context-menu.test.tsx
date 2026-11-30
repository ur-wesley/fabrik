import { describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import { installNativeContextMenuSuppression } from '../../lib/native-context-menu';
import type { CanvasThought } from '../../types/canvas';
import { GraphCard } from './graph-card';
import { getGraphNodeMenuItems } from './graph-node-context-menu';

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
});
