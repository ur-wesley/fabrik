import { errAsync, okAsync } from '@ur-wesley/ts-prelude/result';
import { afterEach, describe, expect, it, spyOn } from 'bun:test';
import { api } from '../../lib/api';
import { queryClient } from '../../lib/query-client';
import { loadOverviewMeta } from './overview-loaders';

describe('loadOverviewMeta', () => {
  const spies: { mockRestore: () => void }[] = [];

  afterEach(() => {
    for (const s of spies.splice(0)) {
      s.mockRestore();
    }
    queryClient.clear();
  });

  it('passes the full targetRepo path (not basename) as the memory project filter', async () => {
    const repo = 'C:\\Arbeit\\project-vault';
    const listMemorySpy = spyOn(api, 'listMemory').mockImplementation(() =>
      okAsync({
        observations: [],
        total: 0,
        session_count: 0,
        kinds: [],
      }),
    );
    spies.push(
      listMemorySpy,
      spyOn(api, 'listIssues').mockImplementation(() => okAsync([])),
      spyOn(api, 'readyIssues').mockImplementation(() => okAsync([])),
      spyOn(api, 'getGraphStatus').mockImplementation(() => errAsync(new Error('no graph'))),
      spyOn(api, 'memStats').mockImplementation(() =>
        okAsync({ observation_count: 0, session_count: 0, projects: [] }),
      ),
      spyOn(api, 'getMemContext').mockImplementation(() =>
        okAsync({
          project: '',
          observations: [],
          decisions: [],
          patterns: [],
          recent: [],
          total_count: 0,
        }),
      ),
      spyOn(api, 'canvasListProjects').mockImplementation(() => okAsync([])),
    );

    await loadOverviewMeta(repo);

    expect(listMemorySpy).toHaveBeenCalledWith(repo, {
      limit: 6,
      offset: 0,
      project: repo,
    });
  });
});
