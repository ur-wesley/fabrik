import { createSignal, For, type JSX, Show } from 'solid-js';
import type { CanvasQueueJob } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import type { AgentWorkload, AssigneeSelection, QuickAction } from '../../lib/api';
import { EMPTY_ASSIGNEE } from '../../lib/api';
import { Badge } from '../../components/ui/badge';
import { Button } from '../../components/ui/button';
import { IconButton } from '../../components/ui/icon-button';
import { Input } from '../../components/ui/input';
import { RowButton } from '../../components/ui/row-button';
import { SelectField } from '../../components/ui/select';
import { FastTip, TruncateTooltip } from '../../components/ui/action-tooltip';
import type { CanvasThought } from '../../types/canvas';
import { formatTokenCount, shortModelLabel } from '../../lib/token-format';
import { MetaRow, SectionTitle } from './detail-sections';
import { formatDateTime } from './detail-helpers';
import { parseAssigneeType } from '../../types/issue';
import {
  ISSUE_KIND_OPTIONS,
  ISSUE_PRIORITY_OPTIONS,
  ISSUE_STATUS_OPTIONS,
  parseIssueKind,
  parseIssuePriority,
  tierOfKind,
} from './issue-form-model';
import type { IssueDetail, UpdateIssueInput } from '../../types/issue';
import { EmptyState } from '../../components/ui/empty-state';
import { AssigneePicker, type PickerAgent, type PickerSquad } from './assignee-picker';
import { IssueExecutionLog } from './issue-execution-log';
import { IssueWakeupsPanel } from './issue-wakeups-panel';
import { QuickActionsStrip } from './quick-actions-strip';

function jobBadgeVariant(status: string): 'info' | 'success' | 'danger' | 'neutral' {
  if (status === 'running') return 'info';
  if (status === 'done') return 'success';
  if (status === 'failed' || status === 'error') return 'danger';
  return 'neutral';
}

export interface DetailSidebarProps {
  readonly detail: IssueDetail;
  readonly blockersCount: number;
  readonly busy?: boolean;
  readonly onOpen: (id: string) => void;
  readonly onTransition?: (status: string) => void;
  readonly onUpdate?: (input: UpdateIssueInput) => void;
  readonly linkedThoughts?: readonly CanvasThought[];
  readonly linkedJobs?: readonly CanvasQueueJob[];
  readonly onOpenThought?: (thoughtId: string) => void;
  readonly onOpenJob?: (jobId: string) => void;
  readonly onEnqueueBuild?: (issueId: string) => void;
  readonly onOpenRoot?: (issueId: string) => void;
  readonly assigneeValue?: AssigneeSelection;
  readonly agents?: readonly PickerAgent[];
  readonly squads?: readonly PickerSquad[];
  readonly workloads?: readonly AgentWorkload[];
  readonly projectLeadLabel?: string;
  readonly onAssign?: (next: AssigneeSelection) => void;
  readonly onDiscussInChat?: () => void;
  readonly runs?: readonly CanvasQueueJob[];
  readonly runsLoading?: boolean;
  readonly busyJobId?: string | null;
  readonly onStopRun?: (jobId: string) => void;
  readonly onRetryRun?: (jobId: string, fresh: boolean) => void;
  readonly quickActions?: readonly QuickAction[];
  readonly quickActionsLoading?: boolean;
  readonly busyQuickActionId?: string | null;
  readonly onRunQuickAction?: (actionId: string) => void;
  readonly repo?: string;
}

/** Sidebar properties: inline status/priority/kind/labels + relationships + timeline. */
export function DetailSidebar(props: DetailSidebarProps): JSX.Element {
  const [newLabel, setNewLabel] = createSignal('');
  const parentId = (): string => props.detail.parent_id ?? props.detail.parent ?? '';
  const labels = (): readonly string[] => props.detail.labels ?? [];

  const handleAddLabel = (): void => {
    const clean = newLabel().trim().toLowerCase();
    if (clean === '' || props.onUpdate === undefined) return;
    if (labels().includes(clean)) {
      setNewLabel('');
      return;
    }
    props.onUpdate({ labels: [...labels(), clean] });
    setNewLabel('');
  };

  const handleRemoveLabel = (target: string): void => {
    if (props.onUpdate === undefined) return;
    props.onUpdate({ labels: labels().filter((l) => l !== target) });
  };

  return (
    <>
      <div>
        <SectionTitle quiet icon="i-mdi-information-outline" label="Properties" />
        <MetaRow label="ID">
          <span class="text-code">{props.detail.id}</span>
        </MetaRow>
        <MetaRow label="Tier">
          <Badge variant={tierOfKind(props.detail.kind) === 'human' ? 'purple' : 'info'}>
            {tierOfKind(props.detail.kind) === 'human' ? 'Product (Human)' : 'Task (Agent)'}
          </Badge>
        </MetaRow>
        <MetaRow label="Status">
          <Show
            when={props.onTransition !== undefined}
            fallback={
              <Badge variant="info" class="capitalize">
                {props.detail.status}
              </Badge>
            }
          >
            <SelectField
              aria-label="Ticket status"
              title="Change workflow status"
              value={props.detail.status}
              disabled={props.busy}
              onChange={(next) => props.onTransition?.(next)}
              options={ISSUE_STATUS_OPTIONS}
              class="h-7 px-2 text-body"
            />
          </Show>
        </MetaRow>
        <MetaRow label="Priority">
          <Show
            when={props.onUpdate !== undefined}
            fallback={<Badge variant="neutral">P{props.detail.priority}</Badge>}
          >
            <SelectField
              aria-label="Ticket priority"
              title="Change priority"
              value={String(props.detail.priority)}
              disabled={props.busy}
              onChange={(next) => props.onUpdate?.({ priority: parseIssuePriority(next) })}
              options={ISSUE_PRIORITY_OPTIONS}
              class="h-7 px-2 text-body"
            />
          </Show>
        </MetaRow>
        <MetaRow label="Kind">
          <Show
            when={props.onUpdate !== undefined}
            fallback={
              <Badge variant="purple" class="capitalize">
                {props.detail.kind}
              </Badge>
            }
          >
            <SelectField
              aria-label="Ticket kind"
              title="Change kind"
              value={props.detail.kind}
              disabled={props.busy}
              onChange={(next) => props.onUpdate?.({ kind: parseIssueKind(next) })}
              options={ISSUE_KIND_OPTIONS}
              class="h-7 px-2 text-body"
            />
          </Show>
        </MetaRow>
        <MetaRow label="Assignee">
          <Show
            when={props.onAssign !== undefined}
            fallback={<span>{props.detail.assignee ?? props.detail.owner ?? 'Unassigned'}</span>}
          >
            <AssigneePicker
              value={
                props.assigneeValue ??
                (props.detail.assignee !== undefined && props.detail.assignee !== ''
                  ? {
                      type: parseAssigneeType(props.detail.assignee_type),
                      id: props.detail.assignee,
                      label: props.detail.assignee,
                    }
                  : EMPTY_ASSIGNEE)
              }
              agents={props.agents ?? []}
              squads={props.squads ?? []}
              workloads={props.workloads}
              projectLeadLabel={props.projectLeadLabel}
              disabled={props.busy}
              onSelect={(next) => props.onAssign?.(next)}
            />
          </Show>
        </MetaRow>
        <Show
          when={
            props.detail.status === 'backlog' &&
            ((props.assigneeValue?.type ?? props.detail.assignee_type ?? '') === 'agent' ||
              (props.assigneeValue?.type ?? props.detail.assignee_type ?? '') === 'squad')
          }
        >
          <p class="mt-1 text-meta italic text-muted">
            Backlog — move to Open to start{' '}
            {props.assigneeValue?.label ?? props.detail.assignee ?? 'the assignee'}
          </p>
        </Show>
        <Show when={props.onDiscussInChat !== undefined}>
          <div class="mt-1.5">
            <FastTip label="Open or create the issue chat" triggerClass="w-full">
              <Button
                variant="secondary"
                size="sm"
                onClick={() => props.onDiscussInChat?.()}
                class="w-full justify-center"
              >
                <span class="i-mdi-forum-outline size-3.5" aria-hidden="true" />
                <span>Discuss in Chat</span>
              </Button>
            </FastTip>
          </div>
        </Show>
        <Show when={props.detail.reporter !== undefined && props.detail.reporter !== ''}>
          <MetaRow label="Reporter">
            <span>{props.detail.reporter ?? ''}</span>
          </MetaRow>
        </Show>
        <Show when={parentId() !== ''}>
          <MetaRow label="Parent">
            <FastTip label="Open parent ticket">
              <Button
                variant="ghost"
                size="sm"
                onClick={() => props.onOpen(parentId())}
                class="h-auto px-1 py-0 text-code text-accent-text hover:underline"
              >
                {parentId()}
              </Button>
            </FastTip>
          </MetaRow>
        </Show>
        <Show when={props.detail.ready !== undefined}>
          <MetaRow label="Ready">
            <Badge variant={props.detail.ready === true ? 'success' : 'neutral'}>
              {props.detail.ready === true ? 'Ready' : 'Not ready'}
            </Badge>
          </MetaRow>
        </Show>
      </div>

      <div>
        <SectionTitle quiet icon="i-mdi-tag-outline" label="Labels" count={labels().length} />
        <div class="flex flex-wrap gap-1 mb-1.5">
          <Show
            when={labels().length > 0}
            fallback={<span class="text-meta italic text-muted">No labels</span>}
          >
            <For each={labels()}>
              {(lbl) => (
                <Badge variant="neutral" class="gap-0.5 pr-0.5 text-fg">
                  <span>{lbl}</span>
                  <Show when={props.onUpdate !== undefined}>
                    <IconButton
                      icon="i-mdi-close"
                      label={`Remove label ${lbl}`}
                      tooltip={false}
                      variant="ghost"
                      size="sm"
                      onClick={() => handleRemoveLabel(lbl)}
                      class="size-4 hover:text-danger"
                    />
                  </Show>
                </Badge>
              )}
            </For>
          </Show>
        </div>
        <Show when={props.onUpdate !== undefined}>
          <form
            class="flex gap-1"
            onSubmit={(e) => {
              e.preventDefault();
              handleAddLabel();
            }}
          >
            <Input
              aria-label="Add label"
              placeholder="Add label…"
              value={newLabel()}
              disabled={props.busy}
              onInput={(e) => setNewLabel(e.currentTarget.value)}
              class="h-7 flex-1 text-body"
            />
            <Button
              type="submit"
              size="sm"
              variant="secondary"
              disabled={props.busy || newLabel().trim() === ''}
              class="h-7 px-2 text-body"
            >
              Add
            </Button>
          </form>
        </Show>
      </div>

      <div>
        <SectionTitle quiet icon="i-mdi-graph-outline" label="Relationships" />
        <MetaRow label="Dependencies">
          <span class="text-code">
            {Math.max(props.blockersCount, props.detail.dependency_count)}
          </span>
        </MetaRow>
        <MetaRow label="Dependents">
          <span class="text-code">
            {Math.max(props.detail.dependents.length, props.detail.dependent_count)}
          </span>
        </MetaRow>
        <MetaRow label="Comments">
          <span class="text-code">
            {Math.max(props.detail.comments.length, props.detail.comment_count)}
          </span>
        </MetaRow>
      </div>

      <Show
        when={
          formatDateTime(props.detail.created_at) !== null ||
          formatDateTime(props.detail.started_at) !== null ||
          formatDateTime(props.detail.updated_at) !== null ||
          formatDateTime(props.detail.closed_at) !== null
        }
      >
        <div>
          <SectionTitle quiet icon="i-mdi-clock-outline" label="Timeline" />
          <Show when={formatDateTime(props.detail.created_at) !== null}>
            <MetaRow label="Created">
              <span>{formatDateTime(props.detail.created_at) ?? ''}</span>
            </MetaRow>
          </Show>
          <Show when={formatDateTime(props.detail.started_at) !== null}>
            <MetaRow label="Started">
              <span>{formatDateTime(props.detail.started_at) ?? ''}</span>
            </MetaRow>
          </Show>
          <Show when={formatDateTime(props.detail.updated_at) !== null}>
            <MetaRow label="Updated">
              <span>{formatDateTime(props.detail.updated_at) ?? ''}</span>
            </MetaRow>
          </Show>
          <Show when={formatDateTime(props.detail.closed_at) !== null}>
            <MetaRow label="Closed">
              <span>{formatDateTime(props.detail.closed_at) ?? ''}</span>
            </MetaRow>
          </Show>
        </div>
      </Show>

      <div>
        <SectionTitle
          quiet
          icon="i-mdi-graph-outline"
          label="Canvas Nodes"
          count={(props.linkedThoughts ?? []).length}
        />
        <Show
          when={(props.linkedThoughts ?? []).length > 0}
          fallback={
            <Show
              when={props.onOpenRoot !== undefined}
              fallback={<EmptyState variant="compact" title="No Canvas node linked yet" />}
            >
              <Button
                variant="secondary"
                size="sm"
                onClick={() => props.onOpenRoot?.(props.detail.id)}
                class="w-full justify-center"
              >
                <span class="i-mdi-source-commit-start size-3.5" aria-hidden="true" />
                <span>Open on Canvas</span>
              </Button>
            </Show>
          }
        >
          <div class="flex flex-col gap-1.5">
            <For each={props.linkedThoughts ?? []}>
              {(th) => (
                <FastTip
                  label={`Open Canvas node ${th.title || th.id}`}
                  triggerClass="w-full min-w-0"
                >
                  <RowButton
                    type="button"
                    onClick={() => props.onOpenThought?.(th.id)}
                    class="w-full min-w-0 cursor-pointer gap-2 rounded-card border border-card-line bg-card px-2 py-1.5 text-body transition-fast hover:border-accent"
                  >
                    <Badge variant="neutral" class="shrink-0 capitalize">
                      {th.kind}
                    </Badge>
                    <TruncateTooltip
                      title={th.title || th.id}
                      triggerClass="min-w-0 flex-1 truncate font-medium text-fg"
                    >
                      {th.title || th.id}
                    </TruncateTooltip>
                    <span
                      class="i-mdi-arrow-top-right size-3.5 shrink-0 text-muted"
                      aria-hidden="true"
                    />
                  </RowButton>
                </FastTip>
              )}
            </For>
          </div>
        </Show>
      </div>

      <Show when={props.runs !== undefined || props.runsLoading === true}>
        <IssueExecutionLog
          issueId={props.detail.id}
          runs={props.runs ?? []}
          loading={props.runsLoading}
          busyJobId={props.busyJobId}
          onOpenJob={props.onOpenJob}
          onStop={props.onStopRun}
          onRetry={props.onRetryRun}
        />
      </Show>

      <Show
        when={
          props.onRunQuickAction !== undefined &&
          (props.quickActionsLoading === true || (props.quickActions ?? []).length > 0)
        }
      >
        <QuickActionsStrip
          actions={props.quickActions ?? []}
          loading={props.quickActionsLoading}
          busyActionId={props.busyQuickActionId}
          onRun={(id) => props.onRunQuickAction?.(id)}
        />
      </Show>

      <Show when={(props.repo ?? '').trim() !== ''}>
        <IssueWakeupsPanel repo={props.repo ?? ''} issueId={props.detail.id} />
      </Show>

      <div>
        <SectionTitle
          quiet
          icon="i-mdi-hammer-wrench"
          label="Launched Builds"
          count={(props.linkedJobs ?? []).length}
        />
        <div class="flex flex-col gap-1.5">
          <For each={props.linkedJobs ?? []}>
            {(job) => (
              <FastTip
                label={`Open build job ${job.title || `${job.kind} · ${job.id}`}`}
                triggerClass="w-full min-w-0"
              >
                <RowButton
                  type="button"
                  onClick={() => props.onOpenJob?.(job.id)}
                  class="w-full min-w-0 cursor-pointer flex-col items-stretch gap-0.5 rounded-card border border-card-line bg-card px-2 py-1.5 text-body transition-fast hover:border-accent"
                >
                  <div class="flex w-full min-w-0 items-center gap-1.5">
                    <Badge variant={jobBadgeVariant(job.status)} class="shrink-0 capitalize">
                      {job.status}
                    </Badge>
                    <TruncateTooltip
                      title={job.title || job.id}
                      triggerClass="min-w-0 flex-1 truncate font-medium text-fg"
                    >
                      {job.title || `${job.kind} · ${job.id}`}
                    </TruncateTooltip>
                  </div>
                  <TruncateTooltip
                    title={`${job.kind} · ${shortModelLabel(job.model)}${job.tokens_in + job.tokens_out > 0 ? ` · ${formatTokenCount(job.tokens_in + job.tokens_out)} tok` : ''}`}
                    triggerClass="tnum block w-full truncate text-code text-muted"
                  >
                    {job.kind} · {shortModelLabel(job.model)}
                    <Show when={job.tokens_in + job.tokens_out > 0}>
                      {' · '}
                      {formatTokenCount(job.tokens_in + job.tokens_out)} tok
                    </Show>
                  </TruncateTooltip>
                </RowButton>
              </FastTip>
            )}
          </For>
          <Show when={props.onEnqueueBuild !== undefined}>
            <FastTip label={`Enqueue build for ${props.detail.id}`} triggerClass="w-full">
              <Button
                variant="secondary"
                size="sm"
                onClick={() => props.onEnqueueBuild?.(props.detail.id)}
                class="w-full justify-center"
              >
                <span class="i-mdi-hammer-wrench size-3.5" aria-hidden="true" />
                <span>Enqueue Build</span>
              </Button>
            </FastTip>
          </Show>
        </div>
      </div>
    </>
  );
}
