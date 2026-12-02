import { describe, expect, test } from 'bun:test';
import type { TerminalSessionInfo, TerminalTab } from '../../types/terminal';
import { attachSessionOutput, mergeAdoptedTabs, planAdoption } from './adoption';
import { groupRehydratedSessions } from './queries';
import {
  loadTerminalTabsState,
  normalizeTerminalRepoKey,
  saveTerminalTabsState,
} from '../terminal-prefs';

const REPO = 'C:\\Arbeit\\remote-repo';
const KEY = normalizeTerminalRepoKey(REPO);

function session(id: string, overrides: Partial<TerminalSessionInfo> = {}): TerminalSessionInfo {
  return {
    id,
    repo_path: REPO,
    shell_id: 'pwsh',
    shell_label: 'PowerShell 7',
    title: 'PowerShell 7',
    pid: 1,
    cols: 80,
    rows: 24,
    status: 'running',
    running_task: true,
    active_command: 'go test ./...',
    created_at: '2026-12-02T10:00:00Z',
    ...overrides,
  };
}

function ownTab(id: string, panes: readonly string[]): TerminalTab {
  return {
    id,
    repoPath: KEY,
    title: 'Own',
    customTitle: true,
    panes,
    splitDirection: 'horizontal',
    focusedSessionId: panes[0] ?? '',
    unread: false,
  };
}

function counter(prefix: string): () => string {
  let n = 0;
  return () => {
    n += 1;
    return `${prefix}-${n}`;
  };
}

/** A fake session output stream: subscribers receive (chunk, seq) like the output events. */
function fakeOutput(): {
  subscribe: (listener: (chunk: string, seq: number) => void) => () => void;
  emit: (chunk: string, seq: number) => void;
} {
  const listeners = new Set<(chunk: string, seq: number) => void>();
  return {
    subscribe: (listener) => {
      listeners.add(listener);
      return () => {
        listeners.delete(listener);
      };
    },
    emit: (chunk, seq) => {
      for (const fn of listeners) {
        fn(chunk, seq);
      }
    },
  };
}

describe('planAdoption', () => {
  test('a state event for an unknown session in a shown repo adds exactly one adopted tab', () => {
    const next = counter('adopted');
    const shown = new Set([KEY]);
    const sess = session('term-remote-1');

    const first = planAdoption({
      sessions: [sess],
      tabsByRepo: {},
      shownRepoKeys: shown,
      dismissed: new Set(),
      nextTabId: next,
    });
    expect(first[KEY]?.length).toBe(1);
    const tab = first[KEY]?.[0];
    expect(tab?.adopted).toBe(true);
    expect(tab?.customTitle).toBe(false);
    expect(tab?.title).toBe('go test ./...');
    expect(tab?.shellId).toBe('pwsh');
    expect(tab?.panes).toEqual(['term-remote-1']);
    expect(tab?.focusedSessionId).toBe('term-remote-1');

    // A repeated event after the tab is merged must not add a second tab.
    const merged = mergeAdoptedTabs({}, first);
    const again = planAdoption({
      sessions: [sess],
      tabsByRepo: merged,
      shownRepoKeys: shown,
      dismissed: new Set(),
      nextTabId: next,
    });
    expect(Object.keys(again).length).toBe(0);
    expect(merged[KEY]?.length).toBe(1);
  });

  test('a session that is already a pane of an own tab never gets a second tab', () => {
    const plan = planAdoption({
      sessions: [session('term-own-1')],
      tabsByRepo: { [KEY]: [ownTab('ttab-own', ['term-own-1'])] },
      shownRepoKeys: new Set([KEY]),
      dismissed: new Set(),
      nextTabId: counter('adopted'),
    });
    expect(Object.keys(plan).length).toBe(0);
  });

  test('a restored (persisted) adopted tab counts as already mapped, so reload restores it once', () => {
    const restored: TerminalTab = { ...ownTab('ttab-restored', ['term-remote-2']), adopted: true };
    const plan = planAdoption({
      sessions: [session('term-remote-2')],
      tabsByRepo: { [KEY]: [restored] },
      shownRepoKeys: new Set([KEY]),
      dismissed: new Set(),
      nextTabId: counter('adopted'),
    });
    expect(Object.keys(plan).length).toBe(0);
  });

  test('ignores sessions in repos that are not shown, exited sessions, and detached sessions', () => {
    const plan = planAdoption({
      sessions: [
        session('term-other', { repo_path: 'C:\\Arbeit\\other' }),
        session('term-exited', { status: 'exited' }),
        session('term-detached'),
      ],
      tabsByRepo: {},
      shownRepoKeys: new Set([KEY]),
      dismissed: new Set(['term-detached']),
      nextTabId: counter('adopted'),
    });
    expect(Object.keys(plan).length).toBe(0);
  });
});

describe('attachSessionOutput (sequence-exact replay)', () => {
  test('replays the snapshot, then writes live chunks above its seq, each once and in order', async () => {
    const out = fakeOutput();
    const replayed: string[] = [];
    const live: string[] = [];

    const unsubscribe = await attachSessionOutput({
      subscribe: out.subscribe,
      fetchSnapshot: async () => {
        // Chunk 1 is emitted before the snapshot, chunk 2 while it is in flight.
        out.emit('A', 1);
        await Promise.resolve();
        out.emit('B', 2);
        return { data: 'A', seq: 1 };
      },
      onReplay: (buffer) => replayed.push(buffer),
      onLive: (chunk) => live.push(chunk),
      isCancelled: () => false,
    });
    out.emit('C', 3);

    expect(replayed).toEqual(['A']);
    expect(live).toEqual(['B', 'C']);
    unsubscribe();
    out.emit('D', 4);
    expect(live).toEqual(['B', 'C']);
  });

  test('repeated identical chunks are neither dropped nor duplicated', async () => {
    const out = fakeOutput();
    const replayed: string[] = [];
    const live: string[] = [];
    const N = 5;

    await attachSessionOutput({
      subscribe: out.subscribe,
      fetchSnapshot: async () => {
        for (let i = 1; i <= N; i += 1) {
          out.emit('y\n', i);
        }
        // Chunks 1..N are inside the snapshot; chunk N+1 arrives while it loads.
        out.emit('y\n', N + 1);
        return { data: 'y\n'.repeat(N), seq: N };
      },
      onReplay: (buffer) => replayed.push(buffer),
      onLive: (chunk) => live.push(chunk),
      isCancelled: () => false,
    });
    out.emit('y\n', N + 2);

    expect(replayed).toEqual(['y\n'.repeat(N)]);
    // Exactly the two chunks above the snapshot: N+1 (held) and N+2 (live).
    expect(live).toEqual(['y\n', 'y\n']);
  });

  test('a late event for a chunk already in the buffer is dropped', async () => {
    const out = fakeOutput();
    const live: string[] = [];
    await attachSessionOutput({
      subscribe: out.subscribe,
      fetchSnapshot: async () => ({ data: 'hello', seq: 5 }),
      onReplay: () => {},
      onLive: (chunk) => live.push(chunk),
      isCancelled: () => false,
    });
    out.emit('late', 3);
    out.emit('edge', 5);
    out.emit('next', 6);
    expect(live).toEqual(['next']);
  });

  test('a failed snapshot writes every held and later chunk', async () => {
    const out = fakeOutput();
    const live: string[] = [];
    await attachSessionOutput({
      subscribe: out.subscribe,
      fetchSnapshot: async () => {
        out.emit('held', 1);
        throw new Error('gone');
      },
      onReplay: () => {
        throw new Error('no replay without a snapshot');
      },
      onLive: (chunk) => live.push(chunk),
      isCancelled: () => false,
    });
    out.emit('after', 2);
    expect(live).toEqual(['held', 'after']);
  });

  test('a cancelled attach unsubscribes and writes nothing', async () => {
    let subscribed = true;
    const live: string[] = [];
    const unsubscribe = await attachSessionOutput({
      subscribe: () => () => {
        subscribed = false;
      },
      fetchSnapshot: async () => ({ data: 'old', seq: 1 }),
      onReplay: () => {
        throw new Error('must not replay after cancel');
      },
      onLive: (chunk) => live.push(chunk),
      isCancelled: () => true,
    });
    unsubscribe();
    expect(subscribed).toBe(false);
    expect(live).toEqual([]);
  });
});

describe('restoring saved tabs at init', () => {
  const sessions = [
    session('term-owned', { repo_path: 'C:\\Arbeit\\other-repo' }),
    session('term-shown'),
    session('term-hidden', { repo_path: 'C:\\Arbeit\\hidden-repo' }),
  ];

  test('a session this GUI owns comes back as an own tab; other live sessions are adopted only in shown repos', () => {
    const { grouped } = groupRehydratedSessions(sessions, {}, counter('t'), {
      owned: new Set(['term-owned']),
      detached: new Set(),
      shownRepoKeys: new Set([KEY]),
    });
    const owned = grouped[normalizeTerminalRepoKey('C:\\Arbeit\\other-repo')]?.[0];
    expect(owned?.panes).toEqual(['term-owned']);
    expect(owned?.adopted).toBeUndefined();

    const shown = grouped[KEY]?.[0];
    expect(shown?.panes).toEqual(['term-shown']);
    expect(shown?.adopted).toBe(true);

    expect(grouped[normalizeTerminalRepoKey('C:\\Arbeit\\hidden-repo')]).toBeUndefined();
  });

  test('a session that already has a saved tab or is detached is not restored again', () => {
    const { grouped } = groupRehydratedSessions(
      sessions,
      { [KEY]: [ownTab('ttab-saved', ['term-shown'])] },
      counter('t'),
      { owned: new Set(), detached: new Set(['term-owned']), shownRepoKeys: new Set([KEY]) },
    );
    expect(Object.keys(grouped).length).toBe(0);
  });
});

describe('adopted flag persistence', () => {
  test('an adopted tab and the session marks round-trip through saved tab state', () => {
    saveTerminalTabsState(
      { [KEY]: [{ ...ownTab('ttab-adopt', ['term-remote-9']), adopted: true }] },
      { [KEY]: 'ttab-adopt' },
      { owned: ['term-owned-1'], dismissed: ['term-detached-1'] },
    );
    const restored = loadTerminalTabsState();
    expect(restored.tabsByRepo[KEY]?.[0]?.adopted).toBe(true);
    expect(restored.tabsByRepo[KEY]?.[0]?.panes).toEqual(['term-remote-9']);
    expect(restored.sessionMarks.owned).toEqual(['term-owned-1']);
    expect(restored.sessionMarks.dismissed).toEqual(['term-detached-1']);
  });
});
