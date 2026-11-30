import { describe, expect, it } from 'bun:test';
import { DEFAULT_DECIDE_CRITERIA, type CanvasBranch } from '../../types/canvas';
import { buildDecisionOptions, weightedOptionTotal } from './decision-gate-helpers';

describe('decision-gate-helpers', () => {
  it('computes weighted average over criteria', () => {
    const criteria = [
      { name: 'Simplicity', weight: 2 },
      { name: 'Speed', weight: 1 },
    ];
    const total = weightedOptionTotal(criteria, { Simplicity: 5, Speed: 2 });
    expect(total).toBeCloseTo(4, 5);
  });

  it('builds active branch options preserving stored scores and ignoring archived branches', () => {
    const branches: CanvasBranch[] = [
      {
        id: 'cbr-1',
        board_id: 'cb-1',
        name: 'main',
        status: 'active',
        parent_branch_id: null,
        commit_rationale: '',
        created_at: '',
        updated_at: '',
      },
      {
        id: 'cbr-2',
        board_id: 'cb-1',
        name: 'old',
        status: 'archived',
        parent_branch_id: null,
        commit_rationale: '',
        created_at: '',
        updated_at: '',
      },
    ];
    const stored = JSON.stringify([
      {
        branch_id: 'cbr-1',
        label: 'Mainline',
        scores: { 'Simplicity / KISS': 4 },
      },
    ]);
    const opts = buildDecisionOptions(branches, stored, DEFAULT_DECIDE_CRITERIA);
    expect(opts).toHaveLength(1);
    expect(opts[0]?.label).toBe('Mainline');
    expect(opts[0]?.scores['Simplicity / KISS']).toBe(4);
    expect(opts[0]?.scores['Blast Radius & Coupling']).toBe(3);
  });
});
