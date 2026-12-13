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

export type AssigneeType = '' | 'human' | 'agent' | 'squad' | 'project_lead';

/** Validates a raw assignee type string without a type assertion. */
export function parseAssigneeType(value: string | undefined): AssigneeType {
  switch (value) {
    case 'human':
      return 'human';
    case 'agent':
      return 'agent';
    case 'squad':
      return 'squad';
    case 'project_lead':
      return 'project_lead';
    default:
      return '';
  }
}

export interface Issue {
  readonly id: string;
  readonly title: string;
  readonly status: string;
  readonly priority: IssuePriority;
  readonly kind: IssueKind;
  readonly assignee?: string;
  readonly assignee_type?: string;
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
  readonly id?: string;
  readonly issue_id?: string;
  readonly author?: string;
  readonly author_type?: string;
  readonly author_id?: string;
  readonly body: string;
  readonly created_at?: string;
  readonly mentions?: readonly string[];
  readonly delivery_mode?: string;
  readonly steer_status?: string;
  readonly is_note?: boolean;
  readonly thread_id?: string;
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
  readonly assignee_type?: string;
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
  readonly request_key?: string;
  readonly title: string;
  readonly body: string;
  readonly acceptance: string;
  readonly priority: IssuePriority;
  readonly kind: IssueKind;
  readonly status?: IssueStatus;
  readonly parent_id?: string;
  readonly labels?: readonly string[];
  readonly reporter?: string;
  /** Client-side only: assigned via a follow-up Assign call after create. */
  readonly assignee_type?: string;
  readonly assignee_id?: string;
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
