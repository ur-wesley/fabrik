import { describe, expect, spyOn, test } from 'bun:test';
import { okAsync } from '@ur-wesley/ts-prelude/result';
import { api } from '../../lib/api';
import {
  emptyWorkingBackwards,
  type CanvasDecideCommitOut,
  type CanvasDecision,
} from '../../types/canvas';
import { createDecisionGateMachine } from './decision-gate-machine';

describe('createDecisionGateMachine', () => {
  test('blocks double-commit and drops stale commit on thought switch', async () => {
    let commitCalls = 0;
    let resolveCommit!: (val: CanvasDecideCommitOut) => void;

    const fakeDecision: CanvasDecision = {
      thought_id: 't-1',
      reversibility: 'type2',
      info_confidence: 80,
      working_backwards_json: '{}',
      criteria_json: '[]',
      options_json: '[]',
      selected_branch_id: 'b-1',
      disagree_and_commit: '',
      decided_by: 'alice',
      decided_at: '2026-11-24T00:00:00Z',
    };

    const upsertSpy = spyOn(api, 'canvasDecideUpsert').mockImplementation((() =>
      okAsync(fakeDecision)) as typeof api.canvasDecideUpsert);
    const commitSpy = spyOn(api, 'canvasDecideCommit').mockImplementation((() => {
      commitCalls += 1;
      return new Promise((resolve) => {
        resolveCommit = (val) => {
          resolve(okAsync(val) as unknown as Awaited<ReturnType<typeof api.canvasDecideCommit>>);
        };
      }) as unknown as ReturnType<typeof api.canvasDecideCommit>;
    }) as typeof api.canvasDecideCommit);

    const committed: string[] = [];
    const machine = createDecisionGateMachine('t-1', 'board-1', {
      onClassified: () => undefined,
      onScored: () => undefined,
      onSaved: () => undefined,
      onCommitted: (out) => committed.push(out.decision.thought_id),
      onError: () => undefined,
    });

    try {
      const matrix = {
        reversibility: 'type2',
        confidence: 80,
        workingBackwards: emptyWorkingBackwards(),
        criteria: [],
        options: [
          {
            branch_id: 'b-1',
            label: 'Main',
            summary: '',
            pros: '',
            cons: '',
            scores: {},
          },
        ],
      };

      const first = machine.send({
        type: 'COMMIT',
        matrix,
        commit: { selectedBranchId: 'b-1', disagreeAndCommit: '', decidedBy: 'alice' },
      });
      const dup = machine.send({
        type: 'COMMIT',
        matrix,
        commit: { selectedBranchId: 'b-1', disagreeAndCommit: '', decidedBy: 'alice' },
      });
      await new Promise((r) => setTimeout(r, 0));

      expect(first.accepted).toBe(true);
      expect(dup.accepted).toBe(false);
      expect(commitCalls).toBe(1);
      expect(machine.status()).toBe('committing');

      // Switching thought mid-commit cancels & drops the stale callback
      machine.send({ type: 'SYNC_TARGET', thoughtId: 't-2', boardId: 'board-1' });
      resolveCommit({ decision: fakeDecision, totals: null, memory_id: 'm-1' });
      await new Promise((r) => setTimeout(r, 0));

      expect(committed).toEqual([]);
      expect(machine.status()).toBe('idle');
    } finally {
      upsertSpy.mockRestore();
      commitSpy.mockRestore();
      machine.dispose();
    }
  });
});
