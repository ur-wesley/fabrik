import { fromPromise } from '@ur-wesley/ts-prelude/result';
import { afterEach, describe, expect, it, spyOn } from 'bun:test';
import { Events } from '@wailsio/runtime';
import { createRoot, createSignal } from 'solid-js';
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
import {
  CANVAS_EVENT_CHAT_SESSION_MOVED,
  CANVAS_EVENT_WORKSPACE_PROJECT_ADDED,
} from '../../types/canvas';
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

describe('useWorkspaceTabs live workspace and chat events', () => {
  it('adds and switches to a project created elsewhere, idempotently, with a toast', async () => {
    const base = persistedWorkspaceDefaults();
    const alpha = 'C:\\Arbeit\\alpha';
    const beta = 'C:\\Work\\beta';
    const handlers = new Map<string, (payload: unknown) => void>();
    const eventsOnSpy = spyOn(Events, 'On').mockImplementation(((name: string, cb: unknown) => {
      handlers.set(name, cb as (payload: unknown) => void);
      return () => undefined;
    }) as never);
    const recentSpy = spyOn(api, 'getRecentRepos').mockImplementation(() => ok([]));
    const isFabrikSpy = spyOn(api, 'isFabrikRepo').mockImplementation(() => ok(true));
    const isGitSpy = spyOn(api, 'isGitRepo').mockImplementation(() => ok(true));
    const toastSpy = spyOn(toast, 'success').mockImplementation(() => '');

    let disposeTabs!: () => void;
    let tabs!: ReturnType<typeof useWorkspaceTabs>;
    createRoot((dispose) => {
      disposeTabs = dispose;
      tabs = useWorkspaceTabs({
        initial: { ...base, openTabs: [alpha], recents: [alpha], selectedTab: alpha },
        screen: () => 'overview',
        onRepoReset: () => undefined,
      });
    });

    try {
      expect(handlers.has(CANVAS_EVENT_WORKSPACE_PROJECT_ADDED)).toBe(true);
      expect(handlers.has(CANVAS_EVENT_CHAT_SESSION_MOVED)).toBe(true);

      const payload = {
        data: {
          repo_path: beta,
          title: 'Beta',
          project_id: 'cp-beta',
          board_id: 'cb-beta',
          open_tab: true,
          switch_to: true,
        },
      };
      handlers.get(CANVAS_EVENT_WORKSPACE_PROJECT_ADDED)?.(payload);
      handlers.get(CANVAS_EVENT_WORKSPACE_PROJECT_ADDED)?.(payload);

      expect(tabs.openTabs().filter((path) => path === beta)).toHaveLength(1);
      expect(tabs.currentRepo()).toBe(beta);
      expect(tabs.recentRepos().some((repo) => repo.path === beta)).toBe(true);
      expect(toastSpy).toHaveBeenCalledWith('Created project Beta');
      expect(recentSpy).toHaveBeenCalled();
    } finally {
      disposeTabs();
      eventsOnSpy.mockRestore();
      recentSpy.mockRestore();
      isFabrikSpy.mockRestore();
      isGitSpy.mockRestore();
      toastSpy.mockRestore();
    }
  });

  it('follows a moved active chat to the target project and restores its selection callback', () => {
    const base = persistedWorkspaceDefaults();
    const alpha = 'C:\\Arbeit\\alpha';
    const gamma = 'C:\\Arbeit\\gamma';
    const handlers = new Map<string, (payload: unknown) => void>();
    const eventsOnSpy = spyOn(Events, 'On').mockImplementation(((name: string, cb: unknown) => {
      handlers.set(name, cb as (payload: unknown) => void);
      return () => undefined;
    }) as never);
    const recentSpy = spyOn(api, 'getRecentRepos').mockImplementation(() => ok([]));
    const isFabrikSpy = spyOn(api, 'isFabrikRepo').mockImplementation(() => ok(true));
    const isGitSpy = spyOn(api, 'isGitRepo').mockImplementation(() => ok(true));
    const toastSpy = spyOn(toast, 'success').mockImplementation(() => '');
    const [activeSession, setActiveSession] = createSignal<string | null>('cas-active');
    const moved: unknown[] = [];

    let disposeTabs!: () => void;
    let tabs!: ReturnType<typeof useWorkspaceTabs>;
    createRoot((dispose) => {
      disposeTabs = dispose;
      tabs = useWorkspaceTabs({
        initial: { ...base, openTabs: [alpha], recents: [alpha], selectedTab: alpha },
        screen: () => 'chats',
        onRepoReset: () => undefined,
        activeChatSessionId: () => activeSession(),
        onChatSessionMoved: (info) => moved.push(info),
      });
    });

    try {
      handlers.get(CANVAS_EVENT_CHAT_SESSION_MOVED)?.({
        data: {
          board_id: 'cb-gamma',
          session_id: 'cas-active',
          project_id: 'cp-gamma',
          project_title: 'Gamma',
          repo_path: gamma,
          switch_to: false,
        },
      });

      expect(tabs.openTabs()).toContain(gamma);
      expect(tabs.currentRepo()).toBe(gamma);
      expect(moved).toEqual([
        { boardId: 'cb-gamma', sessionId: 'cas-active', repoPath: gamma, switchTo: false },
      ]);
      expect(toastSpy).toHaveBeenCalledWith('Moved chat to Gamma');

      // A non-active chat with switch_to=false only adds the tab; it does not hijack the tab.
      setActiveSession('someone-else');
      tabs.setCurrentRepo(alpha);
      handlers.get(CANVAS_EVENT_CHAT_SESSION_MOVED)?.({
        data: {
          board_id: 'cb-other',
          session_id: 'cas-other',
          project_title: 'Other',
          repo_path: 'C:\\Arbeit\\other',
          switch_to: false,
        },
      });
      expect(tabs.currentRepo()).toBe(alpha);
      expect(moved).toHaveLength(1);
    } finally {
      disposeTabs();
      eventsOnSpy.mockRestore();
      recentSpy.mockRestore();
      isFabrikSpy.mockRestore();
      isGitSpy.mockRestore();
      toastSpy.mockRestore();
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

describe('useWorkspaceTabs bulk close and canReopenTab', () => {
  it('closeOtherTabs keeps target tab, switches currentRepo when active was closed, and supports reopenTab', () => {
    const base = persistedWorkspaceDefaults();
    const alpha = 'C:\\Arbeit\\alpha';
    const beta = 'C:\\Arbeit\\beta';
    const gamma = 'C:\\Arbeit\\gamma';
    let resets = 0;
    const switched: Array<string | null> = [];

    let dispose!: () => void;
    let tabs!: ReturnType<typeof useWorkspaceTabs>;
    createRoot((d) => {
      dispose = d;
      tabs = useWorkspaceTabs({
        initial: {
          ...base,
          openTabs: [alpha, beta, gamma],
          recents: [alpha, beta, gamma],
          selectedTab: alpha,
        },
        screen: () => 'tasks',
        onRepoReset: () => {
          resets += 1;
        },
        onRepoSwitched: (repo) => {
          switched.push(repo);
        },
      });
    });

    try {
      expect(tabs.canReopenTab()).toBe(false);
      tabs.closeOtherTabs(beta);
      expect(tabs.openTabs()).toEqual([beta]);
      expect(tabs.currentRepo()).toBe(beta);
      expect(resets).toBe(1);
      expect(switched).toEqual([beta]);
      expect(tabs.canReopenTab()).toBe(true);

      // Closing others when target is already active & only tab is a no-op
      tabs.closeOtherTabs(beta);
      expect(tabs.openTabs()).toEqual([beta]);
      expect(resets).toBe(1);

      // Can reopen closed tabs
      tabs.reopenTab();
      expect(tabs.openTabs()).toEqual([beta, gamma]);
      expect(tabs.currentRepo()).toBe(gamma);
    } finally {
      dispose();
    }
  });

  it('closeOtherTabs does not reset when target is already the active tab', () => {
    const base = persistedWorkspaceDefaults();
    const alpha = 'C:\\Arbeit\\alpha';
    const beta = 'C:\\Arbeit\\beta';
    let resets = 0;

    let dispose!: () => void;
    let tabs!: ReturnType<typeof useWorkspaceTabs>;
    createRoot((d) => {
      dispose = d;
      tabs = useWorkspaceTabs({
        initial: {
          ...base,
          openTabs: [alpha, beta],
          recents: [alpha, beta],
          selectedTab: alpha,
        },
        screen: () => 'tasks',
        onRepoReset: () => {
          resets += 1;
        },
      });
    });

    try {
      tabs.closeOtherTabs(alpha);
      expect(tabs.openTabs()).toEqual([alpha]);
      expect(tabs.currentRepo()).toBe(alpha);
      expect(resets).toBe(0);
      expect(tabs.canReopenTab()).toBe(true);
    } finally {
      dispose();
    }
  });

  it('closeTabsToRight closes only trailing tabs and falls back if active tab was closed', () => {
    const base = persistedWorkspaceDefaults();
    const alpha = 'C:\\Arbeit\\alpha';
    const beta = 'C:\\Arbeit\\beta';
    const gamma = 'C:\\Arbeit\\gamma';
    let resets = 0;

    let dispose!: () => void;
    let tabs!: ReturnType<typeof useWorkspaceTabs>;
    createRoot((d) => {
      dispose = d;
      tabs = useWorkspaceTabs({
        initial: {
          ...base,
          openTabs: [alpha, beta, gamma],
          recents: [alpha, beta, gamma],
          selectedTab: gamma,
        },
        screen: () => 'tasks',
        onRepoReset: () => {
          resets += 1;
        },
      });
    });

    try {
      // No-op on last tab
      tabs.closeTabsToRight(gamma);
      expect(tabs.openTabs()).toEqual([alpha, beta, gamma]);
      expect(tabs.canReopenTab()).toBe(false);

      // Closing right of alpha removes beta & gamma and falls back to alpha
      tabs.closeTabsToRight(alpha);
      expect(tabs.openTabs()).toEqual([alpha]);
      expect(tabs.currentRepo()).toBe(alpha);
      expect(resets).toBe(1);
      expect(tabs.canReopenTab()).toBe(true);
    } finally {
      dispose();
    }
  });

  it('closeTabsToRight preserves currentRepo when active tab stays open', () => {
    const base = persistedWorkspaceDefaults();
    const alpha = 'C:\\Arbeit\\alpha';
    const beta = 'C:\\Arbeit\\beta';
    const gamma = 'C:\\Arbeit\\gamma';
    let resets = 0;

    let dispose!: () => void;
    let tabs!: ReturnType<typeof useWorkspaceTabs>;
    createRoot((d) => {
      dispose = d;
      tabs = useWorkspaceTabs({
        initial: {
          ...base,
          openTabs: [alpha, beta, gamma],
          recents: [alpha, beta, gamma],
          selectedTab: alpha,
        },
        screen: () => 'tasks',
        onRepoReset: () => {
          resets += 1;
        },
      });
    });

    try {
      tabs.closeTabsToRight(beta);
      expect(tabs.openTabs()).toEqual([alpha, beta]);
      expect(tabs.currentRepo()).toBe(alpha);
      expect(resets).toBe(0);
    } finally {
      dispose();
    }
  });

  it('closeAllTabs clears openTabs, sets currentRepo to null, and allows reopenTab', () => {
    const base = persistedWorkspaceDefaults();
    const alpha = 'C:\\Arbeit\\alpha';
    const beta = 'C:\\Arbeit\\beta';
    let resets = 0;
    const switched: Array<string | null> = [];

    let dispose!: () => void;
    let tabs!: ReturnType<typeof useWorkspaceTabs>;
    createRoot((d) => {
      dispose = d;
      tabs = useWorkspaceTabs({
        initial: {
          ...base,
          openTabs: [alpha, beta],
          recents: [alpha, beta],
          selectedTab: alpha,
        },
        screen: () => 'tasks',
        onRepoReset: () => {
          resets += 1;
        },
        onRepoSwitched: (repo) => {
          switched.push(repo);
        },
      });
    });

    try {
      tabs.closeAllTabs();
      expect(tabs.openTabs()).toEqual([]);
      expect(tabs.currentRepo()).toBeNull();
      expect(resets).toBe(1);
      expect(switched).toEqual([null]);
      expect(tabs.canReopenTab()).toBe(true);

      tabs.reopenTab();
      expect(tabs.openTabs()).toEqual([beta]);
      expect(tabs.currentRepo()).toBe(beta);
    } finally {
      dispose();
    }
  });
});
