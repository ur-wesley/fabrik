import { describe, expect, it } from 'bun:test';
import type { ChatThreadItem } from './chats-types';
import { visibleHomeThreads } from './chat-thread-list';

function thread(id: string): ChatThreadItem {
  return { session: { id } } as unknown as ChatThreadItem;
}

const five = ['a', 'b', 'c', 'd', 'e'].map(thread);
const ids = (items: readonly ChatThreadItem[]): readonly string[] => items.map((i) => i.session.id);

describe('visibleHomeThreads', () => {
  it('shows a preview of 3 by default', () => {
    expect(
      ids(visibleHomeThreads(five, { expanded: false, searching: false, selectedSessionId: null })),
    ).toEqual(['a', 'b', 'c']);
  });

  it('shows everything when expanded or searching', () => {
    expect(
      visibleHomeThreads(five, { expanded: true, searching: false, selectedSessionId: null }),
    ).toHaveLength(5);
    expect(
      visibleHomeThreads(five, { expanded: false, searching: true, selectedSessionId: null }),
    ).toHaveLength(5);
  });

  it('keeps the selected thread visible when it is outside the preview', () => {
    expect(
      ids(visibleHomeThreads(five, { expanded: false, searching: false, selectedSessionId: 'e' })),
    ).toEqual(['a', 'b', 'c', 'e']);
  });

  it('returns short lists unchanged', () => {
    expect(
      visibleHomeThreads(five.slice(0, 2), {
        expanded: false,
        searching: false,
        selectedSessionId: null,
      }),
    ).toHaveLength(2);
  });
});
