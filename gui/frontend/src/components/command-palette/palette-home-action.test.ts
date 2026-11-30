import { describe, expect, it, mock } from 'bun:test';
import { buildPaletteActions } from './palette-actions';

describe('New Home chat palette action', () => {
  it('is labelled New Home chat and runs onNewHomeChat', () => {
    const onNewHomeChat = mock(() => {});
    const commitPick = mock(() => {});
    const actions = buildPaletteActions({
      activeScreen: 'chats',
      onNewHomeChat,
      openSubPage: () => {},
      commitPick,
    });
    const action = actions.find((entry) => entry.label === 'New Home chat');
    expect(action).toBeDefined();
    action?.run();
    expect(onNewHomeChat).toHaveBeenCalledTimes(1);
    expect(commitPick).toHaveBeenCalledWith('action:new-home-chat');
  });
});
