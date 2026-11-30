import { describe, expect, test } from 'bun:test';
import { STORAGE_WORKSPACE_KEY } from '../core/constants';
import { removeKey, writeString } from '../core/storage';
import {
  loadPersistedWorkspace,
  persistedWorkspaceDefaults,
  savePersistedWorkspace,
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
      collapsedLanes: ['done'],
      memFilterProject: false,
    });

    savePersistedWorkspace(
      {
        recents: ['/repo/b'],
        openTabs: ['/repo/b'],
        selectedTab: '/repo/b',
        collapsedLanes: [],
        memFilterProject: true,
      },
      2000,
    );

    expect(loadPersistedWorkspace(2000)).toEqual({
      recents: ['/repo/b'],
      openTabs: ['/repo/b'],
      selectedTab: '/repo/b',
      collapsedLanes: [],
      memFilterProject: true,
    });
    removeKey(STORAGE_WORKSPACE_KEY);
  });
});
