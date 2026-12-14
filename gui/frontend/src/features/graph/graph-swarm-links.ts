/* oxlint-disable eslint/max-lines -- Swarm projection owns thought summaries, run grouping and board overview in one pure module. */
/**
 * Pure swarm projection helpers. They aggregate board-level queue jobs,
 * delegated tasks and squad activity onto Canvas thoughts without mutating or
 * creating `canvas_thoughts` rows.
 */

import type { CanvasQueueJob } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import type { TeamAgent, TeamSquad, TeamSquadActivity } from '../../lib/api/team-api';
import type {
  CanvasACPSession,
  CanvasEdge,
  CanvasThought,
  DelegatedTask,
} from '../../types/canvas';
import { compareJobsNewestFirst } from './graph-build-links';
import { scopeIncludes } from './graph-view-helpers';

export type ThoughtSwarmMemberStatus = 'running' | 'queued' | 'done' | 'failed';
export type ThoughtSwarmMemberSource = 'job' | 'delegate' | 'squad';

export interface ThoughtSwarmMember {
  readonly id: string;
  readonly slug: string;
  readonly name: string;
  readonly role: string;
  readonly status: ThoughtSwarmMemberStatus;
  readonly source: ThoughtSwarmMemberSource;
  readonly jobId?: string;
  readonly sessionId?: string;
  readonly taskId?: string;
  readonly worktreeBranch?: string;
  readonly summary?: string;
}

export interface ThoughtSwarmSummary {
  readonly thoughtId: string;
  readonly squadId?: string;
  readonly squadSlug?: string;
  readonly squadName?: string;
  readonly leadName?: string;
  readonly members: readonly ThoughtSwarmMember[];
  readonly activeCount: number;
  readonly queuedCount: number;
  readonly failedCount: number;
  readonly doneCount: number;
  readonly delegates: readonly DelegatedTask[];
  readonly activeJobs: readonly CanvasQueueJob[];
  readonly latestActivity?: TeamSquadActivity;
}

export interface BoardSwarmRun {
  readonly id: string;
  readonly runId: string;
  readonly squadId?: string;
  readonly squadSlug?: string;
  readonly squadName?: string;
  readonly thoughtId?: string;
  readonly parentSessionId?: string;
  readonly jobs: readonly CanvasQueueJob[];
  readonly delegates: readonly DelegatedTask[];
  readonly activity: readonly TeamSquadActivity[];
  readonly members: readonly ThoughtSwarmMember[];
  readonly activeCount: number;
  readonly queuedCount: number;
  readonly failedCount: number;
  readonly doneCount: number;
  readonly updatedAt: string;
}

export interface BoardSwarmOverview {
  readonly activeWorkersCount: number;
  readonly queuedCount: number;
  readonly failedCount: number;
  readonly activeSquadsCount: number;
  readonly runs: readonly BoardSwarmRun[];
  readonly delegates: readonly DelegatedTask[];
}

export interface ThoughtSwarmContext {
  readonly sessions?: readonly CanvasACPSession[];
  readonly delegates?: readonly DelegatedTask[];
  readonly teamAgents?: readonly TeamAgent[];
  readonly teamSquads?: readonly TeamSquad[];
  readonly squadActivity?: readonly TeamSquadActivity[];
}

export interface SwarmTarget {
  readonly ref: string;
  readonly label: string;
  readonly kind: 'squad' | 'agent';
}

/** Flattens active squads and agents into runnable `squad:<slug>` / `agent:<slug>` targets. */
export function buildSwarmTargets(
  squads: readonly TeamSquad[],
  agents: readonly TeamAgent[],
): readonly SwarmTarget[] {
  const targets: SwarmTarget[] = [];
  const seen = new Set<string>();
  const add = (target: SwarmTarget): void => {
    if (seen.has(target.ref)) {
      return;
    }
    seen.add(target.ref);
    targets.push(target);
  };
  for (const squad of squads) {
    if (trim(squad.archived_at) !== '') {
      continue;
    }
    const slug = trim(squad.slug);
    if (slug === '') {
      continue;
    }
    add({
      ref: `squad:${slug}`,
      label: trim(squad.name) || slug,
      kind: 'squad',
    });
  }
  for (const agent of agents) {
    if (trim(agent.archived_at) !== '') {
      continue;
    }
    const slug = trim(agent.slug);
    if (slug === '') {
      continue;
    }
    add({
      ref: `agent:${slug}`,
      label: trim(agent.name) || slug,
      kind: 'agent',
    });
  }
  return targets;
}

interface SquadFields {
  readonly squadId?: string;
  readonly squadSlug?: string;
  readonly squadName?: string;
  readonly leadName?: string;
}

interface MutableRun {
  readonly id: string;
  runId: string;
  squadId: string;
  parentSessionId: string;
  readonly jobs: CanvasQueueJob[];
  readonly delegates: DelegatedTask[];
  readonly activity: TeamSquadActivity[];
}

function trim(value: string | null | undefined): string {
  return (value ?? '').trim();
}

/** Normalizes scheduler/delegate status strings into the four swarm member states. */
export function swarmStatus(status: string): ThoughtSwarmMemberStatus {
  const normalized = trim(status).toLowerCase();
  if (
    normalized === 'running' ||
    normalized === 'working' ||
    normalized === 'active' ||
    normalized === 'in_progress'
  ) {
    return 'running';
  }
  if (normalized === 'queued' || normalized === 'pending' || normalized === 'waiting') {
    return 'queued';
  }
  if (
    normalized === 'done' ||
    normalized === 'completed' ||
    normalized === 'success' ||
    normalized === 'succeeded'
  ) {
    return 'done';
  }
  if (
    normalized === 'failed' ||
    normalized === 'error' ||
    normalized === 'cancelled' ||
    normalized === 'canceled' ||
    normalized === 'interrupted'
  ) {
    return 'failed';
  }
  return 'queued';
}

function activityStatus(verdict: string): ThoughtSwarmMemberStatus {
  const normalized = trim(verdict).toLowerCase();
  if (normalized === 'failed') {
    return 'failed';
  }
  if (normalized === 'escalated' || normalized === 'handoff') {
    return 'queued';
  }
  return 'done';
}

function indexAgents(agents: readonly TeamAgent[]): ReadonlyMap<string, TeamAgent> {
  const map = new Map<string, TeamAgent>();
  for (const agent of agents) {
    const id = trim(agent.id);
    if (id !== '') {
      map.set(id, agent);
    }
    const slug = trim(agent.slug);
    if (slug !== '') {
      map.set(slug, agent);
    }
  }
  return map;
}

function indexSquads(squads: readonly TeamSquad[]): ReadonlyMap<string, TeamSquad> {
  const map = new Map<string, TeamSquad>();
  for (const squad of squads) {
    const id = trim(squad.id);
    if (id !== '') {
      map.set(id, squad);
    }
    const slug = trim(squad.slug);
    if (slug !== '') {
      map.set(slug, squad);
    }
  }
  return map;
}

function squadFields(
  squadKey: string,
  squadsByKey: ReadonlyMap<string, TeamSquad>,
  agentsByKey: ReadonlyMap<string, TeamAgent>,
): SquadFields {
  const key = trim(squadKey);
  if (key === '') {
    return {};
  }
  const squad = squadsByKey.get(key);
  if (squad === undefined) {
    return { squadId: key };
  }
  const leaderKey = trim(squad.leader_id);
  const leader = leaderKey !== '' ? agentsByKey.get(leaderKey) : undefined;
  const leadName = trim(leader?.name) || leaderKey;
  return {
    squadId: trim(squad.id) || key,
    squadSlug: trim(squad.slug) || undefined,
    squadName: trim(squad.name) || undefined,
    leadName: leadName !== '' ? leadName : undefined,
  };
}

function jobMember(job: CanvasQueueJob, agent: TeamAgent | undefined): ThoughtSwarmMember {
  const agentSlug = trim(agent?.slug);
  const profileId = trim(job.agent_profile_id);
  const jobAgent = trim(job.agent);
  const slug = agentSlug || jobAgent || profileId || 'worker';
  const name = trim(agent?.name) || jobAgent || profileId || trim(job.title) || job.id;
  const explicitRole = trim(agent?.role);
  let role = explicitRole || jobAgent || 'worker';
  if (job.is_leader_run === true) {
    role = 'lead';
  }
  const sessionId = trim(job.session_id) || trim(job.origin_session_id);
  const summary = trim(job.title) || trim(job.error_text);
  return {
    id: job.id,
    slug,
    name,
    role,
    status: swarmStatus(job.status),
    source: 'job',
    jobId: job.id,
    ...(sessionId !== '' ? { sessionId } : {}),
    ...(summary !== '' ? { summary } : {}),
  };
}

function delegateMember(task: DelegatedTask, agent: TeamAgent | undefined): ThoughtSwarmMember {
  const agentSlug = trim(agent?.slug);
  const taskAgent = trim(task.agent);
  const slug = agentSlug || taskAgent || 'delegate';
  const name = trim(agent?.name) || taskAgent || task.id;
  const role = trim(agent?.role) || taskAgent || 'delegate';
  const sessionId = trim(task.child_session_id) || trim(task.parent_session_id);
  const worktreeBranch = trim(task.worktree_branch);
  const summary = trim(task.summary) || trim(task.error_text);
  return {
    id: task.id,
    slug,
    name,
    role,
    status: swarmStatus(task.status),
    source: 'delegate',
    taskId: task.id,
    ...(sessionId !== '' ? { sessionId } : {}),
    ...(worktreeBranch !== '' ? { worktreeBranch } : {}),
    ...(summary !== '' ? { summary } : {}),
  };
}

function squadActivityMember(
  activity: TeamSquadActivity,
  agent: TeamAgent | undefined,
): ThoughtSwarmMember | null {
  const rawId = trim(activity.to_member_id) || trim(activity.from_member_id);
  if (rawId === '') {
    return null;
  }
  const slug = trim(agent?.slug) || rawId;
  const name = trim(agent?.name) || rawId;
  const role = trim(agent?.role) || 'squad';
  const summary = trim(activity.reason) || trim(activity.verdict);
  return {
    id: trim(agent?.id) || rawId,
    slug,
    name,
    role,
    status: activityStatus(activity.verdict),
    source: 'squad',
    ...(summary !== '' ? { summary } : {}),
  };
}

function sortDelegates(tasks: readonly DelegatedTask[]): readonly DelegatedTask[] {
  return tasks.toSorted((a, b) => {
    const diff = trim(b.updated_at).localeCompare(trim(a.updated_at));
    return diff !== 0 ? diff : a.id.localeCompare(b.id);
  });
}

function sortActivity(activity: readonly TeamSquadActivity[]): readonly TeamSquadActivity[] {
  return activity.toSorted((a, b) => {
    const diff = trim(a.created_at).localeCompare(trim(b.created_at));
    return diff !== 0 ? diff : a.id.localeCompare(b.id);
  });
}

function countMembers(members: readonly ThoughtSwarmMember[]): {
  readonly activeCount: number;
  readonly queuedCount: number;
  readonly failedCount: number;
  readonly doneCount: number;
} {
  let activeCount = 0;
  let queuedCount = 0;
  let failedCount = 0;
  let doneCount = 0;
  for (const member of members) {
    if (member.status === 'running') {
      activeCount += 1;
    } else if (member.status === 'queued') {
      queuedCount += 1;
    } else if (member.status === 'failed') {
      failedCount += 1;
    } else {
      doneCount += 1;
    }
  }
  return { activeCount, queuedCount, failedCount, doneCount };
}

function memberIdentityKeys(member: ThoughtSwarmMember): readonly string[] {
  const keys: string[] = [];
  for (const value of [member.id, member.slug]) {
    if (value !== '') {
      keys.push(value);
    }
  }
  return keys;
}

function collectMembers(
  jobs: readonly CanvasQueueJob[],
  delegates: readonly DelegatedTask[],
  activities: readonly TeamSquadActivity[],
  agentsByKey: ReadonlyMap<string, TeamAgent>,
): readonly ThoughtSwarmMember[] {
  const members: ThoughtSwarmMember[] = [];
  const known = new Set<string>();
  for (const job of jobs) {
    const agent = agentsByKey.get(trim(job.agent_profile_id));
    const member = jobMember(job, agent);
    members.push(member);
    for (const key of memberIdentityKeys(member)) {
      known.add(key);
    }
  }
  for (const task of delegates) {
    const agent = agentsByKey.get(trim(task.agent));
    const member = delegateMember(task, agent);
    members.push(member);
    for (const key of memberIdentityKeys(member)) {
      known.add(key);
    }
  }
  for (const activity of activities.toReversed()) {
    const rawId = trim(activity.to_member_id) || trim(activity.from_member_id);
    if (rawId === '' || known.has(rawId)) {
      continue;
    }
    const agent = agentsByKey.get(rawId);
    if (agent !== undefined) {
      const agentId = trim(agent.id);
      const agentSlug = trim(agent.slug);
      if ((agentId !== '' && known.has(agentId)) || (agentSlug !== '' && known.has(agentSlug))) {
        continue;
      }
    }
    const member = squadActivityMember(activity, agent);
    if (member === null) {
      continue;
    }
    members.push(member);
    for (const key of memberIdentityKeys(member)) {
      known.add(key);
    }
  }
  return members;
}

function buildSubtreeLookup(edges: readonly CanvasEdge[]): (rootId: string) => ReadonlySet<string> {
  const childrenById = new Map<string, string[]>();
  for (const edge of edges) {
    const list = childrenById.get(edge.from_id) ?? [];
    list.push(edge.to_id);
    childrenById.set(edge.from_id, list);
  }
  const cache = new Map<string, ReadonlySet<string>>();
  return (rootId: string): ReadonlySet<string> => {
    const cached = cache.get(rootId);
    if (cached !== undefined) {
      return cached;
    }
    const seen = new Set<string>([rootId]);
    const queue: string[] = [rootId];
    while (queue.length > 0) {
      const current = queue.shift();
      if (current === undefined) {
        break;
      }
      for (const child of childrenById.get(current) ?? []) {
        if (!seen.has(child)) {
          seen.add(child);
          queue.push(child);
        }
      }
    }
    cache.set(rootId, seen);
    return seen;
  };
}

function sessionIncludesSubtree(session: CanvasACPSession, subtree: ReadonlySet<string>): boolean {
  for (const id of subtree) {
    if (scopeIncludes(session.scope_json ?? '', id)) {
      return true;
    }
  }
  return false;
}

function matchesThoughtActivity(
  activity: TeamSquadActivity,
  thoughtIssueId: string,
  linkedSquadIds: ReadonlySet<string>,
  linkedRunIds: ReadonlySet<string>,
): boolean {
  const activityIssue = trim(activity.issue_id);
  if (activityIssue !== '' && thoughtIssueId !== '' && activityIssue === thoughtIssueId) {
    return true;
  }
  const runId = trim(activity.run_id);
  if (runId !== '' && linkedRunIds.has(runId)) {
    return true;
  }
  const squadId = trim(activity.squad_id);
  if (squadId === '' || !linkedSquadIds.has(squadId)) {
    return false;
  }
  const issueCompatible =
    activityIssue === '' || thoughtIssueId === '' || activityIssue === thoughtIssueId;
  const runCompatible = runId === '' || linkedRunIds.has(runId);
  return issueCompatible && runCompatible;
}

/**
 * Projects jobs, delegated tasks and squad activity onto each thought.
 * Jobs attach by `job.thought_id`, `job.issue_id` or a matched session scope.
 * Delegates attach through their parent/child session `scope_json`, including
 * propagation from a thought's downstream subtree to its ancestors.
 */
export function buildThoughtSwarmSummaries(
  thoughts: readonly CanvasThought[],
  edges: readonly CanvasEdge[],
  jobs: readonly CanvasQueueJob[],
  context: ThoughtSwarmContext = {},
): ReadonlyMap<string, ThoughtSwarmSummary> {
  const sessions = context.sessions ?? [];
  const delegates = context.delegates ?? [];
  const agentsByKey = indexAgents(context.teamAgents ?? []);
  const squadsByKey = indexSquads(context.teamSquads ?? []);
  const squadActivity = context.squadActivity ?? [];

  const subtreeOf = buildSubtreeLookup(edges);

  const jobsByThought = new Map<string, CanvasQueueJob[]>();
  const jobsByIssue = new Map<string, CanvasQueueJob[]>();
  const jobsBySession = new Map<string, CanvasQueueJob[]>();
  for (const job of jobs) {
    const thoughtId = trim(job.thought_id);
    if (thoughtId !== '') {
      const list = jobsByThought.get(thoughtId) ?? [];
      list.push(job);
      jobsByThought.set(thoughtId, list);
    }
    const issueId = trim(job.issue_id);
    if (issueId !== '') {
      const list = jobsByIssue.get(issueId) ?? [];
      list.push(job);
      jobsByIssue.set(issueId, list);
    }
    for (const sessionId of [trim(job.session_id), trim(job.origin_session_id)]) {
      if (sessionId === '') {
        continue;
      }
      const list = jobsBySession.get(sessionId) ?? [];
      list.push(job);
      jobsBySession.set(sessionId, list);
    }
  }

  const delegatesBySession = new Map<string, DelegatedTask[]>();
  for (const task of delegates) {
    for (const sessionId of [trim(task.parent_session_id), trim(task.child_session_id)]) {
      if (sessionId === '') {
        continue;
      }
      const list = delegatesBySession.get(sessionId) ?? [];
      list.push(task);
      delegatesBySession.set(sessionId, list);
    }
  }

  const result = new Map<string, ThoughtSwarmSummary>();

  for (const thought of thoughts) {
    const subtree = subtreeOf(thought.id);
    const matchedSessionIds = new Set<string>();
    for (const session of sessions) {
      if (sessionIncludesSubtree(session, subtree)) {
        matchedSessionIds.add(session.id);
      }
    }

    const seenJobs = new Set<string>();
    const thoughtJobs: CanvasQueueJob[] = [];
    const addJob = (job: CanvasQueueJob): void => {
      if (!seenJobs.has(job.id)) {
        seenJobs.add(job.id);
        thoughtJobs.push(job);
      }
    };
    for (const job of jobsByThought.get(thought.id) ?? []) {
      addJob(job);
    }
    const thoughtIssue = trim(thought.issue_id);
    if (thoughtIssue !== '') {
      for (const job of jobsByIssue.get(thoughtIssue) ?? []) {
        addJob(job);
      }
    }
    for (const sessionId of matchedSessionIds) {
      for (const job of jobsBySession.get(sessionId) ?? []) {
        addJob(job);
      }
    }
    thoughtJobs.sort(compareJobsNewestFirst);

    const seenDelegates = new Set<string>();
    const thoughtDelegates: DelegatedTask[] = [];
    for (const sessionId of matchedSessionIds) {
      for (const task of delegatesBySession.get(sessionId) ?? []) {
        if (!seenDelegates.has(task.id)) {
          seenDelegates.add(task.id);
          thoughtDelegates.push(task);
        }
      }
    }
    const sortedDelegates = sortDelegates(thoughtDelegates);

    const linkedSquadIds = new Set<string>();
    const linkedRunIds = new Set<string>();
    for (const job of thoughtJobs) {
      const squadId = trim(job.squad_id);
      if (squadId !== '') {
        linkedSquadIds.add(squadId);
      }
      const runId = trim(job.run_id);
      if (runId !== '') {
        linkedRunIds.add(runId);
      }
    }
    const matchedActivity = sortActivity(
      squadActivity.filter((activity) =>
        matchesThoughtActivity(activity, thoughtIssue, linkedSquadIds, linkedRunIds),
      ),
    );
    const latestActivity = matchedActivity[matchedActivity.length - 1];

    let squadKey = '';
    for (const job of thoughtJobs) {
      const squadId = trim(job.squad_id);
      if (squadId !== '') {
        squadKey = squadId;
        break;
      }
    }
    if (squadKey === '') {
      squadKey = trim(latestActivity?.squad_id) || trim(matchedActivity[0]?.squad_id);
    }
    const squadInfo = squadFields(squadKey, squadsByKey, agentsByKey);

    const members: ThoughtSwarmMember[] = [
      ...collectMembers(thoughtJobs, sortedDelegates, matchedActivity, agentsByKey),
    ];
    if (members.length === 0 && latestActivity !== undefined && squadKey !== '') {
      const squad = squadsByKey.get(squadKey);
      const summary = trim(latestActivity.reason) || trim(latestActivity.verdict);
      members.push({
        id: trim(squad?.id) || squadKey,
        slug: trim(squad?.slug) || squadKey,
        name: trim(squad?.name) || squadKey,
        role: 'squad',
        status: activityStatus(latestActivity.verdict),
        source: 'squad',
        ...(summary !== '' ? { summary } : {}),
      });
    }

    const hasData =
      members.length > 0 ||
      sortedDelegates.length > 0 ||
      matchedActivity.length > 0 ||
      squadInfo.squadId !== undefined;
    if (!hasData) {
      continue;
    }

    const counts = countMembers(members);
    const activeJobs = thoughtJobs.filter((job) => {
      const status = swarmStatus(job.status);
      return status === 'running' || status === 'queued';
    });

    result.set(thought.id, {
      thoughtId: thought.id,
      ...squadInfo,
      members,
      activeCount: counts.activeCount,
      queuedCount: counts.queuedCount,
      failedCount: counts.failedCount,
      doneCount: counts.doneCount,
      delegates: sortedDelegates,
      activeJobs,
      ...(latestActivity !== undefined ? { latestActivity } : {}),
    });
  }

  return result;
}

function runRecency(run: MutableRun): string {
  let latest = '';
  for (const job of run.jobs) {
    const stamp = trim(job.updated_at) || trim(job.created_at);
    if (stamp > latest) {
      latest = stamp;
    }
  }
  for (const task of run.delegates) {
    const stamp = trim(task.updated_at) || trim(task.created_at);
    if (stamp > latest) {
      latest = stamp;
    }
  }
  for (const activity of run.activity) {
    const stamp = trim(activity.created_at);
    if (stamp > latest) {
      latest = stamp;
    }
  }
  return latest;
}

function getOrCreateRun(
  runsByKey: Map<string, MutableRun>,
  id: string,
  init: { readonly runId?: string; readonly squadId?: string; readonly parentSessionId?: string },
): MutableRun {
  const existing = runsByKey.get(id);
  if (existing !== undefined) {
    if (existing.runId === '' && init.runId !== undefined) {
      existing.runId = init.runId;
    }
    if (existing.squadId === '' && init.squadId !== undefined) {
      existing.squadId = init.squadId;
    }
    if (existing.parentSessionId === '' && init.parentSessionId !== undefined) {
      existing.parentSessionId = init.parentSessionId;
    }
    return existing;
  }
  const created: MutableRun = {
    id,
    runId: init.runId ?? '',
    squadId: init.squadId ?? '',
    parentSessionId: init.parentSessionId ?? '',
    jobs: [],
    delegates: [],
    activity: [],
  };
  runsByKey.set(id, created);
  return created;
}

function groupRuns(
  jobs: readonly CanvasQueueJob[],
  delegates: readonly DelegatedTask[],
  activity: readonly TeamSquadActivity[],
): ReadonlyMap<string, MutableRun> {
  const runsByKey = new Map<string, MutableRun>();
  for (const job of jobs) {
    const runId = trim(job.run_id);
    const squadId = trim(job.squad_id);
    const originSessionId = trim(job.origin_session_id);
    const sessionId = trim(job.session_id);
    let key = `job:${job.id}`;
    let parentSessionId = '';
    if (runId !== '') {
      key = `run:${runId}`;
    } else if (squadId !== '') {
      key = `squad:${squadId}`;
    } else if (originSessionId !== '' || sessionId !== '') {
      parentSessionId = originSessionId || sessionId;
      key = `session:${parentSessionId}`;
    }
    const run = getOrCreateRun(runsByKey, key, {
      runId,
      squadId,
      parentSessionId,
    });
    if (run.squadId === '' && squadId !== '') {
      run.squadId = squadId;
    }
    run.jobs.push(job);
  }

  for (const task of delegates) {
    const parentSessionId = trim(task.parent_session_id);
    const key = parentSessionId !== '' ? `session:${parentSessionId}` : `delegate:${task.id}`;
    const run = getOrCreateRun(runsByKey, key, { parentSessionId });
    run.delegates.push(task);
  }

  for (const row of activity) {
    const runId = trim(row.run_id);
    const squadId = trim(row.squad_id);
    const issueId = trim(row.issue_id);
    if (runId !== '') {
      const run = getOrCreateRun(runsByKey, `run:${runId}`, { runId, squadId });
      run.activity.push(row);
      continue;
    }
    const matching = [...runsByKey.values()].filter((run) => run.squadId === squadId);
    const issueMatch = matching.find(
      (run) => issueId !== '' && run.jobs.some((job) => trim(job.issue_id) === issueId),
    );
    let run = issueMatch;
    if (run === undefined && matching.length > 0) {
      const sorted = matching.toSorted((a, b) => {
        const diff = runRecency(b).localeCompare(runRecency(a));
        return diff !== 0 ? diff : a.id.localeCompare(b.id);
      });
      run = sorted[0];
    }
    if (run === undefined) {
      const id = squadId !== '' ? `squad:${squadId}` : `activity:${row.id}`;
      run = getOrCreateRun(runsByKey, id, { squadId });
    }
    run.activity.push(row);
  }

  return runsByKey;
}

function resolveSessionThought(
  sessionIds: readonly string[],
  sessionsById: ReadonlyMap<string, CanvasACPSession>,
  thoughts: readonly CanvasThought[],
): string | undefined {
  for (const sessionId of sessionIds) {
    if (sessionId === '') {
      continue;
    }
    const session = sessionsById.get(sessionId);
    if (session === undefined) {
      continue;
    }
    const scope = session.scope_json ?? '';
    for (const thought of thoughts) {
      if (scopeIncludes(scope, thought.id)) {
        return thought.id;
      }
    }
  }
  return undefined;
}

function resolveRunThoughtId(
  run: MutableRun,
  thoughts: readonly CanvasThought[],
  sessionsById: ReadonlyMap<string, CanvasACPSession>,
): string | undefined {
  for (const job of run.jobs) {
    const thoughtId = trim(job.thought_id);
    if (thoughtId !== '') {
      return thoughtId;
    }
  }
  for (const job of run.jobs) {
    const issueId = trim(job.issue_id);
    if (issueId !== '') {
      const match = thoughts.find((thought) => trim(thought.issue_id) === issueId);
      if (match !== undefined) {
        return match.id;
      }
    }
  }
  for (const row of run.activity) {
    const issueId = trim(row.issue_id);
    if (issueId !== '') {
      const match = thoughts.find((thought) => trim(thought.issue_id) === issueId);
      if (match !== undefined) {
        return match.id;
      }
    }
  }
  const sessionIds: string[] = [];
  for (const task of run.delegates) {
    sessionIds.push(trim(task.parent_session_id), trim(task.child_session_id));
  }
  for (const job of run.jobs) {
    sessionIds.push(trim(job.session_id), trim(job.origin_session_id));
  }
  if (run.parentSessionId !== '') {
    sessionIds.push(run.parentSessionId);
  }
  return resolveSessionThought(sessionIds, sessionsById, thoughts);
}

function resolveRunSquadKey(run: MutableRun): string {
  for (const job of run.jobs) {
    const squadId = trim(job.squad_id);
    if (squadId !== '') {
      return squadId;
    }
  }
  for (const row of run.activity) {
    const squadId = trim(row.squad_id);
    if (squadId !== '') {
      return squadId;
    }
  }
  return run.squadId;
}

interface RunBuildContext {
  readonly thoughts: readonly CanvasThought[];
  readonly sessionsById: ReadonlyMap<string, CanvasACPSession>;
  readonly agentsByKey: ReadonlyMap<string, TeamAgent>;
  readonly squadsByKey: ReadonlyMap<string, TeamSquad>;
}

function buildRun(run: MutableRun, context: RunBuildContext): BoardSwarmRun {
  const jobs = run.jobs.toSorted(compareJobsNewestFirst);
  const delegates = sortDelegates(run.delegates);
  const activity = sortActivity(run.activity);
  const thoughtId = resolveRunThoughtId(run, context.thoughts, context.sessionsById);
  const squadInfo = squadFields(resolveRunSquadKey(run), context.squadsByKey, context.agentsByKey);
  const members = collectMembers(jobs, delegates, activity, context.agentsByKey);
  const counts = countMembers(members);
  return {
    id: run.id,
    runId: run.runId,
    ...squadInfo,
    ...(thoughtId !== undefined ? { thoughtId } : {}),
    ...(run.parentSessionId !== '' ? { parentSessionId: run.parentSessionId } : {}),
    jobs,
    delegates,
    activity,
    members,
    activeCount: counts.activeCount,
    queuedCount: counts.queuedCount,
    failedCount: counts.failedCount,
    doneCount: counts.doneCount,
    updatedAt: runRecency(run),
  };
}

/**
 * Groups board jobs, delegates and squad activity into swarm runs by
 * `run_id`, `squad_id` and `parent_session_id`, resolving each run back to a
 * Canvas thought without writing any thought rows.
 */
export function buildBoardSwarmOverview(
  thoughts: readonly CanvasThought[],
  jobs: readonly CanvasQueueJob[],
  context: ThoughtSwarmContext = {},
): BoardSwarmOverview {
  const sessions = context.sessions ?? [];
  const delegates = context.delegates ?? [];
  const agentsByKey = indexAgents(context.teamAgents ?? []);
  const squadsByKey = indexSquads(context.teamSquads ?? []);
  const squadActivity = context.squadActivity ?? [];
  const sessionsById = new Map<string, CanvasACPSession>();
  for (const session of sessions) {
    sessionsById.set(session.id, session);
  }

  const grouped = groupRuns(jobs, delegates, squadActivity);
  const buildContext: RunBuildContext = { thoughts, sessionsById, agentsByKey, squadsByKey };
  const runs = [...grouped.values()]
    .map((run) => buildRun(run, buildContext))
    .toSorted((a, b) => {
      const diff = b.updatedAt.localeCompare(a.updatedAt);
      return diff !== 0 ? diff : a.id.localeCompare(b.id);
    });

  let activeWorkersCount = 0;
  let queuedCount = 0;
  let failedCount = 0;
  const activeSquadIds = new Set<string>();
  for (const job of jobs) {
    const status = swarmStatus(job.status);
    if (status === 'running') {
      activeWorkersCount += 1;
    } else if (status === 'queued') {
      queuedCount += 1;
    } else if (status === 'failed') {
      failedCount += 1;
    }
    if (status === 'running' || status === 'queued') {
      const squadId = trim(job.squad_id);
      if (squadId !== '') {
        activeSquadIds.add(squadId);
      }
    }
  }
  for (const task of delegates) {
    const status = swarmStatus(task.status);
    if (status === 'running') {
      activeWorkersCount += 1;
    } else if (status === 'queued') {
      queuedCount += 1;
    } else if (status === 'failed') {
      failedCount += 1;
    }
  }

  return {
    activeWorkersCount,
    queuedCount,
    failedCount,
    activeSquadsCount: activeSquadIds.size,
    runs,
    delegates: [...delegates],
  };
}

/** Compact status label for a thought's swarm pill. */
export function thoughtSwarmLabel(summary: ThoughtSwarmSummary | null | undefined): string {
  if (summary === null || summary === undefined) {
    return '';
  }
  const parts: string[] = [];
  if (summary.activeCount > 0) {
    parts.push(`${summary.activeCount} active`);
  }
  if (summary.queuedCount > 0) {
    parts.push(`${summary.queuedCount} queued`);
  }
  if (summary.failedCount > 0) {
    parts.push(`${summary.failedCount} failed`);
  }
  if (summary.doneCount > 0) {
    parts.push(`${summary.doneCount} done`);
  }
  if (parts.length > 0) {
    return parts.join(' · ');
  }
  if (summary.latestActivity !== undefined) {
    const reason = trim(summary.latestActivity.reason);
    return reason !== '' ? reason : trim(summary.latestActivity.verdict);
  }
  return '';
}
