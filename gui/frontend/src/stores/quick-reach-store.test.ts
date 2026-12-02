import { beforeEach, describe, expect, spyOn, test } from 'bun:test';
import { api } from '../lib/api';
import { setActiveEnvForTest } from '../lib/api/env-runtime';
import { resetMockQuickReachDB } from '../lib/api/mock/mock-quick-reach';
import {
  filterByScope,
  normalizeProjectKey,
  resetQuickReachStoreForTest,
  sortQuickReachItems,
  useQuickReachStore,
} from './quick-reach-store';
import type { QuickReachItem } from '../types/quick-reach';

function makeItem(overrides: Partial<QuickReachItem> = {}): QuickReachItem {
  return {
    id: 'qri-1',
    label: 'Item',
    kind: 'file',
    target: 'C:\\repo\\a.txt',
    args: '',
    working_dir: '',
    open_with: 'default',
    group_id: '',
    stack_id: '',
    project_key: '',
    icon: '',
    color: 'default',
    pinned_to_rail: false,
    sort_order: 0,
    use_count: 0,
    last_used_at: '',
    created_at: '2026-01-01T00:00:00Z',
    updated_at: '2026-01-01T00:00:00Z',
    ...overrides,
  };
}

describe('QuickReachStore (SQLite-backed, zero localStorage)', () => {
  beforeEach(() => {
    localStorage.clear();
    resetMockQuickReachDB();
    resetQuickReachStoreForTest();
  });

  test('does not read or poll local QuickReach state while a remote environment is active', async () => {
    const getState = spyOn(api, 'qrGetState');
    const listRunning = spyOn(api, 'qrListRunning');
    const listRuns = spyOn(api, 'qrListRuns');
    setActiveEnvForTest('remote-1');
    try {
      const store = useQuickReachStore();
      await store.actions.ensureLoaded();
      await store.actions.refresh();
      await store.actions.refreshRunning();
      await store.actions.refreshRuns();

      expect(getState).not.toHaveBeenCalled();
      expect(listRunning).not.toHaveBeenCalled();
      expect(listRuns).not.toHaveBeenCalled();
      expect(store.state.loaded()).toBe(false);
    } finally {
      setActiveEnvForTest('local');
      getState.mockRestore();
      listRunning.mockRestore();
      listRuns.mockRestore();
    }
  });

  test('loads state without touching localStorage', async () => {
    const store = useQuickReachStore();
    await store.actions.ensureLoaded();

    expect(store.state.loaded()).toBe(true);
    expect(store.state.items().length).toBeGreaterThan(0);
    expect(store.state.stacks().length).toBeGreaterThan(0);
    expect(localStorage.length).toBe(0);
  });

  test('adds paths, creates groups, reorders items, and persists prefs without localStorage', async () => {
    const store = useQuickReachStore();
    await store.actions.ensureLoaded();

    const grp = await store.actions.upsertGroup({ name: 'Binaries', color: 'purple' });
    expect(grp).not.toBeNull();

    const added = await store.actions.addPaths(
      ['C:\\Tools\\eclipse.exe', 'https://example.com/docs'],
      { groupId: grp?.id, projectKey: normalizeProjectKey('C:\\Arbeit\\fabrik') },
    );
    expect(added).toBe(2);

    const created = store.state.items().filter((it) => it.group_id === grp?.id);
    expect(created.map((it) => it.kind)).toEqual(['binary', 'url']);

    store.actions.setSortMode('frequent');
    expect(store.state.prefs().sort_mode).toBe('frequent');
    expect(localStorage.length).toBe(0);
  });

  test('sorts and filters by global vs project scope', () => {
    const repoKey = normalizeProjectKey('C:\\Arbeit\\fabrik');
    const otherKey = normalizeProjectKey('C:\\Arbeit\\other');
    const items = [
      makeItem({
        id: '1',
        label: 'Zeta',
        kind: 'file',
        use_count: 1,
        project_key: '',
        sort_order: 2,
      }),
      makeItem({
        id: '2',
        label: 'Alpha',
        kind: 'binary',
        use_count: 9,
        project_key: repoKey,
        sort_order: 0,
      }),
      makeItem({
        id: '3',
        label: 'Beta',
        kind: 'dir',
        use_count: 4,
        project_key: otherKey,
        sort_order: 1,
      }),
    ];

    expect(filterByScope(items, repoKey, 'all').map((i) => i.id)).toEqual(['1', '2']);
    expect(filterByScope(items, repoKey, 'project').map((i) => i.id)).toEqual(['2']);
    expect(filterByScope(items, repoKey, 'global').map((i) => i.id)).toEqual(['1']);

    expect(sortQuickReachItems(items, 'name').map((i) => i.id)).toEqual(['2', '3', '1']);
    expect(sortQuickReachItems(items, 'frequent').map((i) => i.id)).toEqual(['2', '3', '1']);
    expect(sortQuickReachItems(items, 'kind').map((i) => i.id)).toEqual(['2', '3', '1']);
  });
});
