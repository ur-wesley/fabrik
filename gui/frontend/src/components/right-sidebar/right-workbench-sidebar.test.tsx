import { describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import { AppProvider } from '../../context/app-context';
import { useTerminalStore } from '../../stores/terminal-store';
import { useWorkbenchStore } from '../../stores/workbench-prefs';
import { RightWorkbenchSidebar } from './right-workbench-sidebar';

function pressCombo(
  keys: readonly {
    readonly key: string;
    readonly ctrlKey?: boolean;
    readonly shiftKey?: boolean;
  }[],
): void {
  for (const spec of keys) {
    window.dispatchEvent(
      new KeyboardEvent('keydown', {
        key: spec.key,
        ctrlKey: spec.ctrlKey ?? false,
        shiftKey: spec.shiftKey ?? false,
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

describe('RightWorkbenchSidebar tab hotkeys', () => {
  test('switches sidebar tabs with Ctrl+Tab / Ctrl+1..4 and defers to nested terminal when focused', async () => {
    const workbench = useWorkbenchStore();
    const terminal = useTerminalStore();
    const repo = 'C:\\Arbeit\\repo-rws-hotkeys';
    await terminal.closeRepoSessions(repo);
    workbench.openTabForScreen('improve', 'diff');

    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <AppProvider>
          <RightWorkbenchSidebar
            screen="improve"
            repoPath={repo}
            onToggleFullscreenDiff={() => {}}
          />
        </AppProvider>
      ),
      host,
    );

    try {
      const sidebarScope = host.querySelector<HTMLElement>('[data-tab-scope="right-workbench"]');
      expect(sidebarScope).not.toBeNull();
      sidebarScope?.focus();

      // improve allowedTabs: ['files', 'diff', 'checks', 'terminal']
      pressCombo([
        { key: 'Control', ctrlKey: true },
        { key: 'Tab', ctrlKey: true },
      ]);
      expect(workbench.prefsForScreen('improve').activeTab).toBe('checks');

      // Step once more onto the terminal tab so the nested terminal scope mounts.
      pressCombo([
        { key: 'Control', ctrlKey: true },
        { key: 'Tab', ctrlKey: true },
      ]);
      expect(workbench.prefsForScreen('improve').activeTab).toBe('terminal');

      // Focus nested terminal scope: Ctrl+Shift+T creates a terminal tab, Ctrl+Tab stays in terminal
      let termScope = host.querySelector<HTMLElement>('[data-tab-scope="terminal"]');
      for (let i = 0; i < 20 && termScope === null; i += 1) {
        await new Promise((r) => setTimeout(r, 10));
        termScope = host.querySelector<HTMLElement>('[data-tab-scope="terminal"]');
      }
      expect(termScope).not.toBeNull();
      termScope?.focus();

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
      expect(terminal.tabsForRepo(repo).length).toBe(2);

      const secondTermId = terminal.tabsForRepo(repo)[1]?.id;
      const firstTermId = terminal.tabsForRepo(repo)[0]?.id;
      expect(terminal.activeTabForRepo(repo)?.id).toBe(secondTermId);

      pressCombo([
        { key: 'Control', ctrlKey: true },
        { key: 'Tab', ctrlKey: true },
      ]);
      expect(terminal.activeTabForRepo(repo)?.id).toBe(firstTermId);
      // Right sidebar stays on terminal tab
      expect(workbench.prefsForScreen('improve').activeTab).toBe('terminal');

      // Focus back on sidebar shell: Ctrl+1 jumps to 'files', Ctrl+W collapses sidebar
      sidebarScope?.focus();
      pressCombo([
        { key: 'Control', ctrlKey: true },
        { key: '1', ctrlKey: true },
      ]);
      expect(workbench.prefsForScreen('improve').activeTab).toBe('files');

      pressCombo([
        { key: 'Control', ctrlKey: true },
        { key: 'w', ctrlKey: true },
      ]);
      expect(workbench.prefsForScreen('improve').open).toBe(false);
    } finally {
      dispose();
      host.remove();
      await terminal.closeRepoSessions(repo);
    }
  });
});

describe('RightWorkbenchSidebar rail icon sizing', () => {
  test('rail tab buttons use icon sizing without horizontal padding and keep 16px icons', async () => {
    const workbench = useWorkbenchStore();
    const terminal = useTerminalStore();
    const repo = 'C:\\Arbeit\\repo-rws-rail-icons';
    await terminal.closeRepoSessions(repo);
    workbench.setChangedFileCount(0);
    workbench.minimizeForScreen('improve');

    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <AppProvider>
          <RightWorkbenchSidebar
            screen="improve"
            repoPath={repo}
            onToggleFullscreenDiff={() => {}}
          />
        </AppProvider>
      ),
      host,
    );

    try {
      await new Promise((r) => setTimeout(r, 20));
      const rail = host.querySelector('[data-testid="right-workbench-rail"]');
      expect(rail).not.toBeNull();
      const tabButtons = Array.from(
        rail?.querySelectorAll('button[aria-label^="Open "][aria-label$=" panel"]') ?? [],
      );
      expect(tabButtons.length).toBe(4);
      expect(rail?.querySelector('button[aria-label="Hide sidebar rail"]')).toBeNull();
      for (const btn of tabButtons) {
        expect(btn.classList.contains('px-2.5')).toBe(false);
        expect(btn.classList.contains('p-0')).toBe(true);
        expect(btn.classList.contains('size-7')).toBe(true);
        const icon = btn.querySelector('span[class*="i-mdi-"]');
        expect(icon).not.toBeNull();
        expect(icon?.classList.contains('size-4')).toBe(true);
        expect(icon?.classList.contains('shrink-0')).toBe(true);
      }
    } finally {
      dispose();
      host.remove();
      await terminal.closeRepoSessions(repo);
    }
  });
});
