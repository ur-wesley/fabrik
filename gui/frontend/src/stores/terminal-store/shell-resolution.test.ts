import { afterEach, beforeEach, describe, expect, it, mock, spyOn } from 'bun:test';
import { createSignal, untrack } from 'solid-js';
import { TerminalService } from '../../../bindings/github.com/ur-wesley/fabrik/gui/index.js';
import { resolvedCall } from '../../features/environments/env-test-support';
import { createLeafNode } from '../../lib/terminal-split-tree';
import type {
  TerminalCreateRequest,
  TerminalPrefs,
  TerminalSessionInfo,
  TerminalShellProfile,
  TerminalTab,
} from '../../types/terminal';
import { useTerminalStore } from './index';
import { findDetectedShell, pickDefaultShell, resolveCreateShellId } from './queries';
import { wakeDormantTerminalTab, type DormantTabSpec } from './rehydrate';

/** What a Linux sandbox reports: the Windows shells a stored preference may still name are gone. */
const LINUX_SHELLS: readonly TerminalShellProfile[] = [
  {
    id: 'bash',
    label: 'Bash',
    command: 'bash',
    args: ['-l'],
    icon: 'i-mdi-bash',
    available: true,
    default: true,
  },
  {
    id: 'zsh',
    label: 'Zsh',
    command: 'zsh',
    args: ['-l'],
    icon: 'i-mdi-bash',
    available: true,
    default: false,
  },
];

function prefsWith(defaultShellId: string): TerminalPrefs {
  return {
    fontSize: 13,
    cursorStyle: 'bar',
    cursorBlink: true,
    copyOnSelect: false,
    scrollback: 5000,
    defaultShellId,
  };
}

describe('shell resolution', () => {
  it('finds a detected shell case-insensitively and ignores blank ids', () => {
    expect(findDetectedShell(LINUX_SHELLS, 'ZSH')?.id).toBe('zsh');
    expect(findDetectedShell(LINUX_SHELLS, 'pwsh')).toBeNull();
    expect(findDetectedShell(LINUX_SHELLS, '  ')).toBeNull();
  });

  it('keeps pickDefaultShell falling back to the host default', () => {
    expect(pickDefaultShell(LINUX_SHELLS, 'zsh')?.id).toBe('zsh');
    expect(pickDefaultShell(LINUX_SHELLS, 'pwsh')?.id).toBe('bash');
    expect(pickDefaultShell([], 'bash')).toBeNull();
  });

  it('never resolves a shell id this host does not detect', () => {
    expect(resolveCreateShellId(LINUX_SHELLS, 'pwsh')).toBe('');
    expect(resolveCreateShellId(LINUX_SHELLS, 'pwsh', 'cmd')).toBe('');
    expect(resolveCreateShellId(LINUX_SHELLS, 'zsh')).toBe('zsh');
    expect(resolveCreateShellId(LINUX_SHELLS, 'pwsh', 'bash')).toBe('bash');
    expect(resolveCreateShellId(LINUX_SHELLS, 'zsh', 'pwsh')).toBe('zsh');
    expect(resolveCreateShellId([], 'bash')).toBe('');
  });
});

const created: TerminalCreateRequest[] = [];
let reportedShellId = '';
let seq = 0;

function sessionFor(req: TerminalCreateRequest): TerminalSessionInfo {
  seq += 1;
  const shellId = reportedShellId !== '' ? reportedShellId : req.shell_id;
  return {
    id: `term-linux-${seq}`,
    repo_path: req.repo_path,
    shell_id: shellId,
    shell_label: shellId === '' ? 'Default shell' : shellId,
    title: shellId === '' ? 'Terminal' : shellId,
    pid: 1000 + seq,
    cols: req.cols,
    rows: req.rows,
    status: 'running',
    exit_code: null,
    running_task: false,
    active_command: '',
    task_started_at: '',
    created_at: '2026-01-01T00:00:00.000Z',
  };
}

beforeEach(() => {
  created.length = 0;
  reportedShellId = '';
  // Records every create request so a test can assert the exact shell id sent to the engine.
  spyOn(TerminalService, 'Create').mockImplementation(((req: TerminalCreateRequest) => {
    created.push(req);
    return resolvedCall(sessionFor(req));
  }) as never);
});

afterEach(() => {
  mock.restore();
});

/** The shells this run's host reports; earlier test files may already have initialized the store. */
async function detectedShellIds(): Promise<{ readonly ids: readonly string[]; foreign: string }> {
  const store = useTerminalStore();
  await store.ensureInitialized();
  const ids = store.shells().map((shell) => shell.id);
  expect(ids.length).toBeGreaterThan(0);
  return { ids, foreign: ids.includes('pwsh') ? 'no-such-shell' : 'pwsh' };
}

describe('terminal store on a host that does not offer the stored shell', () => {
  it('sends no shell id when the stored preference belongs to another OS', async () => {
    const store = useTerminalStore();
    const { ids, foreign } = await detectedShellIds();
    const detected = ids[ids.length - 1] ?? '';

    const repo = '/srv/repo-foreign-pref';
    store.setDefaultShellId(foreign);
    const tab = await store.createTab(repo);
    expect(tab).not.toBeNull();
    expect(created.at(-1)?.shell_id).toBe('');

    store.setDefaultShellId(detected);
    await store.createTab(repo);
    expect(created.at(-1)?.shell_id).toBe(detected);

    await store.closeRepoSessions(repo);
  });

  it('keeps an explicit per-tab shell only while the host detects it', async () => {
    const store = useTerminalStore();
    const { ids, foreign } = await detectedShellIds();
    const detected = ids[ids.length - 1] ?? '';

    const repo = '/srv/repo-explicit-shell';
    store.setDefaultShellId(detected);

    await store.createTab(repo, { shellId: detected });
    expect(created.at(-1)?.shell_id).toBe(detected);

    await store.createTab(repo, { shellId: foreign });
    expect(created.at(-1)?.shell_id).toBe(detected);

    await store.closeRepoSessions(repo);
  });

  it('splits and restarts a pane with a shell the host detects', async () => {
    const store = useTerminalStore();
    const { ids, foreign } = await detectedShellIds();
    const detected = ids[ids.length - 1] ?? '';

    const repo = '/srv/repo-split-shell';
    store.setDefaultShellId(detected);

    const tab = await store.createTab(repo);
    expect(tab).not.toBeNull();
    if (tab === null) {
      return;
    }

    // An engine session that reports a foreign shell (a tab restored from a Windows machine).
    reportedShellId = foreign;
    const split = await store.splitTab(repo, tab.id, 'horizontal');
    expect(split).not.toBeNull();
    expect(created.at(-1)?.shell_id).toBe(detected);

    const restartTarget = split?.id ?? tab.focusedSessionId;
    await store.restartSession(repo, tab.id, restartTarget);
    expect(created.at(-1)?.shell_id).toBe(detected);

    await store.closeRepoSessions(repo);
  });
});

describe('waking a dormant tab', () => {
  it('sends no shell id when both the tab shell and the preference belong to another OS', async () => {
    const repoPath = '/srv/repo-dormant';
    const dormantLeaf = 'dormant:ttab-dormant:0';
    const tab: TerminalTab = {
      id: 'ttab-dormant',
      repoPath,
      title: 'Windows PowerShell',
      customTitle: false,
      shellId: 'pwsh',
      panes: [dormantLeaf],
      splitDirection: 'horizontal',
      focusedSessionId: dormantLeaf,
      layout: createLeafNode(dormantLeaf),
      unread: false,
    };
    const [tabsByRepo, setTabsByRepo] = createSignal<
      Readonly<Record<string, readonly TerminalTab[]>>
    >({ [repoPath]: [tab] });
    const [sessions, setSessions] = createSignal<Readonly<Record<string, TerminalSessionInfo>>>({});
    const dormantTabSpecs = new Map<string, DormantTabSpec>([
      [tab.id, { repoPath, shellId: 'pwsh', paneCount: 1 }],
    ]);

    await wakeDormantTerminalTab({
      repoPath,
      tabId: tab.id,
      dormantTabSpecs,
      wakingTabs: new Map<string, Promise<void>>(),
      prefs: () => prefsWith('pwsh'),
      shells: () => LINUX_SHELLS,
      tabsByRepo,
      setTabsByRepo,
      upsertSession: (session) => setSessions((prev) => ({ ...prev, [session.id]: session })),
      marks: { owned: new Set<string>(), dismissed: new Set<string>() },
      runOwnCreate: (create) => create(),
    });

    expect(created.length).toBe(1);
    expect(created[0]?.shell_id).toBe('');
    expect(untrack(tabsByRepo)[repoPath]?.[0]?.panes.length).toBe(1);
    expect(Object.keys(untrack(sessions)).length).toBe(1);
  });
});
