import { afterEach, beforeEach, describe, expect, it } from 'bun:test';
import type { AgentStreamEvent } from '../../../components/agent-stream/agent-stream-console';
import {
  addAppliedPatchId,
  appliedEventIds,
  collectLatestPendingPatches,
  collectPendingPatches,
  firstCreatedRootCandidate,
  loadAppliedPatchIds,
  patchContentKey,
  pickPlanRoot,
  saveAppliedPatchIds,
} from './pending-patches';

function event(overrides: Partial<AgentStreamEvent> & { id: string }): AgentStreamEvent {
  return { kind: 'text', body: '', ...overrides };
}

function patch(id: string, rawPatchJSON = `{"op":"${id}"}`): AgentStreamEvent {
  return event({ id, kind: 'patch', rawPatchJSON });
}

describe('collectPendingPatches', () => {
  it('keeps patch events in stream order and skips other kinds', () => {
    const events = [
      event({ id: 't1', kind: 'text', body: 'hi' }),
      patch('p1'),
      event({ id: 'e1', kind: 'error', body: 'boom' }),
      patch('p2'),
    ];
    expect(collectPendingPatches(events, new Set())).toEqual([
      { eventId: 'p1', rawPatchJSON: '{"op":"p1"}' },
      { eventId: 'p2', rawPatchJSON: '{"op":"p2"}' },
    ]);
  });

  it('filters out already applied ids', () => {
    const events = [patch('p1'), patch('p2'), patch('p3')];
    const result = collectPendingPatches(events, new Set(['p2']));
    expect(result.map((entry) => entry.eventId)).toEqual(['p1', 'p3']);
  });

  it('skips patch events with empty raw payloads', () => {
    const events = [patch('p1', ''), patch('p2', '   '), event({ id: 'p3', kind: 'patch' })];
    expect(collectPendingPatches(events, new Set())).toEqual([]);
  });

  it('dedupes by event id, keeping the first occurrence', () => {
    const events = [patch('p1', '{"v":1}'), patch('p1', '{"v":2}'), patch('p2')];
    expect(collectPendingPatches(events, new Set())).toEqual([
      { eventId: 'p1', rawPatchJSON: '{"v":1}' },
      { eventId: 'p2', rawPatchJSON: '{"op":"p2"}' },
    ]);
  });
});

describe('patchContentKey', () => {
  it('is stable, trims whitespace, and differs for different payloads', () => {
    expect(patchContentKey('{"op":"a"}')).toBe(patchContentKey('  {"op":"a"}\n'));
    expect(patchContentKey('{"op":"a"}')).toMatch(/^pc:[0-9a-f]+$/);
    expect(patchContentKey('{"op":"a"}')).not.toBe(patchContentKey('{"op":"b"}'));
  });
});

describe('applied patches across an event id change', () => {
  it('treats a patch as applied when its content key matches after the id changed', () => {
    // Applied during live streaming as live-3; history reload gives the same payload a hist- id.
    const applied = new Set(['live-3', patchContentKey('{"op":"p1"}')]);
    const reloaded = [patch('hist-m1-0', '{"op":"p1"}')];
    expect(collectPendingPatches(reloaded, applied)).toEqual([]);
    expect(appliedEventIds(reloaded, applied)).toEqual(new Set(['hist-m1-0']));
  });

  it('still reports a different payload as pending', () => {
    const applied = new Set([patchContentKey('{"op":"p1"}')]);
    const events = [patch('hist-m1-1', '{"op":"p2"}')];
    expect(collectPendingPatches(events, applied).map((p) => p.eventId)).toEqual(['hist-m1-1']);
  });
});

describe('collectLatestPendingPatches', () => {
  it('returns only the unapplied patches of the most recent turn with a patch', () => {
    const events = [
      event({ id: 'u1', kind: 'text', body: 'plan it', role: 'user' }),
      patch('old-stale', '{"op":"stale"}'),
      event({ id: 'a1', kind: 'text', body: 'here are options' }),
      event({ id: 'u2', kind: 'text', body: 'ok', label: 'You' }),
      patch('new-1', '{"op":"n1"}'),
      patch('new-2', '{"op":"n2"}'),
      event({ id: 'a2', kind: 'text', body: 'done' }),
    ];
    // The stale turn-1 proposal is ignored even though it was never applied.
    expect(collectLatestPendingPatches(events, new Set()).map((p) => p.eventId)).toEqual([
      'new-1',
      'new-2',
    ]);
    expect(collectLatestPendingPatches(events, new Set(['new-1'])).map((p) => p.eventId)).toEqual([
      'new-2',
    ]);
  });

  it('uses the most recent patch turn even when later turns are chat only', () => {
    const events = [
      patch('old', '{"op":"old"}'),
      event({ id: 'u2', kind: 'text', body: 'next', role: 'user' }),
      event({ id: 'a2', kind: 'text', body: 'just chat' }),
    ];
    // Turn 1 is the most recent turn that contains a patch, so its pending patch counts.
    expect(collectLatestPendingPatches(events, new Set()).map((p) => p.eventId)).toEqual(['old']);
  });

  it('returns nothing without any patch event', () => {
    expect(collectLatestPendingPatches([event({ id: 't', kind: 'text' })], new Set())).toEqual([]);
  });
});

describe('firstCreatedRootCandidate', () => {
  it('returns the first ct- id', () => {
    expect(firstCreatedRootCandidate(['tk-1', 'ct-9', 'ct-10'])).toBe('ct-9');
  });

  it('ignores empty and non-root ids', () => {
    expect(firstCreatedRootCandidate(['', 'tk-1', ' '])).toBeNull();
    expect(firstCreatedRootCandidate([])).toBeNull();
  });
});

describe('pickPlanRoot', () => {
  it('prefers a feature card over tasks created earlier', () => {
    const thoughts = [
      { id: 'ct-task', kind: 'task' },
      { id: 'ct-feature', kind: 'feature' },
      { id: 'ct-spec', kind: 'spec' },
    ];
    expect(pickPlanRoot(['ct-task', 'ct-spec', 'ct-feature'], thoughts)).toBe('ct-feature');
  });

  it('follows the kind preference order: spec before root, idea and decision', () => {
    const thoughts = [
      { id: 'ct-decision', kind: 'decision' },
      { id: 'ct-root', kind: 'root' },
      { id: 'ct-spec', kind: 'spec' },
    ];
    expect(pickPlanRoot(['ct-decision', 'ct-root', 'ct-spec'], thoughts)).toBe('ct-spec');
  });

  it('falls back to the first created root candidate when no kind matches', () => {
    const thoughts = [{ id: 'ct-task', kind: 'task' }];
    expect(pickPlanRoot(['tk-1', 'ct-task', 'ct-other'], thoughts)).toBe('ct-task');
    expect(pickPlanRoot(['ct-unknown'], [])).toBe('ct-unknown');
  });

  it('returns null when nothing was created', () => {
    expect(pickPlanRoot([], [{ id: 'ct-1', kind: 'feature' }])).toBeNull();
  });
});

describe('applied patch storage', () => {
  const realStorage = Object.getOwnPropertyDescriptor(globalThis, 'localStorage');
  let store: Map<string, string>;

  beforeEach(() => {
    store = new Map<string, string>();
    Object.defineProperty(globalThis, 'localStorage', {
      configurable: true,
      value: {
        getItem: (key: string) => store.get(key) ?? null,
        setItem: (key: string, value: string) => {
          store.set(key, value);
        },
        removeItem: (key: string) => {
          store.delete(key);
        },
      },
    });
  });

  afterEach(() => {
    if (realStorage !== undefined) {
      Object.defineProperty(globalThis, 'localStorage', realStorage);
    } else {
      Reflect.deleteProperty(globalThis, 'localStorage');
    }
  });

  it('round-trips ids per session under the documented key', () => {
    saveAppliedPatchIds('s1', new Set(['p1', 'p2']));
    expect(store.get('fabrik.chat.appliedPatches.s1')).toBe('["p1","p2"]');
    expect(loadAppliedPatchIds('s1')).toEqual(new Set(['p1', 'p2']));
    expect(loadAppliedPatchIds('other').size).toBe(0);
  });

  it('adds an applied id only under the given session', () => {
    saveAppliedPatchIds('a', new Set(['p1']));
    addAppliedPatchId('a', 'p2', '{"op":"p2"}');
    addAppliedPatchId('a', 'p2', '{"op":"p2"}');
    addAppliedPatchId('b', 'p9', '{"op":"p9"}');
    expect(loadAppliedPatchIds('a')).toEqual(new Set(['p1', 'p2', patchContentKey('{"op":"p2"}')]));
    expect(loadAppliedPatchIds('b')).toEqual(new Set(['p9', patchContentKey('{"op":"p9"}')]));
  });

  it('returns an empty set for corrupt or non-array values', () => {
    store.set('fabrik.chat.appliedPatches.s1', '{not json');
    expect(loadAppliedPatchIds('s1').size).toBe(0);
    store.set('fabrik.chat.appliedPatches.s1', '{"a":1}');
    expect(loadAppliedPatchIds('s1').size).toBe(0);
  });

  it('ignores storage failures on save and load', () => {
    Object.defineProperty(globalThis, 'localStorage', {
      configurable: true,
      value: {
        getItem: () => {
          throw new Error('denied');
        },
        setItem: () => {
          throw new Error('quota');
        },
      },
    });
    expect(() => saveAppliedPatchIds('s1', new Set(['p1']))).not.toThrow();
    expect(loadAppliedPatchIds('s1').size).toBe(0);
  });
});
