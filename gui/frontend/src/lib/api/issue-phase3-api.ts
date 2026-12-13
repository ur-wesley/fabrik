import type { ResultAsync } from '@ur-wesley/ts-prelude/result';
import type {
  IssueTriggerPreview,
  QuickAction,
  QuickActionInput,
  RunContextReceipt,
} from '../../../bindings/github.com/ur-wesley/fabrik/cli/canvasapi/models';
import type { TriggerPreviewTarget } from '../../../bindings/github.com/ur-wesley/fabrik/cli/internal/scheduler/models';
import type { CanvasQueueJob } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import type { Comment } from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/issues/models';
import { IssueService, TeamService } from './services.gen';
import { ISSUE_PHASE3_MOCK_HANDLERS } from './mock/mock-issue-phase3';
import { callBackend, callResult, requireNonNull } from './runtime';
import { withIssuesChanged } from './issues-memory';

export type {
  Comment,
  IssueTriggerPreview,
  QuickAction,
  QuickActionInput,
  RunContextReceipt,
  TriggerPreviewTarget,
};

export const ISSUE_UPDATED_EVENT = 'issue-updated';
export const ISSUE_COMMENT_ADDED_EVENT = 'issue-comment-added';
export const QUEUE_UPDATED_EVENT = 'canvas-queue-updated';

/** Assignee selection shared by the picker, create panel, and sidebar. */
export interface AssigneeSelection {
  readonly type: '' | 'human' | 'agent' | 'squad' | 'project_lead';
  readonly id: string;
  readonly label: string;
}

export const EMPTY_ASSIGNEE: AssigneeSelection = { type: '', id: '', label: 'Unassigned' };

export type DeliveryMode = 'live' | 'queued' | 'restart' | 'skip';

/** Validates a raw delivery mode string without a type assertion. */
export function parseDeliveryMode(value: string | undefined): DeliveryMode {
  switch (value) {
    case 'live':
      return 'live';
    case 'restart':
      return 'restart';
    case 'skip':
      return 'skip';
    default:
      return 'queued';
  }
}

export interface DeliveryOption {
  readonly value: DeliveryMode;
  readonly label: string;
  readonly hint: string;
}

/** Delivery selector options for one trigger target (mirrors Go dispatch modes). */
export function deliveryOptionsForTarget(target: TriggerPreviewTarget): DeliveryOption[] {
  const options: DeliveryOption[] = [];
  if (target.supports_live_steer) {
    options.push({
      value: 'live',
      label: 'Add to current run',
      hint: 'Inject into the live turn',
    });
  }
  options.push(
    { value: 'queued', label: 'Start after this run', hint: 'Queue behind the active run' },
    { value: 'restart', label: 'Stop & start over', hint: 'Interrupt and resume fresh' },
    { value: 'skip', label: "Won't start this time", hint: 'Skip this target for this comment' },
  );
  return options;
}

/** Exact mention markdown the Go router parses (`mention://agent/<slug>`). */
export function mentionMarkdown(
  kind: 'agent' | 'squad' | 'human',
  slug: string,
  name: string,
): string {
  return `[@${name}](mention://${kind}/${slug})`;
}

/** Slugs referenced by `mention://<kind>/<slug>` tokens in a comment body. */
export function extractMentionTargets(body: string): { kind: string; slug: string }[] {
  const out: { kind: string; slug: string }[] = [];
  const re = /mention:\/\/(agent|squad|human)\/([A-Za-z0-9_.-]+)/g;
  let match: RegExpExecArray | null;
  while ((match = re.exec(body)) !== null) {
    out.push({ kind: match[1] ?? '', slug: match[2] ?? '' });
  }
  return out;
}

export function formatSpend(costUsd: number): string {
  if (!Number.isFinite(costUsd) || costUsd <= 0) return '$0.00';
  if (costUsd < 0.01) return '<$0.01';
  return `$${costUsd.toFixed(2)}`;
}

export function formatRunTokens(tokensIn: number, tokensOut: number): string {
  const total = (tokensIn || 0) + (tokensOut || 0);
  if (total >= 1000) return `${(total / 1000).toFixed(1)}k tok`;
  return `${total} tok`;
}

export function isActiveRunStatus(status: string): boolean {
  return status === 'running' || status === 'queued';
}

export interface RunTotals {
  readonly active: number;
  readonly finished: number;
  readonly spend: number;
  readonly tokens: number;
}

export function summarizeRuns(runs: readonly CanvasQueueJob[]): RunTotals {
  let active = 0;
  let finished = 0;
  let spend = 0;
  let tokens = 0;
  for (const run of runs) {
    if (isActiveRunStatus(run.status)) active += 1;
    else finished += 1;
    spend += run.cost_usd ?? 0;
    tokens += (run.tokens_in || 0) + (run.tokens_out || 0);
  }
  return { active, finished, spend, tokens };
}

export const issuePhase3Api = {
  assignIssue(
    repo: string,
    id: string,
    assignee: AssigneeSelection,
    by = '',
  ): ResultAsync<unknown, Error> {
    return withIssuesChanged(repo, () =>
      callBackend<unknown>(
        () => IssueService.Assign(repo, id, assignee.type, assignee.id, by),
        'IssueAssign',
        () => ISSUE_PHASE3_MOCK_HANDLERS.Assign([repo, id, assignee.type, assignee.id, by]),
      ),
    );
  },

  postIssueComment(
    repo: string,
    id: string,
    body: string,
    opts?: { readonly isNote?: boolean },
  ): ResultAsync<Comment, Error> {
    const isNote = opts?.isNote ?? false;
    return withIssuesChanged(repo, () =>
      callBackend<Comment>(
        async () =>
          requireNonNull(
            await IssueService.PostComment(repo, id, body, isNote, '', '', ''),
            'IssuePostComment',
          ),
        'IssuePostComment',
        () => ISSUE_PHASE3_MOCK_HANDLERS.PostComment([repo, id, body, isNote, '', '', '']),
      ),
    );
  },

  previewCommentTriggers(
    repo: string,
    id: string,
    body: string,
    isNote: boolean,
  ): ResultAsync<IssueTriggerPreview, Error> {
    return callResult<IssueTriggerPreview>(
      async () =>
        requireNonNull(
          await IssueService.PreviewCommentTriggers(repo, id, body, isNote),
          'IssuePreviewCommentTriggers',
        ),
      'IssuePreviewCommentTriggers',
      () => ISSUE_PHASE3_MOCK_HANDLERS.PreviewCommentTriggers([repo, id, body, isNote]),
    );
  },

  listIssueRuns(repo: string, id: string): ResultAsync<readonly CanvasQueueJob[], Error> {
    return callResult<readonly CanvasQueueJob[]>(
      async () => (await IssueService.ListIssueRuns(repo, id)) ?? [],
      'IssueListIssueRuns',
      () => ISSUE_PHASE3_MOCK_HANDLERS.ListIssueRuns([repo, id]),
    );
  },

  retryIssueRun(jobID: string, fresh: boolean): ResultAsync<CanvasQueueJob, Error> {
    return callResult<CanvasQueueJob>(
      async () => requireNonNull(await IssueService.RetryIssueRun(jobID, fresh), 'IssueRetryRun'),
      'IssueRetryRun',
      () => ISSUE_PHASE3_MOCK_HANDLERS.RetryIssueRun(),
    );
  },

  steerIssueRun(jobID: string, text: string): ResultAsync<void, Error> {
    return callResult<void>(
      () => IssueService.SteerIssueRun(jobID, text),
      'IssueSteerRun',
      () => ISSUE_PHASE3_MOCK_HANDLERS.SteerIssueRun(),
    );
  },

  getRunContextReceipt(jobID: string): ResultAsync<RunContextReceipt, Error> {
    return callResult<RunContextReceipt>(
      async () => requireNonNull(await IssueService.GetRunContextReceipt(jobID), 'IssueRunReceipt'),
      'IssueRunReceipt',
      () => ISSUE_PHASE3_MOCK_HANDLERS.GetRunContextReceipt([jobID]),
    );
  },

  openOrCreateIssueChat(
    repo: string,
    issueID: string,
    assignee: string,
  ): ResultAsync<{ session_id: string; board_id?: string }, Error> {
    return callResult<{ session_id: string; board_id?: string }>(
      async () => {
        const raw: unknown = await IssueService.OpenOrCreateIssueChat(repo, issueID, assignee);
        if (raw === null || typeof raw !== 'object') throw new Error('Missing issue conversation');
        const session_id: unknown = Reflect.get(raw, 'session_id');
        const board_id: unknown = Reflect.get(raw, 'board_id');
        if (
          typeof session_id !== 'string' ||
          !session_id ||
          typeof board_id !== 'string' ||
          !board_id
        )
          throw new Error('Missing issue conversation IDs');
        const out = { session_id, board_id };
        return out;
      },
      'IssueOpenChat',
      () => {
        const raw = ISSUE_PHASE3_MOCK_HANDLERS.OpenOrCreateIssueChat([repo, issueID, assignee]);
        const out: { session_id: string; board_id?: string } = {
          session_id: String(raw.session_id),
        };
        return out;
      },
    );
  },
};

export interface QuickActionForm {
  readonly name: string;
  readonly targetType: string;
  readonly targetID: string;
  readonly prompt: string;
}

function toQuickInput(form: QuickActionForm): QuickActionInput {
  return {
    Name: form.name,
    TargetType: form.targetType,
    TargetID: form.targetID,
    Prompt: form.prompt,
  };
}

export const quickActionsApi = {
  listQuickActions(includeArchived = false): ResultAsync<readonly QuickAction[], Error> {
    return callResult<readonly QuickAction[]>(
      async () => (await TeamService.ListQuickActions(includeArchived)) ?? [],
      'TeamListQuickActions',
      () => ISSUE_PHASE3_MOCK_HANDLERS.ListQuickActions([includeArchived]),
    );
  },

  createQuickAction(form: QuickActionForm): ResultAsync<QuickAction, Error> {
    const input = toQuickInput(form);
    return callResult<QuickAction>(
      async () => requireNonNull(await TeamService.CreateQuickAction(input), 'TeamCreateQA'),
      'TeamCreateQuickAction',
      () => ISSUE_PHASE3_MOCK_HANDLERS.CreateQuickAction([input]),
    );
  },

  updateQuickAction(id: string, form: QuickActionForm): ResultAsync<QuickAction, Error> {
    const input = toQuickInput(form);
    return callResult<QuickAction>(
      async () => requireNonNull(await TeamService.UpdateQuickAction(id, input), 'TeamUpdateQA'),
      'TeamUpdateQuickAction',
      () => ISSUE_PHASE3_MOCK_HANDLERS.UpdateQuickAction([id, input]),
    );
  },

  archiveQuickAction(id: string): ResultAsync<QuickAction, Error> {
    return callResult<QuickAction>(
      async () => requireNonNull(await TeamService.ArchiveQuickAction(id), 'TeamArchiveQA'),
      'TeamArchiveQuickAction',
      () => ISSUE_PHASE3_MOCK_HANDLERS.ArchiveQuickAction([id]),
    );
  },

  restoreQuickAction(id: string): ResultAsync<QuickAction, Error> {
    return callResult<QuickAction>(
      async () => requireNonNull(await TeamService.RestoreQuickAction(id), 'TeamRestoreQA'),
      'TeamRestoreQuickAction',
      () => ISSUE_PHASE3_MOCK_HANDLERS.RestoreQuickAction([id]),
    );
  },

  runQuickAction(
    actionID: string,
    repo: string,
    issueID: string,
  ): ResultAsync<CanvasQueueJob, Error> {
    return callResult<CanvasQueueJob>(
      async () =>
        requireNonNull(
          await TeamService.RunQuickAction(actionID, repo, issueID, false),
          'TeamRunQuickAction',
        ),
      'TeamRunQuickAction',
      () => ISSUE_PHASE3_MOCK_HANDLERS.RunQuickAction([actionID, repo, issueID, false]),
    );
  },
};
