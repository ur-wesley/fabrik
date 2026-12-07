import { toast } from 'solid-sonner';
import { writeClipboardText } from '../../lib/clipboard';
import type { CanvasQueueJob } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import type { CanvasThought } from '../../types/canvas';
import type { Issue } from '../../types/issue';
import { isClosedIssueStatus } from './task-model';

export interface TaskTableActions {
  readonly onClaim: (id: string) => void;
  readonly onUnclaim: (id: string) => void;
  readonly onEnqueue: (id: string) => void;
  readonly onOpenRoot: (id: string) => void;
  readonly onTransition: (id: string, status: string) => void;
  readonly onClose: (id: string) => void;
  readonly onDiscuss?: (id: string) => void;
}

export interface TaskMenuContext {
  readonly issue: Issue;
  readonly hasBoard: boolean;
  readonly latestJob?: CanvasQueueJob;
  readonly linkedThought?: CanvasThought;
}

export interface TaskMenuHandlers {
  readonly onOpen: (id: string) => void;
  readonly onCopyId: (id: string) => void;
  readonly onOpenJob?: (jobId: string) => void;
  readonly onOpenThought?: (thoughtId: string) => void;
  readonly actions: TaskTableActions;
}

export interface TaskMenuStatusItem {
  readonly id: string;
  readonly status: string;
  readonly label: string;
  readonly iconClass: string;
  readonly current: boolean;
}

export type TaskMenuEntry =
  | {
      readonly kind: 'item';
      readonly id: string;
      readonly label: string;
      readonly iconClass: string;
      readonly shortcut?: string;
      readonly variant?: 'default' | 'destructive';
      readonly disabled?: boolean;
      readonly onSelect: () => void;
    }
  | {
      readonly kind: 'submenu';
      readonly id: string;
      readonly label: string;
      readonly iconClass: string;
      readonly items: readonly TaskMenuStatusItem[];
      readonly onSelectStatus: (status: string) => void;
    }
  | {
      readonly kind: 'separator';
      readonly id: string;
    };

export const STATUS_MOVE_OPTIONS: readonly {
  readonly status: string;
  readonly label: string;
  readonly iconClass: string;
}[] = [
  { status: 'backlog', label: 'Backlog', iconClass: 'i-mdi-tray-full' },
  { status: 'open', label: 'Open (Ready)', iconClass: 'i-mdi-check-circle-outline' },
  { status: 'active', label: 'In Progress', iconClass: 'i-mdi-progress-wrench' },
  { status: 'in_review', label: 'In Review', iconClass: 'i-mdi-eye-check-outline' },
  { status: 'needs_testing', label: 'Needs Testing', iconClass: 'i-mdi-flask-outline' },
  { status: 'blocked', label: 'Blocked', iconClass: 'i-mdi-alert-octagon-outline' },
];

export function isIssueClaimed(issue: Issue): boolean {
  const assignee = (issue.assignee ?? '').trim();
  const s = issue.status.toLowerCase();
  return assignee !== '' || s === 'active' || s === 'in_progress' || s === 'wip';
}

export function isCurrentIssueStatus(issueStatus: string, targetStatus: string): boolean {
  const current = issueStatus.toLowerCase();
  if (targetStatus === 'active') {
    return current === 'active' || current === 'in_progress' || current === 'wip';
  }
  return current === targetStatus;
}

export function copyIssueIdToClipboard(id: string): void {
  void writeClipboardText(id)
    .then(() => {
      toast.success('Issue ID copied');
    })
    .catch(() => {
      toast.error('Copy failed');
    });
}

export function buildTaskMenuEntries(
  ctx: TaskMenuContext,
  handlers: TaskMenuHandlers,
): readonly TaskMenuEntry[] {
  const { issue, hasBoard, latestJob, linkedThought } = ctx;
  const closed = isClosedIssueStatus(issue.status);
  const claimed = isIssueClaimed(issue);

  const entries: TaskMenuEntry[] = [
    {
      kind: 'item',
      id: 'open',
      label: 'Open details',
      iconClass: 'i-mdi-open-in-new',
      shortcut: 'Enter',
      onSelect: () => handlers.onOpen(issue.id),
    },
    {
      kind: 'item',
      id: 'copy-id',
      label: 'Copy issue ID',
      iconClass: 'i-mdi-content-copy',
      onSelect: () => handlers.onCopyId(issue.id),
    },
    { kind: 'separator', id: 'sep-workflow' },
    claimed
      ? {
          kind: 'item',
          id: 'unclaim',
          label: 'Unclaim',
          iconClass: 'i-mdi-account-minus-outline',
          disabled: closed,
          onSelect: () => handlers.actions.onUnclaim(issue.id),
        }
      : {
          kind: 'item',
          id: 'claim',
          label: 'Claim',
          iconClass: 'i-mdi-account-plus-outline',
          disabled: closed,
          onSelect: () => handlers.actions.onClaim(issue.id),
        },
    {
      kind: 'item',
      id: 'enqueue',
      label: 'Enqueue build',
      iconClass: 'i-mdi-hammer-wrench',
      disabled: !hasBoard || closed,
      onSelect: () => handlers.actions.onEnqueue(issue.id),
    },
    linkedThought !== undefined
      ? {
          kind: 'item',
          id: 'focus-canvas',
          label: `Focus Canvas node (${linkedThought.kind})`,
          iconClass: 'i-mdi-graph-outline',
          onSelect: () => handlers.onOpenThought?.(linkedThought.id),
        }
      : {
          kind: 'item',
          id: 'open-root',
          label: 'Open as root node in graph',
          iconClass: 'i-mdi-source-commit-start',
          disabled: !hasBoard,
          onSelect: () => handlers.actions.onOpenRoot(issue.id),
        },
  ];

  if (latestJob !== undefined) {
    entries.push({
      kind: 'item',
      id: 'open-job',
      label: `Open ${latestJob.kind} build (${latestJob.status})`,
      iconClass: 'i-mdi-pulse',
      onSelect: () => handlers.onOpenJob?.(latestJob.id),
    });
  }

  if (handlers.actions.onDiscuss !== undefined) {
    entries.push({
      kind: 'item',
      id: 'discuss',
      label: 'Discuss in Chat',
      iconClass: 'i-mdi-forum-outline',
      onSelect: () => handlers.actions.onDiscuss?.(issue.id),
    });
  }

  entries.push(
    { kind: 'separator', id: 'sep-status' },
    {
      kind: 'submenu',
      id: 'move-status',
      label: 'Move to status',
      iconClass: 'i-mdi-swap-horizontal',
      items: STATUS_MOVE_OPTIONS.map((opt) => ({
        id: `status-${opt.status}`,
        status: opt.status,
        label: opt.label,
        iconClass: opt.iconClass,
        current: isCurrentIssueStatus(issue.status, opt.status),
      })),
      onSelectStatus: (status) => handlers.actions.onTransition(issue.id, status),
    },
    { kind: 'separator', id: 'sep-close' },
    {
      kind: 'item',
      id: 'close',
      label: 'Close issue',
      iconClass: 'i-mdi-check-circle-outline',
      variant: 'destructive',
      disabled: closed,
      onSelect: () => handlers.actions.onClose(issue.id),
    },
  );

  return entries;
}
