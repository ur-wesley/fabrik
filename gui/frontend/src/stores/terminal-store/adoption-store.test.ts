import { afterEach, describe, expect, spyOn, test } from 'bun:test';
import { okAsync } from '@ur-wesley/ts-prelude/result';
import { api } from '../../lib/api';
import type { TerminalSessionInfo } from '../../types/terminal';
import { loadTerminalTabsState } from '../terminal-prefs';
import { useTerminalStore } from '../terminal-store';

const REMOTE_REPO = 'C:\\Arbeit\\adopt-store-remote';
const OWN_REPO = 'C:\\Arbeit\\adopt-store-own';

function engineSession(id: string, repoPath: string): TerminalSessionInfo {
  return {
    id,
    repo_path: repoPath,
    shell_id: 'pwsh',
    shell_label: 'PowerShell 7',
    title: 'PowerShell 7',
    pid: 7,
    cols: 80,
    rows: 24,
    status: 'running',
    running_task: false,
    created_at: '2026-12-02T10:00:00Z',
  };
}

const spies: { mockRestore(): void }[] = [];

afterEach(() => {
  for (const spy of spies.splice(0)) {
    spy.mockRestore();
  }
});

describe('terminal-store adoption of sessions from other GUIs', () => {
  test('adopts a session the engine lists once, and never adds it again on a repeat', async () => {
    const store = useTerminalStore();
    const list = spyOn(api, 'terminalList').mockImplementation(() =>
      okAsync([engineSession('term-remote-adopt-1', REMOTE_REPO)]),
    );
    spies.push(list);

    await store.adoptRepoSessions(REMOTE_REPO);
    await store.adoptRepoSessions(REMOTE_REPO);

    const tabs = store.tabsForRepo(REMOTE_REPO);
    expect(tabs.length).toBe(1);
    expect(tabs[0]?.adopted).toBe(true);
    expect(tabs[0]?.customTitle).toBe(false);
    expect(tabs[0]?.panes).toEqual(['term-remote-adopt-1']);
    await store.closeRepoSessions(REMOTE_REPO);
  });

  test('closing an adopted tab detaches: the session keeps running and does not come back', async () => {
    const store = useTerminalStore();
    const list = spyOn(api, 'terminalList').mockImplementation(() =>
      okAsync([engineSession('term-remote-adopt-2', REMOTE_REPO)]),
    );
    const close = spyOn(api, 'terminalClose').mockImplementation(() => okAsync(true));
    spies.push(list, close);

    await store.adoptRepoSessions(REMOTE_REPO);
    const tab = store.tabsForRepo(REMOTE_REPO)[0];
    expect(tab).toBeDefined();
    if (tab === undefined) {
      return;
    }
    await store.closeTab(REMOTE_REPO, tab.id);

    expect(close.mock.calls.map((call) => call[0])).not.toContain('term-remote-adopt-2');
    expect(store.tabsForRepo(REMOTE_REPO).length).toBe(0);

    // The engine still lists the session, but this GUI detached from it.
    await store.adoptRepoSessions(REMOTE_REPO);
    expect(store.tabsForRepo(REMOTE_REPO).length).toBe(0);
  });

  test('a detached session stays dismissed after a reload: the close saves the dismissed mark', async () => {
    const store = useTerminalStore();
    const list = spyOn(api, 'terminalList').mockImplementation(() =>
      okAsync([engineSession('term-remote-adopt-4', REMOTE_REPO)]),
    );
    const close = spyOn(api, 'terminalClose').mockImplementation(() => okAsync(true));
    spies.push(list, close);

    await store.adoptRepoSessions(REMOTE_REPO);
    const tab = store.tabsForRepo(REMOTE_REPO)[0];
    expect(tab).toBeDefined();
    if (tab === undefined) {
      return;
    }
    await store.closeTab(REMOTE_REPO, tab.id);

    // The tab write saves the persisted state; the mark must be in that save, not only in memory.
    expect(loadTerminalTabsState().sessionMarks.dismissed).toContain('term-remote-adopt-4');
    // After a reload the engine still lists the session, and it is not adopted again.
    await store.adoptRepoSessions(REMOTE_REPO);
    expect(store.tabsForRepo(REMOTE_REPO).length).toBe(0);
  });

  test('closing an adopted tab with an own pane closes the own pane and detaches the adopted one, dismissal saved', async () => {
    const store = useTerminalStore();
    const list = spyOn(api, 'terminalList').mockImplementation(() =>
      okAsync([engineSession('term-remote-mix-1', REMOTE_REPO)]),
    );
    const create = spyOn(api, 'terminalCreate').mockImplementation(() =>
      okAsync(engineSession('term-remote-mix-own', REMOTE_REPO)),
    );
    const close = spyOn(api, 'terminalClose').mockImplementation(() => okAsync(true));
    spies.push(list, create, close);

    await store.adoptRepoSessions(REMOTE_REPO);
    const tab = store.tabsForRepo(REMOTE_REPO)[0];
    expect(tab).toBeDefined();
    if (tab === undefined) {
      return;
    }
    await store.splitTab(REMOTE_REPO, tab.id, 'horizontal');
    expect(store.tabsForRepo(REMOTE_REPO)[0]?.panes).toEqual([
      'term-remote-mix-1',
      'term-remote-mix-own',
    ]);
    expect(store.tabsForRepo(REMOTE_REPO)[0]?.adopted).toBe(true);

    await store.closeTab(REMOTE_REPO, tab.id);

    const closed = close.mock.calls.map((call) => call[0]);
    expect(closed).toContain('term-remote-mix-own');
    expect(closed).not.toContain('term-remote-mix-1');
    expect(loadTerminalTabsState().sessionMarks.dismissed).toContain('term-remote-mix-1');
  });

  test('Close Session on an adopted tab kills its session', async () => {
    const store = useTerminalStore();
    const list = spyOn(api, 'terminalList').mockImplementation(() =>
      okAsync([engineSession('term-remote-adopt-3', REMOTE_REPO)]),
    );
    const close = spyOn(api, 'terminalClose').mockImplementation(() => okAsync(true));
    spies.push(list, close);

    await store.adoptRepoSessions(REMOTE_REPO);
    const tab = store.tabsForRepo(REMOTE_REPO)[0];
    expect(tab).toBeDefined();
    if (tab === undefined) {
      return;
    }
    await store.closeTab(REMOTE_REPO, tab.id, { killSessions: true });

    expect(close.mock.calls.map((call) => call[0])).toContain('term-remote-adopt-3');
  });

  test('a session this GUI created is not adopted a second time as another GUI session', async () => {
    const store = useTerminalStore();
    const created = await store.createTab(OWN_REPO, { title: 'Own shell' });
    expect(created).not.toBeNull();
    const ownSessionId = created?.focusedSessionId ?? '';
    const list = spyOn(api, 'terminalList').mockImplementation(() =>
      okAsync([engineSession(ownSessionId, OWN_REPO)]),
    );
    spies.push(list);

    await store.adoptRepoSessions(OWN_REPO);

    const tabs = store.tabsForRepo(OWN_REPO);
    expect(tabs.length).toBe(1);
    expect(tabs[0]?.adopted).not.toBe(true);
    expect(tabs[0]?.title).toBe('Own shell');
    await store.closeRepoSessions(OWN_REPO);
  });
});
