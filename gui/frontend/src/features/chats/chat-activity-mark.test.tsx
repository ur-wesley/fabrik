import { afterEach, describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import type { ChatActivityState } from './chat-activity';
import { ChatActivityMark } from './chat-activity-mark';

let dispose: (() => void) | undefined;
let host: HTMLElement | undefined;

afterEach(() => {
  dispose?.();
  host?.remove();
  dispose = undefined;
  host = undefined;
});

function mount(activity: ChatActivityState, size?: 'sm' | 'md'): HTMLElement {
  host = document.createElement('div');
  document.body.appendChild(host);
  dispose = render(
    () => <ChatActivityMark activity={activity} sessionId="s-1" size={size} />,
    host,
  );
  return host;
}

const working: ChatActivityState = {
  sessions: { 's-1': { working: true, pendingPromptIds: [], error: null } },
};

const failed: ChatActivityState = {
  sessions: { 's-1': { working: false, pendingPromptIds: [], error: 'boom' } },
};

describe('ChatActivityMark', () => {
  test('defaults to the md size that matches sidebar text height', () => {
    const root = mount(working);
    const glyphBox = root.querySelector<HTMLElement>('[aria-label="Working"]');
    expect(glyphBox?.classList.contains('size-5')).toBe(true);
    const indicator = root.querySelector<HTMLElement>('[role="status"]');
    expect(indicator?.classList.contains('size-5')).toBe(true);
  });

  test('sm keeps the compact tab-bar footprint', () => {
    const root = mount(working, 'sm');
    const glyphBox = root.querySelector<HTMLElement>('[aria-label="Working"]');
    expect(glyphBox?.classList.contains('size-3.5')).toBe(true);
    const indicator = root.querySelector<HTMLElement>('[role="status"]');
    expect(indicator?.classList.contains('size-3')).toBe(true);
  });

  test('md sizes the input/failed/done glyphs to the larger box', () => {
    const root = mount(failed);
    const glyph = root.querySelector<HTMLElement>('.i-mdi-alert-circle-outline');
    expect(glyph?.classList.contains('size-4.5')).toBe(true);
  });

  test('sm keeps the compact state glyphs', () => {
    const root = mount(failed, 'sm');
    const glyph = root.querySelector<HTMLElement>('.i-mdi-alert-circle-outline');
    expect(glyph?.classList.contains('size-3.5')).toBe(true);
  });

  test('renders nothing while the session is idle', () => {
    const root = mount({ sessions: {} });
    expect(root.querySelector('[role="status"]')).toBeNull();
    expect(root.querySelector('[aria-label]')).toBeNull();
  });
});
