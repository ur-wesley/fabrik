/**
 * Tracker queue domain types (Loop Factory `canvas_queue_jobs`).
 * `readonly` everywhere, zero `any`.
 */

import type {
  CanvasQueueJob as BindingQueueJob,
  CanvasQueueJobInput as BindingQueueJobInput,
  CanvasQueueUpdate as BindingQueueUpdate,
} from '../../bindings/github.com/ur-wesley/fabrik/gui/models';

export type QueueKind = 'build' | 'verify' | 'discuss' | 'thread' | 'improve' | 'drop-triage';

export type QueueLane = 'sequential' | 'parallel';

export type QueueStatus = 'queued' | 'running' | 'done' | 'failed' | 'cancelled';

export type QueueFailPolicy = 'dag' | 'fail_fast';

export type QueueIsolation = 'shared' | 'worktree';

export const QUEUE_KINDS: readonly QueueKind[] = [
  'build',
  'verify',
  'discuss',
  'thread',
  'improve',
  'drop-triage',
] as const;

export const PARALLEL_KINDS: readonly QueueKind[] = [
  'discuss',
  'thread',
  'improve',
  'drop-triage',
] as const;

export const QUEUE_LANES: readonly QueueLane[] = ['sequential', 'parallel'] as const;

export const QUEUE_STATUSES: readonly QueueStatus[] = [
  'queued',
  'running',
  'done',
  'failed',
  'cancelled',
] as const;

export const SEQUENTIAL_KINDS: readonly QueueKind[] = ['build', 'verify'] as const;

export interface QueueJob {
  readonly id: string;
  readonly board_id: string;
  readonly repo_path: string;
  readonly thought_id: string | null;
  readonly issue_id: string | null;
  readonly title: string;
  readonly kind: string;
  readonly lane: string;
  readonly provider: string;
  readonly model: string;
  readonly status: string;
  readonly position: number;
  readonly log_text: string;
  readonly diff_text: string;
  readonly tokens_in: number;
  readonly tokens_out: number;
  readonly error_text: string;
  readonly started_at: string | null;
  readonly finished_at: string | null;
  readonly created_at: string;
  readonly updated_at: string;
  readonly run_id?: string;
  readonly depends_on_job_id?: string;
  readonly step_index: number;
  readonly depends_on_job_ids?: readonly string[] | null;
  readonly wave: number;
  readonly fail_policy?: string;
  readonly isolation?: string;
  readonly worktree_path?: string;
  readonly blocked_by_job_id?: string;
  readonly agent?: string;
  readonly allowed_subagents?: readonly string[] | null;
  readonly subagent_models?: Readonly<Record<string, string>> | null;
}

export interface QueueJobInput {
  readonly RepoPath: string;
  readonly ThoughtID: string;
  readonly IssueID: string;
  readonly Title: string;
  readonly Kind: string;
  readonly Lane: string;
  readonly Provider: string;
  readonly Model: string;
  readonly Status: string;
  readonly Position: number;
  readonly RunID: string;
  readonly DependsOnJobID: string;
  readonly StepIndex: number;
  readonly DependsOnJobIDs: readonly string[] | null;
  readonly Wave: number;
  readonly FailPolicy: string;
  readonly Isolation: string;
  readonly Agent?: string;
  readonly AllowedSubagents?: readonly string[] | null;
  readonly SubagentModels?: Readonly<Record<string, string>> | null;
  readonly OriginSessionID?: string;
  readonly OriginTurnID?: string;
  readonly AgentProfileID?: string;
  readonly SquadID?: string;
  readonly IsLeaderRun?: boolean;
  readonly TriggerKind?: string;
  readonly TriggerRefID?: string;
  readonly WorkflowStep?: string;
  readonly SessionID?: string;
  readonly ProviderSessionID?: string;
  readonly FailureCode?: string;
  readonly Attempt?: number;
  readonly MaxAttempts?: number;
  readonly RetryOfJobID?: string;
  readonly CacheRead?: number;
  readonly CacheWrite?: number;
  readonly CostUSD?: number;
}

export interface QueueJobPatch {
  readonly Title: string;
  readonly Kind: string;
  readonly Lane: string;
  readonly Provider: string;
  readonly Model: string;
  readonly Status: string;
  readonly Position: number;
  readonly HasPos: boolean;
  readonly LogText: string;
  readonly DiffText: string;
  readonly TokensIn: number;
  readonly TokensOut: number;
  readonly HasTokens: boolean;
  readonly ErrorText: string;
  readonly StartedAt: string;
  readonly FinishedAt: string;
  readonly DependsOnJobID: string;
  readonly DependsOnJobIDs: readonly string[] | null;
  readonly HasDependsOn: boolean;
  readonly Wave: number;
  readonly HasWave: boolean;
  readonly FailPolicy: string;
  readonly Isolation: string;
  readonly WorktreePath: string;
  readonly HasWorktreePath: boolean;
  readonly BlockedByJobID: string;
  readonly HasBlockedBy: boolean;
  readonly Agent?: string;
  readonly HasAgent?: boolean;
  readonly AllowedSubagents?: readonly string[] | null;
  readonly HasAllowedSubagents?: boolean;
  readonly SubagentModels?: Readonly<Record<string, string>> | null;
  readonly HasSubagentModels?: boolean;
  readonly AgentProfileID?: string;
  readonly HasAgentProfileID?: boolean;
  readonly SquadID?: string;
  readonly HasSquadID?: boolean;
  readonly TriggerKind?: string;
  readonly TriggerRefID?: string;
  readonly WorkflowStep?: string;
  readonly SessionID?: string;
  readonly ProviderSessionID?: string;
  readonly HasProviderSessionID?: boolean;
  readonly FailureCode?: string;
  readonly Attempt?: number;
  readonly HasAttempt?: boolean;
  readonly MaxAttempts?: number;
  readonly HasMaxAttempts?: boolean;
  readonly CacheRead?: number;
  readonly HasCacheRead?: boolean;
  readonly CacheWrite?: number;
  readonly HasCacheWrite?: boolean;
  readonly CostUSD?: number;
  readonly HasCostUSD?: boolean;
}

export function defaultLaneForKind(kind: string): QueueLane {
  const k = kind.trim().toLowerCase();
  if (k === 'discuss' || k === 'thread' || k === 'improve' || k === 'drop-triage') {
    return 'parallel';
  }
  return 'sequential';
}

export function normalizeQueueJobInput(input: Partial<BindingQueueJobInput>): BindingQueueJobInput {
  const kind = (input.Kind ?? 'build').trim() || 'build';
  const lane = (input.Lane ?? '').trim() || defaultLaneForKind(kind);
  const depList = input.DependsOnJobIDs ?? null;
  const primaryDep =
    (input.DependsOnJobID ?? '').trim() !== ''
      ? (input.DependsOnJobID ?? '').trim()
      : (depList?.[0] ?? '');
  return {
    RepoPath: input.RepoPath ?? '',
    ThoughtID: input.ThoughtID ?? '',
    IssueID: input.IssueID ?? '',
    Title: input.Title ?? '',
    Kind: kind,
    Lane: lane,
    Provider: input.Provider ?? '',
    Model: input.Model ?? '',
    Status: input.Status ?? 'queued',
    Position: input.Position ?? 0,
    RunID: input.RunID ?? '',
    DependsOnJobID: primaryDep,
    StepIndex: input.StepIndex ?? 0,
    DependsOnJobIDs: depList,
    Wave: input.Wave ?? 0,
    FailPolicy: input.FailPolicy ?? '',
    Isolation: input.Isolation ?? '',
    Agent: input.Agent ?? '',
    OriginSessionID: input.OriginSessionID ?? '',
    OriginTurnID: input.OriginTurnID ?? '',
    AllowedSubagents: input.AllowedSubagents ? [...input.AllowedSubagents] : null,
    SubagentModels: input.SubagentModels ? { ...input.SubagentModels } : null,
    AgentProfileID: input.AgentProfileID ?? '',
    SquadID: input.SquadID ?? '',
    IsLeaderRun: input.IsLeaderRun ?? false,
    TriggerKind: input.TriggerKind ?? '',
    TriggerRefID: input.TriggerRefID ?? '',
    WorkflowStep: input.WorkflowStep ?? '',
    SessionID: input.SessionID ?? '',
    ProviderSessionID: input.ProviderSessionID ?? '',
    FailureCode: input.FailureCode ?? '',
    Attempt: input.Attempt ?? 0,
    MaxAttempts: input.MaxAttempts ?? 0,
    RetryOfJobID: input.RetryOfJobID ?? '',
    CacheRead: input.CacheRead ?? 0,
    CacheWrite: input.CacheWrite ?? 0,
    CostUSD: input.CostUSD ?? 0,
  };
}

export function normalizeQueueJobUpdate(patch: Partial<BindingQueueUpdate>): BindingQueueUpdate {
  return {
    Title: patch.Title ?? '',
    Kind: patch.Kind ?? '',
    Lane: patch.Lane ?? '',
    Provider: patch.Provider ?? '',
    Model: patch.Model ?? '',
    Status: patch.Status ?? '',
    Position: patch.Position ?? 0,
    HasPos: patch.HasPos ?? false,
    LogText: patch.LogText ?? '',
    DiffText: patch.DiffText ?? '',
    TokensIn: patch.TokensIn ?? 0,
    TokensOut: patch.TokensOut ?? 0,
    HasTokens: patch.HasTokens ?? false,
    ErrorText: patch.ErrorText ?? '',
    StartedAt: patch.StartedAt ?? '',
    FinishedAt: patch.FinishedAt ?? '',
    DependsOnJobID: patch.DependsOnJobID ?? '',
    DependsOnJobIDs: patch.DependsOnJobIDs ?? null,
    HasDependsOn: patch.HasDependsOn ?? false,
    Wave: patch.Wave ?? 0,
    HasWave: patch.HasWave ?? false,
    FailPolicy: patch.FailPolicy ?? '',
    Isolation: patch.Isolation ?? '',
    WorktreePath: patch.WorktreePath ?? '',
    HasWorktreePath: patch.HasWorktreePath ?? false,
    BlockedByJobID: patch.BlockedByJobID ?? '',
    HasBlockedBy: patch.HasBlockedBy ?? false,
    Agent: patch.Agent ?? '',
    HasAgent: patch.HasAgent ?? false,
    AllowedSubagents: patch.AllowedSubagents ?? null,
    HasAllowedSubagents: patch.HasAllowedSubagents ?? false,
    SubagentModels: patch.SubagentModels ?? null,
    HasSubagentModels: patch.HasSubagentModels ?? false,
    AgentProfileID: patch.AgentProfileID ?? '',
    HasAgentProfileID: patch.HasAgentProfileID ?? false,
    SquadID: patch.SquadID ?? '',
    HasSquadID: patch.HasSquadID ?? false,
    TriggerKind: patch.TriggerKind ?? '',
    TriggerRefID: patch.TriggerRefID ?? '',
    WorkflowStep: patch.WorkflowStep ?? '',
    SessionID: patch.SessionID ?? '',
    ProviderSessionID: patch.ProviderSessionID ?? '',
    HasProviderSessionID: patch.HasProviderSessionID ?? false,
    FailureCode: patch.FailureCode ?? '',
    Attempt: patch.Attempt ?? 0,
    HasAttempt: patch.HasAttempt ?? false,
    MaxAttempts: patch.MaxAttempts ?? 0,
    HasMaxAttempts: patch.HasMaxAttempts ?? false,
    CacheRead: patch.CacheRead ?? 0,
    HasCacheRead: patch.HasCacheRead ?? false,
    CacheWrite: patch.CacheWrite ?? 0,
    HasCacheWrite: patch.HasCacheWrite ?? false,
    CostUSD: patch.CostUSD ?? 0,
    HasCostUSD: patch.HasCostUSD ?? false,
  };
}

export function emptyQueueInput(): QueueJobInput {
  return {
    RepoPath: '',
    ThoughtID: '',
    IssueID: '',
    Title: '',
    Kind: 'build',
    Lane: 'sequential',
    Provider: '',
    Model: '',
    Status: 'queued',
    Position: 0,
    RunID: '',
    DependsOnJobID: '',
    StepIndex: 0,
    DependsOnJobIDs: null,
    Wave: 0,
    FailPolicy: '',
    Isolation: '',
  };
}

export function emptyQueuePatch(): QueueJobPatch {
  return {
    Title: '',
    Kind: '',
    Lane: '',
    Provider: '',
    Model: '',
    Status: '',
    Position: 0,
    HasPos: false,
    LogText: '',
    DiffText: '',
    TokensIn: 0,
    TokensOut: 0,
    HasTokens: false,
    ErrorText: '',
    StartedAt: '',
    FinishedAt: '',
    DependsOnJobID: '',
    DependsOnJobIDs: null,
    HasDependsOn: false,
    Wave: 0,
    HasWave: false,
    FailPolicy: '',
    Isolation: '',
    WorktreePath: '',
    HasWorktreePath: false,
    BlockedByJobID: '',
    HasBlockedBy: false,
  };
}

export function isQueueKind(value: string): value is QueueKind {
  return (QUEUE_KINDS as readonly string[]).includes(value);
}

export function isQueueLane(value: string): value is QueueLane {
  return value === 'sequential' || value === 'parallel';
}

export function isQueueStatus(value: string): value is QueueStatus {
  return (QUEUE_STATUSES as readonly string[]).includes(value);
}

export function isSequential(job: Pick<QueueJob, 'kind' | 'lane'>): boolean {
  const kind = job.kind.trim().toLowerCase();
  if (kind === 'discuss' || kind === 'thread' || kind === 'improve' || kind === 'drop-triage') {
    return false;
  }
  if (kind === 'build' || kind === 'verify') {
    return true;
  }
  return job.lane.trim().toLowerCase() !== 'parallel';
}

export function isActiveJob(job: Pick<QueueJob, 'status'>): boolean {
  return job.status === 'queued' || job.status === 'running';
}

export function isTerminalJob(job: Pick<QueueJob, 'status'>): boolean {
  return job.status === 'done' || job.status === 'failed' || job.status === 'cancelled';
}

export function queueTokens(job: Pick<QueueJob, 'tokens_in' | 'tokens_out'>): number {
  return job.tokens_in + job.tokens_out;
}

export function asBinding(job: QueueJob): BindingQueueJob {
  return {
    id: job.id,
    board_id: job.board_id,
    repo_path: job.repo_path,
    thought_id: job.thought_id,
    issue_id: job.issue_id,
    title: job.title,
    kind: job.kind,
    lane: job.lane,
    provider: job.provider,
    model: job.model,
    status: job.status,
    position: job.position,
    log_text: job.log_text,
    diff_text: job.diff_text,
    tokens_in: job.tokens_in,
    tokens_out: job.tokens_out,
    error_text: job.error_text,
    started_at: job.started_at,
    finished_at: job.finished_at,
    created_at: job.created_at,
    updated_at: job.updated_at,
    run_id: job.run_id,
    depends_on_job_id: job.depends_on_job_id,
    step_index: job.step_index,
    depends_on_job_ids: job.depends_on_job_ids ? [...job.depends_on_job_ids] : null,
    wave: job.wave,
    fail_policy: job.fail_policy,
    isolation: job.isolation,
    worktree_path: job.worktree_path,
    blocked_by_job_id: job.blocked_by_job_id,
    agent: job.agent,
    allowed_subagents: job.allowed_subagents ? [...job.allowed_subagents] : null,
    subagent_models: job.subagent_models ? { ...job.subagent_models } : null,
  };
}

export function toBindingInput(input: QueueJobInput): BindingQueueJobInput {
  return {
    RepoPath: input.RepoPath,
    ThoughtID: input.ThoughtID,
    IssueID: input.IssueID,
    Title: input.Title,
    Kind: input.Kind,
    Lane: input.Lane,
    Provider: input.Provider,
    Model: input.Model,
    Status: input.Status,
    Position: input.Position,
    RunID: input.RunID,
    DependsOnJobID: input.DependsOnJobID,
    StepIndex: input.StepIndex,
    DependsOnJobIDs: input.DependsOnJobIDs ? [...input.DependsOnJobIDs] : null,
    Wave: input.Wave,
    FailPolicy: input.FailPolicy,
    Isolation: input.Isolation,
    Agent: input.Agent ?? '',
    AllowedSubagents: input.AllowedSubagents ? [...input.AllowedSubagents] : null,
    SubagentModels: input.SubagentModels ? { ...input.SubagentModels } : null,
    OriginSessionID: input.OriginSessionID ?? '',
    OriginTurnID: input.OriginTurnID ?? '',
    AgentProfileID: input.AgentProfileID ?? '',
    SquadID: input.SquadID ?? '',
    IsLeaderRun: input.IsLeaderRun ?? false,
    TriggerKind: input.TriggerKind ?? '',
    TriggerRefID: input.TriggerRefID ?? '',
    WorkflowStep: input.WorkflowStep ?? '',
    SessionID: input.SessionID ?? '',
    ProviderSessionID: input.ProviderSessionID ?? '',
    FailureCode: input.FailureCode ?? '',
    Attempt: input.Attempt ?? 0,
    MaxAttempts: input.MaxAttempts ?? 0,
    RetryOfJobID: input.RetryOfJobID ?? '',
    CacheRead: input.CacheRead ?? 0,
    CacheWrite: input.CacheWrite ?? 0,
    CostUSD: input.CostUSD ?? 0,
  };
}

export function toBindingPatch(patch: QueueJobPatch): BindingQueueUpdate {
  return {
    Title: patch.Title,
    Kind: patch.Kind,
    Lane: patch.Lane,
    Provider: patch.Provider,
    Model: patch.Model,
    Status: patch.Status,
    Position: patch.Position,
    HasPos: patch.HasPos,
    LogText: patch.LogText,
    DiffText: patch.DiffText,
    TokensIn: patch.TokensIn,
    TokensOut: patch.TokensOut,
    HasTokens: patch.HasTokens,
    ErrorText: patch.ErrorText,
    StartedAt: patch.StartedAt,
    FinishedAt: patch.FinishedAt,
    DependsOnJobID: patch.DependsOnJobID,
    DependsOnJobIDs: patch.DependsOnJobIDs ? [...patch.DependsOnJobIDs] : null,
    HasDependsOn: patch.HasDependsOn,
    Wave: patch.Wave,
    HasWave: patch.HasWave,
    FailPolicy: patch.FailPolicy,
    Isolation: patch.Isolation,
    WorktreePath: patch.WorktreePath,
    HasWorktreePath: patch.HasWorktreePath,
    BlockedByJobID: patch.BlockedByJobID,
    HasBlockedBy: patch.HasBlockedBy,
    Agent: patch.Agent ?? '',
    HasAgent: patch.HasAgent ?? false,
    AllowedSubagents: patch.AllowedSubagents ? [...patch.AllowedSubagents] : null,
    HasAllowedSubagents: patch.HasAllowedSubagents ?? false,
    SubagentModels: patch.SubagentModels ? { ...patch.SubagentModels } : null,
    HasSubagentModels: patch.HasSubagentModels ?? false,
    AgentProfileID: patch.AgentProfileID ?? '',
    HasAgentProfileID: patch.HasAgentProfileID ?? false,
    SquadID: patch.SquadID ?? '',
    HasSquadID: patch.HasSquadID ?? false,
    TriggerKind: patch.TriggerKind ?? '',
    TriggerRefID: patch.TriggerRefID ?? '',
    WorkflowStep: patch.WorkflowStep ?? '',
    SessionID: patch.SessionID ?? '',
    ProviderSessionID: patch.ProviderSessionID ?? '',
    HasProviderSessionID: patch.HasProviderSessionID ?? false,
    FailureCode: patch.FailureCode ?? '',
    Attempt: patch.Attempt ?? 0,
    HasAttempt: patch.HasAttempt ?? false,
    MaxAttempts: patch.MaxAttempts ?? 0,
    HasMaxAttempts: patch.HasMaxAttempts ?? false,
    CacheRead: patch.CacheRead ?? 0,
    HasCacheRead: patch.HasCacheRead ?? false,
    CacheWrite: patch.CacheWrite ?? 0,
    HasCacheWrite: patch.HasCacheWrite ?? false,
    CostUSD: patch.CostUSD ?? 0,
    HasCostUSD: patch.HasCostUSD ?? false,
  };
}
