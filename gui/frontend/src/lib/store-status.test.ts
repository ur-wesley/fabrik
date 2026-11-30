import { describe, expect, spyOn, test } from 'bun:test';
import { createRoot, createSignal } from 'solid-js';
import { errAsync, okAsync } from '@ur-wesley/ts-prelude/result';
import { api } from './api';
import { createStoreStatus } from './store-status';
import type { Issue } from '../types/issue';

function makeIssue(id: string, status: string): Issue {
  return {
    id,
    title: id,
    status,
    priority: 2,
    kind: 'task',
  };
}

describe('createStoreStatus', () => {
  test('retains stale cached count on failure and drops stale repo responses', async () => {
    let resolveSlow!: (val: readonly Issue[]) => void;
    let callNum = 0;

    const spy = spyOn(api, 'listIssues').mockImplementation(((repo: string) => {
      callNum += 1;
      if (repo === '/repo-a' && callNum === 1) {
        return okAsync([makeIssue('f-1', 'open'), makeIssue('f-2', 'closed')]);
      }
      if (repo === '/repo-a') {
        return errAsync(new Error('backend offline'));
      }
      if (repo === '/repo-slow') {
        return new Promise((resolve) => {
          resolveSlow = (val) => {
            resolve(okAsync(val) as unknown as Awaited<ReturnType<typeof api.listIssues>>);
          };
        }) as unknown as ReturnType<typeof api.listIssues>;
      }
      return okAsync([makeIssue('f-3', 'open'), makeIssue('f-4', 'in_progress')]);
    }) as typeof api.listIssues);

    let status!: ReturnType<typeof createStoreStatus>;
    let setRepo!: (r: string | null) => void;
    const stop = createRoot((dispose) => {
      const [repo, updateRepo] = createSignal<string | null>('/repo-a');
      setRepo = updateRepo;
      status = createStoreStatus(repo);
      return dispose;
    });

    try {
      await new Promise((r) => setTimeout(r, 10));
      expect(status.issueCount()).toBe(1);
      expect(status.stale()).toBe(false);

      // Failure retains last cached count and marks stale
      await status.refresh('/repo-a');
      expect(status.issueCount()).toBe(1);
      expect(status.stale()).toBe(true);

      // Slow repo switch gets superseded by fast repo switch
      setRepo('/repo-slow');
      await new Promise((r) => setTimeout(r, 0));
      setRepo('/repo-fast');
      await new Promise((r) => setTimeout(r, 10));
      expect(status.issueCount()).toBe(2);

      resolveSlow([makeIssue('f-9', 'open')]);
      await new Promise((r) => setTimeout(r, 0));
      expect(status.issueCount()).toBe(2);
    } finally {
      stop();
      spy.mockRestore();
    }
  });
});
