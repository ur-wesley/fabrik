import { For, Show, type JSX } from 'solid-js';
import type {
  CanvasOutcome,
  CanvasQueueJob,
} from '../../../bindings/github.com/ur-wesley/fabrik/gui/models.js';
import { RichMarkdown } from '../../components/markdown';
import { FastTip, TruncateTooltip } from '../../components/ui/action-tooltip';
import { Badge } from '../../components/ui/badge';
import { Button } from '../../components/ui/button';
import { IconButton } from '../../components/ui/icon-button';
import { RowButton } from '../../components/ui/row-button';
import { StatusBadge } from '../../components/ui/status-badge';
import { StatusDot } from '../../components/ui/status-dot';
import { runStatusTone } from '../../lib/status-tone';
import type { CanvasACPSession, CanvasChatAgentId, CanvasEdge } from '../../types/canvas';
import type { SessionDiffStat } from '../../types/canvas';
import { formatTokenCount, shortModelLabel } from '../../lib/format-metrics';
import { EmptyState } from '../../components/ui/empty-state';
import { useRemotePermissions } from '../environments/use-remote-permissions';
import { Capability } from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';
import {
  threadDisplayLabel,
  threadDisplayState,
  type ThoughtThreadSummary,
} from './graph-build-links';

export interface InspectorRelatedSectionsProps {
  readonly thoughtId: string;
  readonly issueId: string | null | undefined;
  readonly issueStatus: string;
  readonly issueTitle: string;
  readonly issueAcceptance: string;
  readonly jobs: readonly CanvasQueueJob[];
  readonly linkedSessions: readonly CanvasACPSession[];
  readonly threadSummary?: ThoughtThreadSummary;
  readonly diffStat?: SessionDiffStat | null;
  readonly nodeOutcomes: readonly CanvasOutcome[];
  readonly hasEdges: boolean;
  readonly incomingEdges: readonly CanvasEdge[];
  readonly outgoingEdges: readonly CanvasEdge[];
  readonly edgePeerTitle: (id: string) => string;
  readonly onOpenIssue?: (issueId: string) => void;
  readonly onOpenJob?: (jobId: string) => void;
  readonly onOpenThreadSession?: (sessionId: string) => void;
  readonly onOpenChat?: (
    thoughtId: string,
    opts?: { readonly sessionId?: string | null; readonly agent?: CanvasChatAgentId },
  ) => void;
  readonly onRemoveOutcome: (id: string) => void;
  readonly onSelectThought?: (id: string) => void;
  readonly onDeleteEdge?: (edgeId: string) => void | Promise<void>;
}

export function InspectorRelatedSections(props: InspectorRelatedSectionsProps): JSX.Element {
  const perms = useRemotePermissions();
  return (
    <>
      <Show when={(props.issueId ?? '') !== ''}>
        <div class="mb-3 rounded-card border border-card-line bg-card p-2.5">
          <div class="mb-1 flex items-center gap-2">
            <span class="i-mdi-link-variant size-4 shrink-0 text-muted" aria-hidden="true" />
            <FastTip label={`Open issue ${props.issueId}`}>
              <Button
                variant="ghost"
                size="sm"
                onClick={() => {
                  const iid = props.issueId ?? '';
                  if (iid !== '') {
                    props.onOpenIssue?.(iid);
                  }
                }}
                class="h-auto px-1 py-0 text-code text-accent-text hover:bg-transparent hover:underline"
              >
                {props.issueId}
              </Button>
            </FastTip>
            <Show when={props.issueStatus !== ''}>
              <StatusBadge kind="issue" value={props.issueStatus} class="capitalize" />
            </Show>
          </div>
          <Show when={props.issueTitle !== ''}>
            <p class="text-body-strong">{props.issueTitle}</p>
          </Show>
          <Show when={props.issueAcceptance.trim() !== ''}>
            <div class="inspector-issue-prose mt-1">
              <RichMarkdown source={props.issueAcceptance} />
            </div>
          </Show>
        </div>
      </Show>

      <Show when={props.threadSummary !== undefined && props.onOpenThreadSession !== undefined}>
        <div class="mb-3 flex flex-col gap-1.5">
          <div class="flex items-center gap-2">
            <span class="i-mdi-hammer-wrench size-4 shrink-0 text-muted" aria-hidden="true" />
            <p class="flex-1 text-label">Build Chat</p>
          </div>
          <FastTip
            label={`Open ${props.threadSummary?.threadKind ?? 'build'} chat`}
            triggerClass="block w-full"
          >
            <RowButton
              onClick={() => props.onOpenThreadSession?.(props.threadSummary?.sessionId ?? '')}
              aria-label={`Open build chat: ${props.threadSummary ? threadDisplayLabel(threadDisplayState(props.threadSummary), props.threadSummary.threadKind) : ''}`}
              class="gap-2 rounded-card border border-card-line bg-card px-2.5 py-1.5 hover:border-accent"
            >
              <StatusDot
                tone={(() => {
                  if (props.threadSummary === undefined) {
                    return 'neutral' as const;
                  }
                  const state = threadDisplayState(props.threadSummary);
                  if (state === 'building') {
                    return 'accent' as const;
                  }
                  if (state === 'needs-input') {
                    return 'warning' as const;
                  }
                  if (state === 'failed') {
                    return 'danger' as const;
                  }
                  return 'success' as const;
                })()}
                pulse={
                  props.threadSummary !== undefined &&
                  (threadDisplayState(props.threadSummary) === 'building' ||
                    threadDisplayState(props.threadSummary) === 'needs-input')
                }
              />
              <span class="min-w-0 flex-1 truncate text-body font-medium text-fg">
                {props.threadSummary
                  ? threadDisplayLabel(
                      threadDisplayState(props.threadSummary),
                      props.threadSummary.threadKind,
                    )
                  : 'Build'}
              </span>
              <Show
                when={
                  (props.threadSummary?.diff?.additions ?? 0) +
                    (props.threadSummary?.diff?.deletions ?? 0) >
                  0
                }
              >
                <span class="tnum shrink-0 text-code text-muted">
                  +{String(props.threadSummary?.diff?.additions ?? 0)} -
                  {String(props.threadSummary?.diff?.deletions ?? 0)}
                </span>
              </Show>
              <span class="shrink-0 text-code text-accent-text">Open chat →</span>
            </RowButton>
          </FastTip>
        </div>
      </Show>

      <Show when={props.jobs.length > 0}>
        <div class="mb-2 mt-2 flex items-center gap-2">
          <span class="i-mdi-hammer-wrench size-4 shrink-0 text-muted" aria-hidden="true" />
          <p class="flex-1 text-label">Launched Builds ({props.jobs.length})</p>
        </div>
        <div class="mb-3 flex flex-col gap-1.5">
          <For each={props.jobs}>
            {(job) => (
              <FastTip label={job.title || job.id} triggerClass="block w-full">
                <RowButton
                  onClick={() => props.onOpenJob?.(job.id)}
                  class="flex-col items-stretch gap-1 rounded-card border border-card-line bg-card px-2.5 py-2 hover:border-accent"
                >
                  <div class="flex items-center gap-2">
                    <StatusDot tone={runStatusTone(job.status)} pulse={job.status === 'running'} />
                    <span class="min-w-0 flex-1 truncate text-body font-medium text-fg">
                      {job.title || `${job.kind} · ${job.id}`}
                    </span>
                    <StatusBadge kind="run" value={job.status} class="capitalize" />
                  </div>
                  <div class="tnum flex items-center gap-2 text-code text-muted">
                    <span class="capitalize">{job.kind}</span>
                    <span>·</span>
                    <TruncateTooltip title={job.model} triggerClass="min-w-0 truncate">
                      {shortModelLabel(job.model)}
                    </TruncateTooltip>
                    <Show when={job.tokens_in + job.tokens_out > 0}>
                      <span>· {formatTokenCount(job.tokens_in + job.tokens_out)} tok</span>
                    </Show>
                    <span class="ml-auto text-accent-text">Open →</span>
                  </div>
                </RowButton>
              </FastTip>
            )}
          </For>
        </div>
      </Show>

      <Show when={props.linkedSessions.length > 0}>
        <div class="mb-2 mt-2 flex items-center gap-2">
          <span class="i-mdi-forum-outline size-4 shrink-0 text-muted" aria-hidden="true" />
          <p class="flex-1 text-label">Node Chats ({props.linkedSessions.length})</p>
        </div>
        <div class="mb-3 flex flex-col gap-1.5">
          <For each={props.linkedSessions}>
            {(sess) => (
              <FastTip
                label={(sess.title ?? '').trim() !== '' ? (sess.title ?? '') : 'Open chat thread'}
                triggerClass="block w-full"
              >
                <RowButton
                  onClick={() => props.onOpenChat?.(props.thoughtId, { sessionId: sess.id })}
                  class="gap-2 rounded-card border border-card-line bg-card px-2.5 py-1.5 hover:border-accent"
                >
                  <span
                    class="i-mdi-message-text-outline size-3.5 shrink-0 text-accent"
                    aria-hidden="true"
                  />
                  <span class="min-w-0 flex-1 truncate text-body font-medium text-fg">
                    {(sess.title ?? '').trim() !== '' ? (sess.title ?? '') : 'Untitled thread'}
                  </span>
                  <span class="shrink-0 text-code text-muted">{sess.agent || 'canvas'}</span>
                </RowButton>
              </FastTip>
            )}
          </For>
        </div>
      </Show>

      <Show when={props.nodeOutcomes.length > 0}>
        <div class="mb-2 mt-2 flex items-center gap-2">
          <span class="i-mdi-call-merge size-4 shrink-0 text-muted" aria-hidden="true" />
          <p class="flex-1 text-label">Outcomes</p>
        </div>
        <div class="mb-3 flex flex-col gap-1.5">
          <For each={props.nodeOutcomes}>
            {(item) => (
              <div class="flex items-center gap-2 rounded-card border border-card-line bg-card px-2 py-1.5">
                <TruncateTooltip
                  title={item.summary}
                  triggerClass="min-w-0 flex-1 truncate text-body"
                >
                  {item.summary}
                </TruncateTooltip>
                <Badge variant="neutral" class="shrink-0 capitalize">
                  {item.status}
                </Badge>
                <IconButton
                  label="Remove outcome"
                  disabled={!perms.can(Capability.CapEdit)}
                  title={perms.deniedTitle(Capability.CapEdit)}
                  icon="i-mdi-close"
                  class="shrink-0 hover:bg-danger-bg hover:text-danger"
                  onClick={() => props.onRemoveOutcome(item.id)}
                />
              </div>
            )}
          </For>
        </div>
      </Show>

      <Show when={props.hasEdges}>
        <div class="mb-2 mt-2 flex items-center gap-2">
          <span class="i-mdi-link-variant size-4 shrink-0 text-muted" aria-hidden="true" />
          <p class="flex-1 text-label">Connected Nodes</p>
        </div>
        <div class="mb-3 flex flex-col gap-1.5">
          <For each={props.incomingEdges}>
            {(edge) => (
              <div class="flex items-center gap-2 rounded-card border border-card-line bg-card px-2 py-1.5">
                <span class="i-mdi-arrow-left size-4 shrink-0 text-muted" aria-hidden="true" />
                <FastTip label={props.edgePeerTitle(edge.from_id)} triggerClass="min-w-0 flex-1">
                  <RowButton
                    onClick={() => props.onSelectThought?.(edge.from_id)}
                    class="min-w-0 flex-1 truncate text-body hover:bg-transparent hover:text-accent-text"
                  >
                    {props.edgePeerTitle(edge.from_id)}
                  </RowButton>
                </FastTip>
                <Badge variant="neutral" class="shrink-0 capitalize">
                  {edge.kind}
                </Badge>
                <IconButton
                  label="Remove link"
                  icon="i-mdi-link-off"
                  disabled={!perms.can(Capability.CapEdit)}
                  title={perms.deniedTitle(Capability.CapEdit)}
                  class="shrink-0 hover:bg-danger-bg hover:text-danger"
                  onClick={() => {
                    void props.onDeleteEdge?.(edge.id);
                  }}
                />
              </div>
            )}
          </For>
          <For each={props.outgoingEdges}>
            {(edge) => (
              <div class="flex items-center gap-2 rounded-card border border-card-line bg-card px-2 py-1.5">
                <span class="i-mdi-arrow-right size-4 shrink-0 text-muted" aria-hidden="true" />
                <FastTip label={props.edgePeerTitle(edge.to_id)} triggerClass="min-w-0 flex-1">
                  <RowButton
                    onClick={() => props.onSelectThought?.(edge.to_id)}
                    class="min-w-0 flex-1 truncate text-body hover:bg-transparent hover:text-accent-text"
                  >
                    {props.edgePeerTitle(edge.to_id)}
                  </RowButton>
                </FastTip>
                <Badge variant="neutral" class="shrink-0 capitalize">
                  {edge.kind}
                </Badge>
                <IconButton
                  label="Remove link"
                  icon="i-mdi-link-off"
                  disabled={!perms.can(Capability.CapEdit)}
                  title={perms.deniedTitle(Capability.CapEdit)}
                  class="shrink-0 hover:bg-danger-bg hover:text-danger"
                  onClick={() => {
                    void props.onDeleteEdge?.(edge.id);
                  }}
                />
              </div>
            )}
          </For>
          <Show when={props.incomingEdges.length === 0 && props.outgoingEdges.length === 0}>
            <EmptyState variant="compact" title="No links yet" />
          </Show>
        </div>
      </Show>
    </>
  );
}
