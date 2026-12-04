import { describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import { installNativeContextMenuSuppression } from '../../lib/native-context-menu';
import type { Issue } from '../../types/issue';
import { TaskBoard } from './task-board';
import type { TaskTableActions } from './task-menu-model';
import { TaskList } from './task-list';

const SAMPLE_ISSUES: readonly Issue[] = [
  {
    id: 'f-100',
    title: 'Replace hover actions',
    status: 'open',
    priority: 1,
    kind: 'task',
  },
];

async function waitForMenuItems(timeoutMs = 3000): Promise<Element[]> {
  const started = Date.now();
  for (;;) {
    const items = Array.from(document.body.querySelectorAll('[role="menuitem"]'));
    if (items.length > 0) {
      return items;
    }
    if (Date.now() - started > timeoutMs) {
      throw new Error('Timed out waiting for task menu items');
    }
    await new Promise((resolve) => setTimeout(resolve, 10));
  }
}

function cleanupMenuPortals(): void {
  for (const portal of Array.from(document.body.querySelectorAll('[role="menu"]'))) {
    portal.remove();
  }
}

describe('Tasks context & dropdown actions', () => {
  test('TaskBoard removes hover overlay, highlights on right-click, and opens actions menu', async () => {
    const selected: string[] = [];
    const highlighted: string[] = [];
    const claimed: string[] = [];
    const closed: string[] = [];
    const actions: TaskTableActions = {
      onClaim: (id) => claimed.push(id),
      onUnclaim: () => {},
      onEnqueue: () => {},
      onOpenRoot: () => {},
      onTransition: () => {},
      onClose: (id) => closed.push(id),
    };

    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <TaskBoard
          issues={SAMPLE_ISSUES}
          readyIds={new Set(['f-100'])}
          queuedIds={new Set()}
          hasBoard={true}
          selectedId="f-100"
          onSelect={(id) => selected.push(id)}
          onHighlight={(id) => highlighted.push(id)}
          actions={actions}
        />
      ),
      host,
    );
    const uninstallSuppression = installNativeContextMenuSuppression();

    try {
      expect(host.querySelector('[role="toolbar"]')).toBeNull();

      const card = host.querySelector('#board-card-f-100');
      expect(card).not.toBeNull();

      const event = new MouseEvent('contextmenu', {
        bubbles: true,
        cancelable: true,
        clientX: 40,
        clientY: 40,
      });
      (card as Element).dispatchEvent(event);
      expect(event.defaultPrevented).toBe(true);
      expect(highlighted).toEqual(['f-100']);
      expect(selected).toEqual([]);

      const items = await waitForMenuItems();
      const labels = items.map((i) => i.textContent ?? '');
      expect(labels.some((l) => l.includes('Open details'))).toBe(true);
      expect(labels.some((l) => l.includes('Claim'))).toBe(true);
      expect(labels.some((l) => l.includes('Move to status'))).toBe(true);
      expect(labels.some((l) => l.includes('Close issue'))).toBe(true);

      const claimItem = items.find((i) => i.textContent?.includes('Claim')) as Element;
      claimItem.dispatchEvent(new PointerEvent('pointerup', { bubbles: true, button: 0 }));
      await new Promise((resolve) => setTimeout(resolve, 20));
      expect(claimed).toEqual(['f-100']);
      cleanupMenuPortals();

      const menuBtn = host.querySelector(
        'button[aria-label="Actions for f-100"]',
      ) as HTMLButtonElement | null;
      expect(menuBtn).not.toBeNull();
      menuBtn?.dispatchEvent(new PointerEvent('pointerdown', { bubbles: true, button: 0 }));
      menuBtn?.click();

      const dropdownItems = await waitForMenuItems();
      expect(selected).toEqual([]);
      const closeItem = dropdownItems.find((i) =>
        i.textContent?.includes('Close issue'),
      ) as Element;
      closeItem.dispatchEvent(new PointerEvent('pointerup', { bubbles: true, button: 0 }));
      await new Promise((resolve) => setTimeout(resolve, 20));
      expect(closed).toEqual(['f-100']);
    } finally {
      dispose();
      host.remove();
      cleanupMenuPortals();
      uninstallSuppression();
    }
  });

  test('TaskList opens context menu on right-click of a task row without selecting', async () => {
    const selected: string[] = [];
    const highlighted: string[] = [];
    const enqueued: string[] = [];
    const actions: TaskTableActions = {
      onClaim: () => {},
      onUnclaim: () => {},
      onEnqueue: (id) => enqueued.push(id),
      onOpenRoot: () => {},
      onTransition: () => {},
      onClose: () => {},
    };

    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <TaskList
          issues={SAMPLE_ISSUES}
          laneOf={() => 'ready'}
          onSetPriority={() => {}}
          hasBoard={true}
          selectedId={null}
          onSelect={(id) => selected.push(id)}
          onHighlight={(id) => highlighted.push(id)}
          actions={actions}
        />
      ),
      host,
    );
    const uninstallSuppression = installNativeContextMenuSuppression();

    try {
      const row = host.querySelector('#task-row-f-100');
      expect(row).not.toBeNull();

      const event = new MouseEvent('contextmenu', {
        bubbles: true,
        cancelable: true,
        clientX: 80,
        clientY: 80,
      });
      (row as Element).dispatchEvent(event);
      expect(event.defaultPrevented).toBe(true);
      expect(highlighted).toEqual(['f-100']);
      expect(selected).toEqual([]);

      const items = await waitForMenuItems();
      const queueItem = items.find((i) => i.textContent?.includes('Enqueue build')) as Element;
      expect(queueItem).toBeDefined();
      queueItem.dispatchEvent(new PointerEvent('pointerup', { bubbles: true, button: 0 }));
      await new Promise((resolve) => setTimeout(resolve, 20));
      expect(enqueued).toEqual(['f-100']);
    } finally {
      dispose();
      host.remove();
      cleanupMenuPortals();
      uninstallSuppression();
    }
  });

  test('TaskBoard supports J/K highlight movement and Enter selection', () => {
    const selected: string[] = [];
    const highlighted: string[] = [];
    const issues: readonly Issue[] = [
      ...SAMPLE_ISSUES,
      { id: 'f-101', title: 'Second task', status: 'open', priority: 2, kind: 'task' },
    ];
    const actions: TaskTableActions = {
      onClaim: () => {},
      onUnclaim: () => {},
      onEnqueue: () => {},
      onOpenRoot: () => {},
      onTransition: () => {},
      onClose: () => {},
    };

    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <TaskBoard
          issues={issues}
          readyIds={new Set(['f-100', 'f-101'])}
          queuedIds={new Set()}
          hasBoard={true}
          selectedId="f-100"
          onSelect={(id) => selected.push(id)}
          onHighlight={(id) => highlighted.push(id)}
          actions={actions}
        />
      ),
      host,
    );

    try {
      const boardContainer = host.firstElementChild as HTMLElement | null;
      expect(boardContainer).not.toBeNull();
      boardContainer?.dispatchEvent(new KeyboardEvent('keydown', { key: 'j', bubbles: true }));
      boardContainer?.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }));
      expect(highlighted).toEqual(['f-101']);
      expect(selected).toEqual(['f-100']);
    } finally {
      dispose();
      host.remove();
    }
  });
});
