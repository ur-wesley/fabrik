import { describe, expect, test } from 'bun:test';
import { clampTerminalFontSize, resolveGhosttyTheme } from '../lib/terminal-theme';
import { scopedStorageKey } from '../context/workspace-persistence';
import { STORAGE_TERMINAL_TABS_KEY } from '../core/constants';
import { MAX_TERMINAL_PANES, type TerminalSessionInfo, type TerminalTab } from '../types/terminal';
import {
  clampDockHeight,
  formatTaskElapsed,
  loadTerminalTabsState,
  normalizeTerminalRepoKey,
  resolveTabAutoTitle,
  saveTerminalTabsState,
} from './terminal-prefs';
import { useTerminalStore } from './terminal-store';
import { runningTasksFor } from './terminal-store/queries';

describe('terminal-prefs & helpers', () => {
  test('normalizes Windows and Unix repo paths consistently', () => {
    expect(normalizeTerminalRepoKey('C:\\Arbeit\\fabrik\\')).toBe('c:\\arbeit\\fabrik');
    expect(normalizeTerminalRepoKey('c:/Arbeit/fabrik')).toBe('c:\\arbeit\\fabrik');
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

  test('matches backend lowercased Windows session repo_path against mixed-case tab paths only', () => {
    const sessions: Readonly<Record<string, TerminalSessionInfo>> = {
      'term-1': {
        id: 'term-1',
        repo_path: 'c:\\arbeit\\fabrik',
        shell_id: 'pwsh',
        shell_label: 'PowerShell 7',
        title: 'PowerShell 7',
        pid: 101,
        cols: 80,
        rows: 24,
        status: 'running',
        running_task: true,
        active_command: 'go test ./...',
        created_at: '2026-12-01T12:00:00Z',
      },
    };
    const matched = runningTasksFor(sessions, 'C:\\Arbeit\\Fabrik');
    expect(matched.length).toBe(1);
    expect(matched[0]?.id).toBe('term-1');
    expect(runningTasksFor(sessions, 'C:\\Arbeit\\Other').length).toBe(0);
  });

  test('supports up to MAX_TERMINAL_PANES splits, closePane focus tracking, toggleSplitDirection, and focusAdjacentPane', async () => {
    const store = useTerminalStore();
    const repo = 'C:\\Arbeit\\repo-multi-split';
    await store.closeRepoSessions(repo);

    const tab = await store.createTab(repo, { title: 'Main' });
    expect(tab).not.toBeNull();
    if (tab === null) {
      return;
    }

    // 1-pane toggleSplitDirection is a no-op
    store.toggleSplitDirection(repo, tab.id);
    expect(store.activeTabForRepo(repo)?.splitDirection).toBe('horizontal');

    const panesCreated: string[] = [tab.panes[0] ?? ''];
    for (let i = 1; i < MAX_TERMINAL_PANES; i++) {
      await new Promise((r) => setTimeout(r, 5));
      const splitSess = await store.splitTab(repo, tab.id, i % 2 === 1 ? 'horizontal' : 'vertical');
      expect(splitSess).not.toBeNull();
      if (splitSess !== null) {
        panesCreated.push(splitSess.id);
      }
    }
    expect(store.activeTabForRepo(repo)?.panes.length).toBe(MAX_TERMINAL_PANES);

    // Rejects a 5th split beyond MAX_TERMINAL_PANES
    const rejected = await store.splitTab(repo, tab.id, 'horizontal');
    expect(rejected).toBeNull();
    expect(store.activeTabForRepo(repo)?.panes.length).toBe(MAX_TERMINAL_PANES);

    // Toggle split direction flips between vertical and horizontal
    const beforeDir = store.activeTabForRepo(repo)?.splitDirection;
    store.toggleSplitDirection(repo, tab.id);
    const flippedDir = store.activeTabForRepo(repo)?.splitDirection;
    expect(flippedDir).toBe(beforeDir === 'horizontal' ? 'vertical' : 'horizontal');
    store.toggleSplitDirection(repo, tab.id);
    expect(store.activeTabForRepo(repo)?.splitDirection).toBe(beforeDir);

    // focusAdjacentPane cycles forward and backward
    const currentPanes = store.activeTabForRepo(repo)?.panes ?? [];
    const firstPane = currentPanes[0] ?? '';
    const secondPane = currentPanes[1] ?? '';
    const lastPane = currentPanes[currentPanes.length - 1] ?? '';
    store.focusPane(repo, tab.id, firstPane);
    expect(store.activeTabForRepo(repo)?.focusedSessionId).toBe(firstPane);
    store.focusAdjacentPane(repo, tab.id, 1);
    expect(store.activeTabForRepo(repo)?.focusedSessionId).toBe(secondPane);
    store.focusAdjacentPane(repo, tab.id, -1);
    expect(store.activeTabForRepo(repo)?.focusedSessionId).toBe(firstPane);
    store.focusAdjacentPane(repo, tab.id, -1);
    expect(store.activeTabForRepo(repo)?.focusedSessionId).toBe(lastPane);

    // Closing an unfocused pane preserves current focus
    store.focusPane(repo, tab.id, firstPane);
    await store.closePane(repo, tab.id, secondPane);
    expect(store.activeTabForRepo(repo)?.panes).not.toContain(secondPane);
    expect(store.activeTabForRepo(repo)?.focusedSessionId).toBe(firstPane);

    // Closing the focused pane shifts focus to a surviving neighbor
    await store.closePane(repo, tab.id, firstPane);
    const afterClose = store.activeTabForRepo(repo);
    expect(afterClose?.panes.length).toBe(2);
    expect(afterClose?.focusedSessionId).not.toBe(firstPane);
    expect(afterClose?.panes).toContain(afterClose?.focusedSessionId ?? '');

    // Closing remaining panes one by one closes the tab on the final pane
    for (const sid of Array.from(afterClose?.panes ?? [])) {
      await store.closePane(repo, tab.id, sid);
    }
    expect(store.tabsForRepo(repo).length).toBe(0);
    await store.closeRepoSessions(repo);
  });

  test('nests splits: split right then split down keeps a horizontal root', async () => {
    const store = useTerminalStore();
    const repo = 'C:\\Arbeit\\repo-nested-split';
    await store.closeRepoSessions(repo);

    const tab = await store.createTab(repo, { title: 'Nested' });
    expect(tab).not.toBeNull();
    if (tab === null) return;
    const paneA = tab.focusedSessionId;

    await new Promise((r) => setTimeout(r, 5));
    const right = await store.splitTab(repo, tab.id, 'horizontal');
    expect(right).not.toBeNull();
    if (right === null) return;
    const paneB = right.id;

    await new Promise((r) => setTimeout(r, 5));
    const down = await store.splitTab(repo, tab.id, 'vertical');
    expect(down).not.toBeNull();
    if (down === null) return;
    const paneC = down.id;

    const layout = store.activeTabForRepo(repo)?.layout;
    expect(layout?.kind).toBe('split');
    if (layout?.kind !== 'split') return;
    // The root split stays horizontal (A on the left, B/C stacked on the right), not a flat column.
    expect(layout.direction).toBe('horizontal');
    expect(layout.first).toEqual({ kind: 'leaf', sessionId: paneA });
    expect(layout.second.kind).toBe('split');
    if (layout.second.kind !== 'split') return;
    expect(layout.second.direction).toBe('vertical');
    expect(layout.second.first).toEqual({ kind: 'leaf', sessionId: paneB });
    expect(layout.second.second).toEqual({ kind: 'leaf', sessionId: paneC });

    // Closing C collapses vertical(B, C) back to a clean horizontal(A, B).
    await store.closePane(repo, tab.id, paneC);
    const collapsed = store.activeTabForRepo(repo)?.layout;
    expect(collapsed?.kind).toBe('split');
    if (collapsed?.kind === 'split') {
      expect(collapsed.direction).toBe('horizontal');
      expect(collapsed.first).toEqual({ kind: 'leaf', sessionId: paneA });
      expect(collapsed.second).toEqual({ kind: 'leaf', sessionId: paneB });
    }
    await store.closeRepoSessions(repo);
  });

  test('resizeSplit updates the split ratio and survives save/load', async () => {
    const store = useTerminalStore();
    const repo = 'C:\\Arbeit\\repo-resize-split';
    await store.closeRepoSessions(repo);

    const tab = await store.createTab(repo, { title: 'Resize' });
    expect(tab).not.toBeNull();
    if (tab === null) return;
    await new Promise((r) => setTimeout(r, 5));
    const split = await store.splitTab(repo, tab.id, 'horizontal');
    expect(split).not.toBeNull();
    if (split === null) return;

    const layout = store.activeTabForRepo(repo)?.layout;
    expect(layout?.kind).toBe('split');
    if (layout?.kind !== 'split') return;
    store.resizeSplit(repo, tab.id, layout.id, 0.3);
    const resizedTab = store.activeTabForRepo(repo);
    expect(resizedTab?.layout?.kind).toBe('split');
    if (resizedTab?.layout?.kind === 'split') {
      expect(resizedTab.layout.ratio).toBeCloseTo(0.3, 5);
    }

    expect(resizedTab).not.toBeNull();
    if (resizedTab === null) return;
    saveTerminalTabsState({ [repo]: [resizedTab] }, { [repo]: resizedTab.id });
    const restored = loadTerminalTabsState();
    const key = normalizeTerminalRepoKey(repo);
    const restoredTab = restored.tabsByRepo[key]?.[0];
    expect(restoredTab?.layout?.kind).toBe('split');
    if (restoredTab?.layout?.kind === 'split') {
      expect(restoredTab.layout.ratio).toBeCloseTo(0.3, 5);
    }
    expect(restoredTab?.panes).toEqual(resizedTab.panes);
    await store.closeRepoSessions(repo);
  });

  test('toggleSplitDirection with three panes flips only the focused parent split', async () => {
    const store = useTerminalStore();
    const repo = 'C:\\Arbeit\\repo-toggle-nested';
    await store.closeRepoSessions(repo);

    const tab = await store.createTab(repo, { title: 'Toggle' });
    expect(tab).not.toBeNull();
    if (tab === null) return;
    const paneA = tab.focusedSessionId;
    await new Promise((r) => setTimeout(r, 5));
    const right = await store.splitTab(repo, tab.id, 'horizontal');
    if (right === null) return;
    const paneB = right.id;
    await new Promise((r) => setTimeout(r, 5));
    const down = await store.splitTab(repo, tab.id, 'vertical');
    if (down === null) return;
    const paneC = down.id;

    const before = store.activeTabForRepo(repo)?.layout;
    expect(before?.kind).toBe('split');
    if (before?.kind !== 'split' || before.second.kind !== 'split') return;
    expect(before.direction).toBe('horizontal');
    expect(before.second.direction).toBe('vertical');

    store.toggleSplitDirection(repo, tab.id);

    const after = store.activeTabForRepo(repo)?.layout;
    expect(after?.kind).toBe('split');
    if (after?.kind !== 'split' || after.second.kind !== 'split') return;
    // Root horizontal stays put; only the focused pane's parent (the right branch) flips.
    expect(after.direction).toBe('horizontal');
    expect(after.first).toEqual({ kind: 'leaf', sessionId: paneA });
    expect(after.second.direction).toBe('horizontal');
    expect(after.second.first).toEqual({ kind: 'leaf', sessionId: paneB });
    expect(after.second.second).toEqual({ kind: 'leaf', sessionId: paneC });
    await store.closeRepoSessions(repo);
  });

  test('loads legacy tabs without layout and normalizes a valid split tree', () => {
    const key = scopedStorageKey(STORAGE_TERMINAL_TABS_KEY);
    const repoPath = 'C:\\Arbeit\\repo-legacy';
    globalThis.localStorage.setItem(
      key,
      JSON.stringify({
        version: 1,
        status: 'ready',
        savedAt: Date.now(),
        context: {
          tabsByRepo: {
            [repoPath]: [
              {
                id: 'ttab-legacy',
                repoPath,
                title: 'Legacy',
                customTitle: false,
                shellId: 'pwsh',
                panes: ['legacy-1', 'legacy-2'],
                splitDirection: 'vertical',
                focusedSessionId: 'legacy-2',
              },
            ],
          },
          activeTabIdByRepo: { [repoPath]: 'ttab-legacy' },
          sessionMarks: { owned: [], dismissed: [] },
        },
      }),
    );

    const restored = loadTerminalTabsState();
    const repoKey = normalizeTerminalRepoKey(repoPath);
    const tab = restored.tabsByRepo[repoKey]?.[0];
    expect(tab).toBeDefined();
    expect(tab?.panes).toEqual(['legacy-1', 'legacy-2']);
    expect(tab?.layout?.kind).toBe('split');
    if (tab?.layout?.kind === 'split') {
      expect(tab.layout.direction).toBe('vertical');
      expect(tab.layout.first).toEqual({ kind: 'leaf', sessionId: 'legacy-1' });
      expect(tab.layout.second).toEqual({ kind: 'leaf', sessionId: 'legacy-2' });
    }
    expect(tab?.splitDirection).toBe('vertical');
    expect(tab?.focusedSessionId).toBe('legacy-2');
    globalThis.localStorage.removeItem(key);
  });
});
