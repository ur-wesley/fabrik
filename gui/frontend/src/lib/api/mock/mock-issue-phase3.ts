import type {
  IssueTriggerPreview,
  QuickAction,
  QuickActionInput,
  RunContextReceipt,
} from '../../../../bindings/github.com/ur-wesley/fabrik/cli/canvasapi/models';
import type { CanvasQueueJob } from '../../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import type { Comment } from '../../../../bindings/github.com/ur-wesley/fabrik/gui/internal/issues/models';
import { boolArg, numArg, objArg, strArg, strProp } from './helpers';

function nowIso(): string {
  return new Date().toISOString();
}

let commentSeq = 500;
let quickSeq = 700;

const quickActions = new Map<string, QuickAction>([
  [
    'qa-mock-review',
    {
      id: 'qa-mock-review',
      name: 'Request review',
      target_type: 'agent',
      target_id: 'reviewer',
      prompt: 'Review the latest changes on this issue and leave findings as a comment.',
      created_at: nowIso(),
      updated_at: nowIso(),
    },
  ],
  [
    'qa-mock-plan',
    {
      id: 'qa-mock-plan',
      name: 'Draft plan',
      target_type: 'squad',
      target_id: 'delivery-squad',
      prompt: 'Break this issue into staged sub-tasks with acceptance criteria.',
      created_at: nowIso(),
      updated_at: nowIso(),
    },
  ],
]);

function mockRun(issueID: string, title: string): CanvasQueueJob {
  return {
    id: `cq-mock-${Math.floor(Math.random() * 100000)}`,
    board_id: 'cb-mock',
    repo_path: '/mock/repo',
    thought_id: null,
    issue_id: issueID,
    title,
    kind: 'build',
    lane: 'sequential',
    provider: 'opencode',
    model: 'mock-default',
    status: 'queued',
    position: 0,
    step_index: 0,
    wave: 0,
    log_text: '',
    diff_text: '',
    tokens_in: 128,
    tokens_out: 256,
    error_text: '',
    started_at: nowIso(),
    finished_at: null,
    created_at: nowIso(),
    updated_at: nowIso(),
  };
}

function quickInputOf(args: readonly unknown[], index: number): QuickActionInput {
  const input = objArg(args, index);
  return {
    Name: strProp(input, 'Name'),
    TargetType: strProp(input, 'TargetType', 'none'),
    TargetID: strProp(input, 'TargetID'),
    Prompt: strProp(input, 'Prompt'),
  };
}

export const ISSUE_PHASE3_MOCK_HANDLERS = {
  Assign(args: readonly unknown[]): unknown {
    return {
      id: strArg(args, 1, 'f-mock'),
      title: 'Mock issue',
      status: 'open',
      kind: 'task',
      priority: 2,
      assignee_type: strArg(args, 2),
      assignee: strArg(args, 3),
    };
  },
  PostComment(args: readonly unknown[]): Comment {
    commentSeq += 1;
    return {
      id: `cm-mock-${commentSeq}`,
      issue_id: strArg(args, 1),
      body: strArg(args, 2),
      is_note: boolArg(args, 3),
      author_type: strArg(args, 4, 'human'),
      author_id: strArg(args, 5),
      author: strArg(args, 6, 'you'),
      mentions: [],
      created_at: nowIso(),
    };
  },
  PreviewCommentTriggers(args: readonly unknown[]): IssueTriggerPreview {
    const body = strArg(args, 2);
    const hasMention = body.includes('mention://');
    return {
      issue_id: strArg(args, 1),
      targets: hasMention
        ? [
            {
              kind: 'agent',
              id: 'cag-mock-builder',
              slug: 'builder',
              reason: 'mention',
              available: true,
              supports_live_steer: true,
            },
          ]
        : [],
      reasons: [],
    };
  },
  ListIssueRuns(args: readonly unknown[]): CanvasQueueJob[] {
    const issueID = strArg(args, 1, 'f-mock');
    return [mockRun(issueID, 'Mock builder run')];
  },
  RetryIssueRun(): CanvasQueueJob {
    return mockRun('f-mock', 'Mock retry run');
  },
  SteerIssueRun(): void {
    return undefined;
  },
  GetRunContextReceipt(args: readonly unknown[]): RunContextReceipt {
    return {
      job_id: strArg(args, 0, 'cq-mock1'),
      agent_id: 'cag-mock-builder',
      squad_id: '',
      brief_sha256: 'mock-brief-sha256-9f2c',
      skills: ['tdd'],
      materialized_paths: ['.agents/skills/tdd/SKILL.md'],
      created_at: nowIso(),
    };
  },
  OpenOrCreateIssueChat(args: readonly unknown[]): Record<string, string> {
    const issueID = strArg(args, 1, 'f-mock');
    return {
      repo_path: strArg(args, 0),
      issue_id: issueID,
      assignee: strArg(args, 2),
      session_id: `issue-${issueID}`,
    };
  },
  ListQuickActions(args: readonly unknown[]): QuickAction[] {
    const includeArchived = boolArg(args, 0);
    const out = [...quickActions.values()];
    return structuredClone(includeArchived ? out : out.filter((a) => (a.archived_at ?? '') === ''));
  },
  CreateQuickAction(args: readonly unknown[]): QuickAction {
    const raw = quickInputOf(args, 0);
    quickSeq += 1;
    const next: QuickAction = {
      id: `qa-mock-${quickSeq}`,
      name: raw.Name !== '' ? raw.Name : `Quick action ${quickSeq}`,
      target_type: raw.TargetType,
      target_id: raw.TargetID,
      prompt: raw.Prompt,
      created_at: nowIso(),
      updated_at: nowIso(),
    };
    quickActions.set(next.id, next);
    return structuredClone(next);
  },
  UpdateQuickAction(args: readonly unknown[]): QuickAction {
    const id = strArg(args, 0);
    const raw = quickInputOf(args, 1);
    const prev = quickActions.get(id) ?? {
      id,
      name: id,
      target_type: 'none',
      target_id: '',
      prompt: '',
      created_at: nowIso(),
      updated_at: nowIso(),
    };
    const next: QuickAction = {
      ...prev,
      name: raw.Name !== '' ? raw.Name : prev.name,
      target_type: raw.TargetType !== '' ? raw.TargetType : prev.target_type,
      target_id: raw.TargetID !== '' ? raw.TargetID : prev.target_id,
      prompt: raw.Prompt !== '' ? raw.Prompt : prev.prompt,
      updated_at: nowIso(),
    };
    quickActions.set(id, next);
    return structuredClone(next);
  },
  ArchiveQuickAction(args: readonly unknown[]): QuickAction {
    const id = strArg(args, 0, 'qa-mock-review');
    const prev = quickActions.get(id) ?? {
      id,
      name: id,
      target_type: 'none',
      target_id: '',
      prompt: '',
      created_at: nowIso(),
      updated_at: nowIso(),
    };
    const next: QuickAction = { ...prev, archived_at: nowIso(), updated_at: nowIso() };
    quickActions.set(id, next);
    return structuredClone(next);
  },
  RestoreQuickAction(args: readonly unknown[]): QuickAction {
    const id = strArg(args, 0, 'qa-mock-review');
    const prev = quickActions.get(id) ?? {
      id,
      name: id,
      target_type: 'none',
      target_id: '',
      prompt: '',
      created_at: nowIso(),
      updated_at: nowIso(),
    };
    const next: QuickAction = { ...prev, archived_at: '', updated_at: nowIso() };
    quickActions.set(id, next);
    return structuredClone(next);
  },
  RunQuickAction(args: readonly unknown[]): CanvasQueueJob {
    void numArg(args, 3, 0);
    return mockRun(strArg(args, 2, 'f-mock'), 'Mock quick action run');
  },
};

export function resetIssuePhase3MockForTest(): void {
  commentSeq = 500;
  quickActions.clear();
  quickActions.set('qa-mock-review', {
    id: 'qa-mock-review',
    name: 'Request review',
    target_type: 'agent',
    target_id: 'reviewer',
    prompt: 'Review the latest changes on this issue and leave findings as a comment.',
    created_at: nowIso(),
    updated_at: nowIso(),
  });
  quickActions.set('qa-mock-plan', {
    id: 'qa-mock-plan',
    name: 'Draft plan',
    target_type: 'squad',
    target_id: 'delivery-squad',
    prompt: 'Break this issue into staged sub-tasks with acceptance criteria.',
    created_at: nowIso(),
    updated_at: nowIso(),
  });
}
