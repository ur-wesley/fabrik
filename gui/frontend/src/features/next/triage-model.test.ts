import { describe, expect, it } from 'bun:test';
import type {
  CanvasDecision,
  CanvasThought,
} from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import { buildTriageEntries } from './triage-model';

function makeThought(id: string, title: string, archivedAt = ''): CanvasThought {
  return {
    id,
    board_id: 'cb-1',
    branch_id: 'cbr-1',
    kind: 'decision',
    title,
    body: '',
    issue_id: null,
    issue_repo: null,
    file_refs_json: '[]',
    meta_json: '{}',
    archived_at: archivedAt,
    created_at: '',
    updated_at: '',
  };
}

function makeDecision(thoughtId: string, selectedBranchId: string | null): CanvasDecision {
  return {
    thought_id: thoughtId,
    reversibility: 'type1',
    info_confidence: 80,
    working_backwards_json: '{}',
    criteria_json: '[]',
    options_json: '[]',
    selected_branch_id: selectedBranchId,
    disagree_and_commit: '',
    decided_by: '',
    decided_at: null,
  };
}

describe('buildTriageEntries decisions', () => {
  it('includes uncommitted active decisions and skips committed, archived, or dismissed ones', () => {
    const rows = buildTriageEntries({
      outcomes: [],
      decisions: [
        { thought: makeThought('ct-open', 'Pick auth strategy'), decision: null },
        {
          thought: makeThought('ct-draft', 'Pick DB engine'),
          decision: makeDecision('ct-draft', null),
        },
        {
          thought: makeThought('ct-committed', 'Already decided'),
          decision: makeDecision('ct-committed', 'cbr-1'),
        },
        { thought: makeThought('ct-archived', 'Archived', '2026-11-24T00:00:00Z'), decision: null },
        { thought: makeThought('ct-dismissed', 'Dismissed'), decision: null },
      ],
      jobs: [],
      issues: [],
      readyIds: new Set<string>(),
      drops: [],
      dismissedIssueIds: new Set<string>(),
      dismissedDecisionIds: new Set<string>(['ct-dismissed']),
    });

    expect(rows.map((r) => r.id)).toEqual(['decision:ct-open', 'decision:ct-draft']);
    expect(rows[1]?.detail).toContain('type1');
  });
});
