import { describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import { installNativeContextMenuSuppression } from '../../../lib/native-context-menu';
import {
  ContextMenuContent,
  ContextMenuItem,
  ContextMenuRoot,
  ContextMenuSeparator,
  ContextMenuSub,
  ContextMenuSubContent,
  ContextMenuSubTrigger,
  ContextMenuTrigger,
} from './index';

async function waitForMenuItem(timeoutMs = 3000): Promise<Element> {
  const started = Date.now();
  for (;;) {
    const item = document.body.querySelector('[role="menuitem"]');
    if (item !== null) {
      return item;
    }
    if (Date.now() - started > timeoutMs) {
      throw new Error('Timed out waiting for the context menu to open');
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

describe('themed context-menu primitives', () => {
  test('custom Kobalte menu opens on right-click while global suppression is installed', async () => {
    // Mirrors production order: the root installs suppression in `onMount`,
    // after child triggers have rendered and Solid has registered its
    // delegated `contextmenu` handler on the document. Installed here, the
    // suppressor's extra `preventDefault()` is a harmless no-op and Kobalte
    // opens normally. Installing it *before* render would let it run first
    // and pre-set `defaultPrevented`, which makes Kobalte abort.
    const selections: string[] = [];
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <ContextMenuRoot>
          <ContextMenuTrigger data-testid="menu-target">Right click me</ContextMenuTrigger>
          <ContextMenuContent>
            <ContextMenuItem
              iconClass="i-mdi-content-copy"
              shortcut="Ctrl+C"
              onSelect={() => selections.push('copy')}
            >
              Copy
            </ContextMenuItem>
            <ContextMenuItem
              variant="destructive"
              iconClass="i-mdi-delete"
              onSelect={() => selections.push('delete')}
            >
              Delete
            </ContextMenuItem>
            <ContextMenuSeparator />
            <ContextMenuItem disabled onSelect={() => selections.push('undo')}>
              Undo
            </ContextMenuItem>
          </ContextMenuContent>
        </ContextMenuRoot>
      ),
      host,
    );
    const uninstallSuppression = installNativeContextMenuSuppression();
    try {
      const trigger = host.querySelector('[data-testid="menu-target"]');
      expect(trigger).not.toBeNull();
      const event = fireContextMenu(trigger as Element);
      expect(event.defaultPrevented).toBe(true);

      const firstItem = await waitForMenuItem();
      expect(firstItem.textContent).toContain('Copy');

      const menu = firstItem.closest('[role="menu"]');
      expect(menu).not.toBeNull();
      const menuClasses = (menu as Element).className.split(/\s+/);
      expect(menuClasses).toContain('surface-floating');
      expect(menuClasses).toContain('rounded-floating');
      expect(menuClasses).not.toContain('bg-pop');
      expect(menuClasses).toContain('text-pop-fg');

      const items = Array.from(document.body.querySelectorAll('[role="menuitem"]'));
      const labels = items.map((item) => item.textContent ?? '');
      for (const name of ['Copy', 'Delete']) {
        expect(labels.some((label) => label.includes(name))).toBe(true);
      }

      const copyItem = items.find((item) => item.textContent?.includes('Copy')) as Element;
      expect(copyItem.querySelector('.i-mdi-content-copy')).not.toBeNull();
      expect(copyItem.querySelector('kbd')?.textContent).toBe('Ctrl+C');

      const deleteItem = items.find((item) => item.textContent?.includes('Delete')) as Element;
      expect(deleteItem.className.split(/\s+/)).toContain('text-danger');

      const undoItem = items.find((item) => item.textContent?.includes('Undo')) as Element;
      expect(undoItem.hasAttribute('data-disabled')).toBe(true);

      const separator = menu?.querySelector('hr[data-orientation="horizontal"]');
      expect(separator).not.toBeNull();
      expect(separator?.className.split(/\s+/)).toContain('border-0');

      copyItem.dispatchEvent(new PointerEvent('pointerup', { bubbles: true, button: 0 }));
      await new Promise((resolve) => setTimeout(resolve, 20));
      expect(selections).toContain('copy');

      undoItem.dispatchEvent(new PointerEvent('pointerup', { bubbles: true, button: 0 }));
      await new Promise((resolve) => setTimeout(resolve, 20));
      expect(selections).not.toContain('undo');
    } finally {
      dispose();
      host.remove();
      for (const portal of Array.from(document.body.querySelectorAll('[role="menu"]'))) {
        portal.remove();
      }
      uninstallSuppression();
    }
  });

  test('right-clicks outside a trigger stay suppressed without opening a menu', async () => {
    const uninstallSuppression = installNativeContextMenuSuppression();
    const plain = document.createElement('div');
    plain.textContent = 'plain area';
    document.body.appendChild(plain);
    try {
      const event = fireContextMenu(plain);
      expect(event.defaultPrevented).toBe(true);
      await new Promise((resolve) => setTimeout(resolve, 60));
      expect(document.body.querySelector('[role="menuitem"]')).toBeNull();
    } finally {
      plain.remove();
      uninstallSuppression();
    }
  });

  test('context submenu trigger renders with chevron indicator and themed subcontent', async () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <ContextMenuRoot>
          <ContextMenuTrigger data-testid="submenu-target">Target</ContextMenuTrigger>
          <ContextMenuContent>
            <ContextMenuSub>
              <ContextMenuSubTrigger iconClass="i-mdi-swap-horizontal">Move</ContextMenuSubTrigger>
              <ContextMenuSubContent>
                <ContextMenuItem>Backlog</ContextMenuItem>
              </ContextMenuSubContent>
            </ContextMenuSub>
          </ContextMenuContent>
        </ContextMenuRoot>
      ),
      host,
    );
    const uninstallSuppression = installNativeContextMenuSuppression();
    try {
      const trigger = host.querySelector('[data-testid="submenu-target"]');
      expect(trigger).not.toBeNull();
      fireContextMenu(trigger as Element);

      const subTrigger = await waitForMenuItem();
      expect(subTrigger.textContent).toContain('Move');
      expect(subTrigger.querySelector('.i-mdi-chevron-right')).not.toBeNull();
      expect(subTrigger.getAttribute('aria-haspopup')).toBe('true');
    } finally {
      dispose();
      host.remove();
      for (const portal of Array.from(document.body.querySelectorAll('[role="menu"]'))) {
        portal.remove();
      }
      uninstallSuppression();
    }
  });

  test('pointer and click events inside portaled menu do not bubble to ancestor wrappers', async () => {
    const ancestorEvents: string[] = [];
    const selections: string[] = [];
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <div
          onPointerDown={() => ancestorEvents.push('pointerdown')}
          onPointerUp={() => ancestorEvents.push('pointerup')}
          onClick={() => ancestorEvents.push('click')}
          onDblClick={() => ancestorEvents.push('dblclick')}
        >
          <ContextMenuRoot>
            <ContextMenuTrigger data-testid="bubble-target">Node</ContextMenuTrigger>
            <ContextMenuContent>
              <ContextMenuItem onSelect={() => selections.push('edit')}>Edit</ContextMenuItem>
            </ContextMenuContent>
          </ContextMenuRoot>
        </div>
      ),
      host,
    );
    const uninstallSuppression = installNativeContextMenuSuppression();
    try {
      const trigger = host.querySelector('[data-testid="bubble-target"]') as Element;
      expect(trigger).not.toBeNull();
      fireContextMenu(trigger);
      await waitForMenuItem();

      const editItem = Array.from(document.body.querySelectorAll('[role="menuitem"]')).find(
        (item) => item.textContent?.includes('Edit'),
      ) as Element;
      expect(editItem).toBeDefined();

      editItem.dispatchEvent(new PointerEvent('pointerdown', { bubbles: true, button: 0 }));
      editItem.dispatchEvent(new PointerEvent('pointerup', { bubbles: true, button: 0 }));
      editItem.dispatchEvent(new MouseEvent('click', { bubbles: true, button: 0 }));
      editItem.dispatchEvent(new MouseEvent('dblclick', { bubbles: true, button: 0 }));
      await new Promise((resolve) => setTimeout(resolve, 30));

      expect(selections).toEqual(['edit']);
      expect(ancestorEvents).toEqual([]);
    } finally {
      dispose();
      host.remove();
      for (const portal of Array.from(document.body.querySelectorAll('[role="menu"]'))) {
        portal.remove();
      }
      uninstallSuppression();
    }
  });

  test('pointer and click events inside portaled submenu do not bubble to ancestor wrappers', async () => {
    const ancestorEvents: string[] = [];
    const selections: string[] = [];
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <div
          onPointerDown={() => ancestorEvents.push('pointerdown')}
          onPointerUp={() => ancestorEvents.push('pointerup')}
          onClick={() => ancestorEvents.push('click')}
          onDblClick={() => ancestorEvents.push('dblclick')}
        >
          <ContextMenuRoot>
            <ContextMenuTrigger data-testid="sub-bubble-target">Node</ContextMenuTrigger>
            <ContextMenuContent>
              <ContextMenuSub>
                <ContextMenuSubTrigger>Move</ContextMenuSubTrigger>
                <ContextMenuSubContent>
                  <ContextMenuItem onSelect={() => selections.push('backlog')}>
                    Backlog
                  </ContextMenuItem>
                </ContextMenuSubContent>
              </ContextMenuSub>
            </ContextMenuContent>
          </ContextMenuRoot>
        </div>
      ),
      host,
    );
    const uninstallSuppression = installNativeContextMenuSuppression();
    try {
      const trigger = host.querySelector('[data-testid="sub-bubble-target"]') as Element;
      expect(trigger).not.toBeNull();
      fireContextMenu(trigger);
      await waitForMenuItem();

      const subTrigger = Array.from(document.body.querySelectorAll('[role="menuitem"]')).find(
        (item) => item.textContent?.includes('Move'),
      ) as HTMLElement;
      expect(subTrigger).toBeDefined();
      subTrigger.focus();
      subTrigger.dispatchEvent(
        new KeyboardEvent('keydown', { key: 'ArrowRight', bubbles: true, cancelable: true }),
      );
      const started = Date.now();
      while (document.body.querySelectorAll('[role="menu"]').length < 2) {
        if (Date.now() - started > 1000) {
          throw new Error('Timed out waiting for submenu to open');
        }
        await new Promise((resolve) => setTimeout(resolve, 10));
      }

      const backlogItem = Array.from(document.body.querySelectorAll('[role="menuitem"]')).find(
        (item) => item.textContent?.includes('Backlog'),
      ) as Element;
      expect(backlogItem).toBeDefined();
      backlogItem.dispatchEvent(new PointerEvent('pointerdown', { bubbles: true, button: 0 }));
      backlogItem.dispatchEvent(new PointerEvent('pointerup', { bubbles: true, button: 0 }));
      backlogItem.dispatchEvent(new MouseEvent('click', { bubbles: true, button: 0 }));
      backlogItem.dispatchEvent(new MouseEvent('dblclick', { bubbles: true, button: 0 }));
      await new Promise((resolve) => setTimeout(resolve, 30));

      expect(selections).toEqual(['backlog']);
      expect(ancestorEvents).toEqual([]);
    } finally {
      dispose();
      host.remove();
      for (const portal of Array.from(document.body.querySelectorAll('[role="menu"]'))) {
        portal.remove();
      }
      uninstallSuppression();
    }
  });
});
