import { describe, expect, it } from 'bun:test';
import type { CanvasQueueJob } from '../../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import type { CanvasEdge, CanvasThought } from '../../../types/canvas';
import {
  collectPlanSubtreeIds,
  collectThreadSubtree,
  deriveThreadBuildState,
  latestRunId,
  NEXT_ACTION_TO_FLOW,
  resolveThreadRootId,
  threadJobs,
  type BuildNextActionId,
  type ThreadBuildInput,
} from './build-flow-model';
import { BUILD_FLOW_ACTION_NAMES } from './build-flow-actions';

interface ThoughtOpts {
  readonly kind?: string;
  readonly archivedAt?: string;
}

function makeThought(id: string, opts: ThoughtOpts = {}): CanvasThought {
  return {
    id,
    board_id: 'cb-1',
    branch_id: null,
    kind: opts.kind ?? 'task',
    title: id,
    body: '',
    issue_id: null,
    issue_repo: null,
    file_refs_json: '[]',
    meta_json: '{}',
    archived_at: opts.archivedAt ?? '',
    created_at: '2026-01-01T00:00:00Z',
    updated_at: '2026-01-01T00:00:00Z',
  };
}

function makeEdge(fromId: string, toId: string, kind = 'leads_to'): CanvasEdge {
  return {
    id: `${fromId}-${toId}`,
    board_id: 'cb-1',
    from_id: fromId,
    to_id: toId,
    kind,
    auto_linked: false,
    confidence: 1,
    created_at: '2026-01-01T00:00:00Z',
  };
}

interface JobOpts {
  readonly thoughtId?: string | null;
  readonly runId?: string;
  readonly status?: string;
  readonly kind?: string;
  readonly createdAt?: string;
}

function makeJob(id: string, opts: JobOpts = {}): CanvasQueueJob {
  const createdAt = opts.createdAt ?? '2026-01-01T00:00:00Z';
  return {
    id,
    board_id: 'cb-1',
    repo_path: '/repo',
    thought_id: opts.thoughtId === undefined ? 't1' : opts.thoughtId,
    issue_id: '',
    title: id,
    kind: opts.kind ?? 'build',
    lane: 'sequential',
    provider: 'opencode',
    model: 'claude',
    status: opts.status ?? 'done',
    position: 0,
    log_text: '',
    diff_text: '',
    tokens_in: 0,
    tokens_out: 0,
    error_text: '',
    started_at: createdAt,
    finished_at: '',
    created_at: createdAt,
    updated_at: createdAt,
    step_index: 0,
    wave: 0,
    run_id: opts.runId,
  };
}

/** Root `root` with two buildable children (`t1`, `t2`) and one note. */
function baseInput(overrides: Partial<ThreadBuildInput> = {}): ThreadBuildInput {
  return {
    rootId: 'root',
    thoughts: [
      makeThought('root', { kind: 'thread' }),
      makeThought('t1'),
      makeThought('t2', { kind: 'todo-draft' }),
      makeThought('note', { kind: 'note' }),
    ],
    edges: [makeEdge('root', 't1'), makeEdge('root', 't2'), makeEdge('root', 'note')],
    jobs: [],
    pendingPatchCount: 0,
    ...overrides,
  };
}

describe('resolveThreadRootId', () => {
  it('returns the first scope id', () => {
    expect(resolveThreadRootId('["ct-1","ct-2"]')).toBe('ct-1');
  });

  it('returns null for empty or invalid scope json', () => {
    expect(resolveThreadRootId('')).toBeNull();
    expect(resolveThreadRootId('not json')).toBeNull();
    expect(resolveThreadRootId(null)).toBeNull();
  });
});

describe('collectPlanSubtreeIds', () => {
  it('follows forward leads_to, blocks and branch_of chains', () => {
    const thoughts = [
      makeThought('root', { kind: 'feature' }),
      makeThought('a', { kind: 'spec' }),
      makeThought('b', { kind: 'note' }),
      makeThought('c', { kind: 'note' }),
    ];
    const edges = [
      makeEdge('root', 'a', 'leads_to'),
      makeEdge('a', 'b', 'blocks'),
      makeEdge('b', 'c', 'branch_of'),
    ];
    expect(collectPlanSubtreeIds(thoughts, edges, 'root')).toEqual(['root', 'a', 'b', 'c']);
  });

  it('includes a task that points up with implements', () => {
    const thoughts = [
      makeThought('feat', { kind: 'feature' }),
      makeThought('task1', { kind: 'task' }),
      makeThought('draft1', { kind: 'todo-draft' }),
    ];
    const edges = [
      makeEdge('task1', 'feat', 'implements'),
      makeEdge('draft1', 'feat', 'implements'),
    ];
    expect(collectPlanSubtreeIds(thoughts, edges, 'feat')).toEqual(['feat', 'task1', 'draft1']);
  });

  it('from a task root, excludes sibling tasks linked by implements to the same feature', () => {
    const thoughts = [
      makeThought('feat', { kind: 'feature' }),
      makeThought('t1', { kind: 'task' }),
      makeThought('t2', { kind: 'task' }),
      makeThought('t3', { kind: 'task' }),
      makeThought('n1', { kind: 'note' }),
    ];
    const edges = [
      makeEdge('t1', 'feat', 'implements'),
      makeEdge('t2', 'feat', 'implements'),
      makeEdge('t3', 'feat', 'implements'),
      makeEdge('t1', 'n1', 'leads_to'),
    ];
    expect(collectPlanSubtreeIds(thoughts, edges, 't1')).toEqual(['t1', 'n1']);
  });

  it('from the feature root, includes all sibling tasks', () => {
    const thoughts = [
      makeThought('feat', { kind: 'feature' }),
      makeThought('t1', { kind: 'task' }),
      makeThought('t2', { kind: 'task' }),
      makeThought('t3', { kind: 'task' }),
    ];
    const edges = [
      makeEdge('t1', 'feat', 'implements'),
      makeEdge('t2', 'feat', 'implements'),
      makeEdge('t3', 'feat', 'implements'),
    ];
    expect(collectPlanSubtreeIds(thoughts, edges, 'feat')).toEqual(['feat', 't1', 't2', 't3']);
  });

  it('does not follow a reverse implements from a non-task', () => {
    const thoughts = [
      makeThought('root', { kind: 'feature' }),
      makeThought('spec', { kind: 'spec' }),
    ];
    const edges = [makeEdge('spec', 'root', 'implements')];
    expect(collectPlanSubtreeIds(thoughts, edges, 'root')).toEqual(['root']);
  });

  it('does not follow forward relates, rollup or context edges', () => {
    const thoughts = [
      makeThought('feat', { kind: 'feature' }),
      makeThought('unrelated', { kind: 'task' }),
      makeThought('parent', { kind: 'thread' }),
      makeThought('ctx', { kind: 'context' }),
    ];
    const edges = [
      makeEdge('feat', 'unrelated', 'relates'),
      makeEdge('unrelated', 'parent', 'rollup'),
      makeEdge('feat', 'ctx', 'context'),
    ];
    expect(collectPlanSubtreeIds(thoughts, edges, 'feat')).toEqual(['feat']);
  });

  it('is cycle-safe and returns [] for a blank root', () => {
    const thoughts = [makeThought('a', { kind: 'feature' }), makeThought('b', { kind: 'task' })];
    const edges = [
      makeEdge('a', 'b', 'leads_to'),
      makeEdge('b', 'a', 'blocks'),
      makeEdge('b', 'a', 'implements'),
      makeEdge('a', 'b', 'implements'),
    ];
    expect(collectPlanSubtreeIds(thoughts, edges, 'a')).toEqual(['a', 'b']);
    expect(collectPlanSubtreeIds(thoughts, edges, '  ')).toEqual([]);
  });
});

describe('collectThreadSubtree', () => {
  it('includes a task linked up with implements and ignores relates links', () => {
    const thoughts = [
      makeThought('feat', { kind: 'feature' }),
      makeThought('task1', { kind: 'task' }),
      makeThought('other', { kind: 'task' }),
    ];
    const edges = [makeEdge('task1', 'feat', 'implements'), makeEdge('feat', 'other', 'relates')];
    expect(collectThreadSubtree('feat', thoughts, edges).map((t) => t.id)).toEqual([
      'feat',
      'task1',
    ]);
  });

  it('returns BFS order and drops archived descendants and missing ids', () => {
    const thoughts = [
      makeThought('r'),
      makeThought('a'),
      makeThought('b'),
      makeThought('c'),
      makeThought('arch', { archivedAt: '2026-01-02T00:00:00Z' }),
    ];
    const edges = [
      makeEdge('r', 'a'),
      makeEdge('r', 'b'),
      makeEdge('a', 'c'),
      makeEdge('r', 'arch'),
      makeEdge('r', 'ghost'),
    ];
    expect(collectThreadSubtree('r', thoughts, edges).map((t) => t.id)).toEqual([
      'r',
      'a',
      'b',
      'c',
    ]);
  });

  it('keeps the root even when it is archived', () => {
    const thoughts = [makeThought('r', { archivedAt: '2026-01-02T00:00:00Z' }), makeThought('a')];
    expect(collectThreadSubtree('r', thoughts, [makeEdge('r', 'a')]).map((t) => t.id)).toEqual([
      'r',
      'a',
    ]);
  });

  it('returns an empty list for a null or missing root', () => {
    const thoughts = [makeThought('a')];
    expect(collectThreadSubtree(null, thoughts, [])).toEqual([]);
    expect(collectThreadSubtree('missing', thoughts, [])).toEqual([]);
  });
});

describe('threadJobs', () => {
  it('includes sibling jobs that share a run id, once, in input order', () => {
    const jobs = [
      makeJob('j1', { thoughtId: 't1', runId: 'run-a' }),
      makeJob('j2', { thoughtId: 'other', runId: 'run-a' }),
      makeJob('j3', { thoughtId: 'other', runId: 'run-b' }),
      makeJob('j4', { thoughtId: 't1', runId: '' }),
      makeJob('j5', { thoughtId: 't1', runId: 'run-a' }),
    ];
    expect(threadJobs(jobs, new Set(['t1'])).map((j) => j.id)).toEqual(['j1', 'j2', 'j4', 'j5']);
  });
});

describe('latestRunId', () => {
  it('returns the run id of the job with the greatest created_at', () => {
    const jobs = [
      makeJob('a', { runId: 'r-old', createdAt: '2026-01-01T00:00:00Z' }),
      makeJob('b', { runId: 'r-new', createdAt: '2026-01-03T00:00:00Z' }),
      makeJob('c', { runId: '', createdAt: '2026-01-04T00:00:00Z' }),
      makeJob('d', { runId: 'r-mid', createdAt: '2026-01-02T00:00:00Z' }),
    ];
    expect(latestRunId(jobs)).toBe('r-new');
  });

  it('returns null when no job has a run id', () => {
    expect(
      latestRunId([makeJob('a', { runId: '' }), makeJob('b', { runId: undefined })]),
    ).toBeNull();
    expect(latestRunId([])).toBeNull();
  });
});

describe('deriveThreadBuildState', () => {
  it('counts buildable non-archived children and excludes the root', () => {
    const state = deriveThreadBuildState(
      baseInput({
        thoughts: [
          makeThought('root', { kind: 'thread' }),
          makeThought('t1'),
          makeThought('t2', { kind: 'todo-draft' }),
          makeThought('arch', { archivedAt: '2026-01-02T00:00:00Z' }),
          makeThought('note', { kind: 'note' }),
        ],
        edges: [
          makeEdge('root', 't1'),
          makeEdge('root', 't2'),
          makeEdge('root', 'arch'),
          makeEdge('root', 'note'),
        ],
      }),
    );
    expect(state.taskCount).toBe(2);
    expect(state.subtree.map((t) => t.id)).toEqual(['root', 't1', 't2', 'note']);
    expect(state.rootId).toBe('root');
  });

  it('rule 1: a pending patch wins over everything else', () => {
    const state = deriveThreadBuildState(baseInput({ rootId: null, pendingPatchCount: 2 }));
    expect(state.stage).toBe('approve');
    expect(state.next).toEqual({ id: 'accept_plan', label: 'Accept plan' });
  });

  it('rule 2: no root, or a root that is not found, is shape', () => {
    const noRoot = deriveThreadBuildState(baseInput({ rootId: null }));
    expect(noRoot.stage).toBe('shape');
    expect(noRoot.next).toEqual({ id: 'draft_plan', label: 'Draft plan' });
    const missing = deriveThreadBuildState(baseInput({ rootId: 'ghost' }));
    expect(missing.stage).toBe('shape');
    expect(missing.next).toEqual({ id: 'draft_plan', label: 'Draft plan' });
  });

  it('rule 3: an archived root is done, even with active jobs', () => {
    const state = deriveThreadBuildState(
      baseInput({
        thoughts: [
          makeThought('root', { kind: 'thread', archivedAt: '2026-01-02T00:00:00Z' }),
          makeThought('t1'),
        ],
        edges: [makeEdge('root', 't1')],
        jobs: [makeJob('j1', { status: 'running', runId: 'r1' })],
      }),
    );
    expect(state.stage).toBe('done');
    expect(state.next).toEqual({ id: 'none', label: '' });
  });

  it('rule 4: active jobs mean build with a watch action', () => {
    const state = deriveThreadBuildState(
      baseInput({ jobs: [makeJob('j1', { status: 'queued', runId: 'r1' })] }),
    );
    expect(state.stage).toBe('build');
    expect(state.activeCount).toBe(1);
    expect(state.next).toEqual({ id: 'open_tracker', label: 'Watch builds' });
  });

  it('rule 5: no buildable tasks and no jobs means plan', () => {
    const state = deriveThreadBuildState(
      baseInput({
        thoughts: [makeThought('root', { kind: 'thread' }), makeThought('note', { kind: 'note' })],
        edges: [makeEdge('root', 'note')],
      }),
    );
    expect(state.taskCount).toBe(0);
    expect(state.stage).toBe('plan');
    expect(state.next).toEqual({ id: 'split_tasks', label: 'Split into tasks' });
  });

  it('rule 6: buildable tasks without jobs means build', () => {
    const state = deriveThreadBuildState(baseInput());
    expect(state.stage).toBe('build');
    expect(state.next).toEqual({ id: 'build_subtree', label: 'Build it' });
  });

  it('rule 6: a standalone task root builds itself instead of splitting into tasks', () => {
    const state = deriveThreadBuildState(
      baseInput({
        rootId: 't1',
        thoughts: [makeThought('t1'), makeThought('note', { kind: 'note' })],
        edges: [makeEdge('t1', 'note')],
      }),
    );
    expect(state.taskCount).toBe(1);
    expect(state.stage).toBe('build');
    expect(state.next).toEqual({ id: 'build_subtree', label: 'Build it' });
  });

  it('rule 6: a todo-draft root also builds itself', () => {
    const state = deriveThreadBuildState(
      baseInput({
        rootId: 'd1',
        thoughts: [makeThought('d1', { kind: 'todo-draft' })],
        edges: [],
      }),
    );
    expect(state.taskCount).toBe(1);
    expect(state.next).toEqual({ id: 'build_subtree', label: 'Build it' });
  });

  it('rule 5: an archived task root stays done, not buildable', () => {
    const state = deriveThreadBuildState(
      baseInput({
        rootId: 't1',
        thoughts: [makeThought('t1', { archivedAt: '2026-01-02T00:00:00Z' })],
        edges: [],
      }),
    );
    expect(state.taskCount).toBe(0);
    expect(state.stage).toBe('done');
  });

  it('rule 7: failed or cancelled jobs in the latest run mean verify with retry', () => {
    const state = deriveThreadBuildState(
      baseInput({
        jobs: [
          makeJob('j1', { status: 'done', runId: 'r1', createdAt: '2026-01-01T00:00:00Z' }),
          makeJob('j2', { status: 'cancelled', runId: 'r2', createdAt: '2026-01-02T00:00:00Z' }),
        ],
      }),
    );
    expect(state.latestRunId).toBe('r2');
    expect(state.failedCount).toBe(1);
    expect(state.stage).toBe('verify');
    expect(state.next).toEqual({ id: 'retry_run', label: 'Retry failed' });
  });

  it('rule 8: a done verify job in the latest run means ship', () => {
    const state = deriveThreadBuildState(
      baseInput({
        jobs: [
          makeJob('j1', {
            status: 'done',
            runId: 'r1',
            kind: 'build',
            createdAt: '2026-01-01T00:00:00Z',
          }),
          makeJob('j2', {
            status: 'done',
            runId: 'r2',
            kind: 'verify',
            createdAt: '2026-01-02T00:00:00Z',
          }),
        ],
      }),
    );
    expect(state.stage).toBe('ship');
    expect(state.next).toEqual({ id: 'archive_tree', label: 'Ship & archive' });
  });

  it('rule 8: a done verify job with an empty run id still means ship', () => {
    const state = deriveThreadBuildState(
      baseInput({
        jobs: [
          makeJob('j1', {
            status: 'done',
            runId: 'r1',
            kind: 'build',
            createdAt: '2026-01-01T00:00:00Z',
          }),
          makeJob('j2', {
            status: 'done',
            runId: '',
            kind: 'verify',
            createdAt: '2026-01-02T00:00:00Z',
          }),
        ],
      }),
    );
    expect(state.stage).toBe('ship');
    expect(state.next).toEqual({ id: 'archive_tree', label: 'Ship & archive' });
  });

  it('rule 8: a verify older than the newest build does not mean ship', () => {
    const state = deriveThreadBuildState(
      baseInput({
        jobs: [
          makeJob('v1', {
            status: 'done',
            runId: '',
            kind: 'verify',
            createdAt: '2026-01-01T00:00:00Z',
          }),
          makeJob('b1', {
            status: 'done',
            runId: 'r2',
            kind: 'build',
            createdAt: '2026-01-02T00:00:00Z',
          }),
        ],
      }),
    );
    expect(state.stage).toBe('verify');
    expect(state.next).toEqual({ id: 'verify', label: 'Verify' });
  });

  it('rule 9: otherwise verify, ignoring failures from older runs', () => {
    const state = deriveThreadBuildState(
      baseInput({
        jobs: [
          makeJob('old', { status: 'failed', runId: 'r1', createdAt: '2026-01-01T00:00:00Z' }),
          makeJob('new', {
            status: 'done',
            runId: 'r2',
            kind: 'build',
            createdAt: '2026-01-02T00:00:00Z',
          }),
        ],
      }),
    );
    expect(state.failedCount).toBe(0);
    expect(state.stage).toBe('verify');
    expect(state.next).toEqual({ id: 'verify', label: 'Verify' });
  });
});

describe('NEXT_ACTION_TO_FLOW', () => {
  it('maps every concrete next action to a known flow action', () => {
    const ids: readonly Exclude<BuildNextActionId, 'none'>[] = [
      'draft_plan',
      'split_tasks',
      'accept_plan',
      'build_subtree',
      'open_tracker',
      'retry_run',
      'verify',
      'archive_tree',
    ];
    expect(Object.keys(NEXT_ACTION_TO_FLOW).toSorted()).toEqual([...ids].toSorted());
    for (const id of ids) {
      expect(BUILD_FLOW_ACTION_NAMES).toContain(NEXT_ACTION_TO_FLOW[id]);
    }
    expect(NEXT_ACTION_TO_FLOW.draft_plan).toBe('draft_plan');
    expect(NEXT_ACTION_TO_FLOW.archive_tree).toBe('archive_tree');
  });
});
