import { describe, expect, test } from 'bun:test';
import type { CanvasQueueJob } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import type { TeamAgent, TeamSquad, TeamSquadActivity } from '../../lib/api/team-api';
import type {
  CanvasACPSession,
  CanvasEdge,
  CanvasThought,
  DelegatedTask,
} from '../../types/canvas';
import {
  buildBoardSwarmOverview,
  buildThoughtSwarmSummaries,
  swarmStatus,
  thoughtSwarmLabel,
  type BoardSwarmOverview,
  type ThoughtSwarmSummary,
} from './graph-swarm-links';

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

function makeEdge(id: string, from_id: string, to_id: string): CanvasEdge {
  return {
    id,
    board_id: 'b-1',
    from_id,
    to_id,
    kind: 'leads_to',
    auto_linked: false,
    confidence: 1,
    created_at: '2026-11-22T20:00:00Z',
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
    model: 'mock-default',
    status: 'done',
    position: 0,
    log_text: '',
    diff_text: '',
    tokens_in: 0,
    tokens_out: 0,
    error_text: '',
    started_at: '',
    finished_at: '',
    created_at: '2026-11-22T20:00:00Z',
    updated_at: '2026-11-22T20:00:00Z',
    step_index: 0,
    wave: 0,
    ...overrides,
  };
}

function makeSession(
  overrides: Partial<CanvasACPSession> & { readonly id: string },
): CanvasACPSession {
  return {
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

function makeDelegate(overrides: Partial<DelegatedTask> & { readonly id: string }): DelegatedTask {
  return {
    parent_session_id: 'cas-parent',
    parent_turn_id: '',
    child_session_id: '',
    board_id: 'b-1',
    agent: 'builder',
    provider: 'opencode',
    model: 'mock-default',
    isolation: 'shared',
    worktree_path: '',
    worktree_branch: '',
    status: 'running',
    summary: '',
    error_text: '',
    delivered_generation: 0,
    created_at: '2026-11-22T20:00:00Z',
    updated_at: '2026-11-22T20:00:00Z',
    ...overrides,
  };
}

function makeAgent(
  overrides: Partial<TeamAgent> & {
    readonly id: string;
    readonly slug: string;
    readonly name: string;
  },
): TeamAgent {
  return {
    avatar: '',
    description: '',
    instructions: '',
    conversation_starters: [],
    role: 'teammate',
    builtin_template: '',
    provider: 'opencode',
    model: '',
    thinking_level: 'auto',
    access_mode: 'full',
    max_concurrent_runs: 1,
    archived_at: '',
    created_at: '2026-11-22T20:00:00Z',
    updated_at: '2026-11-22T20:00:00Z',
    ...overrides,
  };
}

function makeSquad(
  overrides: Partial<TeamSquad> & {
    readonly id: string;
    readonly slug: string;
    readonly name: string;
  },
): TeamSquad {
  return {
    description: '',
    leader_id: '',
    instructions: '',
    handoff_mode: 'leader',
    archived_at: '',
    created_at: '2026-11-22T20:00:00Z',
    updated_at: '2026-11-22T20:00:00Z',
    ...overrides,
  };
}

function makeActivity(
  overrides: Partial<TeamSquadActivity> & { readonly id: string },
): TeamSquadActivity {
  return {
    squad_id: 'csq-1',
    issue_id: '',
    repo_path: '/repo',
    run_id: '',
    verdict: 'action',
    reason: '',
    from_member_id: '',
    to_member_id: '',
    round: 1,
    created_at: '2026-11-22T20:00:00Z',
    ...overrides,
  };
}

function requireSummary(
  map: ReadonlyMap<string, ThoughtSwarmSummary>,
  thoughtId: string,
): ThoughtSwarmSummary {
  const summary = map.get(thoughtId);
  if (summary === undefined) {
    throw new Error(`missing swarm summary for ${thoughtId}`);
  }
  return summary;
}

function requireRun(overview: BoardSwarmOverview, runId: string) {
  const run = overview.runs.find((candidate) => candidate.id === runId);
  if (run === undefined) {
    throw new Error(`missing swarm run ${runId}`);
  }
  return run;
}

describe('swarmStatus', () => {
  test('maps in_progress to running and interrupted to failed', () => {
    expect(swarmStatus('in_progress')).toBe('running');
    expect(swarmStatus('running')).toBe('running');
    expect(swarmStatus('queued')).toBe('queued');
    expect(swarmStatus('interrupted')).toBe('failed');
    expect(swarmStatus('failed')).toBe('failed');
    expect(swarmStatus('done')).toBe('done');
    expect(swarmStatus('unknown-value')).toBe('queued');
  });
});

describe('buildThoughtSwarmSummaries', () => {
  test('attributes direct jobs with agent_profile_id, squad_id and is_leader_run', () => {
    const thought = makeThought({ id: 'th-1', issue_id: 'iss-1' });
    const agents: readonly TeamAgent[] = [
      makeAgent({ id: 'cag-lead', slug: 'lead', name: 'Lead', role: 'lead' }),
      makeAgent({ id: 'cag-builder', slug: 'builder', name: 'Builder' }),
    ];
    const squads: readonly TeamSquad[] = [
      makeSquad({
        id: 'csq-1',
        slug: 'delivery',
        name: 'Delivery Squad',
        leader_id: 'cag-lead',
      }),
    ];
    const jobs: readonly CanvasQueueJob[] = [
      makeJob({
        id: 'j-lead',
        thought_id: 'th-1',
        squad_id: 'csq-1',
        agent_profile_id: 'cag-lead',
        is_leader_run: true,
        run_id: 'run-1',
        status: 'running',
        title: 'Lead plan',
        updated_at: '2026-11-22T20:05:00Z',
      }),
      makeJob({
        id: 'j-builder',
        issue_id: 'iss-1',
        squad_id: 'csq-1',
        agent_profile_id: 'cag-builder',
        run_id: 'run-1',
        status: 'queued',
        title: 'Build feature',
        updated_at: '2026-11-22T20:04:00Z',
      }),
    ];

    const summaries = buildThoughtSwarmSummaries([thought], [], jobs, {
      teamAgents: agents,
      teamSquads: squads,
    });
    const summary = requireSummary(summaries, 'th-1');

    expect(summary.squadId).toBe('csq-1');
    expect(summary.squadSlug).toBe('delivery');
    expect(summary.squadName).toBe('Delivery Squad');
    expect(summary.leadName).toBe('Lead');
    expect(summary.activeCount).toBe(1);
    expect(summary.queuedCount).toBe(1);
    expect(summary.failedCount).toBe(0);
    expect(summary.doneCount).toBe(0);
    expect(summary.activeJobs.map((job) => job.id)).toEqual(['j-lead', 'j-builder']);
    expect(summary.members).toHaveLength(2);

    const lead = summary.members.find((member) => member.jobId === 'j-lead');
    expect(lead?.slug).toBe('lead');
    expect(lead?.name).toBe('Lead');
    expect(lead?.role).toBe('lead');
    expect(lead?.status).toBe('running');
    expect(lead?.source).toBe('job');

    const builder = summary.members.find((member) => member.jobId === 'j-builder');
    expect(builder?.slug).toBe('builder');
    expect(builder?.name).toBe('Builder');
    expect(builder?.role).toBe('teammate');
    expect(builder?.status).toBe('queued');
  });

  test('links delegated tasks through session.scope_json and propagates across subtrees', () => {
    const root = makeThought({ id: 'th-root', kind: 'spec' });
    const child = makeThought({ id: 'th-child', kind: 'task' });
    const unrelated = makeThought({ id: 'th-other', kind: 'task' });
    const edges: readonly CanvasEdge[] = [makeEdge('e-1', 'th-root', 'th-child')];
    const sessions: readonly CanvasACPSession[] = [
      makeSession({
        id: 'cas-parent',
        scope_json: JSON.stringify({ thought_ids: ['th-child'] }),
      }),
      makeSession({
        id: 'cas-other',
        scope_json: JSON.stringify({ thought_ids: ['th-other'] }),
      }),
    ];
    const task = makeDelegate({
      id: 'cdt-1',
      parent_session_id: 'cas-parent',
      child_session_id: 'cas-child',
      agent: 'builder',
      status: 'running',
      summary: 'Implement the child task',
      worktree_branch: 'fabrik/chat-child',
    });
    const agents: readonly TeamAgent[] = [
      makeAgent({ id: 'cag-builder', slug: 'builder', name: 'Builder' }),
    ];
    const thoughtsBefore = JSON.stringify([root, child, unrelated]);

    const summaries = buildThoughtSwarmSummaries([root, child, unrelated], edges, [], {
      sessions,
      delegates: [task],
      teamAgents: agents,
    });

    const childSummary = requireSummary(summaries, 'th-child');
    expect(childSummary.delegates.map((item) => item.id)).toEqual(['cdt-1']);
    expect(childSummary.activeCount).toBe(1);
    const member = childSummary.members[0];
    expect(member?.source).toBe('delegate');
    expect(member?.taskId).toBe('cdt-1');
    expect(member?.sessionId).toBe('cas-child');
    expect(member?.worktreeBranch).toBe('fabrik/chat-child');
    expect(member?.summary).toBe('Implement the child task');
    expect(member?.slug).toBe('builder');
    expect(member?.name).toBe('Builder');

    const rootSummary = requireSummary(summaries, 'th-root');
    expect(rootSummary.delegates.map((item) => item.id)).toEqual(['cdt-1']);
    expect(rootSummary.members[0]?.source).toBe('delegate');

    expect(summaries.has('th-other')).toBe(false);
    expect(JSON.stringify([root, child, unrelated])).toBe(thoughtsBefore);
  });

  test('matches TeamSquadActivity by issue, run and squad and keeps the latest row', () => {
    const thought = makeThought({ id: 'th-activity', issue_id: 'iss-1' });
    const agents: readonly TeamAgent[] = [
      makeAgent({ id: 'cag-builder', slug: 'builder', name: 'Builder' }),
      makeAgent({ id: 'cag-tester', slug: 'tester', name: 'Tester' }),
      makeAgent({ id: 'cag-lead', slug: 'lead', name: 'Lead', role: 'lead' }),
    ];
    const squads: readonly TeamSquad[] = [
      makeSquad({
        id: 'csq-1',
        slug: 'delivery',
        name: 'Delivery Squad',
        leader_id: 'cag-lead',
      }),
    ];
    const jobs: readonly CanvasQueueJob[] = [
      makeJob({
        id: 'j-1',
        thought_id: 'th-activity',
        squad_id: 'csq-1',
        agent_profile_id: 'cag-builder',
        run_id: 'run-1',
        status: 'running',
      }),
    ];
    const activity: readonly TeamSquadActivity[] = [
      makeActivity({
        id: 'act-old',
        squad_id: 'csq-1',
        issue_id: 'iss-1',
        run_id: 'run-1',
        verdict: 'handoff',
        reason: 'handoff to tester',
        from_member_id: 'cag-builder',
        to_member_id: 'cag-tester',
        round: 1,
        created_at: '2026-11-22T20:01:00Z',
      }),
      makeActivity({
        id: 'act-new',
        squad_id: 'csq-1',
        issue_id: 'iss-1',
        run_id: 'run-1',
        verdict: 'action',
        reason: 'tests pass',
        from_member_id: 'cag-tester',
        to_member_id: 'cag-lead',
        round: 2,
        created_at: '2026-11-22T20:02:00Z',
      }),
      makeActivity({
        id: 'act-other',
        squad_id: 'csq-1',
        issue_id: 'iss-other',
        run_id: 'run-other',
        verdict: 'failed',
        reason: 'other issue',
        created_at: '2026-11-22T20:03:00Z',
      }),
    ];

    const summaries = buildThoughtSwarmSummaries([thought], [], jobs, {
      teamAgents: agents,
      teamSquads: squads,
      squadActivity: activity,
    });
    const summary = requireSummary(summaries, 'th-activity');
    expect(summary.latestActivity?.id).toBe('act-new');
    expect(summary.latestActivity?.reason).toBe('tests pass');
    expect(summary.squadId).toBe('csq-1');
    expect(summary.leadName).toBe('Lead');
    expect(summary.failedCount).toBe(0);

    const squadMembers = summary.members.filter((member) => member.source === 'squad');
    expect(squadMembers.map((member) => member.slug)).toEqual(['lead', 'tester']);
  });

  test('uses issue_id alone to attach squad activity without jobs', () => {
    const thought = makeThought({ id: 'th-issue', issue_id: 'iss-9' });
    const squads: readonly TeamSquad[] = [
      makeSquad({ id: 'csq-9', slug: 'ops', name: 'Ops Squad', leader_id: 'cag-lead' }),
    ];
    const activity: readonly TeamSquadActivity[] = [
      makeActivity({
        id: 'act-9',
        squad_id: 'csq-9',
        issue_id: 'iss-9',
        verdict: 'failed',
        reason: 'blocked',
      }),
    ];
    const summaries = buildThoughtSwarmSummaries([thought], [], [], {
      teamAgents: [makeAgent({ id: 'cag-lead', slug: 'lead', name: 'Lead' })],
      teamSquads: squads,
      squadActivity: activity,
    });
    const summary = requireSummary(summaries, 'th-issue');
    expect(summary.squadId).toBe('csq-9');
    expect(summary.squadSlug).toBe('ops');
    expect(summary.latestActivity?.verdict).toBe('failed');
    expect(summary.failedCount).toBe(1);
    expect(summary.members[0]?.source).toBe('squad');
  });

  test('thoughtSwarmLabel summarizes status counts in priority order', () => {
    const base: ThoughtSwarmSummary = {
      thoughtId: 'th-1',
      members: [],
      activeCount: 2,
      queuedCount: 1,
      failedCount: 1,
      doneCount: 3,
      delegates: [],
      activeJobs: [],
    };
    expect(thoughtSwarmLabel(base)).toBe('2 active · 1 queued · 1 failed · 3 done');
    expect(
      thoughtSwarmLabel({
        ...base,
        activeCount: 0,
        queuedCount: 0,
        failedCount: 0,
        doneCount: 3,
      }),
    ).toBe('3 done');
    expect(thoughtSwarmLabel(undefined)).toBe('');
  });
});

describe('buildBoardSwarmOverview', () => {
  test('groups jobs, delegates and activity into runs and computes overview counts', () => {
    const thoughts: readonly CanvasThought[] = [
      makeThought({ id: 'th-run', issue_id: 'iss-1' }),
      makeThought({ id: 'th-session', issue_id: 'iss-session' }),
      makeThought({ id: 'th-other', issue_id: 'iss-other' }),
    ];
    const agents: readonly TeamAgent[] = [
      makeAgent({ id: 'cag-builder', slug: 'builder', name: 'Builder' }),
    ];
    const squads: readonly TeamSquad[] = [
      makeSquad({ id: 'csq-1', slug: 'delivery', name: 'Delivery Squad' }),
      makeSquad({ id: 'csq-2', slug: 'ops', name: 'Ops Squad' }),
    ];
    const sessions: readonly CanvasACPSession[] = [
      makeSession({
        id: 'cas-parent',
        scope_json: JSON.stringify({ thought_ids: ['th-session'] }),
      }),
    ];
    const jobs: readonly CanvasQueueJob[] = [
      makeJob({
        id: 'j-run',
        run_id: 'run-1',
        squad_id: 'csq-1',
        thought_id: 'th-run',
        agent_profile_id: 'cag-builder',
        status: 'running',
        updated_at: '2026-11-22T20:05:00Z',
      }),
      makeJob({
        id: 'j-queued',
        run_id: 'run-1',
        squad_id: 'csq-1',
        thought_id: 'th-run',
        agent_profile_id: 'cag-builder',
        status: 'queued',
        updated_at: '2026-11-22T20:04:00Z',
      }),
      makeJob({
        id: 'j-failed',
        run_id: 'run-2',
        squad_id: 'csq-2',
        issue_id: 'iss-session',
        agent_profile_id: 'cag-builder',
        status: 'failed',
        updated_at: '2026-11-22T20:03:00Z',
      }),
      makeJob({
        id: 'j-done',
        run_id: 'run-3',
        squad_id: 'csq-1',
        thought_id: 'th-other',
        status: 'done',
        updated_at: '2026-11-22T20:02:00Z',
      }),
    ];
    const delegates: readonly DelegatedTask[] = [
      makeDelegate({
        id: 'cdt-run',
        parent_session_id: 'cas-parent',
        child_session_id: 'cas-child',
        status: 'running',
        updated_at: '2026-11-22T20:06:00Z',
      }),
      makeDelegate({
        id: 'cdt-failed',
        parent_session_id: 'cas-parent',
        status: 'failed',
        updated_at: '2026-11-22T20:01:00Z',
      }),
    ];
    const activity: readonly TeamSquadActivity[] = [
      makeActivity({
        id: 'act-run',
        squad_id: 'csq-1',
        issue_id: 'iss-1',
        run_id: 'run-1',
        verdict: 'action',
        reason: 'working',
        to_member_id: 'cag-builder',
      }),
      makeActivity({
        id: 'act-failed',
        squad_id: 'csq-2',
        issue_id: 'iss-session',
        run_id: '',
        verdict: 'failed',
        reason: 'boom',
        to_member_id: 'cag-builder',
      }),
    ];

    const overview = buildBoardSwarmOverview(thoughts, jobs, {
      sessions,
      delegates,
      teamAgents: agents,
      teamSquads: squads,
      squadActivity: activity,
    });

    expect(overview.activeWorkersCount).toBe(2);
    expect(overview.queuedCount).toBe(1);
    expect(overview.failedCount).toBe(2);
    expect(overview.activeSquadsCount).toBe(1);
    expect(overview.delegates.map((task) => task.id)).toEqual(['cdt-run', 'cdt-failed']);

    const run1 = requireRun(overview, 'run:run-1');
    expect(run1.runId).toBe('run-1');
    expect(run1.thoughtId).toBe('th-run');
    expect(run1.squadId).toBe('csq-1');
    expect(run1.squadSlug).toBe('delivery');
    expect(run1.jobs.map((job) => job.id)).toEqual(['j-run', 'j-queued']);
    expect(run1.activity.map((row) => row.id)).toEqual(['act-run']);
    expect(run1.activeCount).toBe(1);
    expect(run1.queuedCount).toBe(1);

    const run2 = requireRun(overview, 'run:run-2');
    expect(run2.thoughtId).toBe('th-session');
    expect(run2.squadId).toBe('csq-2');
    expect(run2.activity.map((row) => row.id)).toEqual(['act-failed']);
    expect(run2.failedCount).toBe(1);

    const sessionRun = requireRun(overview, 'session:cas-parent');
    expect(sessionRun.parentSessionId).toBe('cas-parent');
    expect(sessionRun.thoughtId).toBe('th-session');
    expect(sessionRun.delegates.map((task) => task.id)).toEqual(['cdt-run', 'cdt-failed']);
    expect(sessionRun.activeCount).toBe(1);
    expect(sessionRun.failedCount).toBe(1);

    const run3 = requireRun(overview, 'run:run-3');
    expect(run3.thoughtId).toBe('th-other');
    expect(run3.doneCount).toBe(1);
  });

  test('groups jobs without a run_id by squad_id and attaches activity to that run', () => {
    const thought = makeThought({ id: 'th-squad', issue_id: 'iss-squad' });
    const jobs: readonly CanvasQueueJob[] = [
      makeJob({
        id: 'j-1',
        squad_id: 'csq-7',
        issue_id: 'iss-squad',
        status: 'running',
      }),
    ];
    const activity: readonly TeamSquadActivity[] = [
      makeActivity({
        id: 'act-7',
        squad_id: 'csq-7',
        issue_id: 'iss-squad',
        verdict: 'handoff',
        reason: 'handoff',
      }),
    ];
    const overview = buildBoardSwarmOverview([thought], jobs, {
      teamSquads: [makeSquad({ id: 'csq-7', slug: 'squad-7', name: 'Squad 7' })],
      squadActivity: activity,
    });
    const run = requireRun(overview, 'squad:csq-7');
    expect(run.thoughtId).toBe('th-squad');
    expect(run.squadName).toBe('Squad 7');
    expect(run.activity.map((row) => row.id)).toEqual(['act-7']);
    expect(overview.activeSquadsCount).toBe(1);
    expect(overview.activeWorkersCount).toBe(1);
  });
});
