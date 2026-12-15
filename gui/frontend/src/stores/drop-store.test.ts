import { describe, expect, spyOn, test } from 'bun:test';
import { errAsync, okAsync } from '@ur-wesley/ts-prelude/result';
import type { CanvasDropItem } from '../../bindings/github.com/ur-wesley/fabrik/gui/models';
import { api } from '../lib/api';
import { fabrikKeys } from '../lib/queries';
import { queryClient } from '../lib/query-client';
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

  test('successful create invalidates cached project drop queries', async () => {
    const projectId = 'proj-create-invalidate';
    queryClient.setQueryData(fabrikKeys.canvas.drops(projectId), [makeDrop('d-old', 'old')]);
    const spy = spyOn(api, 'canvasCreateDropItem').mockImplementation(() =>
      okAsync(makeDrop('d-new', 'new')),
    );
    try {
      const store = createDropStore(false);
      expect(
        await store.actions.create(projectId, {
          ProjectID: projectId,
          ClearProject: false,
          BoardID: '',
          Body: 'new',
          Kind: 'note',
          Source: 'user',
          TagsJSON: '[]',
          Status: 'unsorted',
          TargetThoughtID: '',
        }),
      ).toBe(true);
      expect(queryClient.getQueryState(fabrikKeys.canvas.drops(projectId))?.isInvalidated).toBe(
        true,
      );
    } finally {
      spy.mockRestore();
      queryClient.removeQueries({ queryKey: fabrikKeys.canvas.drops(projectId) });
    }
  });

  test('remove keeps the item and returns false when the backend rejects deletion', async () => {
    const spy = spyOn(api, 'canvasDeleteDropItem').mockImplementation(() =>
      errAsync(new Error('delete denied')),
    );
    try {
      const store = createDropStore(false, {
        loadByProject: async () => [makeDrop('d-1', 'keep me')],
      });
      await store.actions.refresh('proj-1');

      expect(await store.actions.remove('d-1')).toBe(false);
      expect(store.state.items().map((item) => item.id)).toEqual(['d-1']);
      expect(store.state.error()).toContain('delete denied');
    } finally {
      spy.mockRestore();
    }
  });

  test('refresh requests fresh project drops instead of reusing the cached list', async () => {
    const projectId = 'proj-refresh-fresh';
    let calls = 0;
    const spy = spyOn(api, 'canvasListDropItems').mockImplementation(() => {
      calls += 1;
      return okAsync([makeDrop(`d-${calls}`, `loaded ${calls}`)]);
    });
    try {
      const store = createDropStore(false);
      await store.actions.refresh(projectId);
      expect(calls).toBe(1);
      expect(store.state.items().map((item) => item.id)).toEqual(['d-1']);

      await store.actions.refresh(projectId);
      expect(calls).toBe(2);
      expect(store.state.items().map((item) => item.id)).toEqual(['d-2']);
    } finally {
      spy.mockRestore();
      queryClient.removeQueries({ queryKey: fabrikKeys.canvas.drops(projectId) });
    }
  });

  test('refreshByBoard requests fresh board drops instead of reusing the cached list', async () => {
    const boardId = 'cb-refresh-board';
    let calls = 0;
    const spy = spyOn(api, 'canvasListDropItemsByBoard').mockImplementation(() => {
      calls += 1;
      return okAsync([makeDrop(`d-${calls}`, `loaded ${calls}`)]);
    });
    try {
      const store = createDropStore(false);
      await store.actions.refreshByBoard(boardId);
      expect(calls).toBe(1);
      expect(store.state.items().map((item) => item.id)).toEqual(['d-1']);

      // The cached entry is still fresh by staleTime; refreshByBoard must force a refetch.
      await store.actions.refreshByBoard(boardId);
      expect(calls).toBe(2);
      expect(store.state.items().map((item) => item.id)).toEqual(['d-2']);
    } finally {
      spy.mockRestore();
      queryClient.removeQueries({ queryKey: fabrikKeys.canvas.dropsByBoard(boardId) });
    }
  });
});
