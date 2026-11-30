export type IssueKind = 'bug' | 'feature' | 'task' | 'epic' | 'chore';

export type IssueStatus =
  | 'backlog'
  | 'open'
  | 'active'
  | 'in_review'
  | 'needs_testing'
  | 'blocked'
  | 'done'
  | 'cancelled';

export type IssueTier = 'human' | 'agent';

export type IssuePriority = 0 | 1 | 2 | 3 | 4;

export type LaneKey = 'backlog' | 'ready' | 'wip' | 'review' | 'testing' | 'blocked' | 'done';

export interface Issue {
  readonly id: string;
  readonly title: string;
  readonly status: string;
  readonly priority: IssuePriority;
  readonly kind: IssueKind;
  readonly assignee?: string;
  readonly parent_id?: string;
  readonly labels?: readonly string[];
  readonly reporter?: string;
  readonly updated_at?: string;
  readonly body?: string;
  readonly description?: string;
  readonly acceptance?: string;
  readonly acceptance_criteria?: string;
  readonly ready?: boolean;
  readonly started_at?: string;
  readonly closed_at?: string;
}

export interface DepNode {
  readonly id: string;
  readonly title: string;
  readonly status?: string;
  readonly priority?: IssuePriority;
  readonly kind?: IssueKind;
  readonly dep_type?: string;
}

export interface Comment {
  readonly author?: string;
  readonly body: string;
  readonly created_at?: string;
}

export interface IssueDetail {
  readonly id: string;
  readonly title: string;
  readonly body?: string;
  readonly description?: string;
  readonly acceptance?: string;
  readonly acceptance_criteria?: string;
  readonly status: string;
  readonly priority: IssuePriority;
  readonly kind: IssueKind;
  readonly assignee?: string;
  readonly owner?: string;
  readonly parent?: string;
  readonly parent_id?: string;
  readonly labels?: readonly string[];
  readonly reporter?: string;
  readonly children?: readonly DepNode[];
  readonly blocking: readonly DepNode[];
  readonly ready?: boolean;
  readonly created_at?: string;
  readonly updated_at?: string;
  readonly started_at?: string;
  readonly closed_at?: string;
  readonly dependencies: readonly DepNode[];
  readonly dependents: readonly DepNode[];
  readonly dependency_count: number;
  readonly dependent_count: number;
  readonly comment_count: number;
  readonly comments: readonly Comment[];
}

export interface CreateIssueInput {
  readonly title: string;
  readonly body: string;
  readonly acceptance: string;
  readonly priority: IssuePriority;
  readonly kind: IssueKind;
  readonly status?: IssueStatus;
  readonly parent_id?: string;
  readonly labels?: readonly string[];
  readonly reporter?: string;
}

export interface UpdateIssueInput {
  readonly title?: string;
  readonly body?: string;
  readonly acceptance?: string;
  readonly priority?: IssuePriority;
  readonly kind?: IssueKind;
  readonly status?: IssueStatus;
  readonly parent_id?: string;
  readonly clear_parent?: boolean;
  readonly labels?: readonly string[];
  readonly assignee?: string;
  readonly clear_assignee?: boolean;
  readonly reporter?: string;
}
