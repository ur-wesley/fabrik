import { StatusDot } from '../../components/ui/status-dot';
import { issueStatusTone, priorityTone, toneTextClass } from '../../lib/status-tone';
import { For, type JSX, Show } from 'solid-js';
import { Badge } from '../../components/ui/badge';
import { Card } from '../../components/ui/card';
import { FastTip, TruncateTooltip } from '../../components/ui/action-tooltip';
import { cn } from '../../lib/utils';
import type { Issue } from '../../types/issue';
import { formatIssueStatusLabel, LANES, laneOfIssue } from './issue-form-model';

export interface IssueCardProps {
  readonly issue: Issue;
  readonly isReady?: boolean;
  readonly isSelected?: boolean;
  readonly trailing?: JSX.Element;
  readonly onSelect: (id: string) => void;
}

export function boardCardDomId(issueId: string): string {
  return `board-card-${issueId}`;
}

/** Line 1 (shared): priority pip + title clamp-2 + Ready dot + optional trailing controls. */
function IssueTitleLine(props: {
  readonly issue: Issue;
  readonly isReady?: boolean;
  readonly trailing?: JSX.Element;
}): JSX.Element {
  return (
    <div class="flex items-start gap-1.5 min-w-0">
      <StatusDot tone={priorityTone(props.issue.priority)} class="mt-1" />
      <TruncateTooltip
        title={props.issue.title}
        triggerClass="text-body text-card-fg line-clamp-2 leading-snug flex-1 min-w-0"
      >
        {props.issue.title}
      </TruncateTooltip>
      {props.isReady === true && (
        <FastTip label="Ready for agent pickup" triggerClass="shrink-0 mt-1">
          <StatusDot tone="success" label="Ready" class="size-1.5" />
        </FastTip>
      )}
      <Show when={props.trailing !== undefined}>
        <div class="flex shrink-0 items-center gap-1">{props.trailing}</div>
      </Show>
    </div>
  );
}

/** Line 2 (shared): id + kind + status inline + compact labels + assignee initial circle. */
function IssueMetaLine(props: { readonly issue: Issue }): JSX.Element {
  const rawAssignee = () => (props.issue.assignee === undefined ? '' : props.issue.assignee.trim());
  const visibleLabels = () => (props.issue.labels ?? []).slice(0, 2);
  return (
    <div class="flex items-center gap-1.5 text-meta min-w-0">
      <span class="text-code font-semibold text-muted shrink-0">{props.issue.id}</span>
      <TruncateTooltip
        title={props.issue.kind}
        triggerClass="capitalize text-muted truncate min-w-0"
      >
        {props.issue.kind}
      </TruncateTooltip>
      <span class={cn('shrink-0', toneTextClass(issueStatusTone(props.issue.status)))}>
        {formatIssueStatusLabel(props.issue.status)}
      </span>
      <Show when={visibleLabels().length > 0}>
        <div class="flex items-center gap-1 min-w-0 overflow-hidden">
          <For each={visibleLabels()}>
            {(lbl) => (
              <Badge variant="neutral" class="min-w-0 max-w-full truncate px-1.5">
                {lbl}
              </Badge>
            )}
          </For>
        </div>
      </Show>
      {rawAssignee() !== '' && (
        <FastTip label={rawAssignee()}>
          <span class="ml-auto size-4 rounded-pill flex items-center justify-center text-meta font-semibold bg-accent/15 text-accent-text shrink-0">
            {rawAssignee().charAt(0).toUpperCase()}
          </span>
        </FastTip>
      )}
    </div>
  );
}

export interface IssueListRowProps {
  readonly issue: Issue;
  readonly isReady?: boolean;
  readonly isSelected?: boolean;
  readonly onSelect: (id: string) => void;
}

/** Strict list grid (Linear-style): status icon, id, title, kind, status, pri pip, assignee.
    6 cols on small screens (kind hidden), 7 cols on md+ so every x stays stable. */
const LIST_GRID =
  'grid grid-cols-[20px_76px_minmax(0,1fr)_96px_20px_24px] md:grid-cols-[20px_76px_minmax(0,1fr)_88px_104px_20px_24px] items-center gap-2 px-2.5';

/** List header: same grid as rows, anchors every column. Top-only (group subheaders keep counts). */
export function ListHeaderRow(): JSX.Element {
  return (
    <div
      class={cn(
        LIST_GRID,
        'h-7 sticky top-0 z-[2] bg-sunken text-label border-b border-line-subtle',
      )}
      aria-hidden="true"
    >
      <span />
      <span class="truncate">ID</span>
      <span class="truncate">Title</span>
      <span class="hidden md:block truncate">Kind</span>
      <span class="truncate">Status</span>
      <span class="text-center truncate">Pri</span>
      <span class="text-center truncate">Assignee</span>
    </div>
  );
}

/** List-mode row: strict 7-col grid so id/kind/status/pri/assignee share the same x every row. */
export function IssueListRow(props: IssueListRowProps): JSX.Element {
  const laneIcon = () => {
    const lane = laneOfIssue(props.issue.status, props.isReady === true);
    return LANES.find((l) => l.key === lane)?.icon ?? 'i-mdi-folder-open-outline';
  };
  const rawAssignee = () => {
    const a = props.issue.assignee === undefined ? '' : props.issue.assignee.trim();
    return a;
  };
  const isReady = () => props.isReady === true;
  return (
    <div
      id={boardCardDomId(props.issue.id)}
      role="button"
      tabIndex={-1}
      aria-label={`Open issue ${props.issue.title}`}
      onClick={() => {
        props.onSelect(props.issue.id);
      }}
      onKeyDown={(event) => {
        if (event.key === 'Enter' || event.key === ' ') {
          event.preventDefault();
          props.onSelect(props.issue.id);
        }
      }}
      class={cn(
        LIST_GRID,
        'h-9 cursor-pointer transition-fast',
        props.isSelected === true
          ? 'border-l-2 border-l-accent bg-accent/10'
          : 'hover:bg-raised/60',
      )}
    >
      <FastTip label={isReady() ? `Ready · ${props.issue.title}` : props.issue.title}>
        <span
          class={cn(
            laneIcon(),
            'size-3.5 shrink-0 justify-self-center',
            isReady() ? 'rounded-pill ring-1 ring-success text-success' : 'text-muted',
          )}
          aria-hidden="true"
        />
      </FastTip>
      <TruncateTooltip title={props.issue.id} triggerClass="text-code text-muted truncate">
        {props.issue.id}
      </TruncateTooltip>
      <TruncateTooltip title={props.issue.title} triggerClass="min-w-0 truncate text-body">
        {props.issue.title}
      </TruncateTooltip>
      <TruncateTooltip
        title={props.issue.kind}
        triggerClass="hidden md:block text-meta text-muted truncate capitalize"
      >
        {props.issue.kind}
      </TruncateTooltip>
      <TruncateTooltip
        title={formatIssueStatusLabel(props.issue.status)}
        triggerClass={cn('text-meta truncate', toneTextClass(issueStatusTone(props.issue.status)))}
      >
        {formatIssueStatusLabel(props.issue.status)}
      </TruncateTooltip>
      <FastTip label={`Priority ${props.issue.priority}`}>
        <span class="flex items-center justify-center" aria-hidden="true">
          <StatusDot tone={priorityTone(props.issue.priority)} class="size-1.5" />
        </span>
      </FastTip>
      {rawAssignee() !== '' ? (
        <FastTip label={rawAssignee()}>
          <span class="size-5 rounded-pill flex items-center justify-center text-meta font-semibold bg-accent/15 text-accent-text shrink-0 justify-self-center">
            {rawAssignee().charAt(0).toUpperCase()}
          </span>
        </FastTip>
      ) : (
        <span class="size-5 justify-self-center" aria-hidden="true" />
      )}
    </div>
  );
}

/** Board card: 2-line compact (title line + meta line), no shadow/blur. */
export function IssueCard(props: IssueCardProps): JSX.Element {
  return (
    <Card
      id={boardCardDomId(props.issue.id)}
      onClick={() => {
        props.onSelect(props.issue.id);
      }}
      class={cn(
        'flex flex-col gap-1 p-1.5 cursor-pointer transition-colors hover:border-accent hover:bg-panel/50',
        props.isSelected === true && 'border-accent ring-1 ring-accent',
      )}
    >
      <IssueTitleLine issue={props.issue} isReady={props.isReady} trailing={props.trailing} />
      <IssueMetaLine issue={props.issue} />
    </Card>
  );
}
