import { afterEach, describe, expect, spyOn, test } from 'bun:test';
import type { Screen } from '../types/workspace';
import { EMBED_CONFIG_KEY } from './embed';
import { resetEnvRuntimeForTest, setActiveEnvForTest } from './api/env-runtime';
import { clearChatSurfacePrefForTest, setChatSurfacePref } from './t3-chat/settings';
import {
  pendingT3Request,
  registerT3ChatNavigation,
  resetT3ChatStoreForTest,
} from './t3-chat/store';
import {
  navigateToNotificationTarget,
  type NotificationNavigationDeps,
} from './notification-navigation';

const testWindow = globalThis as unknown as { window: Record<string, unknown> };

function setEmbedded(embedded: boolean): void {
  if (embedded) {
    Reflect.set(testWindow.window, EMBED_CONFIG_KEY, {
      host: 't3',
      v: 1,
      parentOrigins: ['t3code://app'],
    });
  } else {
    Reflect.deleteProperty(testWindow.window, EMBED_CONFIG_KEY);
  }
}

afterEach(() => {
  setEmbedded(false);
});

function createRecorder(currentRepo = 'C:\\Arbeit\\alpha') {
  const switchedRepos: string[] = [];
  const screens: Screen[] = [];
  const canvasPatches: unknown[] = [];
  const openedDocks: (string | null)[] = [];
  const selectedTabs: { readonly repo: string; readonly sid: string }[] = [];
  const loadedSlugs: string[] = [];
  const readIds: string[] = [];
  const readSessions: string[] = [];
  const readTerminals: string[] = [];
  const readSources: { readonly source: string; readonly repo?: string | null }[] = [];

  const deps: NotificationNavigationDeps = {
    getCurrentRepo: () => currentRepo,
    setCurrentRepo: (repo) => switchedRepos.push(repo),
    setScreen: (screen) => screens.push(screen),
    navigateCanvas: (patch) => canvasPatches.push(patch),
    openTerminalDock: async (repo) => {
      openedDocks.push(repo);
    },
    selectTerminalTabBySession: (repo, sid) => selectedTabs.push({ repo, sid }),
    loadWorkflowBySlug: async (slug) => {
      loadedSlugs.push(slug);
    },
    markReadById: (id) => readIds.push(id),
    markSessionRead: (sid) => readSessions.push(sid),
    markTerminalSessionRead: (tid) => readTerminals.push(tid),
    markSourceRead: (source, repo) => readSources.push({ source, repo }),
  };

  return {
    deps,
    switchedRepos,
    screens,
    canvasPatches,
    openedDocks,
    selectedTabs,
    loadedSlugs,
    readIds,
    readSessions,
    readTerminals,
    readSources,
  };
}

describe('navigateToNotificationTarget', () => {
  test('switches repo, opens canvas thread, and marks session read for chat targets', () => {
    const rec = createRecorder('C:\\Arbeit\\alpha');
    navigateToNotificationTarget(
      {
        id: 'notif-1',
        source: 'chat',
        screen: 'chats',
        repoPath: 'C:\\Arbeit\\beta',
        boardId: 'cb-beta',
        sessionId: 'sess-beta',
      },
      rec.deps,
    );

    expect(rec.readIds).toEqual(['notif-1']);
    expect(rec.readSessions).toEqual(['sess-beta']);
    expect(rec.switchedRepos).toEqual(['C:\\Arbeit\\beta']);
    expect(rec.canvasPatches).toEqual([{ boardId: 'cb-beta', sessionId: 'sess-beta' }]);
    expect(rec.screens).toEqual(['chats']);
  });

  test('opens terminal dock and selects exact terminal tab', async () => {
    const rec = createRecorder('C:\\Arbeit\\alpha');
    navigateToNotificationTarget(
      {
        id: 'fabrik-term-done-t1',
        source: 'terminal',
        repoPath: 'C:\\Arbeit\\alpha',
        terminalSessionId: 't1',
      },
      rec.deps,
    );
    await Promise.resolve();

    // Synthetic fabrik-* IDs are not inbox UUIDs, so markReadById is skipped.
    expect(rec.readIds).toEqual([]);
    expect(rec.readTerminals).toEqual(['t1']);
    expect(rec.switchedRepos).toEqual([]);
    expect(rec.openedDocks).toEqual(['C:\\Arbeit\\alpha']);
    expect(rec.selectedTabs).toEqual([{ repo: 'C:\\Arbeit\\alpha', sid: 't1' }]);
  });

  test('routes queue and flow targets and marks source read', () => {
    const rec = createRecorder('C:\\Arbeit\\alpha');
    navigateToNotificationTarget(
      {
        source: 'queue',
        repoPath: 'C:\\Arbeit\\alpha',
      },
      rec.deps,
    );
    navigateToNotificationTarget(
      {
        source: 'flow',
        repoPath: 'C:\\Arbeit\\beta',
        flowSlug: 'ci-local',
      },
      rec.deps,
    );

    expect(rec.screens).toEqual(['chats', 'flows']);
    expect(rec.loadedSlugs).toEqual(['ci-local']);
    expect(rec.readSources).toEqual([
      { source: 'queue', repo: 'C:\\Arbeit\\alpha' },
      { source: 'flow', repo: 'C:\\Arbeit\\beta' },
    ]);
  });

  test('embedded chat targets open the T3 thread and stay on the current screen', () => {
    setEmbedded(true);
    const post = spyOn(window, 'postMessage').mockImplementation(() => undefined);
    try {
      const rec = createRecorder('C:\\Arbeit\\alpha');
      navigateToNotificationTarget(
        {
          id: 'notif-1',
          source: 'chat',
          screen: 'chats',
          repoPath: 'C:\\Arbeit\\beta',
          boardId: 'cb-beta',
          sessionId: 'sess-beta',
        },
        rec.deps,
      );
      expect(rec.screens).toEqual([]);
      expect(rec.canvasPatches).toEqual([]);
      expect(rec.readSessions).toEqual(['sess-beta']);
      expect(post).toHaveBeenCalledWith(
        { source: 'fabrik', v: 1, type: 'open-thread', threadId: 'sess-beta' },
        't3code://app',
      );
    } finally {
      post.mockRestore();
    }
  });

  test('embedded queue targets stay on the current screen instead of navigating to chats', () => {
    setEmbedded(true);
    const rec = createRecorder('C:\\Arbeit\\alpha');
    navigateToNotificationTarget({ source: 'queue', repoPath: 'C:\\Arbeit\\alpha' }, rec.deps);
    expect(rec.screens).toEqual([]);
  });
});

describe('navigateToNotificationTarget with T3 chat active', () => {
  test('chat notifications open the T3 thread and go to chats', () => {
    Reflect.set(globalThis.window as unknown as Record<string, unknown>, '_wails', {
      environment: {},
    });
    setActiveEnvForTest('local');
    setChatSurfacePref('t3');
    resetT3ChatStoreForTest();
    const navigated: string[] = [];
    registerT3ChatNavigation(() => navigated.push('chats'));
    const rec = createRecorder('C:\\Arbeit\\alpha');
    try {
      navigateToNotificationTarget(
        { source: 'chat', sessionId: 'thread-77', boardId: 'board-1' },
        rec.deps,
      );
      expect(pendingT3Request()).toEqual({ type: 'open-thread', threadId: 'thread-77' });
      expect(navigated).toEqual(['chats']);
    } finally {
      registerT3ChatNavigation(null);
      clearChatSurfacePrefForTest();
      resetEnvRuntimeForTest();
      resetT3ChatStoreForTest();
      Reflect.deleteProperty(globalThis.window as unknown as Record<string, unknown>, '_wails');
    }
  });
});
