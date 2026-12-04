import { describe, expect, test } from 'bun:test';
import { patchToStreamEvent, toStreamEvents } from './canvas-chat-text';
import type { CanvasChatMessage, CanvasPatchEvent } from '../../types/canvas';

function historyMessage(overrides: Record<string, unknown>): CanvasChatMessage {
  return {
    id: 'm1',
    session_id: 'cas-1',
    role: 'user',
    body: 'Restore the queue',
    patch_json: null,
    activity_json: null,
    attachments_json: '[]',
    created_at: '2026-11-22T12:00:00Z',
    ...overrides,
  } as unknown as CanvasChatMessage;
}

describe('canvas-chat-text patch mapping', () => {
  test('patchToStreamEvent preserves rawPatchJSON and patchOp for patch events', () => {
    const ev = {
      kind: 'patch',
      op: 'create',
      payload: { kind: 'feature', title: 'Offline queue' },
      reply: 'Proposed a feature card',
    } as unknown as CanvasPatchEvent;
    const mapped = patchToStreamEvent(ev, 'p-1');
    expect(mapped).not.toBeNull();
    expect(mapped?.kind).toBe('patch');
    expect(mapped?.patchOp).toBe('create');
    expect(mapped?.rawPatchJSON).toContain('"op":"create"');
    expect(mapped?.body).toContain('feature: Offline queue');
  });

  test('toStreamEvents restores patch_json when activity_json has no patch events', () => {
    const msg = {
      id: 'ccm-1',
      session_id: 'cas-1',
      role: 'assistant',
      body: 'Here is a split proposal.',
      patch_json: JSON.stringify([
        {
          kind: 'patch',
          op: 'split',
          payload: {
            thought_id: 'ct-1',
            parts: [{ kind: 'task', title: 'Step 1', body: 'Do X' }],
          },
        },
      ]),
      activity_json: '[]',
      attachments_json: '[]',
      created_at: '2026-11-22T12:00:00Z',
    } as unknown as CanvasChatMessage;
    const events = toStreamEvents(msg, 0);
    expect(events.some((e) => e.kind === 'text' && e.body === 'Here is a split proposal.')).toBe(
      true,
    );
    const patch = events.find((e) => e.kind === 'patch');
    expect(patch).toBeDefined();
    expect(patch?.patchOp).toBe('split');
    expect(patch?.rawPatchJSON).toContain('ct-1');
  });
});

describe('canvas-chat-text message ids', () => {
  test('history user message body event carries messageId', () => {
    const events = toStreamEvents(historyMessage({}), 0);
    const userEvent = events.find((e) => e.role === 'user' && e.kind === 'text');
    expect(userEvent).toBeDefined();
    expect(userEvent?.messageId).toBe('m1');
  });

  test('activity-derived events carry messageId', () => {
    const events = toStreamEvents(
      historyMessage({
        role: 'assistant',
        body: '',
        activity_json: JSON.stringify([
          { kind: 'thinking', reply: 'Considering the plan.' },
          { kind: 'text', reply: 'Done thinking.' },
        ]),
      }),
      0,
    );
    expect(events.length).toBeGreaterThan(0);
    for (const event of events) {
      expect(event.messageId).toBe('m1');
    }
  });

  test('restored patch_json events carry messageId', () => {
    const events = toStreamEvents(
      historyMessage({
        role: 'assistant',
        body: '',
        activity_json: '[]',
        patch_json: JSON.stringify([{ kind: 'patch', op: 'create', payload: { title: 'x' } }]),
      }),
      0,
    );
    const patch = events.find((e) => e.kind === 'patch');
    expect(patch).toBeDefined();
    expect(patch?.messageId).toBe('m1');
  });
});
