import { afterEach, describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import { StreamMessageContextMenu } from './stream-message-context-menu';

let host: HTMLElement | undefined;
let dispose: (() => void) | undefined;
const origGetSelection = window.getSelection;
const origClipboard = navigator.clipboard;

afterEach(() => {
  dispose?.();
  host?.remove();
  for (const portal of Array.from(document.body.querySelectorAll('[role="menu"]'))) {
    portal.remove();
  }
  dispose = undefined;
  host = undefined;
  window.getSelection = origGetSelection;
  Object.defineProperty(navigator, 'clipboard', { value: origClipboard, configurable: true });
});

async function flushUi(): Promise<void> {
  await Promise.resolve();
  await new Promise((resolve) => setTimeout(resolve, 25));
}

describe('StreamMessageContextMenu', () => {
  test('copies selected text when selection is non-empty, otherwise copies full response', async () => {
    const copied: string[] = [];
    Object.defineProperty(navigator, 'clipboard', {
      value: {
        writeText: async (text: string) => {
          copied.push(text);
        },
      },
      configurable: true,
    });

    let selected = 'selected snippet';
    window.getSelection = () => ({ toString: () => selected }) as Selection;

    host = document.createElement('div');
    document.body.appendChild(host);
    dispose = render(
      () => (
        <StreamMessageContextMenu copyBody="Full assistant response" copyLabel="Response">
          <p>Message body</p>
        </StreamMessageContextMenu>
      ),
      host,
    );

    const trigger = host.querySelector('div');
    trigger?.dispatchEvent(
      new MouseEvent('contextmenu', { bubbles: true, cancelable: true, clientX: 10, clientY: 10 }),
    );
    await flushUi();
    let items = Array.from(document.body.querySelectorAll<HTMLElement>('[role="menuitem"]'));
    expect(items.map((el) => el.textContent?.trim())).toEqual(['Copy Selection']);
    items[0]?.dispatchEvent(new PointerEvent('pointerup', { bubbles: true, button: 0 }));
    await flushUi();

    selected = '   ';
    trigger?.dispatchEvent(
      new MouseEvent('contextmenu', { bubbles: true, cancelable: true, clientX: 10, clientY: 10 }),
    );
    await flushUi();
    items = Array.from(document.body.querySelectorAll<HTMLElement>('[role="menuitem"]'));
    expect(items.map((el) => el.textContent?.trim())).toEqual(['Copy Response']);
    items[0]?.dispatchEvent(new PointerEvent('pointerup', { bubbles: true, button: 0 }));
    await flushUi();

    expect(copied).toEqual(['selected snippet', 'Full assistant response']);
  });
});
