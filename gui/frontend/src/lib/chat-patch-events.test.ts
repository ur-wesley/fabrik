import { describe, expect, test } from 'bun:test';
import type { CanvasPatchEvent } from '../types/canvas';
import {
  canvasPatchKindOf,
  isPatchReplyChunk,
  patchEventTimestamp,
  patchToStreamEvent,
} from './chat-patch-events';

function patch(overrides: Record<string, unknown>): CanvasPatchEvent {
  return overrides as unknown as CanvasPatchEvent;
}

describe('chat-patch-events session metadata', () => {
  test('session event maps to null and is never a reply chunk', () => {
    const ev = patch({
      kind: 'session',
      status: 'info',
      title: 'Claude Code session',
      provider_session_id: 'sess-1',
      ts: 1_767_225_600_000,
    });
    expect(canvasPatchKindOf(ev)).toBe('session');
    expect(patchToStreamEvent(ev, 's-1')).toBeNull();
    expect(isPatchReplyChunk(ev)).toBe(false);
  });

  test('session event with reply text still produces no row', () => {
    const ev = patch({ kind: 'session', reply: 'should not render', ts: 1 });
    expect(patchToStreamEvent(ev, 's-2')).toBeNull();
    expect(isPatchReplyChunk(ev)).toBe(false);
  });
});

describe('chat-patch-events timestamps', () => {
  test('ts (unix ms) is mapped to an ISO timestamp on the stream event', () => {
    const ev = patch({
      kind: 'tool_start',
      tool: 'read',
      title: 'Read file',
      status: 'running',
      ts: Date.parse('2026-12-01T10:15:30.000Z'),
    });
    const mapped = patchToStreamEvent(ev, 't-1');
    expect(mapped?.kind).toBe('tool_start');
    expect(mapped?.timestamp).toBe('2026-12-01T10:15:30.000Z');
  });

  test('ts is applied to activity and reply-chunk events too', () => {
    const activity = patchToStreamEvent(
      patch({ kind: 'activity', title: 'Build', status: 'finish', ts: 1_000 }),
      'a-1',
    );
    expect(activity?.timestamp).toBe('1970-01-01T00:00:01.000Z');

    const text = patchToStreamEvent(patch({ reply: 'Hello', ts: 2_000 }), 'x-1');
    expect(text?.kind).toBe('text');
    expect(text?.timestamp).toBe('1970-01-01T00:00:02.000Z');
  });

  test('events without ts carry no timestamp key', () => {
    const mapped = patchToStreamEvent(patch({ kind: 'activity', title: 'Build' }), 'a-2');
    expect(mapped).not.toBeNull();
    expect(mapped && 'timestamp' in mapped).toBe(false);
  });

  test('invalid ts values are ignored', () => {
    expect(patchEventTimestamp(patch({ ts: 0 }))).toBeUndefined();
    expect(patchEventTimestamp(patch({ ts: -5 }))).toBeUndefined();
    expect(patchEventTimestamp(patch({ ts: Number.NaN }))).toBeUndefined();
    expect(patchEventTimestamp(patch({ ts: 1e20 }))).toBeUndefined();
    expect(patchEventTimestamp(patch({}))).toBeUndefined();
  });
});

describe('chat-patch-events html renders', () => {
  const RENDER = { id: 'hr_0123456789ab', title: 'Issue status mix', height: 280 };

  test('an html_render event becomes a part carrying the reference', () => {
    const mapped = patchToStreamEvent(
      patch({ kind: 'html_render', html_render: RENDER, ts: 5_000 }),
      'r-1',
    );
    expect(mapped?.kind).toBe('html_render');
    expect(mapped?.htmlRender).toEqual(RENDER);
    expect(mapped?.body).toBe('');
    expect(mapped?.timestamp).toBe('1970-01-01T00:00:05.000Z');
  });

  test('an html_render event is never treated as reply text', () => {
    const ev = patch({ kind: 'html_render', html_render: RENDER, reply: 'not text' });
    expect(isPatchReplyChunk(ev)).toBe(false);
    expect(patchToStreamEvent(ev, 'r-2')?.kind).toBe('html_render');
  });

  test('a malformed html_render payload produces no part', () => {
    for (const html_render of [
      null,
      undefined,
      { id: 'nope', title: 'X', height: 280 },
      { id: 'hr_0123456789ab', title: '', height: 280 },
      { id: 'hr_0123456789ab', title: 'Tall', height: 9000 },
    ]) {
      expect(patchToStreamEvent(patch({ kind: 'html_render', html_render }), 'r-3')).toBeNull();
    }
  });
});
