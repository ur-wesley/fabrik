import { fromPromise } from '@ur-wesley/ts-prelude/result';
import { afterEach, describe, expect, it, spyOn } from 'bun:test';
import { createRoot } from 'solid-js';
import { toast } from 'solid-sonner';
import {
  clearOverviewCache,
  getOverviewCache,
  patchOverviewCache,
} from '../../features/overview/overview-cache';
import { api } from '../../lib/api';
import { FABRIK_ISSUES_CHANGED } from '../../lib/issue-events';
import { buildMockProjectOverview } from '../../lib/api/mock/mock-workspace-overview';
import { FABRIK_REPO_INITIALIZED } from '../../lib/repo-events';
import { persistedWorkspaceDefaults } from '../workspace-persistence';
import { useWorkspaceTabs } from './use-workspace-tabs';

afterEach(() => {
  clearOverviewCache();
});

function ok<T>(value: T) {
  return fromPromise(Promise.resolve(value), (err) =>
    err instanceof Error ? err : new Error(String(err)),
  );
}

function fail<T>(message: string) {
  return fromPromise(Promise.reject(new Error(message)) as Promise<T>, (err) =>
    err instanceof Error ? err : new Error(String(err)),
  );
}

describe('useWorkspaceTabs.initProject', () => {
  it('invalidates overview cache, flips repoInitialized, dispatches events, and toasts on success', async () => {
    const repo = 'C:\\Arbeit\\zen-marbles';
    const base = persistedWorkspaceDefaults();
    let initialized = false;

    const initSpy = spyOn(api, 'initProject').mockImplementation(() => {
      initialized = true;
      return ok('{"created":true}');
    });
    const isFabrikSpy = spyOn(api, 'isFabrikRepo').mockImplementation(() => ok(initialized));
    const isGitSpy = spyOn(api, 'isGitRepo').mockImplementation(() => ok(true));
    const toastSuccessSpy = spyOn(toast, 'success').mockImplementation(() => '');

    patchOverviewCache(repo, {
      overview: { ...buildMockProjectOverview([repo], []), is_fabrik: false },
      overviewUpdatedAt: Date.now(),
    });
    expect(getOverviewCache(repo)).not.toBeNull();

    const events: string[] = [];
    const onIssues = (e: Event): void => {
      events.push(`issues:${String(Reflect.get(e, 'detail'))}`);
    };
    const onInit = (e: Event): void => {
      events.push(`init:${String(Reflect.get(e, 'detail'))}`);
    };
    window.addEventListener(FABRIK_ISSUES_CHANGED, onIssues);
    window.addEventListener(FABRIK_REPO_INITIALIZED, onInit);

    let dispose!: () => void;
    let tabs!: ReturnType<typeof useWorkspaceTabs>;
    createRoot((d) => {
      dispose = d;
      tabs = useWorkspaceTabs({
        initial: {
          ...base,
          openTabs: [repo],
          recents: [repo],
          selectedTab: repo,
        },
        screen: () => 'overview',
        onRepoReset: () => undefined,
      });
    });

    try {
      await tabs.initProject();
      expect(initSpy).toHaveBeenCalledWith(repo);
      expect(tabs.repoInitialized()).toBe(true);
      expect(tabs.initInProgress()).toBe(false);
      expect(tabs.error()).toBeNull();
      expect(getOverviewCache(repo)).toBeNull();
      expect(events).toEqual([`issues:${repo}`, `init:${repo}`]);
      expect(toastSuccessSpy).toHaveBeenCalledTimes(1);
    } finally {
      window.removeEventListener(FABRIK_ISSUES_CHANGED, onIssues);
      window.removeEventListener(FABRIK_REPO_INITIALIZED, onInit);
      initSpy.mockRestore();
      isFabrikSpy.mockRestore();
      isGitSpy.mockRestore();
      toastSuccessSpy.mockRestore();
      dispose();
    }
  });

  it('records error and surfaces toast.error when initProject fails', async () => {
    const repo = 'C:\\Arbeit\\zen-marbles';
    const base = persistedWorkspaceDefaults();

    const initSpy = spyOn(api, 'initProject').mockImplementation(() => fail('CLI not found'));
    const toastErrSpy = spyOn(toast, 'error').mockImplementation(() => '');

    let dispose!: () => void;
    let tabs!: ReturnType<typeof useWorkspaceTabs>;
    createRoot((d) => {
      dispose = d;
      tabs = useWorkspaceTabs({
        initial: {
          ...base,
          openTabs: [repo],
          recents: [repo],
          selectedTab: repo,
        },
        screen: () => 'overview',
        onRepoReset: () => undefined,
      });
    });

    try {
      await tabs.initProject();
      expect(tabs.initInProgress()).toBe(false);
      expect(tabs.error()).toContain('CLI not found');
      expect(toastErrSpy).toHaveBeenCalledTimes(1);
    } finally {
      initSpy.mockRestore();
      toastErrSpy.mockRestore();
      dispose();
    }
  });
});

describe('useWorkspaceTabs.reorderTab', () => {
  it('reorders openTabs, keeps currentRepo unchanged, and ignores out-of-range moves', () => {
    const base = persistedWorkspaceDefaults();
    const alpha = 'C:\\Arbeit\\alpha';
    const beta = 'C:\\Arbeit\\beta';
    const gamma = 'C:\\Arbeit\\gamma';

    let dispose!: () => void;
    let tabs!: ReturnType<typeof useWorkspaceTabs>;
    createRoot((d) => {
      dispose = d;
      tabs = useWorkspaceTabs({
        initial: {
          ...base,
          openTabs: [alpha, beta, gamma],
          recents: [alpha, beta, gamma],
          selectedTab: beta,
        },
        screen: () => 'tasks',
        onRepoReset: () => undefined,
      });
    });

    try {
      tabs.reorderTab(0, 2);
      expect(tabs.openTabs()).toEqual([beta, gamma, alpha]);
      expect(tabs.currentRepo()).toBe(beta);

      tabs.reorderTab(2, 1);
      expect(tabs.openTabs()).toEqual([beta, alpha, gamma]);

      // No-op & out-of-bounds indices leave openTabs intact
      tabs.reorderTab(1, 1);
      tabs.reorderTab(-1, 1);
      tabs.reorderTab(0, 99);
      expect(tabs.openTabs()).toEqual([beta, alpha, gamma]);
    } finally {
      dispose();
    }
  });
});
