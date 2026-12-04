import { describe, expect, spyOn, test } from 'bun:test';
import { okAsync } from '@ur-wesley/ts-prelude/result';
import { api } from './api';
import {
  fabrikKeys,
  fetchCanvasDecision,
  fetchGraphStatus,
  fetchIssues,
  fetchMemoryPage,
  invalidateCodegraphQueries,
  invalidateMemoryQueries,
  queryIssues,
} from './queries';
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

  test('fetchGraphStatus, fetchCanvasDecision, and fetchMemoryPage reuse cached data until invalidated', async () => {
    const repo = 'c:/repo/test-route-cache';
    const statusSpy = spyOn(api, 'getGraphStatus').mockReturnValue(
      okAsync({ indexed: true, nodes: 10, edges: 12, stale_files: 0 }),
    );
    const decisionSpy = spyOn(api, 'canvasGetDecision').mockReturnValue(okAsync(null));
    const memorySpy = spyOn(api, 'listMemory').mockReturnValue(
      okAsync({
        observations: [],
        total: 0,
        session_count: 0,
        kinds: [],
      }),
    );

    try {
      await fetchGraphStatus(repo);
      await fetchGraphStatus(repo);
      expect(statusSpy).toHaveBeenCalledTimes(1);

      invalidateCodegraphQueries(repo);
      await fetchGraphStatus(repo);
      expect(statusSpy).toHaveBeenCalledTimes(2);

      await fetchCanvasDecision('thought-1');
      await fetchCanvasDecision('thought-1');
      expect(decisionSpy).toHaveBeenCalledTimes(1);

      await fetchMemoryPage(repo, { limit: 40, offset: 0, project: repo, kind: '' });
      await fetchMemoryPage(repo, { limit: 40, offset: 0, project: repo, kind: '' });
      expect(memorySpy).toHaveBeenCalledTimes(1);

      invalidateMemoryQueries(repo);
      await fetchMemoryPage(repo, { limit: 40, offset: 0, project: repo, kind: '' });
      expect(memorySpy).toHaveBeenCalledTimes(2);
    } finally {
      statusSpy.mockRestore();
      decisionSpy.mockRestore();
      memorySpy.mockRestore();
      queryClient.removeQueries({ queryKey: fabrikKeys.codegraph.status(repo) });
      queryClient.removeQueries({ queryKey: fabrikKeys.canvas.decision('thought-1') });
      queryClient.removeQueries({ queryKey: fabrikKeys.memory.all });
    }
  });
});
