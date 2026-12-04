import { afterEach, describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import { DiffFileTree } from './diff-file-tree';
import { parseDiffDocuments } from './diff-model';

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

const SAMPLE_DIFF = [
  'diff --git a/src/app.ts b/src/app.ts',
  'index 1111111..2222222 100644',
  '--- a/src/app.ts',
  '+++ b/src/app.ts',
  '@@ -1,1 +1,2 @@',
  ' export const a = 1;',
  '+export const b = 2;',
].join('\n');

describe('DiffFileTree context menu', () => {
  test('right-clicking a changed file shows Select, Focus, Copy Path, Copy Patch, and Open External', async () => {
    const docs = parseDiffDocuments(SAMPLE_DIFF);
    const calls: string[] = [];
    host = document.createElement('div');
    document.body.appendChild(host);

    dispose = render(
      () => (
        <DiffFileTree
          files={docs}
          totalCount={docs.length}
          filter=""
          onFilterChange={() => {}}
          activePath={null}
          focusedPath={null}
          onSelectFile={(p) => calls.push(`select:${p}`)}
          onToggleFocusFile={(p) => calls.push(`focus:${p ?? 'none'}`)}
          onOpenExternal={(p) => calls.push(`open:${p}`)}
        />
      ),
      host,
    );

    const row = host.querySelector('li');
    expect(row).not.toBeNull();
    row?.dispatchEvent(
      new MouseEvent('contextmenu', { bubbles: true, cancelable: true, clientX: 12, clientY: 12 }),
    );
    await flushUi();

    const items = Array.from(document.body.querySelectorAll<HTMLElement>('[role="menuitem"]'));
    expect(items.map((el) => el.textContent?.trim())).toEqual([
      'Select',
      'Focus Only This File',
      'Copy Path',
      'Copy Patch',
      'Open External',
    ]);

    const openItem = items.find((el) => el.textContent?.trim() === 'Open External');
    expect(openItem).toBeDefined();
    openItem?.dispatchEvent(new PointerEvent('pointerup', { bubbles: true, button: 0 }));
    await flushUi();
    expect(calls).toEqual(['open:src/app.ts']);
  });
});
