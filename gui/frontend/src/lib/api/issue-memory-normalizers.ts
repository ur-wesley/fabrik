/**
 * Normalizers converting Wails Go issue/memory binding payloads into strict frontend types.
 */

import type {
  DepNode as BindingDepNode,
  Issue as BindingIssue,
  IssueDetail as BindingIssueDetail,
} from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/issues/models';
import type {
  MemCheck as BindingMemCheck,
  MemContext as BindingMemContext,
  MemContextStats as BindingMemContextStats,
  MemDiagnostics as BindingMemDiagnostics,
  MemListPage as BindingMemListPage,
  MemStats as BindingMemStats,
  MemTimeline as BindingMemTimeline,
} from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/memory/models';
import type {
  Comment,
  DepNode,
  Issue,
  IssueDetail,
  IssueKind,
  IssuePriority,
} from '../../types/issue';
import type {
  MemCheck,
  MemContext,
  MemContextStats,
  MemDiagnostics,
  MemListPage,
  MemStats,
  MemTimeline,
} from '../../types/memory';

export function clampIssuePriority(raw: number): IssuePriority {
  if (raw <= 0) return 0;
  if (raw === 1) return 1;
  if (raw === 2) return 2;
  if (raw === 3) return 3;
  return 4;
}

export function normalizeIssueKind(raw: string): IssueKind {
  if (raw === 'bug' || raw === 'feature' || raw === 'task' || raw === 'epic' || raw === 'chore') {
    return raw;
  }
  return 'task';
}

function normalizeDepNode(dep: BindingDepNode): DepNode {
  return {
    id: dep.id,
    title: dep.title,
    status: dep.status,
    priority:
      dep.priority !== null && dep.priority !== undefined
        ? clampIssuePriority(dep.priority)
        : undefined,
    kind: dep.kind !== undefined ? normalizeIssueKind(dep.kind) : undefined,
    dep_type: dep.dep_type,
  };
}

function normalizeComment(raw: {
  readonly author?: string;
  readonly body: string;
  readonly created_at?: string;
  readonly id?: string;
  readonly issue_id?: string;
  readonly author_type?: string;
  readonly author_id?: string;
  readonly mentions?: readonly string[] | null;
  readonly delivery_mode?: string;
  readonly steer_status?: string;
  readonly is_note?: boolean;
}): Comment {
  return {
    author: raw.author,
    body: raw.body,
    created_at: raw.created_at,
    id: raw.id,
    issue_id: raw.issue_id,
    author_type: raw.author_type,
    author_id: raw.author_id,
    mentions: raw.mentions ?? undefined,
    delivery_mode: raw.delivery_mode,
    steer_status: raw.steer_status,
    is_note: raw.is_note,
  };
}

export function normalizeIssue(raw: BindingIssue): Issue {
  return {
    id: raw.id,
    title: raw.title,
    status: raw.status,
    priority: clampIssuePriority(raw.priority),
    kind: normalizeIssueKind(raw.kind),
    assignee: raw.assignee,
    assignee_type: raw.assignee_type,
    parent_id: raw.parent_id,
    labels: raw.labels ?? undefined,
    reporter: raw.reporter,
    updated_at: raw.updated_at,
    body: raw.body,
    description: raw.description,
    acceptance: raw.acceptance,
    acceptance_criteria: raw.acceptance_criteria,
    ready: raw.ready,
    started_at: raw.started_at,
    closed_at: raw.closed_at,
  };
}

export function normalizeIssueDetail(raw: BindingIssueDetail): IssueDetail {
  const comments: readonly Comment[] = (raw.comments ?? []).map(normalizeComment);
  return {
    id: raw.id,
    title: raw.title,
    body: raw.body,
    description: raw.description,
    acceptance: raw.acceptance,
    acceptance_criteria: raw.acceptance_criteria,
    status: raw.status,
    priority: clampIssuePriority(raw.priority),
    kind: normalizeIssueKind(raw.kind),
    assignee: raw.assignee,
    assignee_type: raw.assignee_type,
    owner: raw.owner,
    parent: raw.parent,
    parent_id: raw.parent_id,
    labels: raw.labels ?? undefined,
    reporter: raw.reporter,
    children: raw.children ? raw.children.map(normalizeDepNode) : undefined,
    blocking: (raw.blocking ?? []).map(normalizeDepNode),
    ready: raw.ready,
    created_at: raw.created_at,
    updated_at: raw.updated_at,
    started_at: raw.started_at,
    closed_at: raw.closed_at,
    dependencies: (raw.dependencies ?? []).map(normalizeDepNode),
    dependents: (raw.dependents ?? []).map(normalizeDepNode),
    dependency_count: raw.dependency_count,
    dependent_count: raw.dependent_count,
    comment_count: raw.comment_count,
    comments,
  };
}

function normalizeMemContextStats(
  raw: BindingMemContextStats | null | undefined,
): MemContextStats | undefined {
  if (!raw) {
    return undefined;
  }
  return {
    observation_count: raw.observation_count,
    session_count: raw.session_count,
    projects: raw.projects ?? [],
  };
}

export function normalizeMemContext(raw: BindingMemContext): MemContext {
  return {
    project: raw.project,
    session: raw.session ?? undefined,
    observations: raw.observations ?? [],
    stats: normalizeMemContextStats(raw.stats),
    recent: raw.recent ?? [],
    decisions: raw.decisions ?? [],
    patterns: raw.patterns ?? [],
    total_count: raw.total_count,
  };
}

export function normalizeMemListPage(raw: BindingMemListPage): MemListPage {
  return {
    observations: raw.observations ?? [],
    total: raw.total,
    session_count: raw.session_count,
    kinds: raw.kinds ?? [],
  };
}

export function normalizeMemTimeline(raw: BindingMemTimeline): MemTimeline {
  return {
    id: raw.id,
    before: raw.before ?? [],
    after: raw.after ?? [],
    observation: raw.observation ?? undefined,
  };
}

export function normalizeMemStats(raw: BindingMemStats): MemStats {
  return {
    observation_count: raw.observation_count,
    session_count: raw.session_count,
    projects: raw.projects ?? [],
  };
}

export function normalizeMemCheck(raw: BindingMemCheck): MemCheck {
  return {
    memory: raw.memory,
    memory_path: raw.memory_path,
    schema_memory: raw.schema_memory,
    observations: raw.observations,
    sessions: raw.sessions,
    projects: raw.projects ?? [],
  };
}

export function normalizeMemDiagnostics(raw: BindingMemDiagnostics): MemDiagnostics {
  return {
    check: raw.check ? normalizeMemCheck(raw.check) : undefined,
    stats: raw.stats ? normalizeMemStats(raw.stats) : undefined,
  };
}
