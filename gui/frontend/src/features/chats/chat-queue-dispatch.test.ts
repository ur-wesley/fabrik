import { describe, expect, it } from 'bun:test';
import type { CanvasChatQueueItem } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import {
  isSlashCommandDraft,
  parseQueuedAttachmentsCount,
  queuedMoveTargets,
  resolveComposerDispatchMode,
  type ComposerDispatchInput,
} from './chat-queue-dispatch';

function item(
  id: string,
  source: CanvasChatQueueItem['source'] = 'user',
  position = 1,
): CanvasChatQueueItem {
  return {
    id,
    session_id: 's-1',
    body: id,
    attachments_json: '',
    source,
    position,
    created_at: '2026-01-01T00:00:00Z',
  };
}

function dispatch(overrides: Partial<ComposerDispatchInput> = {}): ComposerDispatchInput {
  return {
    running: true,
    alternateModifier: false,
    followUpBehavior: 'queue',
    canSteer: true,
    isSlashCommand: false,
    hasAttachments: false,
    ...overrides,
  };
}

describe('isSlashCommandDraft', () => {
  it('detects a leading slash after trimming surrounding whitespace', () => {
    expect(isSlashCommandDraft('/compact')).toBe(true);
    expect(isSlashCommandDraft('  /ask would this work?')).toBe(true);
    expect(isSlashCommandDraft('\n/reset')).toBe(true);
  });

  it('ignores slashes that are not the first non-whitespace character', () => {
    expect(isSlashCommandDraft('explain /compact')).toBe(false);
    expect(isSlashCommandDraft('@/path/to/file')).toBe(false);
    expect(isSlashCommandDraft('')).toBe(false);
    expect(isSlashCommandDraft('   ')).toBe(false);
  });
});

describe('resolveComposerDispatchMode', () => {
  it('sends immediately when idle, regardless of other inputs', () => {
    expect(resolveComposerDispatchMode(dispatch({ running: false }))).toBe('send');
    expect(
      resolveComposerDispatchMode(
        dispatch({
          running: false,
          followUpBehavior: 'steer',
          alternateModifier: true,
          canSteer: false,
          hasAttachments: true,
          isSlashCommand: true,
        }),
      ),
    ).toBe('send');
  });

  it('uses the configured follow-up behavior while running and steerable', () => {
    expect(resolveComposerDispatchMode(dispatch({ followUpBehavior: 'queue' }))).toBe('queue');
    expect(resolveComposerDispatchMode(dispatch({ followUpBehavior: 'steer' }))).toBe('steer');
  });

  it('inverts the configured behavior when the alternate modifier is held', () => {
    expect(
      resolveComposerDispatchMode(dispatch({ alternateModifier: true, followUpBehavior: 'queue' })),
    ).toBe('steer');
    expect(
      resolveComposerDispatchMode(dispatch({ alternateModifier: true, followUpBehavior: 'steer' })),
    ).toBe('queue');
  });

  it('always queues slash commands, attachments, and sessions that cannot steer', () => {
    for (const followUpBehavior of ['queue', 'steer'] as const) {
      expect(
        resolveComposerDispatchMode(
          dispatch({ followUpBehavior, isSlashCommand: true, alternateModifier: true }),
        ),
      ).toBe('queue');
      expect(
        resolveComposerDispatchMode(
          dispatch({ followUpBehavior, hasAttachments: true, alternateModifier: true }),
        ),
      ).toBe('queue');
      expect(
        resolveComposerDispatchMode(
          dispatch({ followUpBehavior, canSteer: false, alternateModifier: true }),
        ),
      ).toBe('queue');
    }
  });
});

describe('queuedMoveTargets', () => {
  it('reports no reorder targets for an empty queue or out-of-range index', () => {
    expect(queuedMoveTargets([], 0)).toEqual({ canReorder: false });
    expect(queuedMoveTargets([item('a')], 3)).toEqual({ canReorder: false });
    expect(queuedMoveTargets([item('a')], -1)).toEqual({ canReorder: false });
  });

  it('rejects automatic items and queues with fewer than two user items', () => {
    expect(queuedMoveTargets([item('auto', 'auto'), item('user')], 0)).toEqual({
      canReorder: false,
    });
    expect(queuedMoveTargets([item('auto', 'auto'), item('user')], 1)).toEqual({
      canReorder: false,
    });
    expect(queuedMoveTargets([item('a'), item('auto', 'auto')], 0)).toEqual({ canReorder: false });
  });

  it('computes before-ids to move user items up and down', () => {
    const items = [item('a'), item('b'), item('c')];

    expect(queuedMoveTargets(items, 0)).toEqual({
      canReorder: true,
      moveUpBeforeId: undefined,
      moveDownBeforeId: 'c',
    });
    expect(queuedMoveTargets(items, 1)).toEqual({
      canReorder: true,
      moveUpBeforeId: 'a',
      moveDownBeforeId: '',
    });
    expect(queuedMoveTargets(items, 2)).toEqual({
      canReorder: true,
      moveUpBeforeId: 'b',
      moveDownBeforeId: undefined,
    });
  });

  it('skips automatic items when finding neighbors and mapping the index', () => {
    const items = [item('auto-1', 'auto'), item('a'), item('auto-2', 'auto'), item('b'), item('c')];

    expect(queuedMoveTargets(items, 0)).toEqual({ canReorder: false });
    expect(queuedMoveTargets(items, 2)).toEqual({ canReorder: false });
    expect(queuedMoveTargets(items, 1)).toEqual({
      canReorder: true,
      moveUpBeforeId: undefined,
      moveDownBeforeId: 'c',
    });
    expect(queuedMoveTargets(items, 3)).toEqual({
      canReorder: true,
      moveUpBeforeId: 'a',
      moveDownBeforeId: '',
    });
    expect(queuedMoveTargets(items, 4)).toEqual({
      canReorder: true,
      moveUpBeforeId: 'b',
      moveDownBeforeId: undefined,
    });
  });
});

describe('parseQueuedAttachmentsCount', () => {
  it('returns the array length for attachment arrays', () => {
    expect(parseQueuedAttachmentsCount('[]')).toBe(0);
    expect(parseQueuedAttachmentsCount('[{"name":"a.png"}]')).toBe(1);
    expect(parseQueuedAttachmentsCount('[{"name":"a.png"},{"name":"b.txt"}]')).toBe(2);
  });

  it('returns 0 for empty, invalid, or non-array payloads', () => {
    expect(parseQueuedAttachmentsCount('')).toBe(0);
    expect(parseQueuedAttachmentsCount('   ')).toBe(0);
    expect(parseQueuedAttachmentsCount('{broken-json')).toBe(0);
    expect(parseQueuedAttachmentsCount('{"name":"a.png"}')).toBe(0);
    expect(parseQueuedAttachmentsCount('null')).toBe(0);
    expect(parseQueuedAttachmentsCount('"text"')).toBe(0);
  });
});
