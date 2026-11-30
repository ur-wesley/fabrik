import { describe, expect, it } from 'bun:test';
import type { CanvasQueueJob } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import type { CanvasEdge, CanvasThought } from '../../types/canvas';
import type { ThoughtBuildSummary } from './graph-build-links';
import { computeDoneCandidates } from './done-candidates';

function makeThought(id: string, overrides: Partial<CanvasThought> = {}): CanvasThought {
  return {
    id,
    board_id: 'cb-1',
    branch_id: null,
    kind: 'task',
    title: id,
    body: '',
    meta_json: '{}',
    file_refs_json: '[]',
    issue_id: null,
    issue_repo: null,
    archived_at: '',
    created_at: '2026-11-25T10:00:00Z',
    updated_at: '2026-11-25T10:00:00Z',
    ...overrides,
  };
}

function makeEdge(fromId: string, toId: string, kind = 'leads_to'): CanvasEdge {
  return {
    id: `ce-${fromId}-${toId}`,
    board_id: 'cb-1',
    from_id: fromId,
    to_id: toId,
    kind,
    confidence: 1,
    auto_linked: false,
    created_at: '2026-11-25T10:00:00Z',
  };
}

function makeJob(id: string, status: string, kind = 'build'): CanvasQueueJob {
  return {
    id,
    board_id: 'cb-1',
    repo_path: '/repo',
    thought_id: '',
    issue_id: '',
    title: id,
    kind,
    lane: 'sequential',
    provider: 'opencode',
    model: 'model',
    status,
    position: 0,
    run_id: '',
    depends_on_job_id: '',
    step_index: 0,
    wave: 0,
    log_text: '',
    error_text: '',
    diff_text: '',
    created_at: '2026-11-25T10:00:00Z',
    updated_at: '2026-11-25T10:00:00Z',
    started_at: '',
    finished_at: status === 'done' ? '2026-11-25T10:05:00Z' : '',
    tokens_in: 0,
    tokens_out: 0,
  };
}

function makeSummary(overrides: Partial<ThoughtBuildSummary> = {}): ThoughtBuildSummary {
  return {
    latestJob: null,
    jobs: [],
    totalJobs: 0,
    queuedCount: 0,
    runningCount: 0,
    doneCount: 0,
    failedCount: 0,
    totalTokens: 0,
    issueStatus: '',
    issueTitle: '',
    ...overrides,
  };
}

describe('computeDoneCandidates', () => {
  it('detects linked done and cancelled issues', () => {
    const t1 = makeThought('ct-1', { issue_id: 'f-1' });
    const t2 = makeThought('ct-2', { issue_id: 'f-2' });
    const t3 = makeThought('ct-3', { issue_id: 'f-3' });
    const summaries = new Map<string, ThoughtBuildSummary>([
      ['ct-1', makeSummary({ issueStatus: 'done' })],
      ['ct-2', makeSummary({ issueStatus: 'cancelled' })],
      ['ct-3', makeSummary({ issueStatus: 'open' })],
    ]);

    const res = computeDoneCandidates([t1, t2, t3], [], summaries);
    expect(res.byId.get('ct-1')?.reason).toBe('issue_done');
    expect(res.byId.get('ct-1')?.label).toBe('Issue done');
    expect(res.byId.get('ct-2')?.reason).toBe('issue_done');
    expect(res.byId.get('ct-2')?.label).toBe('Issue cancelled');
    expect(res.byId.has('ct-3')).toBe(false);
  });

  it('detects parent subtree completion bottom-up and collapses topLevel', () => {
    const root = makeThought('ct-root', { kind: 'feature', title: 'Auth Feature' });
    const c1 = makeThought('ct-c1', { issue_id: 'f-1' });
    const c2 = makeThought('ct-c2', { archived_at: '2026-11-25T11:00:00Z' });
    const edges = [makeEdge('ct-root', 'ct-c1'), makeEdge('ct-root', 'ct-c2')];
    const summaries = new Map<string, ThoughtBuildSummary>([
      ['ct-c1', makeSummary({ issueStatus: 'done' })],
    ]);

    const res = computeDoneCandidates([root, c1, c2], edges, summaries);
    expect(res.byId.has('ct-c1')).toBe(true);
    expect(res.byId.has('ct-c2')).toBe(false);
    expect(res.byId.get('ct-root')?.reason).toBe('subtree_done');
    expect(res.byId.get('ct-root')?.label).toBe('2/2 subtasks done');
    expect(res.byId.get('ct-root')?.subtreeCount).toBe(1);

    expect(res.topLevel.map((c) => c.thoughtId)).toEqual(['ct-root']);
  });

  it('keeps parent active when any child is still open or running', () => {
    const root = makeThought('ct-root', { kind: 'feature' });
    const c1 = makeThought('ct-c1', { issue_id: 'f-1' });
    const c2 = makeThought('ct-c2', { issue_id: 'f-2' });
    const edges = [makeEdge('ct-root', 'ct-c1'), makeEdge('ct-root', 'ct-c2')];
    const summaries = new Map<string, ThoughtBuildSummary>([
      ['ct-c1', makeSummary({ issueStatus: 'done' })],
      ['ct-c2', makeSummary({ issueStatus: 'active', runningCount: 1 })],
    ]);

    const res = computeDoneCandidates([root, c1, c2], edges, summaries);
    expect(res.byId.has('ct-root')).toBe(false);
    expect(res.topLevel.map((c) => c.thoughtId)).toEqual(['ct-c1']);
  });

  it('detects build/verify done and suppresses when running or failed jobs exist', () => {
    const passed = makeThought('ct-pass');
    const failing = makeThought('ct-fail');
    const passJob = makeJob('jq-1', 'done', 'verify');
    const failJob = makeJob('jq-2', 'failed', 'build');
    const summaries = new Map<string, ThoughtBuildSummary>([
      ['ct-pass', makeSummary({ latestJob: passJob, jobs: [passJob], doneCount: 1 })],
      ['ct-fail', makeSummary({ latestJob: failJob, jobs: [failJob], failedCount: 1 })],
    ]);

    const res = computeDoneCandidates([passed, failing], [], summaries);
    expect(res.byId.get('ct-pass')?.reason).toBe('build_done');
    expect(res.byId.get('ct-pass')?.label).toBe('Verify passed');
    expect(res.byId.has('ct-fail')).toBe(false);
  });

  it('snoozes dismissed nodes until fingerprint changes', () => {
    const t1 = makeThought('ct-1', { issue_id: 'f-1', updated_at: '2026-11-25T10:00:00Z' });
    const summaries = new Map<string, ThoughtBuildSummary>([
      ['ct-1', makeSummary({ issueStatus: 'done' })],
    ]);

    const first = computeDoneCandidates([t1], [], summaries);
    const fp = first.byId.get('ct-1')?.fingerprint ?? '';
    expect(fp).not.toBe('');

    const snoozed = computeDoneCandidates([t1], [], summaries, { 'ct-1': fp });
    expect(snoozed.byId.has('ct-1')).toBe(false);

    const t1Updated = makeThought('ct-1', { issue_id: 'f-1', updated_at: '2026-11-25T12:00:00Z' });
    const resurfaced = computeDoneCandidates([t1Updated], [], summaries, { 'ct-1': fp });
    expect(resurfaced.byId.has('ct-1')).toBe(true);
  });
});
