import { afterEach, describe, expect, spyOn, test } from 'bun:test';
import { okAsync } from '@ur-wesley/ts-prelude/result';
import { api } from '../../lib/api';
import { fabrikKeys } from '../../lib/queries';
import { queryClient } from '../../lib/query-client';
import { createTasksIssueOps } from './use-tasks-issue-ops';

const activeSpies: { mockRestore: () => void }[] = [];

afterEach(() => {
  for (const spy of activeSpies.splice(0)) {
    spy.mockRestore();
  }
});

describe('createTasksIssueOps dependency mutation', () => {
  test('handleAddDep invalidates issue queries and refetches tasks so blocked issues move lanes', async () => {
    const repo = 'c:/repo/tasks-add-dep';
    queryClient.setQueryData(fabrikKeys.issues(repo), []);
    const spy = spyOn(api, 'addDependency').mockImplementation(() => okAsync(undefined));
    activeSpies.push(spy);
    const fetches: Array<boolean | undefined> = [];
    const refreshed: string[] = [];
    const ops = createTasksIssueOps({
      repo: () => repo,
      boardCtx: () => null,
      issues: () => [],
      fetchAll: async (force) => {
        fetches.push(force);
      },
      refreshDetail: async (id) => {
        refreshed.push(id);
      },
      navigateToRoot: () => undefined,
    });
    try {
      await ops.handleAddDep('f-blocked', 'f-blocker');

      expect(spy.mock.calls).toEqual([[repo, 'f-blocked', 'f-blocker', 'blocks']]);
      expect(fetches).toEqual([true]);
      expect(refreshed).toEqual(['f-blocked']);
      expect(queryClient.getQueryState(fabrikKeys.issues(repo))?.isInvalidated).toBe(true);
    } finally {
      queryClient.removeQueries({ queryKey: fabrikKeys.all });
    }
  });
});
