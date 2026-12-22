import { afterEach, describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import { ContextMenuRoot, ContextMenuTrigger } from '../../components/ui/context-menu';
import { TerminalTabContextMenu } from './terminal-tab-context-menu';

let host: HTMLElement | undefined;
let dispose: (() => void) | undefined;

afterEach(() => {
  dispose?.();
  host?.remove();
  for (const portal of Array.from(document.body.querySelectorAll('[role="menu"]'))) {
    portal.remove();
  }
  dispose = undefined;
  host = undefined;
});

async function flushUi(): Promise<void> {
  await Promise.resolve();
  await new Promise((resolve) => setTimeout(resolve, 25));
}

describe('TerminalTabContextMenu', () => {
  test('opens on right-click and dispatches active tab actions', async () => {
    const calls: string[] = [];
    host = document.createElement('div');
    document.body.appendChild(host);

    dispose = render(
      () => (
        <ContextMenuRoot>
          <ContextMenuTrigger as="button" type="button">
            Tab 1
          </ContextMenuTrigger>
          <TerminalTabContextMenu
            isActive={true}
            canSplit={true}
            runningTask={true}
            onOpen={() => calls.push('open')}
            onRename={() => calls.push('rename')}
            onSplitRight={() => calls.push('split-right')}
            onSplitDown={() => calls.push('split-down')}
            onRestart={() => calls.push('restart')}
            onInterrupt={() => calls.push('interrupt')}
            onClose={() => calls.push('close')}
          />
        </ContextMenuRoot>
      ),
      host,
    );

    const trigger = host.querySelector('button');
    trigger?.dispatchEvent(
      new MouseEvent('contextmenu', { bubbles: true, cancelable: true, clientX: 10, clientY: 10 }),
    );
    await flushUi();

    const items = Array.from(document.body.querySelectorAll<HTMLElement>('[role="menuitem"]'));
    expect(items.map((el) => el.textContent?.trim())).toEqual([
      'RenameF2',
      'Focus Tab',
      'Split Right',
      'Split Down',
      'Restart',
      'Interrupt',
      'Close Tab',
    ]);

    const interruptItem = items.find((el) => el.textContent?.trim() === 'Interrupt');
    expect(interruptItem).toBeDefined();
    interruptItem?.dispatchEvent(new PointerEvent('pointerup', { bubbles: true, button: 0 }));
    await flushUi();
    expect(calls).toEqual(['interrupt']);
  });

  test('shows Close Session only when the tab is adopted and the caller allows it', async () => {
    const calls: string[] = [];
    host = document.createElement('div');
    document.body.appendChild(host);

    dispose = render(
      () => (
        <ContextMenuRoot>
          <ContextMenuTrigger as="button" type="button">
            Tab 1
          </ContextMenuTrigger>
          <TerminalTabContextMenu
            isActive={false}
            canSplit={true}
            runningTask={false}
            onOpen={() => calls.push('open')}
            onRename={() => calls.push('rename')}
            onSplitRight={() => calls.push('split-right')}
            onSplitDown={() => calls.push('split-down')}
            onRestart={() => calls.push('restart')}
            onInterrupt={() => calls.push('interrupt')}
            onClose={() => calls.push('close')}
            showCloseSession={true}
            onCloseSession={() => calls.push('close-session')}
          />
        </ContextMenuRoot>
      ),
      host,
    );

    host.querySelector('button')?.dispatchEvent(
      new MouseEvent('contextmenu', {
        bubbles: true,
        cancelable: true,
        clientX: 10,
        clientY: 10,
      }),
    );
    await flushUi();

    const items = Array.from(document.body.querySelectorAll<HTMLElement>('[role="menuitem"]'));
    expect(items.map((el) => el.textContent?.trim())).toEqual([
      'RenameF2',
      'Open Tab',
      'Close Tab',
      'Close Session',
    ]);
    const closeSession = items.find((el) => el.textContent?.trim() === 'Close Session');
    closeSession?.dispatchEvent(new PointerEvent('pointerup', { bubbles: true, button: 0 }));
    await flushUi();
    expect(calls).toEqual(['close-session']);
  });
});
