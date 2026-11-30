import { describe, expect, spyOn, test } from 'bun:test';
import { okAsync } from '@ur-wesley/ts-prelude/result';
import { api } from './api';
import { fabrikKeys, fetchIssues, queryIssues } from './queries';
import { queryClient } from './query-client';

describe('queries cache & queryFn separation', () => {
  test('queryIssues resolves inside queryClient.fetchQuery without self-deadlock and warms fetchIssues', async () => {
    const repo = 'c:/repo/test-deadlock-check';
    const sample = [
      {
        id: 'f-11112222',
        title: 'Sample ticket',
        status: 'open',
        priority: 2,
        kind: 'task',
      } as const,
    ];
    const spy = spyOn(api, 'listIssues').mockReturnValue(okAsync(sample));

    try {
      const fromQuery = await queryClient.fetchQuery({
        queryKey: fabrikKeys.issues(repo),
        queryFn: () => queryIssues(repo),
      });
      expect(fromQuery).toEqual(sample);

      const fromCache = await fetchIssues(repo);
      expect(fromCache).toEqual(sample);
      expect(spy).toHaveBeenCalledTimes(1);
    } finally {
      spy.mockRestore();
      queryClient.removeQueries({ queryKey: fabrikKeys.issues(repo) });
    }
  });
});
