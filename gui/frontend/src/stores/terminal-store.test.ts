import { describe, expect, test } from 'bun:test';
import { clampTerminalFontSize, resolveGhosttyTheme } from '../features/terminal/ghostty-loader';
import type { TerminalSessionInfo, TerminalTab } from '../types/terminal';
import {
  clampDockHeight,
  formatTaskElapsed,
  loadTerminalTabsState,
  normalizeTerminalRepoKey,
  resolveTabAutoTitle,
  saveTerminalTabsState,
} from './terminal-prefs';
import { useTerminalStore } from './terminal-store';

describe('terminal-prefs & helpers', () => {
  test('normalizes Windows and Unix repo paths consistently', () => {
    expect(normalizeTerminalRepoKey('C:\\Arbeit\\fabrik\\')).toBe('c:\\Arbeit\\fabrik');
    expect(normalizeTerminalRepoKey('c:/Arbeit/fabrik')).toBe('c:\\Arbeit\\fabrik');
    expect(normalizeTerminalRepoKey('/Users/dev/repo/')).toBe('/Users/dev/repo');
    expect(normalizeTerminalRepoKey('  ')).toBe('');
  });

  test('clamps dock height and font size within safe bounds', () => {
    expect(clampDockHeight(50)).toBe(160);
    expect(clampDockHeight(320)).toBe(320);
    expect(clampDockHeight(9999)).toBe(680);
    expect(clampTerminalFontSize(4)).toBe(10);
    expect(clampTerminalFontSize(14)).toBe(14);
    expect(clampTerminalFontSize(48)).toBe(24);
  });

  test('resolves auto tab title unless customTitle is set', () => {
    const baseTab: TerminalTab = {
      id: 'ttab-1',
      repoPath: '/repo',
      title: 'Bash',
      customTitle: false,
      panes: ['term-1'],
      splitDirection: 'horizontal',
      focusedSessionId: 'term-1',
      unread: false,
    };
    const runningSession: TerminalSessionInfo = {
      id: 'term-1',
      repo_path: '/repo',
      shell_id: 'bash',
      shell_label: 'Bash',
      title: 'Bash',
      pid: 123,
      cols: 80,
      rows: 24,
      status: 'running',
      running_task: true,
      active_command: 'go test',
      created_at: new Date().toISOString(),
    };
    expect(resolveTabAutoTitle(baseTab, runningSession)).toBe('go test');
    expect(resolveTabAutoTitle({ ...baseTab, customTitle: true }, runningSession)).toBeNull();
  });

  test('formats elapsed duration and builds light/dark Ghostty themes', () => {
    const now = Date.parse('2026-11-22T22:05:00.000Z');
    expect(formatTaskElapsed('2026-11-22T22:04:45.000Z', now)).toBe('15s');
    expect(formatTaskElapsed('2026-11-22T22:03:55.000Z', now)).toBe('1m 05s');
    expect(formatTaskElapsed('', now)).toBe('');

    const light = resolveGhosttyTheme(false);
    const dark = resolveGhosttyTheme(true);
    expect(light.background).not.toBe(dark.background);
    expect(light.foreground).toBeDefined();
    expect(dark.cursor).toBeDefined();
  });
});

describe('terminal-store', () => {
  test('isolates terminal tabs per project and supports splits, rename, and font zoom', async () => {
    const store = useTerminalStore();
    const repoA = 'C:\\Arbeit\\repo-alpha';
    const repoB = 'C:\\Arbeit\\repo-beta';

    const tabA = await store.createTab(repoA, { title: 'Shell A' });
    expect(tabA).not.toBeNull();
    const tabB = await store.createTab(repoB, { title: 'Shell B' });
    expect(tabB).not.toBeNull();

    expect(store.tabsForRepo(repoA).length).toBe(1);
    expect(store.tabsForRepo(repoB).length).toBe(1);
    expect(store.activeTabForRepo(repoA)?.title).toBe('Shell A');
    expect(store.activeTabForRepo(repoB)?.title).toBe('Shell B');

    if (tabA !== null) {
      const splitSess = await store.splitTab(repoA, tabA.id, 'horizontal');
      expect(splitSess).not.toBeNull();
      expect(store.activeTabForRepo(repoA)?.panes.length).toBe(2);

      store.renameTab(repoA, tabA.id, 'Build Runner');
      expect(store.activeTabForRepo(repoA)?.title).toBe('Build Runner');
      expect(store.activeTabForRepo(repoA)?.customTitle).toBe(true);
    }

    const beforeFont = store.prefs().fontSize;
    store.zoomFont(2);
    expect(store.prefs().fontSize).toBe(beforeFont + 2);
    store.resetFont();
    expect(store.prefs().fontSize).toBe(13);

    await store.closeRepoSessions(repoA);
    await store.closeRepoSessions(repoB);
    expect(store.tabsForRepo(repoA).length).toBe(0);
    expect(store.tabsForRepo(repoB).length).toBe(0);
  });

  test('tracks detected shells, default shell selection, and per-shell tab creation', async () => {
    const store = useTerminalStore();
    await store.ensureInitialized();
    const detected = store.shells();
    expect(detected.length).toBeGreaterThanOrEqual(2);

    store.setDefaultShellId('git-bash');
    expect(store.effectiveDefaultShell()?.id).toBe('git-bash');

    const repo = 'C:\\Arbeit\\repo-shells';
    const cmdTab = await store.createTab(repo, { shellId: 'cmd', title: 'Command Prompt' });
    expect(cmdTab).not.toBeNull();
    if (cmdTab !== null) {
      const sess = store.sessionById(cmdTab.focusedSessionId);
      expect(sess?.shell_id).toBe('cmd');
      expect(sess?.shell_label).toBe('Command Prompt');

      // Focusing an already-focused pane should not replace the tab object reference.
      const beforeTabs = store.tabsForRepo(repo);
      store.focusPane(repo, cmdTab.id, cmdTab.focusedSessionId);
      expect(store.tabsForRepo(repo)).toBe(beforeTabs);
    }
    await store.closeRepoSessions(repo);
  });

  test('supports bottom and right dock placement transitions', async () => {
    const store = useTerminalStore();
    await store.openDock('C:\\Arbeit\\repo-placement');
    expect(store.dock().open).toBe(true);
    expect(store.dock().placement).toBe('bottom');

    store.setPlacement('right');
    expect(store.dock().placement).toBe('right');
    expect(store.dock().open).toBe(false);

    store.setPlacement('bottom');
    expect(store.dock().placement).toBe('bottom');
    expect(store.dock().open).toBe(true);

    store.closeDock();
    expect(store.dock().open).toBe(false);
    await store.closeRepoSessions('C:\\Arbeit\\repo-placement');
  });

  test('allows empty terminal dock without an open tab on open and after closing the last tab', async () => {
    const store = useTerminalStore();
    const repo = 'C:\\Arbeit\\repo-empty-allowed';
    await store.closeRepoSessions(repo);

    await store.openDock(repo);
    expect(store.dock().open).toBe(true);
    expect(store.tabsForRepo(repo).length).toBe(0);

    const tab = await store.createTab(repo, { title: 'Temp' });
    expect(tab).not.toBeNull();
    expect(store.tabsForRepo(repo).length).toBe(1);

    if (tab !== null) {
      await store.closeTab(repo, tab.id);
    }
    expect(store.tabsForRepo(repo).length).toBe(0);
    expect(store.dock().open).toBe(true);

    store.closeDock();
    await store.closeRepoSessions(repo);
  });

  test('steps tabs, selects tab slots, and reopens closed tabs per repo', async () => {
    const store = useTerminalStore();
    const repo = 'C:\\Arbeit\\repo-tab-nav';
    await store.closeRepoSessions(repo);

    const t1 = await store.createTab(repo, { title: 'One' });
    const t2 = await store.createTab(repo, { title: 'Two' });
    const t3 = await store.createTab(repo, { title: 'Three' });
    expect(t1).not.toBeNull();
    expect(t2).not.toBeNull();
    expect(t3).not.toBeNull();
    expect(store.activeTabForRepo(repo)?.id).toBe(t3?.id);

    store.stepTab(repo, 1);
    expect(store.activeTabForRepo(repo)?.id).toBe(t1?.id);

    store.stepTab(repo, -1);
    expect(store.activeTabForRepo(repo)?.id).toBe(t3?.id);

    store.selectTabSlot(repo, 2);
    expect(store.activeTabForRepo(repo)?.id).toBe(t2?.id);

    store.selectTabSlot(repo, 8);
    expect(store.activeTabForRepo(repo)?.id).toBe(t3?.id);

    if (t2 !== null) {
      await store.closeTab(repo, t2.id);
      expect(store.tabsForRepo(repo).length).toBe(2);
      const reopened = await store.reopenTab(repo);
      expect(reopened).not.toBeNull();
      expect(reopened?.title).toBe('Two');
      expect(store.tabsForRepo(repo).length).toBe(3);
      expect(store.tabsForRepo(repo)[1]?.id).toBe(reopened?.id);
    }

    await store.closeRepoSessions(repo);
  });

  test('persists terminal tabs and active tab selection per repo', () => {
    saveTerminalTabsState(
      {
        'C:\\Arbeit\\proj-a': [
          {
            id: 'ttab-1',
            repoPath: 'C:\\Arbeit\\proj-a',
            title: 'Build Shell',
            customTitle: true,
            shellId: 'pwsh',
            panes: ['term-1', 'term-2'],
            splitDirection: 'vertical',
            focusedSessionId: 'term-2',
            unread: false,
          },
        ],
      },
      { 'C:\\Arbeit\\proj-a': 'ttab-1' },
    );

    const restored = loadTerminalTabsState();
    const key = normalizeTerminalRepoKey('C:\\Arbeit\\proj-a');
    expect(restored.tabsByRepo[key]?.length).toBe(1);
    expect(restored.tabsByRepo[key]?.[0]?.title).toBe('Build Shell');
    expect(restored.tabsByRepo[key]?.[0]?.shellId).toBe('pwsh');
    expect(restored.tabsByRepo[key]?.[0]?.panes).toEqual(['term-1', 'term-2']);
    expect(restored.activeTabIdByRepo[key]).toBe('ttab-1');
  });
});
