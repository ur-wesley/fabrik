import { describe, expect, it } from 'bun:test';
import type {
  CanvasDecision,
  CanvasImproveItem,
  CanvasQueueJob,
  CanvasThought,
} from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import type { Issue } from '../../types/issue';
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

  it('includes completed builds awaiting verify, preserves issue priority order, and feeds open improve items', () => {
    const doneBuild: CanvasQueueJob = {
      id: 'job-build-done',
      board_id: 'cb-1',
      repo_path: '/repo',
      thought_id: 'ct-1',
      issue_id: 'f-1',
      title: 'Build Done',
      kind: 'build',
      lane: 'sequential',
      provider: 'opencode',
      model: 'gpt-5',
      status: 'done',
      position: 0,
      run_id: 'run-1',
      depends_on_job_id: '',
      step_index: 0,
      wave: 0,
      log_text: '',
      diff_text: '',
      error_text: '',
      tokens_in: 0,
      tokens_out: 0,
      started_at: '',
      finished_at: '',
      created_at: '',
      updated_at: '',
    };
    const runningBuild: CanvasQueueJob = {
      ...doneBuild,
      id: 'job-build-running',
      status: 'running',
    };
    const queuedVerify: CanvasQueueJob = {
      ...doneBuild,
      id: 'job-verify-queued',
      kind: 'verify',
      status: 'queued',
    };
    const issues: readonly Issue[] = [
      { id: 'f-low', title: 'Alpha low prio', status: 'open', priority: 3, kind: 'task' },
      { id: 'f-high', title: 'Zeta p0 urgent', status: 'open', priority: 0, kind: 'bug' },
    ];
    const improveItems: readonly CanvasImproveItem[] = [
      {
        id: 'ci-open',
        board_id: 'cb-1',
        repo_path: '/repo',
        category: 'security',
        title: 'Sanitize HTML attributes',
        rationale: 'Prevent style injection',
        file_path: 'src/markdown.ts',
        line_start: 14,
        line_end: 20,
        code_snippet: '',
        status: 'open',
        root_thought_id: null,
        issue_id: null,
        created_at: '',
        updated_at: '',
      },
      {
        id: 'ci-dismissed',
        board_id: 'cb-1',
        repo_path: '/repo',
        category: 'tests',
        title: 'Already dismissed',
        rationale: '',
        file_path: 'src/b.ts',
        line_start: 1,
        line_end: 1,
        code_snippet: '',
        status: 'dismissed',
        root_thought_id: null,
        issue_id: null,
        created_at: '',
        updated_at: '',
      },
    ];

    const rows = buildTriageEntries({
      outcomes: [],
      decisions: [],
      jobs: [runningBuild, queuedVerify, doneBuild],
      issues,
      readyIds: new Set(['f-low', 'f-high']),
      improveItems,
      drops: [],
      dismissedIssueIds: new Set<string>(),
      dismissedDecisionIds: new Set<string>(),
    });

    expect(rows.map((r) => r.id)).toEqual([
      'queue:job-build-done',
      'queue:job-verify-queued',
      'issue:f-high',
      'issue:f-low',
      'improve:ci-open',
    ]);
  });
});
