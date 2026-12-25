import { afterEach, describe, expect, spyOn, test } from 'bun:test';
import { createRoot } from 'solid-js';
import { api } from '../../lib/api';
import { chatGateApi } from '../../lib/t3-chat/api';
import { resetEnvRuntimeForTest, setActiveEnvForTest } from '../../lib/api/env-runtime';
import { repoPathKey } from '../../lib/repo';
import { persistedWorkspaceDefaults } from '../workspace-persistence';
import { useWorkspaceTabs } from './use-workspace-tabs';

const testWindow = globalThis as unknown as { window: Record<string, unknown> };
const flush = (): Promise<void> => new Promise((resolve) => setTimeout(resolve, 0));

function mount(initialOpenTabs: readonly string[] = []) {
  const base = persistedWorkspaceDefaults();
  let dispose!: () => void;
  let tabs!: ReturnType<typeof useWorkspaceTabs>;
  createRoot((d) => {
    dispose = d;
    tabs = useWorkspaceTabs({
      initial: {
        ...base,
        openTabs: [...initialOpenTabs],
        recents: [...initialOpenTabs],
        selectedTab: initialOpenTabs[0] ?? null,
      },
      screen: () => 'chats',
      onRepoReset: () => undefined,
    });
  });
  return { tabs, dispose };
}

afterEach(() => {
  Reflect.deleteProperty(testWindow.window, '_wails');
  resetEnvRuntimeForTest();
});

describe('workspace tabs with T3 projects', () => {
  test('user opening a project calls EnsureT3Project on the local desktop', async () => {
    Reflect.set(testWindow.window, '_wails', { environment: {} });
    setActiveEnvForTest('local');
    const fab = spyOn(api, 'isFabrikRepo').mockResolvedValue({
      isOk: () => true,
      isErr: () => false,
      value: true,
    } as never);
    const git = spyOn(api, 'isGitRepo').mockResolvedValue({
      isOk: () => true,
      isErr: () => false,
      value: true,
    } as never);
    const ensure = spyOn(chatGateApi, 'ensureT3Project').mockResolvedValue(null);
    const { tabs, dispose } = mount(['C:\\Repo\\Alpha']);
    try {
      await flush();
      expect(ensure).not.toHaveBeenCalled();
      tabs.setCurrentRepo('C:\\Repo\\Beta');
      await flush();
      expect(ensure).toHaveBeenCalledWith('C:\\Repo\\Beta');
    } finally {
      fab.mockRestore();
      git.mockRestore();
      ensure.mockRestore();
      dispose();
    }
  });

  test('host-driven switches and remote environments never call EnsureT3Project', async () => {
    Reflect.set(testWindow.window, '_wails', { environment: {} });
    setActiveEnvForTest('local');
    const fab = spyOn(api, 'isFabrikRepo').mockResolvedValue({
      isOk: () => true,
      isErr: () => false,
      value: true,
    } as never);
    const git = spyOn(api, 'isGitRepo').mockResolvedValue({
      isOk: () => true,
      isErr: () => false,
      value: true,
    } as never);
    const ensure = spyOn(chatGateApi, 'ensureT3Project').mockResolvedValue(null);
    const { tabs, dispose } = mount(['C:\\Repo\\Alpha']);
    try {
      await flush();
      tabs.setCurrentRepo('C:\\Repo\\Host', { ensureT3: false });
      await flush();
      expect(ensure).not.toHaveBeenCalled();

      setActiveEnvForTest('remote-box');
      tabs.setCurrentRepo('C:\\Repo\\Remote');
      await flush();
      expect(ensure).not.toHaveBeenCalled();
    } finally {
      fab.mockRestore();
      git.mockRestore();
      ensure.mockRestore();
      dispose();
    }
  });

  test('closing a tab only hides it in Fabrik (never deletes/ensures in T3)', async () => {
    Reflect.set(testWindow.window, '_wails', { environment: {} });
    setActiveEnvForTest('local');
    const ensure = spyOn(chatGateApi, 'ensureT3Project').mockResolvedValue(null);
    const { tabs, dispose } = mount(['C:\\Repo\\Alpha', 'C:\\Repo\\Beta']);
    try {
      await flush();
      expect(ensure).not.toHaveBeenCalled();
      tabs.closeTab('C:\\Repo\\Beta');
      await flush();
      expect(tabs.openTabs()).toEqual(['C:\\Repo\\Alpha']);
      expect(ensure).not.toHaveBeenCalled();
    } finally {
      ensure.mockRestore();
      dispose();
    }
  });

  test('mergeKnownProjects adds deduped T3 projects to recents without opening tabs', () => {
    const { tabs, dispose } = mount(['C:\\Repo\\Alpha']);
    try {
      tabs.mergeKnownProjects([
        'c:/repo/alpha',
        'C:\\Repo\\Gamma',
        'C:\\Repo\\Gamma',
        '/home/u/delta',
      ]);
      expect(tabs.openTabs()).toEqual(['C:\\Repo\\Alpha']);
      const keys = tabs.recentRepos().map((repo) => repo.path);
      expect(keys.map(repoPathKey)).toContain(repoPathKey('C:\\Repo\\Gamma'));
      expect(keys.map(repoPathKey)).toContain(repoPathKey('/home/u/delta'));
      expect(keys.length).toBe(new Set(keys.map(repoPathKey)).size);
    } finally {
      dispose();
    }
  });
});
