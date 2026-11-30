import type { HomeChange, HomeChangeSet } from '../../../types/home';

let sets: HomeChangeSet[] = [];

export function resetMockHomeForTest(): void {
  sets = [];
}

export function setMockHomeChangeSetsForTest(next: readonly HomeChangeSet[]): void {
  sets = next.map((cs) => ({ ...cs, changes: [...cs.changes] }));
}

function transition(
  id: string,
  nextStatus: string,
  fromChange: HomeChange['status'],
  toChange: HomeChange['status'],
): HomeChangeSet {
  const cur = sets.find((cs) => cs.id === id);
  if (cur === undefined) {
    throw new Error(`change set not found: ${id}`);
  }
  const updated: HomeChangeSet = {
    ...cur,
    status: nextStatus,
    changes: cur.changes.map((c) => (c.status === fromChange ? { ...c, status: toChange } : c)),
  };
  sets = sets.map((cs) => (cs.id === id ? updated : cs));
  return { ...updated, changes: [...updated.changes] };
}

export const HOME_MOCK_HANDLERS = {
  ListChangeSets: (status: string): HomeChangeSet[] =>
    sets
      .filter((cs) => status === '' || cs.status === status)
      .map((cs) => ({ ...cs, changes: [...cs.changes] })),

  ApplyChangeSet: (id: string): HomeChangeSet => transition(id, 'applied', 'pending', 'applied'),

  DiscardChangeSet: (id: string): HomeChangeSet =>
    transition(id, 'discarded', 'pending', 'discarded'),

  UndoChangeSet: (id: string): HomeChangeSet => transition(id, 'undone', 'applied', 'undone'),
};
