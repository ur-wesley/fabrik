import { afterEach, describe, expect, test } from 'bun:test';
import { STORAGE_DROP_OPEN_KEY, STORAGE_WORKSPACE_KEY } from '../core/constants';
import { readString, removeKey, writeString } from '../core/storage';
import { setActiveEnvForTest } from '../lib/api/env-runtime';
import {
  hasPersistedWorkspace,
  loadPersistedWorkspace,
  persistedWorkspaceDefaults,
  resolveInitialSelectedRepo,
  savePersistedWorkspace,
  scopedStorageKey,
  workspaceStorageKey,
} from './workspace-persistence';

describe('workspace-persistence', () => {
  test('recovers cleanly from corrupt JSON and rejects tampered non-matching payloads', () => {
    removeKey(STORAGE_WORKSPACE_KEY);
    expect(loadPersistedWorkspace()).toEqual(persistedWorkspaceDefaults());

    writeString(STORAGE_WORKSPACE_KEY, '{corrupt-json');
    expect(loadPersistedWorkspace()).toEqual(persistedWorkspaceDefaults());

    writeString(
      STORAGE_WORKSPACE_KEY,
      JSON.stringify({
        version: 1,
        status: 'ready',
        context: { recents: [123], openTabs: 'bad' },
        savedAt: 1000,
      }),
    );
    expect(loadPersistedWorkspace(1000)).toEqual(persistedWorkspaceDefaults());
    removeKey(STORAGE_WORKSPACE_KEY);
  });

  test('migrates legacy unversioned v0 payloads and round-trips versioned snapshots', () => {
    writeString(
      STORAGE_WORKSPACE_KEY,
      JSON.stringify({
        recents: ['/repo/a', 42],
        openTabs: ['/repo/a'],
        selectedTab: '/repo/a',
        collapsedLanes: ['done'],
        memFilterProject: false,
        initApps: ['Cursor', 'invalid app!', 'opencode'],
      }),
    );

    expect(loadPersistedWorkspace(1000)).toEqual({
      recents: ['/repo/a'],
      openTabs: ['/repo/a'],
      selectedTab: '/repo/a',
      memFilterProject: false,
    });

    savePersistedWorkspace(
      {
        recents: ['/repo/b'],
        openTabs: ['/repo/b'],
        selectedTab: '/repo/b',
        memFilterProject: true,
      },
      2000,
    );

    expect(loadPersistedWorkspace(2000)).toEqual({
      recents: ['/repo/b'],
      openTabs: ['/repo/b'],
      selectedTab: '/repo/b',
      memFilterProject: true,
    });
    expect(hasPersistedWorkspace()).toBe(true);
    removeKey(STORAGE_WORKSPACE_KEY);
    expect(hasPersistedWorkspace()).toBe(false);
  });

  test('resolveInitialSelectedRepo matches Windows casing and keeps empty openTabs empty', () => {
    expect(
      resolveInitialSelectedRepo({
        recents: ['C:\\Arbeit\\fabrik'],
        openTabs: [],
        selectedTab: 'C:\\Arbeit\\fabrik',
        memFilterProject: true,
      }),
    ).toBeNull();

    expect(
      resolveInitialSelectedRepo({
        recents: ['C:\\Arbeit\\alpha', 'C:\\Arbeit\\beta'],
        openTabs: ['C:\\Arbeit\\alpha', 'C:\\Arbeit\\beta'],
        selectedTab: 'c:\\arbeit\\beta',
        memFilterProject: true,
      }),
    ).toBe('C:\\Arbeit\\beta');
  });
});

describe('workspace-persistence per environment', () => {
  const remoteKey = `${STORAGE_WORKSPACE_KEY}@env:remote-1`;
  const localWorkspace = {
    recents: ['/repo/local'],
    openTabs: ['/repo/local'],
    selectedTab: '/repo/local',
    memFilterProject: true,
  };

  afterEach(() => {
    setActiveEnvForTest('local');
    removeKey(STORAGE_WORKSPACE_KEY);
    removeKey(remoteKey);
  });

  test('a remote environment reads and writes its own @env key and never touches the local key', () => {
    savePersistedWorkspace(localWorkspace, 1000);
    const localRaw = readString(STORAGE_WORKSPACE_KEY, null);

    setActiveEnvForTest('remote-1');
    expect(loadPersistedWorkspace(1000)).toEqual(persistedWorkspaceDefaults());
    expect(hasPersistedWorkspace()).toBe(false);

    savePersistedWorkspace(
      {
        recents: ['/srv/remote'],
        openTabs: ['/srv/remote'],
        selectedTab: '/srv/remote',
        memFilterProject: false,
      },
      2000,
    );
    expect(readString(remoteKey, null)).not.toBeNull();
    expect(readString(STORAGE_WORKSPACE_KEY, null)).toBe(localRaw);
    expect(loadPersistedWorkspace(2000).openTabs).toEqual(['/srv/remote']);

    setActiveEnvForTest('local');
    expect(loadPersistedWorkspace(2000).openTabs).toEqual(['/repo/local']);
  });

  test('the local environment keeps the existing un-suffixed key', () => {
    setActiveEnvForTest('local');
    expect(workspaceStorageKey()).toBe(STORAGE_WORKSPACE_KEY);
    setActiveEnvForTest('remote-1');
    expect(workspaceStorageKey()).toBe(remoteKey);
  });
});

describe('scopedStorageKey', () => {
  afterEach(() => {
    setActiveEnvForTest('local');
  });

  test('leaves this machine on the base key and scopes every other environment', () => {
    setActiveEnvForTest('local');
    expect(scopedStorageKey(STORAGE_WORKSPACE_KEY)).toBe(STORAGE_WORKSPACE_KEY);
    expect(scopedStorageKey(STORAGE_DROP_OPEN_KEY)).toBe(STORAGE_DROP_OPEN_KEY);

    setActiveEnvForTest('remote-1');
    expect(scopedStorageKey(STORAGE_DROP_OPEN_KEY)).toBe(`${STORAGE_DROP_OPEN_KEY}@env:remote-1`);

    expect(scopedStorageKey(STORAGE_DROP_OPEN_KEY, 'remote-2')).toBe(
      `${STORAGE_DROP_OPEN_KEY}@env:remote-2`,
    );
  });
});
