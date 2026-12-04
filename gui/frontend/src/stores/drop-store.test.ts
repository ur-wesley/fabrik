import { describe, expect, test } from 'bun:test';
import type { CanvasDropItem } from '../../bindings/github.com/ur-wesley/fabrik/gui/models';
import { createDropStore } from './drop-store';

function makeDrop(id: string, body: string): CanvasDropItem {
  return {
    id,
    project_id: 'proj-1',
    body,
    kind: 'idea',
    source: 'manual',
    tags_json: '[]',
    status: 'unsorted',
    created_at: '2026-11-24T10:00:00Z',
    updated_at: '2026-11-24T10:00:00Z',
  };
}

describe('drop-store refresh', () => {
  test("refresh('') clears items and never calls loadByProject", async () => {
    const calls: string[] = [];
    const store = createDropStore(false, {
      loadByProject: async (projectID) => {
        calls.push(projectID);
        return [makeDrop('d-loaded', 'Loaded item')];
      },
    });

    await store.actions.refresh('proj-1');
    expect(calls).toEqual(['proj-1']);
    expect(store.state.items().map((i) => i.id)).toEqual(['d-loaded']);

    // Switching to or clearing the repo passes an empty project id. That must reset, not list with "".
    await store.actions.refresh('   ');
    expect(calls).toEqual(['proj-1']);
    expect(store.state.items()).toEqual([]);
  });
});
