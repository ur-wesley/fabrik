import { describe, expect, test } from 'bun:test';
import {
  STORAGE_BOARD_COLLAPSED_KEY,
  STORAGE_BUILD_QUEUE_PREFS_KEY,
  STORAGE_GRAPH_CHAT_TABS_KEY,
  STORAGE_GRAPH_COLLAPSED_KEY,
  STORAGE_GRAPH_PREFS_KEY,
  STORAGE_PALETTE_RECENTS_KEY,
} from '../core/constants';
import { readPreferredBuildModel, writePreferredBuildModel } from './use-acp-model-selection';
import { loadCollapsed, saveCollapsed } from '../features/board/board-model';
import { loadPersistedChatTabs, savePersistedChatTabs } from '../features/graph/canvas-chat-tabs';
import {
  DEFAULT_GRAPH_PREFS,
  loadGraphCollapsedIds,
  loadGraphPrefs,
  saveGraphCollapsedIds,
  saveGraphPrefs,
} from '../features/graph/graph-background';
import {
  loadPaletteRecents,
  recordPaletteRecent,
} from '../components/command-palette/palette-ranking';

describe('Wave 7 Zod storage hardening & legacy migration', () => {
  test('migrates legacy flat JSON and rejects corrupt envelopes cleanly across Wave 7 codecs', () => {
    // 1. ACP build model
    localStorage.setItem(
      STORAGE_BUILD_QUEUE_PREFS_KEY,
      JSON.stringify({ provider: 'cursor', model: ' claude-4 ' }),
    );
    expect(readPreferredBuildModel()).toEqual({ provider: 'cursor', model: 'claude-4' });
    localStorage.setItem(STORAGE_BUILD_QUEUE_PREFS_KEY, '{corrupt json');
    expect(readPreferredBuildModel()).toEqual({ provider: '', model: '' });
    writePreferredBuildModel('opencode', 'gpt-5');
    expect(readPreferredBuildModel()).toEqual({ provider: 'opencode', model: 'gpt-5' });
    writePreferredBuildModel('antigravity', 'gemini-4-hydrogen-high');
    expect(readPreferredBuildModel()).toEqual({
      provider: 'antigravity',
      model: 'gemini-4-hydrogen-high',
    });

    // 2. Board collapsed lanes
    localStorage.setItem(STORAGE_BOARD_COLLAPSED_KEY, JSON.stringify(['wip', 'invalid', 'done']));
    expect(loadCollapsed()).toEqual(['wip', 'done']);
    localStorage.setItem(
      STORAGE_BOARD_COLLAPSED_KEY,
      JSON.stringify({ version: 1, status: 'ready', context: ['bogus'], savedAt: 1 }),
    );
    expect(loadCollapsed()).toEqual([]);
    saveCollapsed(['blocked']);
    expect(loadCollapsed()).toEqual(['blocked']);

    // 3. Graph prefs + collapsed roots
    localStorage.setItem(STORAGE_GRAPH_PREFS_KEY, '{not-json');
    expect(loadGraphPrefs()).toEqual(DEFAULT_GRAPH_PREFS);
    saveGraphPrefs({ ...DEFAULT_GRAPH_PREFS, spacing: 36, snapToGrid: false });
    expect(loadGraphPrefs()).toEqual({ ...DEFAULT_GRAPH_PREFS, spacing: 36, snapToGrid: false });

    localStorage.setItem(`${STORAGE_GRAPH_COLLAPSED_KEY}:b1`, JSON.stringify(['n1', 42, 'n2']));
    expect(loadGraphCollapsedIds('b1')).toEqual(['n1', 'n2']);
    saveGraphCollapsedIds('b1', ['n3']);
    expect(loadGraphCollapsedIds('b1')).toEqual(['n3']);

    // 4. Canvas chat tabs
    localStorage.setItem(
      STORAGE_GRAPH_CHAT_TABS_KEY,
      JSON.stringify({
        b1: {
          tabs: [
            {
              tabId: 't1',
              boardId: 'b1',
              sessionId: 's1',
              title: 'Chat',
              scopeThoughtIds: ['th1'],
              initialAgent: 'discuss',
            },
            { tabId: 99, boardId: 'wrong' },
          ],
          activeTabId: 't1',
        },
      }),
    );
    expect(loadPersistedChatTabs('b1')).toEqual({
      tabs: [
        {
          tabId: 't1',
          boardId: 'b1',
          sessionId: 's1',
          title: 'Chat',
          scopeThoughtIds: ['th1'],
          initialAgent: 'discuss',
        },
      ],
      activeTabId: 't1',
    });
    savePersistedChatTabs('b1', [], 'node');
    expect(loadPersistedChatTabs('b1')).toEqual({ tabs: [], activeTabId: null });

    // 5. Palette recents
    localStorage.setItem(STORAGE_PALETTE_RECENTS_KEY, JSON.stringify(['cmd:a', '', 123, 'cmd:b']));
    expect(loadPaletteRecents()).toEqual(['cmd:a', 'cmd:b']);
    expect(recordPaletteRecent('cmd:c')).toEqual(['cmd:c', 'cmd:a', 'cmd:b']);
  });

  test('minimap minimized flag defaults to expanded and persists across reload', () => {
    // Legacy flat JSON without the new flag falls back to expanded.
    const { minimapMinimized: _dropped, ...legacyPrefs } = DEFAULT_GRAPH_PREFS;
    localStorage.setItem(STORAGE_GRAPH_PREFS_KEY, JSON.stringify(legacyPrefs));
    expect(loadGraphPrefs().minimapMinimized).toBe(false);

    // Minimized collapse persists across reload.
    saveGraphPrefs({ ...DEFAULT_GRAPH_PREFS, showMinimap: true, minimapMinimized: true });
    expect(loadGraphPrefs()).toEqual({
      ...DEFAULT_GRAPH_PREFS,
      showMinimap: true,
      minimapMinimized: true,
    });

    // Hidden + minimized persists (toolbar hide does not lose collapse state).
    saveGraphPrefs({ ...DEFAULT_GRAPH_PREFS, showMinimap: false, minimapMinimized: true });
    expect(loadGraphPrefs().minimapMinimized).toBe(true);
  });
});
