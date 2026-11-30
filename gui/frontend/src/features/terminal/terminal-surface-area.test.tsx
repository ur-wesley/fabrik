import { describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import { useTerminalStore } from '../../stores/terminal-store';
import { TerminalSurfaceArea } from './terminal-surface-area';

function pressCombo(
  keys: readonly {
    readonly key: string;
    readonly ctrlKey?: boolean;
    readonly shiftKey?: boolean;
    readonly altKey?: boolean;
  }[],
): void {
  for (const spec of keys) {
    window.dispatchEvent(
      new KeyboardEvent('keydown', {
        key: spec.key,
        ctrlKey: spec.ctrlKey ?? false,
        shiftKey: spec.shiftKey ?? false,
        altKey: spec.altKey ?? false,
        bubbles: true,
        cancelable: true,
      }),
    );
  }
  for (let i = keys.length - 1; i >= 0; i--) {
    const spec = keys[i];
    if (spec !== undefined) {
      window.dispatchEvent(new KeyboardEvent('keyup', { key: spec.key, bubbles: true }));
    }
  }
}

describe('TerminalSurfaceArea', () => {
  test('renders empty state without auto-creating a terminal tab', async () => {
    const store = useTerminalStore();
    const repo = 'C:\\Arbeit\\repo-empty-surface';
    await store.closeRepoSessions(repo);

    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <TerminalSurfaceArea repoPath={repo} />, host);

    try {
      await Promise.resolve();
      expect(store.tabsForRepo(repo).length).toBe(0);
      expect(host.textContent).toContain('No open terminal sessions for this project');

      const openBtn = Array.from(host.querySelectorAll('button')).find((b) =>
        b.textContent?.includes('Open Terminal'),
      );
      expect(openBtn).toBeDefined();

      const splitRightBtn = host.querySelector<HTMLButtonElement>(
        'button[aria-label="Split terminal right"]',
      );
      const splitDownBtn = host.querySelector<HTMLButtonElement>(
        'button[aria-label="Split terminal down"]',
      );
      expect(splitRightBtn?.disabled).toBe(true);
      expect(splitDownBtn?.disabled).toBe(true);

      openBtn?.click();
      await new Promise((r) => setTimeout(r, 20));
      expect(store.tabsForRepo(repo).length).toBe(1);
    } finally {
      dispose();
      host.remove();
      await store.closeRepoSessions(repo);
    }
  });

  test('handles terminal-emulator tab hotkeys when focused and does not close on bare Ctrl+W', async () => {
    const store = useTerminalStore();
    const repo = 'C:\\Arbeit\\repo-term-hotkeys';
    await store.closeRepoSessions(repo);

    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <TerminalSurfaceArea repoPath={repo} />, host);

    try {
      const scope = host.querySelector<HTMLElement>('[data-tab-scope="terminal"]');
      expect(scope).not.toBeNull();
      scope?.focus();

      // Ctrl+Shift+T opens two terminal tabs
      pressCombo([
        { key: 'Control', ctrlKey: true },
        { key: 'Shift', ctrlKey: true, shiftKey: true },
        { key: 'T', ctrlKey: true, shiftKey: true },
      ]);
      await new Promise((r) => setTimeout(r, 20));
      pressCombo([
        { key: 'Control', ctrlKey: true },
        { key: 'Shift', ctrlKey: true, shiftKey: true },
        { key: 'T', ctrlKey: true, shiftKey: true },
      ]);
      await new Promise((r) => setTimeout(r, 20));
      expect(store.tabsForRepo(repo).length).toBe(2);
      const firstId = store.tabsForRepo(repo)[0]?.id;
      const secondId = store.tabsForRepo(repo)[1]?.id;
      expect(store.activeTabForRepo(repo)?.id).toBe(secondId);

      // Ctrl+Tab cycles back to first tab
      pressCombo([
        { key: 'Control', ctrlKey: true },
        { key: 'Tab', ctrlKey: true },
      ]);
      expect(store.activeTabForRepo(repo)?.id).toBe(firstId);

      // Alt+2 selects second tab
      pressCombo([
        { key: 'Alt', altKey: true },
        { key: '2', altKey: true },
      ]);
      expect(store.activeTabForRepo(repo)?.id).toBe(secondId);

      // Bare Ctrl+W must NOT close the terminal tab (stays available for shell ^W)
      pressCombo([
        { key: 'Control', ctrlKey: true },
        { key: 'w', ctrlKey: true },
      ]);
      await new Promise((r) => setTimeout(r, 20));
      expect(store.tabsForRepo(repo).length).toBe(2);

      // Ctrl+Shift+W closes active terminal tab
      pressCombo([
        { key: 'Control', ctrlKey: true },
        { key: 'Shift', ctrlKey: true, shiftKey: true },
        { key: 'W', ctrlKey: true, shiftKey: true },
      ]);
      await new Promise((r) => setTimeout(r, 20));
      expect(store.tabsForRepo(repo).length).toBe(1);
    } finally {
      dispose();
      host.remove();
      await store.closeRepoSessions(repo);
    }
  });
});
