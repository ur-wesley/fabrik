import { afterEach, describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import { ContextMenuRoot, ContextMenuTrigger } from '../../components/ui/context-menu';
import { TrackerBatchContextMenu, TrackerJobContextMenu } from './tracker-context-menu';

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

describe('Tracker context menus', () => {
  test('job row context menu dispatches reorder, retry, and remove for queued/failed jobs', async () => {
    const calls: string[] = [];
    host = document.createElement('div');
    document.body.appendChild(host);

    dispose = render(
      () => (
        <ContextMenuRoot>
          <ContextMenuTrigger as="div">Job row</ContextMenuTrigger>
          <TrackerJobContextMenu
            status="failed"
            allowReorder={true}
            busy={false}
            hasThoughtChat={true}
            onOpen={() => calls.push('open')}
            onOpenChat={() => calls.push('chat')}
            onMoveUp={() => calls.push('up')}
            onMoveDown={() => calls.push('down')}
            onCancel={() => calls.push('cancel')}
            onRetry={() => calls.push('retry')}
            onRemove={() => calls.push('remove')}
          />
        </ContextMenuRoot>
      ),
      host,
    );

    host.querySelector('div')?.dispatchEvent(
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
      'Open',
      'Open Chat',
      'Move Up',
      'Move Down',
      'Retry',
      'Remove',
    ]);
    const retryItem = items.find((el) => el.textContent?.trim() === 'Retry');
    expect(retryItem).toBeDefined();
    retryItem?.dispatchEvent(new PointerEvent('pointerup', { bubbles: true, button: 0 }));
    await flushUi();
    expect(calls).toEqual(['retry']);
  });

  test('batch header context menu offers Collapse and Retry Failed Steps', async () => {
    const calls: string[] = [];
    host = document.createElement('div');
    document.body.appendChild(host);

    dispose = render(
      () => (
        <ContextMenuRoot>
          <ContextMenuTrigger as="div">Batch header</ContextMenuTrigger>
          <TrackerBatchContextMenu
            collapsed={false}
            hasRetryable={true}
            busy={false}
            onToggleCollapse={() => calls.push('toggle')}
            onRetryFailed={() => calls.push('retry-batch')}
          />
        </ContextMenuRoot>
      ),
      host,
    );

    host.querySelector('div')?.dispatchEvent(
      new MouseEvent('contextmenu', {
        bubbles: true,
        cancelable: true,
        clientX: 15,
        clientY: 15,
      }),
    );
    await flushUi();

    const items = Array.from(document.body.querySelectorAll<HTMLElement>('[role="menuitem"]'));
    expect(items.map((el) => el.textContent?.trim())).toEqual(['Collapse', 'Retry Failed Steps']);
    const retryBatchItem = items.find((el) => el.textContent?.trim() === 'Retry Failed Steps');
    expect(retryBatchItem).toBeDefined();
    retryBatchItem?.dispatchEvent(new PointerEvent('pointerup', { bubbles: true, button: 0 }));
    await flushUi();
    expect(calls).toEqual(['retry-batch']);
  });
});
