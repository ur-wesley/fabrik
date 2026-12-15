import { describe, expect, spyOn, test } from 'bun:test';
import { okAsync } from '@ur-wesley/ts-prelude/result';
import { api } from './api';
import { fetchDropItemsByBoard, invalidateDropQueries } from './queries';
import {
  fabrikKeys,
  fetchCanvasDecision,
  fetchGraphStatus,
  fetchIssueDetail,
  fetchIssues,
  fetchMemoryDetail,
  fetchMemoryPage,
  fetchMemoryTimeline,
  invalidateCodegraphQueries,
  invalidateIssueQueries,
  invalidateMemoryQueries,
  queryIssues,
} from './queries';
import { queryClient } from './query-client';
import type { IssueDetail } from '../types/issue';

const SAMPLE_DETAIL: IssueDetail = {
  id: 'f-33334444',
  title: 'Cached detail',
  status: 'open',
  priority: 2,
  kind: 'task',
  blocking: [],
  dependencies: [],
  dependents: [],
  dependency_count: 0,
  dependent_count: 0,
  comment_count: 0,
  comments: [],
};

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

  test('fetchIssueDetail caches per issue and refetches when fresh or invalidated', async () => {
    const repo = 'c:/repo/test-issue-detail-cache';
    const spy = spyOn(api, 'showIssue').mockReturnValue(okAsync(SAMPLE_DETAIL));

    try {
      expect(await fetchIssueDetail(repo, SAMPLE_DETAIL.id)).toEqual(SAMPLE_DETAIL);
      expect(await fetchIssueDetail(repo, SAMPLE_DETAIL.id)).toEqual(SAMPLE_DETAIL);
      expect(spy).toHaveBeenCalledTimes(1);

      await fetchIssueDetail(repo, SAMPLE_DETAIL.id, { fresh: true });
      expect(spy).toHaveBeenCalledTimes(2);

      invalidateIssueQueries(repo);
      await fetchIssueDetail(repo, SAMPLE_DETAIL.id);
      expect(spy).toHaveBeenCalledTimes(3);
    } finally {
      spy.mockRestore();
      queryClient.removeQueries({ queryKey: fabrikKeys.issueDetail(repo, SAMPLE_DETAIL.id) });
    }
  });

  test('fetchDropItemsByBoard caches, refetches fresh, and invalidateDropQueries clears it', async () => {
    const boardId = 'cb-test-drops-board';
    const spy = spyOn(api, 'canvasListDropItemsByBoard').mockImplementation(() =>
      okAsync([
        {
          id: 'd-1',
          project_id: 'proj-1',
          board_id: boardId,
          body: 'drop',
          kind: 'note',
          source: 'user',
          tags_json: '[]',
          status: 'unsorted',
          created_at: '2026-01-01T00:00:00Z',
          updated_at: '2026-01-01T00:00:00Z',
        },
      ]),
    );
    try {
      await fetchDropItemsByBoard(boardId);
      await fetchDropItemsByBoard(boardId);
      expect(spy).toHaveBeenCalledTimes(1);

      await fetchDropItemsByBoard(boardId, { fresh: true });
      expect(spy).toHaveBeenCalledTimes(2);

      invalidateDropQueries('proj-1');
      await fetchDropItemsByBoard(boardId);
      expect(spy).toHaveBeenCalledTimes(3);
    } finally {
      spy.mockRestore();
      queryClient.removeQueries({ queryKey: fabrikKeys.canvas.dropsByBoard(boardId) });
    }
  });

  test('fetchMemoryDetail and fetchMemoryTimeline reuse cached results until invalidated', async () => {
    const repo = 'c:/repo/test-memory-detail-cache';
    const observation = { id: 'obs-1', title: 'Observation', body: 'body', kind: 'discovery' };
    const timeline = { id: 'obs-1', before: [], after: [] };
    const detailSpy = spyOn(api, 'memDetail').mockReturnValue(okAsync(observation));
    const timelineSpy = spyOn(api, 'memTimeline').mockReturnValue(okAsync(timeline));

    try {
      await fetchMemoryDetail(repo, 'obs-1');
      await fetchMemoryDetail(repo, 'obs-1');
      expect(detailSpy).toHaveBeenCalledTimes(1);

      await fetchMemoryTimeline(repo, 'obs-1');
      await fetchMemoryTimeline(repo, 'obs-1');
      expect(timelineSpy).toHaveBeenCalledTimes(1);

      await fetchMemoryTimeline(repo, 'obs-1', { window: 3 });
      expect(timelineSpy).toHaveBeenCalledTimes(2);

      invalidateMemoryQueries(repo);
      await fetchMemoryDetail(repo, 'obs-1');
      expect(detailSpy).toHaveBeenCalledTimes(2);
    } finally {
      detailSpy.mockRestore();
      timelineSpy.mockRestore();
      queryClient.removeQueries({ queryKey: fabrikKeys.memory.all });
    }
  });
});
