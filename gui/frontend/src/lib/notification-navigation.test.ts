import { describe, expect, test } from 'bun:test';
import type { Screen } from '../types/workspace';
import {
  navigateToNotificationTarget,
  type NotificationNavigationDeps,
} from './notification-navigation';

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

    expect(rec.screens).toEqual(['tracker', 'flows']);
    expect(rec.loadedSlugs).toEqual(['ci-local']);
    expect(rec.readSources).toEqual([
      { source: 'queue', repo: 'C:\\Arbeit\\alpha' },
      { source: 'flow', repo: 'C:\\Arbeit\\beta' },
    ]);
  });
});
