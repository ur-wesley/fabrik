import { afterEach, describe, expect, test } from 'bun:test';
import { buildPaletteActions } from '../components/command-palette/palette-actions';
import {
  filterPaletteScreens,
  filterPaletteThreads,
} from '../components/command-palette/palette-filters';
import { EMBED_CONFIG_KEY } from './embed';
import { fabrikRouter } from '../router';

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

const thread = {
  id: 't-1',
  boardId: 'b-1',
  title: 'Thread',
  provider: 'opencode',
  model: 'm',
  agent: 'a',
  thoughtTitle: '',
  lastMessageAt: '',
  working: false,
};

describe('chat surfaces when embedded', () => {
  test('palette screens hide Chats when embedded and include it otherwise', () => {
    setEmbedded(true);
    const embeddedScreens = filterPaletteScreens(null, 'all', '', []);
    expect(embeddedScreens.map((s) => s.screen)).not.toContain('chats');

    setEmbedded(false);
    const desktopScreens = filterPaletteScreens(null, 'all', '', []);
    expect(desktopScreens.map((s) => s.screen)).toContain('chats');
  });

  test('palette chat actions and threads are gone when embedded', () => {
    const shared = {
      activeScreen: 'overview' as const,
      onNewChatThread: () => {},
      onNewHomeChat: () => {},
      onMoveChatToProject: () => {},
      onOpenBoardChat: () => {},
      onSelectModel: () => {},
      onSelectAgent: () => {},
      onSelectThinking: () => {},
      openSubPage: () => {},
      commitPick: () => {},
    };
    setEmbedded(true);
    const embeddedActions = buildPaletteActions(shared);
    expect(embeddedActions.some((a) => a.id.startsWith('chat-'))).toBe(false);
    expect(embeddedActions.some((a) => a.id === 'new-home-chat')).toBe(false);
    expect(embeddedActions.some((a) => a.id === 'canvas-board-chat')).toBe(false);
    expect(
      filterPaletteThreads([thread], { capture: null, mode: 'all', search: '', recents: [] }),
    ).toEqual([]);

    setEmbedded(false);
    const desktopActions = buildPaletteActions(shared);
    expect(desktopActions.some((a) => a.id === 'new-home-chat')).toBe(true);
    expect(desktopActions.some((a) => a.id === 'canvas-board-chat')).toBe(true);
    expect(
      filterPaletteThreads([thread], { capture: null, mode: 'all', search: '', recents: [] }),
    ).toHaveLength(1);
  });

  test('/chats routes to /overview when embedded', async () => {
    setEmbedded(true);
    await fabrikRouter.navigate({ to: '/$screen', params: { screen: 'overview' }, search: {} });
    await fabrikRouter.navigate({ to: '/$screen', params: { screen: 'chats' }, search: {} });
    expect(fabrikRouter.state.location.pathname).toBe('/overview');
  });

  test('/chats still works when not embedded', async () => {
    setEmbedded(false);
    await fabrikRouter.navigate({ to: '/$screen', params: { screen: 'chats' }, search: {} });
    expect(fabrikRouter.state.location.pathname).toBe('/chats');
  });
});
