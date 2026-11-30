import { describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import { installNativeContextMenuSuppression } from '../../lib/native-context-menu';
import { Input } from './input';
import { Textarea } from './textarea';

async function waitForMenuItem(timeoutMs = 3000): Promise<Element> {
  const started = Date.now();
  for (;;) {
    const item = document.body.querySelector('[role="menuitem"]');
    if (item !== null) {
      return item;
    }
    if (Date.now() - started > timeoutMs) {
      throw new Error('Timed out waiting for the Input/Textarea menu to open');
    }
    await new Promise((resolve) => setTimeout(resolve, 10));
  }
}

function menuItemNames(): string[] {
  return Array.from(document.body.querySelectorAll('[role="menuitem"]')).map(
    (item) => item.textContent ?? '',
  );
}

function expectMenuLabels(names: readonly string[]): void {
  const texts = menuItemNames();
  for (const name of names) {
    expect(texts.some((text) => text.includes(name))).toBe(true);
  }
}

function menuItemNamed(name: string): Element {
  const found = Array.from(document.body.querySelectorAll('[role="menuitem"]')).find((item) =>
    item.textContent?.includes(name),
  );
  if (found === undefined) {
    throw new Error(`Menu item "${name}" not found`);
  }
  return found;
}

function cleanupMenus(): void {
  for (const portal of Array.from(document.body.querySelectorAll('[role="menu"]'))) {
    portal.remove();
  }
}

function installClipboard(): { readonly written: string[]; readonly restore: () => void } {
  const written: string[] = [];
  const nav = globalThis.navigator as unknown as Record<string, unknown>;
  const descriptor = Object.getOwnPropertyDescriptor(nav, 'clipboard');
  Object.defineProperty(nav, 'clipboard', {
    value: {
      writeText: (text: string): Promise<void> => {
        written.push(text);
        return Promise.resolve();
      },
      readText: (): Promise<string> => Promise.resolve(''),
    },
    configurable: true,
    writable: true,
  });
  return {
    written,
    restore: () => {
      if (descriptor === undefined) {
        delete nav['clipboard'];
      } else {
        Object.defineProperty(nav, 'clipboard', descriptor);
      }
    },
  };
}

describe('Input/Textarea editable context menus', () => {
  test('right-clicking an Input opens Cut/Copy/Paste/Select All without a wrapper layout change', async () => {
    const clip = installClipboard();
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <Input value="hello world" aria-label="Name" />, host);
    const uninstall = installNativeContextMenuSuppression();
    try {
      const field = host.querySelector('input');
      expect(field).not.toBeNull();
      // The Kobalte trigger IS the field (polymorphic `as`): no wrapper div.
      expect(field?.parentElement).toBe(host);
      expect(field?.tagName).toBe('INPUT');
      field?.setSelectionRange(0, 5);
      field?.dispatchEvent(new MouseEvent('contextmenu', { bubbles: true, cancelable: true }));
      await waitForMenuItem();
      expectMenuLabels(['Cut', 'Copy', 'Paste', 'Select all']);
      menuItemNamed('Copy').dispatchEvent(
        new PointerEvent('pointerup', { bubbles: true, button: 0 }),
      );
      await new Promise((resolve) => setTimeout(resolve, 30));
      expect(clip.written).toEqual(['hello']);
    } finally {
      dispose();
      uninstall();
      host.remove();
      clip.restore();
      cleanupMenus();
    }
  });

  test('right-clicking a Textarea opens the same editing menu', async () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <Textarea value="hello world" aria-label="Notes" />, host);
    const uninstall = installNativeContextMenuSuppression();
    try {
      const field = host.querySelector('textarea');
      expect(field).not.toBeNull();
      expect(field?.parentElement).toBe(host);
      field?.dispatchEvent(new MouseEvent('contextmenu', { bubbles: true, cancelable: true }));
      await waitForMenuItem();
      expectMenuLabels(['Cut', 'Copy', 'Paste', 'Select all']);
    } finally {
      dispose();
      uninstall();
      host.remove();
      cleanupMenus();
    }
  });

  test("contextMenu='none' and unsupported input types open no menu", async () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <>
          <Input type="text" value="plain" aria-label="Plain" contextMenu="none" />
          <Input type="number" value="42" aria-label="Count" />
          <Input type="number" value="43" aria-label="CountForced" disabled={false} />
        </>
      ),
      host,
    );
    const uninstall = installNativeContextMenuSuppression();
    try {
      const fields = Array.from(host.querySelectorAll('input'));
      expect(fields).toHaveLength(3);
      for (const field of fields) {
        // Disabled triggers keep the native menu suppressed but open nothing.
        expect(field.hasAttribute('data-disabled')).toBe(true);
        field.dispatchEvent(new MouseEvent('contextmenu', { bubbles: true, cancelable: true }));
      }
      await new Promise((resolve) => setTimeout(resolve, 80));
      expect(document.body.querySelector('[role="menuitem"]')).toBeNull();
    } finally {
      dispose();
      uninstall();
      host.remove();
    }
  });

  test('consumer ref on Input coexists with the internal menu target', async () => {
    const clip = installClipboard();
    let captured: HTMLInputElement | null = null;
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <Input
          ref={(el: HTMLInputElement) => {
            captured = el;
          }}
          value="hello world"
          aria-label="Name"
        />
      ),
      host,
    );
    const uninstall = installNativeContextMenuSuppression();
    try {
      const field = host.querySelector('input');
      expect(field).not.toBeNull();
      // The consumer ref resolves to the same native field the menu edits.
      expect(captured === field).toBe(true);
      field?.setSelectionRange(0, 5);
      field?.dispatchEvent(new MouseEvent('contextmenu', { bubbles: true, cancelable: true }));
      await waitForMenuItem();
      // The internal target survived the consumer ref: Copy stays enabled.
      expect(menuItemNamed('Copy').hasAttribute('data-disabled')).toBe(false);
      menuItemNamed('Copy').dispatchEvent(
        new PointerEvent('pointerup', { bubbles: true, button: 0 }),
      );
      await new Promise((resolve) => setTimeout(resolve, 30));
      expect(clip.written).toEqual(['hello']);
    } finally {
      dispose();
      uninstall();
      host.remove();
      clip.restore();
      cleanupMenus();
    }
  });

  test('consumer ref on Textarea coexists with the internal menu target', async () => {
    let captured: HTMLTextAreaElement | null = null;
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <Textarea
          ref={(el: HTMLTextAreaElement) => {
            captured = el;
          }}
          value="hello world"
          aria-label="Notes"
        />
      ),
      host,
    );
    const uninstall = installNativeContextMenuSuppression();
    try {
      const field = host.querySelector('textarea');
      expect(field).not.toBeNull();
      expect(captured === field).toBe(true);
      field?.setSelectionRange(0, 5);
      field?.dispatchEvent(new MouseEvent('contextmenu', { bubbles: true, cancelable: true }));
      await waitForMenuItem();
      expectMenuLabels(['Cut', 'Copy', 'Paste', 'Select all']);
      expect(menuItemNamed('Copy').hasAttribute('data-disabled')).toBe(false);
    } finally {
      dispose();
      uninstall();
      host.remove();
      cleanupMenus();
    }
  });

  test('natively disabled Input/Textarea stay disabled and open no menu', async () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <>
          <Input value="locked" aria-label="LockedInput" disabled />
          <Textarea value="locked" aria-label="LockedTextarea" disabled />
        </>
      ),
      host,
    );
    const uninstall = installNativeContextMenuSuppression();
    try {
      const input = host.querySelector('input');
      const area = host.querySelector('textarea');
      expect(input).not.toBeNull();
      expect(area).not.toBeNull();
      // The native fields (not just the Kobalte triggers) are disabled:
      // Kobalte consumes `disabled` as trigger state and never forwards it.
      expect(input?.disabled).toBe(true);
      expect(area?.disabled).toBe(true);
      // Disabled form controls receive no mouse events, so no menu can open;
      // the global suppressor still swallows the native menu.
      const event = new MouseEvent('contextmenu', { bubbles: true, cancelable: true });
      input?.dispatchEvent(event);
      area?.dispatchEvent(new MouseEvent('contextmenu', { bubbles: true, cancelable: true }));
      expect(event.defaultPrevented).toBe(true);
      await new Promise((resolve) => setTimeout(resolve, 80));
      expect(document.body.querySelector('[role="menuitem"]')).toBeNull();
    } finally {
      dispose();
      uninstall();
      host.remove();
      cleanupMenus();
    }
  });

  test('Input and Textarea support size="sm" and invalid aria/danger classes', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <div>
          <Input size="sm" invalid value="bad" aria-label="BadInput" />
          <Textarea invalid value="bad" aria-label="BadTextarea" />
        </div>
      ),
      host,
    );
    try {
      const input = host.querySelector('input');
      const area = host.querySelector('textarea');
      expect(input?.classList.contains('h-control-md')).toBe(true);
      expect(input?.classList.contains('border-danger')).toBe(true);
      expect(input?.getAttribute('aria-invalid')).toBe('true');
      expect(area?.classList.contains('border-danger')).toBe(true);
      expect(area?.getAttribute('aria-invalid')).toBe('true');
    } finally {
      dispose();
      host.remove();
    }
  });
});
