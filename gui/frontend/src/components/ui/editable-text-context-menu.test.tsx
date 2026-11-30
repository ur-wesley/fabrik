import { describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import { installNativeContextMenuSuppression } from '../../lib/native-context-menu';
import { ContextMenuContent, ContextMenuRoot, ContextMenuTrigger } from './context-menu';
import { EditableTextMenuItems } from './editable-text-context-menu';

async function waitForMenuItem(timeoutMs = 3000): Promise<Element> {
  const started = Date.now();
  for (;;) {
    const item = document.body.querySelector('[role="menuitem"]');
    if (item !== null) {
      return item;
    }
    if (Date.now() - started > timeoutMs) {
      throw new Error('Timed out waiting for the editable-text menu to open');
    }
    await new Promise((resolve) => setTimeout(resolve, 10));
  }
}

interface ClipboardHarness {
  readonly written: string[];
  readonly restore: () => void;
  readonly setText: (text: string) => void;
  readonly failNext: (op: 'read' | 'write') => void;
}

function installClipboard(initialText: string): ClipboardHarness {
  const written: string[] = [];
  let stored = initialText;
  let failRead = false;
  let failWrite = false;
  const nav = globalThis.navigator as unknown as Record<string, unknown>;
  const descriptor = Object.getOwnPropertyDescriptor(nav, 'clipboard');
  Object.defineProperty(nav, 'clipboard', {
    value: {
      writeText: (text: string): Promise<void> => {
        if (failWrite) {
          failWrite = false;
          return Promise.reject(new Error('denied'));
        }
        written.push(text);
        return Promise.resolve();
      },
      readText: (): Promise<string> => {
        if (failRead) {
          failRead = false;
          return Promise.reject(new Error('denied'));
        }
        return Promise.resolve(stored);
      },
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
    setText: (text: string) => {
      stored = text;
    },
    failNext: (op: 'read' | 'write') => {
      if (op === 'read') {
        failRead = true;
      } else {
        failWrite = true;
      }
    },
  };
}

function renderMenu(
  target: () => HTMLInputElement | HTMLTextAreaElement | null,
  onClipboardError?: (message: string) => void,
): () => void {
  const host = document.createElement('div');
  document.body.appendChild(host);
  const dispose = render(
    () => (
      <ContextMenuRoot>
        <ContextMenuTrigger data-testid="editable-field-trigger">
          <input data-testid="editable-field" type="text" value="hook" readOnly />
        </ContextMenuTrigger>
        <ContextMenuContent>
          <EditableTextMenuItems target={target} rev={0} onClipboardError={onClipboardError} />
        </ContextMenuContent>
      </ContextMenuRoot>
    ),
    host,
  );
  return () => {
    dispose();
    host.remove();
    cleanupMenus();
  };
}

function openTrigger(): void {
  const trigger = document.querySelector('[data-testid="editable-field-trigger"]');
  if (trigger === null) {
    throw new Error('Menu trigger not found');
  }
  trigger.dispatchEvent(
    new MouseEvent('contextmenu', { bubbles: true, cancelable: true, clientX: 10, clientY: 10 }),
  );
}

function expectMenuLabels(names: readonly string[]): void {
  const texts = Array.from(document.body.querySelectorAll('[role="menuitem"]')).map(
    (item) => item.textContent ?? '',
  );
  for (const name of names) {
    expect(texts.some((text) => text.includes(name))).toBe(true);
  }
}

function menuItemNamed(name: string): Element {
  const found = Array.from(document.body.querySelectorAll('[role="menuitem"]')).find(
    (item: Element) => item.textContent?.includes(name),
  );
  if (found === undefined) {
    throw new Error(`Menu item "${name}" not found`);
  }
  return found;
}

function select(item: Element): void {
  item.dispatchEvent(new PointerEvent('pointerup', { bubbles: true, button: 0 }));
}

async function settle(): Promise<void> {
  await new Promise((resolve) => setTimeout(resolve, 30));
}

function cleanupMenus(): void {
  for (const portal of Array.from(document.body.querySelectorAll('[role="menu"]'))) {
    portal.remove();
  }
}

describe('EditableTextMenuItems', () => {
  test('copy writes the selection and leaves the field untouched', async () => {
    const clip = installClipboard('');
    const input = document.createElement('input');
    input.type = 'text';
    input.value = 'hello world';
    document.body.appendChild(input);
    const dispose = renderMenu(() => input);
    // Production order: menus render before the global suppressor installs.
    const uninstall = installNativeContextMenuSuppression();
    try {
      input.setSelectionRange(0, 5);
      openTrigger();
      await waitForMenuItem();
      expectMenuLabels(['Cut', 'Copy', 'Paste', 'Select all']);
      select(menuItemNamed('Copy'));
      await settle();
      expect(clip.written).toEqual(['hello']);
      expect(input.value).toBe('hello world');
    } finally {
      dispose();
      uninstall();
      input.remove();
      clip.restore();
    }
  });

  test('cut removes the selection, keeps focus, and emits a bubbling input event', async () => {
    const clip = installClipboard('');
    const input = document.createElement('input');
    input.type = 'text';
    input.value = 'hello world';
    document.body.appendChild(input);
    let inputEvents = 0;
    input.addEventListener('input', () => {
      inputEvents += 1;
    });
    const dispose = renderMenu(() => input);
    const uninstall = installNativeContextMenuSuppression();
    try {
      input.focus();
      input.setSelectionRange(6, 11);
      openTrigger();
      await waitForMenuItem();
      select(menuItemNamed('Cut'));
      await settle();
      expect(clip.written).toEqual(['world']);
      expect(input.value).toBe('hello ');
      expect(inputEvents).toBe(1);
    } finally {
      dispose();
      uninstall();
      input.remove();
      clip.restore();
    }
  });

  test('paste inserts clipboard text at the caret', async () => {
    const clip = installClipboard('there');
    const area = document.createElement('textarea');
    area.value = 'hello ';
    document.body.appendChild(area);
    let inputEvents = 0;
    area.addEventListener('input', () => {
      inputEvents += 1;
    });
    const dispose = renderMenu(() => area);
    const uninstall = installNativeContextMenuSuppression();
    try {
      area.focus();
      area.setSelectionRange(6, 6);
      openTrigger();
      await waitForMenuItem();
      select(menuItemNamed('Paste'));
      await settle();
      expect(area.value).toBe('hello there');
      expect(inputEvents).toBe(1);
      expect(clip.written).toHaveLength(0);
    } finally {
      dispose();
      uninstall();
      area.remove();
      clip.restore();
    }
  });

  test('select all selects the whole field value', async () => {
    const input = document.createElement('input');
    input.type = 'text';
    input.value = 'hello world';
    document.body.appendChild(input);
    const dispose = renderMenu(() => input);
    const uninstall = installNativeContextMenuSuppression();
    try {
      input.setSelectionRange(2, 2);
      openTrigger();
      await waitForMenuItem();
      select(menuItemNamed('Select all'));
      await settle();
      expect(input.selectionStart).toBe(0);
      expect(input.selectionEnd).toBe(11);
    } finally {
      dispose();
      uninstall();
      input.remove();
    }
  });

  test('read-only fields offer copy and select-all but disable cut and paste', async () => {
    const clip = installClipboard('');
    const input = document.createElement('input');
    input.type = 'text';
    input.value = 'hello world';
    input.readOnly = true;
    document.body.appendChild(input);
    const dispose = renderMenu(() => input);
    const uninstall = installNativeContextMenuSuppression();
    try {
      input.setSelectionRange(0, 5);
      openTrigger();
      await waitForMenuItem();
      expect(menuItemNamed('Copy').hasAttribute('data-disabled')).toBe(false);
      expect(menuItemNamed('Cut').hasAttribute('data-disabled')).toBe(true);
      expect(menuItemNamed('Paste').hasAttribute('data-disabled')).toBe(true);
      expect(menuItemNamed('Select all').hasAttribute('data-disabled')).toBe(false);
      select(menuItemNamed('Copy'));
      await settle();
      expect(clip.written).toEqual(['hello']);
    } finally {
      dispose();
      uninstall();
      input.remove();
      clip.restore();
    }
  });

  test('cut deletes the snapshot selection when the selection moves during the write', async () => {
    const written: string[] = [];
    let releaseWrite!: () => void;
    const writeGate = new Promise<void>((resolve) => {
      releaseWrite = resolve;
    });
    const nav = globalThis.navigator as unknown as Record<string, unknown>;
    const descriptor = Object.getOwnPropertyDescriptor(nav, 'clipboard');
    Object.defineProperty(nav, 'clipboard', {
      value: {
        writeText: (text: string): Promise<void> => {
          written.push(text);
          return writeGate;
        },
        readText: (): Promise<string> => Promise.resolve(''),
      },
      configurable: true,
      writable: true,
    });
    const input = document.createElement('input');
    input.type = 'text';
    input.value = 'hello world';
    document.body.appendChild(input);
    const dispose = renderMenu(() => input);
    const uninstall = installNativeContextMenuSuppression();
    try {
      input.focus();
      input.setSelectionRange(0, 5);
      openTrigger();
      await waitForMenuItem();
      select(menuItemNamed('Cut'));
      // The clipboard write is still pending here (handleCut already copied
      // 'hello'): moving the selection now must not change what gets deleted.
      input.setSelectionRange(6, 11);
      releaseWrite();
      await settle();
      await settle();
      expect(written).toEqual(['hello']);
      expect(input.value).toBe(' world');
    } finally {
      dispose();
      uninstall();
      input.remove();
      if (descriptor === undefined) {
        delete nav['clipboard'];
      } else {
        Object.defineProperty(nav, 'clipboard', descriptor);
      }
    }
  });

  test('clipboard failures surface through onClipboardError without touching the field', async () => {
    const clip = installClipboard('');
    clip.failNext('write');
    const errors: string[] = [];
    const input = document.createElement('input');
    input.type = 'text';
    input.value = 'hello world';
    document.body.appendChild(input);
    const dispose = renderMenu(
      () => input,
      (message) => errors.push(message),
    );
    const uninstall = installNativeContextMenuSuppression();
    try {
      input.setSelectionRange(0, 5);
      openTrigger();
      await waitForMenuItem();
      select(menuItemNamed('Cut'));
      await settle();
      expect(errors).toHaveLength(1);
      expect(errors[0]).toMatch(/cut/i);
      expect(input.value).toBe('hello world');
      expect(clip.written).toHaveLength(0);
    } finally {
      dispose();
      uninstall();
      input.remove();
      clip.restore();
    }
  });
});
