import { describe, expect, it } from 'bun:test';
import {
  DEFAULT_CHAT_SIDEBARS,
  NARROW_CHAT_SIDEBARS,
  matchChatSidebarToggleKey,
  normalizeChatSidebars,
  resolveInitialChatSidebars,
} from './chat-sidebars';

describe('normalizeChatSidebars', () => {
  it('accepts a valid persisted state', () => {
    expect(normalizeChatSidebars({ leftCollapsed: true, rightCollapsed: false })).toEqual({
      leftCollapsed: true,
      rightCollapsed: false,
    });
  });

  it('rejects non-objects and partial payloads', () => {
    expect(normalizeChatSidebars(null)).toBeNull();
    expect(normalizeChatSidebars([])).toBeNull();
    expect(normalizeChatSidebars('collapsed')).toBeNull();
    expect(normalizeChatSidebars({ leftCollapsed: true })).toBeNull();
    expect(normalizeChatSidebars({ leftCollapsed: 'yes', rightCollapsed: false })).toBeNull();
  });
});

describe('resolveInitialChatSidebars', () => {
  it('restores stored state even on narrow viewports', () => {
    expect(
      resolveInitialChatSidebars({ leftCollapsed: false, rightCollapsed: true }, true),
    ).toEqual({ leftCollapsed: false, rightCollapsed: true });
  });

  it('starts expanded on wide viewports without stored state', () => {
    expect(resolveInitialChatSidebars(null, false)).toEqual({ ...DEFAULT_CHAT_SIDEBARS });
  });

  it('starts collapsed on narrow viewports without stored state', () => {
    expect(resolveInitialChatSidebars(null, true)).toEqual({ ...NARROW_CHAT_SIDEBARS });
  });

  it('falls back to narrow defaults for invalid stored payloads', () => {
    expect(resolveInitialChatSidebars({ leftCollapsed: 1 }, true)).toEqual({
      ...NARROW_CHAT_SIDEBARS,
    });
  });
});

describe('matchChatSidebarToggleKey', () => {
  const base = {
    key: '',
    ctrlKey: false,
    metaKey: false,
    altKey: false,
    shiftKey: false,
    repeat: false,
  };

  it('matches Ctrl/Cmd+B for the left sidebar', () => {
    expect(matchChatSidebarToggleKey({ ...base, key: 'b', ctrlKey: true })).toBe('left');
    expect(matchChatSidebarToggleKey({ ...base, key: 'B', metaKey: true })).toBe('left');
  });

  it('matches Ctrl/Cmd+. for the right sidebar', () => {
    expect(matchChatSidebarToggleKey({ ...base, key: '.', ctrlKey: true })).toBe('right');
    expect(matchChatSidebarToggleKey({ ...base, key: '.', metaKey: true })).toBe('right');
  });

  it('ignores repeats, Alt/Shift chords, and modifier-less keys', () => {
    expect(
      matchChatSidebarToggleKey({ ...base, key: 'b', ctrlKey: true, repeat: true }),
    ).toBeNull();
    expect(
      matchChatSidebarToggleKey({ ...base, key: 'b', ctrlKey: true, altKey: true }),
    ).toBeNull();
    expect(
      matchChatSidebarToggleKey({ ...base, key: 'b', ctrlKey: true, shiftKey: true }),
    ).toBeNull();
    expect(matchChatSidebarToggleKey({ ...base, key: 'b' })).toBeNull();
    expect(matchChatSidebarToggleKey({ ...base, key: 'x', ctrlKey: true })).toBeNull();
  });
});
