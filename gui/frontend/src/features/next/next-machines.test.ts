import { describe, expect, spyOn, test } from 'bun:test';
import { errAsync, okAsync } from '@ur-wesley/ts-prelude/result';
import type {
  CanvasDropItem,
  CanvasOutcome,
} from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import { api } from '../../lib/api';
import {
  createNextIssueDetailMachine,
  restoreDropWithRollback,
  restoreOutcomeWithRollback,
} from './next-machines';

describe('next-machines', () => {
  test('createNextIssueDetailMachine drops stale out-of-order detail responses', async () => {
    let resolveFirst!: (val: { id: string; title: string }) => void;
    let resolveSecond!: (val: { id: string; title: string }) => void;
    let callIdx = 0;

    const spy = spyOn(api, 'showIssue').mockImplementation((() => {
      callIdx += 1;
      const current = callIdx;
      return new Promise((resolve) => {
        const deliver = (val: { id: string; title: string }) => {
          resolve(okAsync(val) as unknown as Awaited<ReturnType<typeof api.showIssue>>);
        };
        if (current === 1) {
          resolveFirst = deliver;
        } else {
          resolveSecond = deliver;
        }
      }) as unknown as ReturnType<typeof api.showIssue>;
    }) as typeof api.showIssue);

    const machine = createNextIssueDetailMachine();
    try {
      machine.send({ type: 'LOAD', input: { repo: '/repo', issueId: 'f-1' } });
      machine.send({ type: 'LOAD', input: { repo: '/repo', issueId: 'f-2' } });

      resolveSecond({ id: 'f-2', title: 'Second issue' });
      await new Promise((r) => setTimeout(r, 0));
      expect(machine.context().data?.id).toBe('f-2');

      resolveFirst({ id: 'f-1', title: 'Stale first issue' });
      await new Promise((r) => setTimeout(r, 0));
      expect(machine.context().data?.id).toBe('f-2');
    } finally {
      spy.mockRestore();
      machine.dispose();
    }
  });

  test('restoreOutcomeWithRollback swaps in real DB ID on success and rolls back on failure', async () => {
    const oldOutcome: CanvasOutcome = {
      id: 'out-old',
      board_id: 'b-1',
      thought_id: 't-1',
      session_id: '',
      summary: 'Ship it',
      status: 'pending',
      target_thought_id: '',
      mem_obs_id: '',
      created_at: '',
      updated_at: '',
    };
    const newOutcome: CanvasOutcome = { ...oldOutcome, id: 'out-db-new' };

    let outcomes: readonly CanvasOutcome[] = [];
    const createSpy = spyOn(api, 'canvasCreateOutcome')
      .mockImplementationOnce((() => okAsync(newOutcome)) as typeof api.canvasCreateOutcome)
      .mockImplementationOnce((() =>
        errAsync(new Error('db write failed'))) as typeof api.canvasCreateOutcome);

    const errors: string[] = [];
    try {
      const ok = await restoreOutcomeWithRollback({
        ctx: { boardId: 'b-1', projectId: 'p-1' },
        snapshot: oldOutcome,
        getList: () => outcomes,
        setList: (next) => {
          outcomes = next;
        },
        onError: (msg) => errors.push(msg),
      });
      expect(ok).toBe(true);
      expect(outcomes.map((o) => o.id)).toEqual(['out-db-new']);

      const fail = await restoreOutcomeWithRollback({
        ctx: { boardId: 'b-1', projectId: 'p-1' },
        snapshot: { ...oldOutcome, id: 'out-2' },
        getList: () => outcomes,
        setList: (next) => {
          outcomes = next;
        },
        onError: (msg) => errors.push(msg),
      });
      expect(fail).toBe(false);
      expect(outcomes.map((o) => o.id)).toEqual(['out-db-new']);
      expect(errors).toEqual(['db write failed']);
    } finally {
      createSpy.mockRestore();
    }
  });

  test('restoreDropWithRollback swaps in real DB ID on success and rolls back on failure', async () => {
    const oldDrop: CanvasDropItem = {
      id: 'drop-old',
      project_id: 'p-1',
      board_id: 'b-1',
      body: 'idea',
      kind: 'note',
      source: 'gui',
      tags_json: '[]',
      status: 'unsorted',
      target_thought_id: '',
      created_at: '',
      updated_at: '',
    };
    const newDrop: CanvasDropItem = { ...oldDrop, id: 'drop-db-new' };

    let drops: readonly CanvasDropItem[] = [];
    const createSpy = spyOn(api, 'canvasCreateDropItem')
      .mockImplementationOnce((() => okAsync(newDrop)) as typeof api.canvasCreateDropItem)
      .mockImplementationOnce((() =>
        errAsync(new Error('drop restore failed'))) as typeof api.canvasCreateDropItem);

    const errors: string[] = [];
    try {
      const ok = await restoreDropWithRollback({
        snapshot: oldDrop,
        getList: () => drops,
        setList: (next) => {
          drops = next;
        },
        onError: (msg) => errors.push(msg),
      });
      expect(ok).toBe(true);
      expect(drops.map((d) => d.id)).toEqual(['drop-db-new']);

      const fail = await restoreDropWithRollback({
        snapshot: { ...oldDrop, id: 'drop-2' },
        getList: () => drops,
        setList: (next) => {
          drops = next;
        },
        onError: (msg) => errors.push(msg),
      });
      expect(fail).toBe(false);
      expect(drops.map((d) => d.id)).toEqual(['drop-db-new']);
      expect(errors).toEqual(['drop restore failed']);
    } finally {
      createSpy.mockRestore();
    }
  });
});
