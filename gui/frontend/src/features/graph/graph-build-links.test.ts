import { describe, expect, test } from 'bun:test';
import type { CanvasQueueJob } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import type { CanvasACPSession, CanvasEdge, CanvasThought } from '../../types/canvas';
import type { SessionDiffStat } from '../../types/canvas';
import type { Issue } from '../../types/issue';
import type { ChatActivityState } from '../../stores/chat-activity';
import {
  buildEdgeActivityMap,
  buildNodeActivityMap,
  buildSubtreeProgressMap,
  buildThoughtSummaries,
  buildThoughtThreadSummaries,
  classifyEdgeActivity,
  threadDisplayLabel,
  threadDisplayState,
} from './graph-build-links';

function makeThought(overrides: Partial<CanvasThought> & { readonly id: string }): CanvasThought {
  return {
    board_id: 'b-1',
    branch_id: null,
    kind: 'task',
    title: 'Node',
    body: '',
    issue_id: null,
    issue_repo: null,
    file_refs_json: '[]',
    meta_json: '{}',
    created_at: '2026-11-22T20:00:00Z',
    updated_at: '2026-11-22T20:00:00Z',
    ...overrides,
  };
}

function makeJob(overrides: Partial<CanvasQueueJob> & { readonly id: string }): CanvasQueueJob {
  return {
    board_id: 'b-1',
    repo_path: '/repo',
    thought_id: '',
    issue_id: '',
    title: 'Build job',
    kind: 'build',
    lane: 'sequential',
    provider: 'opencode',
    model: 'anthropic/claude-sonnet-4-5',
    status: 'done',
    position: 0,
    log_text: '',
    diff_text: '',
    tokens_in: 120,
    tokens_out: 80,
    error_text: '',
    started_at: '',
    finished_at: '',
    created_at: '2026-11-22T20:00:00Z',
    updated_at: '2026-11-22T20:05:00Z',
    step_index: 0,
    wave: 0,
    ...overrides,
  };
}

function makeEdge(
  id: string,
  from_id: string,
  to_id: string,
  opts?: { readonly kind?: CanvasEdge['kind']; readonly auto_linked?: boolean },
): CanvasEdge {
  return {
    id,
    board_id: 'b-1',
    from_id,
    to_id,
    kind: opts?.kind ?? 'leads_to',
    auto_linked: opts?.auto_linked ?? false,
    confidence: 1,
    created_at: '2026-11-22T20:00:00Z',
  };
}

describe('graph-build-links', () => {
  test('aggregates direct build jobs, child build edges, live tokens, and issue statuses', () => {
    const parent = makeThought({
      id: 'th-spec',
      kind: 'spec',
      title: 'Auth Spec',
      issue_id: 'f-1',
    });
    const buildNode = makeThought({
      id: 'th-build',
      kind: 'build',
      title: 'Build: Auth Spec',
      issue_id: 'f-1',
    });
    const edges: readonly CanvasEdge[] = [
      {
        id: 'e-1',
        board_id: 'b-1',
        from_id: 'th-spec',
        to_id: 'th-build',
        kind: 'leads_to',
        auto_linked: false,
        confidence: 1,
        created_at: '2026-11-22T20:00:00Z',
      },
    ];
    const jobs: readonly CanvasQueueJob[] = [
      makeJob({ id: 'j-done', thought_id: 'th-build', issue_id: 'f-1', status: 'done' }),
      makeJob({
        id: 'j-run',
        thought_id: 'th-build',
        issue_id: 'f-1',
        kind: 'verify',
        status: 'running',
        tokens_in: 50,
        tokens_out: 10,
      }),
    ];
    const issues = new Map<string, Issue>([
      [
        'f-1',
        {
          id: 'f-1',
          title: 'Auth issue',
          body: '',
          acceptance: '',
          status: 'active',
          priority: 1,
          kind: 'task',
          assignee: 'fabrik',
          updated_at: '2026-11-22T20:00:00Z',
        },
      ],
    ]);

    const summaries = buildThoughtSummaries([parent, buildNode], edges, jobs, {
      issuesById: issues,
      liveTokens: { 'j-run': { in: 400, out: 150 } },
    });

    const buildSum = summaries.get('th-build');
    expect(buildSum?.latestJob?.id).toBe('j-run');
    expect(buildSum?.totalJobs).toBe(2);
    expect(buildSum?.runningCount).toBe(1);
    expect(buildSum?.doneCount).toBe(1);
    expect(buildSum?.totalTokens).toBe(200 + 550);
    expect(buildSum?.issueStatus).toBe('active');

    const parentSum = summaries.get('th-spec');
    expect(parentSum?.latestJob?.id).toBe('j-run');
    expect(parentSum?.totalJobs).toBe(2);

    const parentJobOnly = makeJob({
      id: 'j-parent',
      thought_id: 'th-spec',
      issue_id: '',
      status: 'queued',
    });
    const twoWay = buildThoughtSummaries([parent, buildNode], edges, [parentJobOnly], {
      issuesById: issues,
    });
    expect(twoWay.get('th-build')?.latestJob?.id).toBe('j-parent');
  });

  test('classifies direct node activity and directional edge states without lighting idle siblings', () => {
    const feat = makeThought({ id: 'th-feat', kind: 'feature', title: 'Checkout' });
    const t1 = makeThought({ id: 'th-t1', kind: 'task', title: 'API' });
    const t2 = makeThought({ id: 'th-t2', kind: 'task', title: 'UI' });
    const t3 = makeThought({ id: 'th-t3', kind: 'task', title: 'Idle Docs' });
    const disc = makeThought({ id: 'th-disc', kind: 'discuss', title: 'Design' });

    const featToT1 = makeEdge('e-f-t1', 'th-feat', 'th-t1', { kind: 'implements' });
    const t1BlocksT2 = makeEdge('e-t1-t2', 'th-t1', 'th-t2', { kind: 'blocks' });
    const edges: readonly CanvasEdge[] = [
      featToT1,
      makeEdge('e-f-t2', 'th-feat', 'th-t2', { kind: 'implements' }),
      makeEdge('e-f-t3', 'th-feat', 'th-t3', { kind: 'implements' }),
      t1BlocksT2,
      makeEdge('e-disc-feat', 'th-disc', 'th-feat', { kind: 'rollup' }),
      makeEdge('e-soft', 'th-feat', 'th-t1', { kind: 'relates' }),
      makeEdge('e-auto', 'th-feat', 'th-t1', { kind: 'leads_to', auto_linked: true }),
    ];

    const jobs: readonly CanvasQueueJob[] = [
      makeJob({ id: 'j-1', thought_id: 'th-t1', status: 'running' }),
      makeJob({ id: 'j-2', thought_id: 'th-t2', status: 'queued' }),
    ];

    const thoughts = [feat, t1, t2, t3, disc];
    const nodeActivity = buildNodeActivityMap(thoughts, edges, jobs, {
      chatStreamingIds: new Set(['th-disc']),
      livePhases: { 'j-1': 'tool' },
    });

    expect(nodeActivity.get('th-t1')).toEqual({
      running: true,
      queued: false,
      failed: false,
      chatStreaming: false,
      livePhase: 'tool',
    });
    expect(nodeActivity.get('th-t2')?.queued).toBe(true);
    expect(nodeActivity.get('th-feat')?.running).toBe(false);
    expect(nodeActivity.get('th-disc')?.chatStreaming).toBe(true);

    const byId = new Map(thoughts.map((t) => [t.id, t] as const));
    const edgeStates = buildEdgeActivityMap(edges, nodeActivity, byId);
    expect(edgeStates.get('e-f-t1')).toBe('running');
    expect(edgeStates.get('e-t1-t2')).toBe('running');
    expect(edgeStates.get('e-f-t2')).toBe('queued');
    expect(edgeStates.get('e-disc-feat')).toBe('chat');
    expect(edgeStates.has('e-f-t3')).toBe(false);
    expect(edgeStates.has('e-soft')).toBe(false);
    expect(edgeStates.has('e-auto')).toBe(false);

    // When t1 fails, blocks edge and parent->t1 transition to failed.
    const failedNodeMap = buildNodeActivityMap(thoughts, edges, [
      makeJob({ id: 'j-1', thought_id: 'th-t1', status: 'failed' }),
    ]);
    expect(classifyEdgeActivity(featToT1, failedNodeMap, byId)).toBe('failed');
    expect(classifyEdgeActivity(t1BlocksT2, failedNodeMap, byId)).toBe('failed');

    const progressMap = buildSubtreeProgressMap(
      thoughts,
      edges,
      buildThoughtSummaries(
        thoughts,
        edges,
        [
          makeJob({ id: 'j-1', thought_id: 'th-t1', status: 'done' }),
          makeJob({ id: 'j-2', thought_id: 'th-t2', status: 'running' }),
        ],
        { issuesById: new Map() },
      ),
    );
    expect(progressMap.get('th-feat')).toEqual({
      total: 3,
      done: 1,
      running: 1,
      queued: 0,
      failed: 0,
    });
  });
});

function makeSession(overrides: Partial<CanvasACPSession> = {}): CanvasACPSession {
  return {
    id: 'cas-1',
    board_id: 'b-1',
    provider: 'opencode',
    model: 'mock-default',
    scope_json: '{}',
    provider_session_id: '',
    tools_config_json: '{}',
    last_message_at: '2026-11-22T20:00:00Z',
    created_at: '2026-11-22T20:00:00Z',
    tokens_in: 0,
    tokens_out: 0,
    reasoning_tokens: 0,
    cache_read_tokens: 0,
    cache_write_tokens: 0,
    cost_usd: 0,
    last_context_tokens: 0,
    last_input_tokens: 0,
    last_output_tokens: 0,
    last_reasoning_tokens: 0,
    last_cache_read_tokens: 0,
    last_cache_write_tokens: 0,
    message_count: 0,
    auto_continue_count: 0,
    queue_paused: false,
    replay_pending: false,
    auto_continue: true,
    ...overrides,
  };
}

function makeDiff(
  overrides: Partial<SessionDiffStat> & { readonly session_id: string },
): SessionDiffStat {
  return { files_changed: 1, additions: 10, deletions: 2, dirty: true, ...overrides };
}

describe('buildThoughtThreadSummaries', () => {
  test('links build/verify threads by scope, ignores chats and archived sessions', () => {
    const parent = makeThought({ id: 'th-spec', kind: 'spec' });
    const thoughts = [parent];
    const edges: readonly CanvasEdge[] = [];
    const sessions: readonly CanvasACPSession[] = [
      makeSession({
        id: 'cas-build',
        thread_kind: 'build',
        build_status: 'running',
        scope_json: JSON.stringify({ thought_ids: ['th-spec'] }),
        title: 'Build auth',
        worktree_branch: 'fabrik/build-auth-abc',
      }),
      makeSession({
        id: 'cas-chat',
        thread_kind: 'chat',
        scope_json: JSON.stringify({ thought_ids: ['th-spec'] }),
      }),
      makeSession({
        id: 'cas-archived',
        thread_kind: 'build',
        archived_at: '2026-11-22T21:00:00Z',
        scope_json: JSON.stringify({ thought_ids: ['th-spec'] }),
      }),
    ];
    const summaries = buildThoughtThreadSummaries(thoughts, edges, sessions, {
      chatActivity: { sessions: {} },
      diffStats: [makeDiff({ session_id: 'cas-build' })],
    });
    expect(summaries.size).toBe(1);
    const summary = summaries.get('th-spec');
    expect(summary?.sessionId).toBe('cas-build');
    expect(summary?.threadKind).toBe('build');
    expect(summary?.worktreeBranch).toBe('fabrik/build-auth-abc');
    expect(summary?.diff?.additions).toBe(10);
    expect(
      threadDisplayState(
        summary ?? {
          sessionId: '',
          threadKind: 'build',
          buildStatus: 'running',
          activity: 'idle',
          title: '',
          worktreeBranch: '',
          diff: null,
        },
      ),
    ).toBe('building');
  });

  test('a thread scoped to a child links the parent via its subtree', () => {
    const parent = makeThought({ id: 'th-parent', kind: 'feature' });
    const child = makeThought({ id: 'th-child', kind: 'task' });
    const edges: readonly CanvasEdge[] = [
      {
        id: 'e-1',
        board_id: 'b-1',
        from_id: 'th-parent',
        to_id: 'th-child',
        kind: 'leads_to',
        auto_linked: false,
        confidence: 1,
        created_at: '2026-11-22T20:00:00Z',
      },
    ];
    const sessions: readonly CanvasACPSession[] = [
      makeSession({
        id: 'cas-child-build',
        thread_kind: 'build',
        build_status: 'review',
        scope_json: JSON.stringify({ thought_ids: ['th-child'] }),
      }),
    ];
    const summaries = buildThoughtThreadSummaries([parent, child], edges, sessions, {
      chatActivity: { sessions: {} },
      diffStats: [],
    });
    expect(summaries.get('th-child')?.sessionId).toBe('cas-child-build');
    expect(summaries.get('th-parent')?.sessionId).toBe('cas-child-build');
  });

  test('live activity wins over stored build_status', () => {
    const thought = makeThought({ id: 'th-1', kind: 'task' });
    const sessions: readonly CanvasACPSession[] = [
      makeSession({
        id: 'cas-needs',
        thread_kind: 'verify',
        build_status: 'running',
        scope_json: JSON.stringify({ thought_ids: ['th-1'] }),
      }),
      makeSession({
        id: 'cas-failed',
        thread_kind: 'build',
        build_status: 'failed',
        scope_json: JSON.stringify({ thought_ids: ['th-1'] }),
        created_at: '2026-11-22T21:00:00Z',
        last_message_at: '2026-11-22T21:00:00Z',
      }),
    ];
    const activity: ChatActivityState = {
      sessions: { 'cas-needs': { working: false, pendingPromptIds: ['q-1'], error: null } },
    };
    const summaries = buildThoughtThreadSummaries([thought], [], sessions, {
      chatActivity: activity,
      diffStats: [],
    });
    const summary = summaries.get('th-1');
    expect(summary?.sessionId).toBe('cas-needs');
    expect(
      threadDisplayState(
        summary ?? {
          sessionId: '',
          threadKind: 'verify',
          buildStatus: '',
          activity: 'input',
          title: '',
          worktreeBranch: '',
          diff: null,
        },
      ),
    ).toBe('needs-input');
    expect(threadDisplayLabel('needs-input', 'verify')).toBe('Needs input');
    expect(threadDisplayLabel('building', 'verify')).toBe('Verifying…');
    expect(threadDisplayLabel('verified', 'build')).toBe('Verified');
    expect(threadDisplayLabel('shipped', 'build')).toBe('Shipped');
    expect(threadDisplayLabel('failed', 'build')).toBe('Failed');
  });
});
