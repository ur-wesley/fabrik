import { afterEach, describe, expect, spyOn, test } from 'bun:test';
import { createRoot, createSignal } from 'solid-js';
import type { AppActions } from '../../context/app-context';
import { EMBED_CONFIG_KEY } from '../../lib/embed';
import type { CanvasACPSession, CanvasThought } from '../../types/canvas';
import { useGraphChatTabs } from './use-graph-chat-tabs';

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

function mountChatTabs() {
  const canvasPatches: unknown[] = [];
  const screens: string[] = [];
  const appActions = {
    navigateCanvas: (patch: unknown) => canvasPatches.push(patch),
    setScreen: (screen: string) => screens.push(screen),
  } as unknown as AppActions;
  const [sessions, setSessions] = createSignal<readonly CanvasACPSession[]>([]);
  const [collapsedRootIds, setCollapsed] = createSignal<ReadonlySet<string>>(new Set());
  const [dismissedDone, setDismissed] = createSignal<Record<string, string>>({});
  const thoughts = new Map<string, CanvasThought>();
  let dispose!: () => void;
  let tabs!: ReturnType<typeof useGraphChatTabs>;
  createRoot((d) => {
    dispose = d;
    tabs = useGraphChatTabs({
      activeBoard: () => 'board-1',
      appActions,
      thoughtsById: () => thoughts,
      sessions,
      setSessions,
      setCollapsedRootIds: setCollapsed,
      setDismissedDone: setDismissed,
    });
  });
  return {
    tabs,
    canvasPatches,
    screens,
    collapsedRootIds,
    dismissedDone,
    dispose,
  };
}

describe('graph chat tabs when embedded', () => {
  test('popOutChat opens the T3 thread and stays on graph', () => {
    setEmbedded(true);
    const post = spyOn(window, 'postMessage').mockImplementation(() => undefined);
    const h = mountChatTabs();
    try {
      h.tabs.popOutChat('sess-9');
      expect(h.screens).toEqual([]);
      expect(h.canvasPatches).toEqual([]);
      expect(post).toHaveBeenCalledWith(
        { source: 'fabrik', v: 1, type: 'open-thread', threadId: 'sess-9' },
        't3code://app',
      );
    } finally {
      post.mockRestore();
      h.dispose();
    }
  });

  test('popOutChat keeps today’s navigation when not embedded', () => {
    setEmbedded(false);
    const h = mountChatTabs();
    try {
      h.tabs.popOutChat('sess-9');
      expect(h.screens).toEqual(['chats']);
      expect(h.canvasPatches).toEqual([{ sub: 'chat', boardId: 'board-1', sessionId: 'sess-9' }]);
    } finally {
      h.dispose();
    }
  });

  test('pure chat tab controls do nothing when embedded', () => {
    setEmbedded(true);
    const h = mountChatTabs();
    try {
      h.tabs.openBoardChat();
      h.tabs.openChatForThoughts(['thought-1']);
      h.tabs.restoreTabsForBoard('board-1');
      expect(h.tabs.openChatTabs()).toEqual([]);
      expect(h.tabs.activePanelTab()).toBe('node');
      expect(h.collapsedRootIds().size).toBe(0);
      expect(h.dismissedDone()).toEqual({});
      expect(h.screens).toEqual([]);
    } finally {
      h.dispose();
    }
  });
});
