import { describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import { useTerminalStore } from '../../stores/terminal-store';
import { TerminalSurfaceArea } from './terminal-surface-area';

interface PaneRect {
  readonly left: string;
  readonly top: string;
  readonly width: string;
  readonly height: string;
}

function expectPaneRect(host: HTMLElement, sessionId: string, expected: PaneRect): void {
  const pane = host.querySelector<HTMLElement>(`[data-testid="terminal-split-pane-${sessionId}"]`);
  expect(pane).not.toBeNull();
  if (pane === null) {
    return;
  }
  expect(pane.style.left).toBe(expected.left);
  expect(pane.style.top).toBe(expected.top);
  expect(pane.style.width).toBe(expected.width);
  expect(pane.style.height).toBe(expected.height);
}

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

  test('manages split panes: close buttons, DOM preservation, orientation toggle, and keyboard shortcuts', async () => {
    const store = useTerminalStore();
    const repo = 'C:\\Arbeit\\repo-split-surface';
    await store.closeRepoSessions(repo);

    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <TerminalSurfaceArea repoPath={repo} />, host);

    try {
      const tab = await store.createTab(repo, { title: 'Shell' });
      expect(tab).not.toBeNull();
      if (tab === null) {
        return;
      }
      await new Promise((r) => setTimeout(r, 20));

      const firstSessionId = tab.panes[0] ?? '';
      const originalPaneNode = host.querySelector<HTMLElement>(
        `[data-testid="ghostty-pane-${firstSessionId}"]`,
      );
      expect(originalPaneNode).not.toBeNull();
      expect(host.querySelectorAll('[data-testid^="terminal-pane-header-"]').length).toBe(0);

      // Split right via toolbar button
      const splitRightBtn = host.querySelector<HTMLButtonElement>(
        'button[aria-label="Split terminal right"]',
      );
      expect(splitRightBtn).not.toBeNull();
      splitRightBtn?.click();
      await new Promise((r) => setTimeout(r, 20));

      const splitTabState = store.activeTabForRepo(repo);
      expect(splitTabState?.panes.length).toBe(2);
      const secondSessionId = splitTabState?.panes[1] ?? '';

      // Surviving pane DOM node must be preserved (no WASM remount) across 1 -> 2
      expect(
        host.querySelector<HTMLElement>(`[data-testid="ghostty-pane-${firstSessionId}"]`),
      ).toBe(originalPaneNode);
      expect(host.querySelectorAll('[data-testid^="terminal-pane-header-"]').length).toBe(2);
      expect(host.querySelectorAll('[data-testid^="terminal-pane-close-"]').length).toBe(2);
      expect(
        host.querySelector<HTMLButtonElement>('button[aria-label="Close focused terminal pane"]'),
      ).not.toBeNull();
      expect(
        host.querySelector<HTMLButtonElement>('button[aria-label="Toggle split orientation"]'),
      ).not.toBeNull();

      // Toggle split orientation flips the layout direction and pane geometry
      const splitContainer = host.querySelector<HTMLElement>(
        '[data-testid="terminal-split-layout"]',
      );
      expect(splitContainer?.dataset.splitDirection).toBe('horizontal');
      expectPaneRect(host, firstSessionId, {
        left: '0%',
        top: '0%',
        width: '50%',
        height: '100%',
      });
      expectPaneRect(host, secondSessionId, {
        left: '50%',
        top: '0%',
        width: '50%',
        height: '100%',
      });
      host
        .querySelector<HTMLButtonElement>('button[aria-label="Toggle split orientation"]')
        ?.click();
      await new Promise((r) => setTimeout(r, 10));
      expect(splitContainer?.dataset.splitDirection).toBe('vertical');
      expectPaneRect(host, firstSessionId, {
        left: '0%',
        top: '0%',
        width: '100%',
        height: '50%',
      });
      expectPaneRect(host, secondSessionId, {
        left: '0%',
        top: '50%',
        width: '100%',
        height: '50%',
      });

      // Ctrl+Alt+ArrowLeft / ArrowRight cycles focus between panes
      const scope = host.querySelector<HTMLElement>('[data-tab-scope="terminal"]');
      scope?.focus();
      expect(store.activeTabForRepo(repo)?.focusedSessionId).toBe(secondSessionId);
      pressCombo([
        { key: 'Control', ctrlKey: true },
        { key: 'Alt', ctrlKey: true, altKey: true },
        { key: 'ArrowLeft', ctrlKey: true, altKey: true },
      ]);
      expect(store.activeTabForRepo(repo)?.focusedSessionId).toBe(firstSessionId);
      pressCombo([
        { key: 'Control', ctrlKey: true },
        { key: 'Alt', ctrlKey: true, altKey: true },
        { key: 'ArrowRight', ctrlKey: true, altKey: true },
      ]);
      expect(store.activeTabForRepo(repo)?.focusedSessionId).toBe(secondSessionId);

      // Clicking the split pane header close button closes only that pane and preserves original DOM node
      const secondCloseBtn = host.querySelector<HTMLButtonElement>(
        `[data-testid="terminal-pane-close-${secondSessionId}"]`,
      );
      expect(secondCloseBtn).not.toBeNull();
      secondCloseBtn?.click();
      await new Promise((r) => setTimeout(r, 20));

      expect(store.activeTabForRepo(repo)?.panes).toEqual([firstSessionId]);
      expect(host.querySelectorAll('[data-testid^="terminal-pane-header-"]').length).toBe(0);
      expect(
        host.querySelector<HTMLElement>(`[data-testid="ghostty-pane-${firstSessionId}"]`),
      ).toBe(originalPaneNode);

      // Split again and test toolbar "Close focused terminal pane" button
      splitRightBtn?.click();
      await new Promise((r) => setTimeout(r, 20));
      expect(store.activeTabForRepo(repo)?.panes.length).toBe(2);
      host
        .querySelector<HTMLButtonElement>('button[aria-label="Close focused terminal pane"]')
        ?.click();
      await new Promise((r) => setTimeout(r, 20));
      expect(store.activeTabForRepo(repo)?.panes).toEqual([firstSessionId]);

      // Split again and test Shift+Ctrl+W (Shift pressed before Control): first closes pane, second closes tab
      splitRightBtn?.click();
      await new Promise((r) => setTimeout(r, 20));
      expect(store.activeTabForRepo(repo)?.panes.length).toBe(2);
      scope?.focus();
      pressCombo([
        { key: 'Shift', shiftKey: true },
        { key: 'Control', ctrlKey: true, shiftKey: true },
        { key: 'W', ctrlKey: true, shiftKey: true },
      ]);
      await new Promise((r) => setTimeout(r, 20));
      expect(store.tabsForRepo(repo).length).toBe(1);
      expect(store.activeTabForRepo(repo)?.panes.length).toBe(1);

      pressCombo([
        { key: 'Shift', shiftKey: true },
        { key: 'Control', ctrlKey: true, shiftKey: true },
        { key: 'W', ctrlKey: true, shiftKey: true },
      ]);
      await new Promise((r) => setTimeout(r, 20));
      expect(store.tabsForRepo(repo).length).toBe(0);
    } finally {
      dispose();
      host.remove();
      await store.closeRepoSessions(repo);
    }
  });

  test('splitting right then splitting down nests only the focused pane and preserves surviving Ghostty DOM nodes', async () => {
    const store = useTerminalStore();
    const repo = 'C:\\Arbeit\\repo-nested-split-surface';
    await store.closeRepoSessions(repo);

    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <TerminalSurfaceArea repoPath={repo} />, host);

    try {
      const tab = await store.createTab(repo, { title: 'Shell' });
      expect(tab).not.toBeNull();
      if (tab === null) {
        return;
      }
      await new Promise((r) => setTimeout(r, 20));

      const paneA = tab.panes[0] ?? '';
      const paneANode = host.querySelector<HTMLElement>(`[data-testid="ghostty-pane-${paneA}"]`);
      expect(paneANode).not.toBeNull();

      const splitRightBtn = host.querySelector<HTMLButtonElement>(
        'button[aria-label="Split terminal right"]',
      );
      splitRightBtn?.click();
      await new Promise((r) => setTimeout(r, 20));

      const afterRight = store.activeTabForRepo(repo);
      expect(afterRight?.panes.length).toBe(2);
      const paneB = afterRight?.panes[1] ?? '';
      const paneBNode = host.querySelector<HTMLElement>(`[data-testid="ghostty-pane-${paneB}"]`);
      expect(paneBNode).not.toBeNull();
      expect(afterRight?.focusedSessionId).toBe(paneB);

      expectPaneRect(host, paneA, { left: '0%', top: '0%', width: '50%', height: '100%' });
      expectPaneRect(host, paneB, { left: '50%', top: '0%', width: '50%', height: '100%' });

      const splitDownBtn = host.querySelector<HTMLButtonElement>(
        'button[aria-label="Split terminal down"]',
      );
      splitDownBtn?.click();
      await new Promise((r) => setTimeout(r, 20));

      const afterDown = store.activeTabForRepo(repo);
      expect(afterDown?.panes.length).toBe(3);
      const paneC = afterDown?.panes[2] ?? '';
      expect(afterDown?.focusedSessionId).toBe(paneC);

      // Only the focused pane (B) becomes a column: A stays full-height, C nests under B.
      expectPaneRect(host, paneA, { left: '0%', top: '0%', width: '50%', height: '100%' });
      expectPaneRect(host, paneB, { left: '50%', top: '0%', width: '50%', height: '50%' });
      expectPaneRect(host, paneC, { left: '50%', top: '50%', width: '50%', height: '50%' });

      // Surviving WASM panes keep the exact same DOM nodes (zero remounts).
      expect(host.querySelector<HTMLElement>(`[data-testid="ghostty-pane-${paneA}"]`)).toBe(
        paneANode,
      );
      expect(host.querySelector<HTMLElement>(`[data-testid="ghostty-pane-${paneB}"]`)).toBe(
        paneBNode,
      );

      const paneCClose = host.querySelector<HTMLButtonElement>(
        `[data-testid="terminal-pane-close-${paneC}"]`,
      );
      expect(paneCClose).not.toBeNull();
      paneCClose?.click();
      await new Promise((r) => setTimeout(r, 20));

      const afterClose = store.activeTabForRepo(repo);
      expect(afterClose?.panes).toEqual([paneA, paneB]);
      expectPaneRect(host, paneB, { left: '50%', top: '0%', width: '50%', height: '100%' });
      expect(host.querySelector<HTMLElement>(`[data-testid="ghostty-pane-${paneA}"]`)).toBe(
        paneANode,
      );
      expect(host.querySelector<HTMLElement>(`[data-testid="ghostty-pane-${paneB}"]`)).toBe(
        paneBNode,
      );
    } finally {
      dispose();
      host.remove();
      await store.closeRepoSessions(repo);
    }
  });
});
