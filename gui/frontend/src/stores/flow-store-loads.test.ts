import { describe, expect, spyOn, test } from 'bun:test';
import { okAsync } from '@ur-wesley/ts-prelude/result';
import { api } from '../lib/api';
import { createFlowLoadGuard } from './flow-store-loads';
import { loadTriggerStatus } from './flow-store-triggers';
import type { FlowTriggerStatus } from '../../bindings/github.com/ur-wesley/fabrik/cli/canvasapi/models';

const flushMicrotasks = (): Promise<void> => new Promise((resolve) => setTimeout(resolve, 0));

describe('flow load guard', () => {
  test('shares one in-flight promise per key, then re-runs once it settles', async () => {
    const guard = createFlowLoadGuard();
    let calls = 0;
    const task = async (): Promise<void> => {
      calls += 1;
      await flushMicrotasks();
    };

    await Promise.all([guard.run('repo-a', task), guard.run('repo-a', task)]);
    expect(calls).toBe(1);

    await guard.run('repo-a', task);
    expect(calls).toBe(2);
  });

  test('drops a stale commit when a newer key starts first', async () => {
    const guard = createFlowLoadGuard();
    const committed: string[] = [];
    const slow = guard.run('a', async (isStale) => {
      await new Promise((resolve) => setTimeout(resolve, 20));
      if (!isStale()) committed.push('a');
    });
    const fast = guard.run('b', async (isStale) => {
      if (!isStale()) committed.push('b');
    });

    await Promise.all([slow, fast]);
    expect(committed).toEqual(['b']);
  });
});

describe('loadTriggerStatus dedup', () => {
  const status: FlowTriggerStatus = {
    running: false,
    host: '127.0.0.1',
    port: 0,
    armed_count: 0,
    armed_triggers: null,
    git_hooks: { repo_path: '/tmp/repo-dedup', hooks_dir: '', hooks: null, all_synced: false },
  };

  test('two concurrent loads for one repo hit the RPC once', async () => {
    let calls = 0;
    const spy = spyOn(api, 'canvasFlowTriggerStatus').mockImplementation(() => {
      calls += 1;
      return okAsync(status);
    });
    try {
      await Promise.all([
        loadTriggerStatus('/tmp/repo-dedup', true),
        loadTriggerStatus('/tmp/repo-dedup', true),
      ]);
      expect(calls).toBe(1);
    } finally {
      spy.mockRestore();
    }
  });
});
