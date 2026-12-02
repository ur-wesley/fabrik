import { afterEach, describe, expect, it } from 'bun:test';
import { render } from 'solid-js/web';
import { setActiveEnvForTest } from '../../lib/api/env-runtime';
import { installNativeContextMenuSuppression } from '../../lib/native-context-menu';
import type { OverviewController } from './use-overview-controller';
import { OverviewFileContextTarget } from './overview-file-context-target';

const flush = async (ms = 10): Promise<void> => {
  await new Promise((resolve) => setTimeout(resolve, ms));
};

// Only the members the file context menu reads are provided.
const ctrl = {
  repo: () => 'C:\\Arbeit\\fabrik',
  currentDir: () => '',
  handleOpenFile: () => undefined,
  handleRevealInExplorer: () => undefined,
  actions: {
    openFileInExternalEditor: async () => undefined,
    revealFileInExplorer: async () => undefined,
  },
} as unknown as OverviewController;

let dispose: (() => void) | null = null;
let host: HTMLDivElement | null = null;
let uninstall: (() => void) | null = null;

function mountTarget(): HTMLElement {
  host = document.createElement('div');
  document.body.appendChild(host);
  dispose = render(
    () => (
      <OverviewFileContextTarget path="src/main.go" isDir={false} ctrl={ctrl}>
        <span data-testid="row">src/main.go</span>
      </OverviewFileContextTarget>
    ),
    host,
  );
  return host.querySelector('[data-testid="row"]') as HTMLElement;
}

async function openMenuLabels(): Promise<string[]> {
  await flush(20);
  const row = host?.querySelector('[data-testid="row"]') as HTMLElement;
  row.dispatchEvent(
    new MouseEvent('contextmenu', { bubbles: true, cancelable: true, clientX: 10, clientY: 10 }),
  );
  for (let i = 0; i < 1000; i += 1) {
    const items = Array.from(document.body.querySelectorAll('[role="menuitem"]'));
    if (items.length > 0) {
      return items.map((item) => (item.textContent ?? '').trim());
    }
    await flush();
  }
  throw new Error('file context menu did not open');
}

afterEach(() => {
  uninstall?.();
  uninstall = null;
  dispose?.();
  host?.remove();
  dispose = null;
  host = null;
  for (const menu of Array.from(document.body.querySelectorAll('[role="menu"]'))) {
    menu.remove();
  }
  setActiveEnvForTest('local');
});

describe('OverviewFileContextMenu', () => {
  it('offers Open in Code Editor and Reveal in Explorer on the local machine', async () => {
    setActiveEnvForTest('local');

    mountTarget();
    uninstall = installNativeContextMenuSuppression();

    const labels = await openMenuLabels();

    expect(labels.some((l) => l.includes('Open in Code Editor'))).toBe(true);
    expect(labels.some((l) => l.includes('Reveal in Explorer'))).toBe(true);
  }, 15000);

  it('hides the editor and reveal items on a remote environment but keeps copy actions', async () => {
    setActiveEnvForTest('remote-1');

    mountTarget();
    uninstall = installNativeContextMenuSuppression();

    const labels = await openMenuLabels();

    expect(labels.some((l) => l.includes('Open in Code Editor'))).toBe(false);
    expect(labels.some((l) => l.includes('Reveal in Explorer'))).toBe(false);
    expect(labels.some((l) => l.includes('Copy Full Path'))).toBe(true);
  }, 15000);
});
