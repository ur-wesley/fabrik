import { describe, expect, test } from 'bun:test';
import { STORAGE_HOME_DISMISSED_CHANGESETS_KEY } from '../../core/constants';
import { removeKey } from '../../core/storage';
import type { HomeChangeSet } from '../../types/home';
import {
  failedChangeLines,
  isRecentlyApplied,
  loadDismissedChangeSetIds,
  saveDismissedChangeSetIds,
  splitChangeSets,
} from './use-home-changes';

const NOW = Date.parse('2026-11-29T10:05:00Z');

function set(changes: HomeChangeSet['changes']): HomeChangeSet {
  return { id: 'cs_x', created_at: '2026-11-29T10:00:00Z', status: 'applied', changes };
}

describe('isRecentlyApplied', () => {
  test('true when an applied change still has undo', () => {
    const cs = set([
      {
        op: 'project.add',
        summary: 'Add demo',
        risk: 'additive',
        status: 'applied',
        undo: { op: 'project.remove' },
      },
    ]);
    expect(isRecentlyApplied(cs, NOW)).toBe(true);
  });

  test('true for a partial set that still has an applied change with undo', () => {
    const cs = {
      ...set([
        {
          op: 'project.add',
          summary: 'Add demo',
          risk: 'additive' as const,
          status: 'applied' as const,
          undo: { op: 'project.remove' },
        },
        {
          op: 'note.add',
          summary: 'Broken note',
          risk: 'additive' as const,
          status: 'failed' as const,
          error: 'boom',
        },
      ]),
      status: 'partial',
    };
    expect(isRecentlyApplied(cs, NOW)).toBe(true);
  });

  test('false for a partial set with nothing left to undo', () => {
    const cs = {
      ...set([
        {
          op: 'note.add',
          summary: 'Broken note',
          risk: 'additive' as const,
          status: 'failed' as const,
          error: 'boom',
        },
      ]),
      status: 'partial',
    };
    expect(isRecentlyApplied(cs, NOW)).toBe(false);
  });

  test('false when the only undoable change is already undone and the rest have no undo', () => {
    const cs = set([
      {
        op: 'project.add',
        summary: 'Add demo',
        risk: 'additive',
        status: 'undone',
        undo: { op: 'project.remove' },
      },
      { op: 'note.add', summary: 'Note', risk: 'additive', status: 'applied' },
    ]);
    expect(isRecentlyApplied(cs, NOW)).toBe(false);
  });

  test('false when older than 10 minutes', () => {
    const cs = set([
      {
        op: 'project.add',
        summary: 'Add demo',
        risk: 'additive',
        status: 'applied',
        undo: { op: 'project.remove' },
      },
    ]);
    expect(isRecentlyApplied(cs, NOW + 11 * 60 * 1000)).toBe(false);
  });
});

describe('failedChangeLines', () => {
  test('lists failed changes with their error text', () => {
    const cs = set([
      { op: 'note.add', summary: 'Note A', risk: 'additive', status: 'applied' },
      { op: 'note.add', summary: 'Note B', risk: 'additive', status: 'failed', error: 'boom' },
      {
        op: 'project.add',
        summary: 'Undo C',
        risk: 'additive',
        status: 'applied',
        undo: { op: 'project.remove' },
        error: 'undo failed: nope',
      },
    ]);
    expect(failedChangeLines(cs)).toEqual(['Note B: boom', 'Undo C: undo failed: nope']);
  });

  test('empty when nothing failed', () => {
    expect(
      failedChangeLines(set([{ op: 'a', summary: 'A', risk: 'read', status: 'applied' }])),
    ).toEqual([]);
  });
});

describe('splitChangeSets', () => {
  test('derives pending and recent from one unfiltered list', () => {
    const pending = { ...set([]), id: 'cs_p', status: 'pending' };
    const recent = set([
      {
        op: 'project.add',
        summary: 'Add demo',
        risk: 'additive',
        status: 'applied',
        undo: { op: 'project.remove' },
      },
    ]);
    const old = {
      ...recent,
      id: 'cs_old',
      created_at: '2026-11-29T09:00:00Z',
    };
    const undone = { ...recent, id: 'cs_undone', status: 'undone' };
    const out = splitChangeSets([pending, recent, old, undone], NOW);
    expect(out.pending.map((c) => c.id)).toEqual(['cs_p']);
    expect(out.recent.map((c) => c.id)).toEqual(['cs_x']);
  });

  test('excludes dismissed ids from recent without affecting pending', () => {
    const recent = set([
      {
        op: 'quickreach.add',
        summary: 'Add Cursor',
        risk: 'additive',
        status: 'applied',
        undo: { op: 'quickreach.remove' },
      },
    ]);
    const other = { ...recent, id: 'cs_keep' };
    const out = splitChangeSets([recent, other], NOW, new Set(['cs_x']));
    expect(out.recent.map((c) => c.id)).toEqual(['cs_keep']);
  });
});

describe('dismissed change sets storage', () => {
  test('round-trips dismissed change set ids and clears storage when empty', () => {
    removeKey(STORAGE_HOME_DISMISSED_CHANGESETS_KEY);
    expect(loadDismissedChangeSetIds().size).toBe(0);

    saveDismissedChangeSetIds(new Set(['cs_1', 'cs_2']));
    expect(loadDismissedChangeSetIds()).toEqual(new Set(['cs_1', 'cs_2']));

    saveDismissedChangeSetIds(new Set());
    expect(loadDismissedChangeSetIds().size).toBe(0);
  });
});
