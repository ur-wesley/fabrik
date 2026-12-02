import { describe, expect, test } from 'bun:test';
import { STORAGE_GRAPH_CHAT_TABS_KEY } from '../../core/constants';
import { setActiveEnvForTest } from '../../lib/api/env-runtime';
import {
  bindChatTabSession,
  closeChatTab,
  loadPersistedChatTabs,
  openOrFocusChatTab,
  renameChatTab,
  savePersistedChatTabs,
  type CanvasChatTab,
} from './canvas-chat-tabs';

describe('canvas-chat-tabs', () => {
  test('openOrFocusChatTab deduplicates by sessionId and draft scope', () => {
    const first = openOrFocusChatTab([], {
      boardId: 'cb-1',
      sessionId: null,
      title: 'Offline sync',
      scopeThoughtIds: ['ct-1'],
      initialAgent: 'canvas',
    });
    expect(first.tabs).toHaveLength(1);

    const dupScope = openOrFocusChatTab(first.tabs, {
      boardId: 'cb-1',
      sessionId: null,
      title: 'Offline sync',
      scopeThoughtIds: ['ct-1'],
      initialAgent: 'canvas',
    });
    expect(dupScope.tabs).toHaveLength(1);
    expect(dupScope.activeTabId).toBe(first.activeTabId);

    const bound = bindChatTabSession(first.tabs, first.activeTabId, 'cas-99', 'Offline sync chat');
    expect(bound[0]?.sessionId).toBe('cas-99');
    expect(bound[0]?.title).toBe('Offline sync chat');

    const bySession = openOrFocusChatTab(bound, {
      boardId: 'cb-1',
      sessionId: 'cas-99',
      title: 'Ignored',
      scopeThoughtIds: ['ct-1'],
      initialAgent: 'discuss',
    });
    expect(bySession.tabs).toHaveLength(1);
    expect(bySession.activeTabId).toBe(first.activeTabId);
  });

  test('renameChatTab and closeChatTab pick adjacent tab cleanly', () => {
    const t1: CanvasChatTab = {
      tabId: 'tab-1',
      boardId: 'cb-1',
      sessionId: 'cas-1',
      title: 'First',
      scopeThoughtIds: ['ct-1'],
      initialAgent: 'canvas',
    };
    const t2: CanvasChatTab = {
      tabId: 'tab-2',
      boardId: 'cb-1',
      sessionId: 'cas-2',
      title: 'Second',
      scopeThoughtIds: ['ct-2'],
      initialAgent: 'discuss',
    };
    const renamed = renameChatTab([t1, t2], 'cas-2', 'Refined Second');
    expect(renamed[1]?.title).toBe('Refined Second');

    const closed = closeChatTab(renamed, 'tab-2', 'tab-2');
    expect(closed.tabs).toHaveLength(1);
    expect(closed.activeTabId).toBe('tab-1');
  });
});

describe('canvas chat tabs per environment', () => {
  const tab: CanvasChatTab = {
    tabId: 't-scope',
    boardId: 'board-scope',
    sessionId: 's-scope',
    title: 'Scoped chat',
    scopeThoughtIds: [],
    initialAgent: 'discuss',
  };

  test('a remote environment stores chat tabs under its own key, apart from this machine', () => {
    const remoteKey = `${STORAGE_GRAPH_CHAT_TABS_KEY}@env:remote-1`;
    try {
      setActiveEnvForTest('remote-1');
      savePersistedChatTabs('board-scope', [tab], 't-scope');
      expect(localStorage.getItem(STORAGE_GRAPH_CHAT_TABS_KEY)).toBeNull();
      expect(localStorage.getItem(remoteKey)).not.toBeNull();
      expect(loadPersistedChatTabs('board-scope').tabs.map((t) => t.tabId)).toEqual(['t-scope']);

      setActiveEnvForTest('local');
      expect(loadPersistedChatTabs('board-scope').tabs).toEqual([]);
    } finally {
      setActiveEnvForTest('local');
      localStorage.removeItem(remoteKey);
    }
  });
});
