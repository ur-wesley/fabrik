/* oxlint-disable eslint/max-lines -- GraphCard owns card chrome, swarm pill/dim states, quick actions and context menu wiring. */
import { Badge } from '../../components/ui/badge';
import { Button } from '../../components/ui/button';
import { IconButton } from '../../components/ui/icon-button';
import { RowButton } from '../../components/ui/row-button';
import { StatusDot } from '../../components/ui/status-dot';
import { issueStatusTone, kindTone, toneBadgeVariant, toneTextClass } from '../../lib/status-tone';
import { Show, splitProps, type JSX } from 'solid-js';
import type { CanvasQueueJob } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models.js';
import { FastTip, TruncateTooltip } from '../../components/ui/action-tooltip';
import { ContextMenuRoot, ContextMenuTrigger } from '../../components/ui/context-menu';
import { writeClipboardText } from '../../lib/clipboard';
import { cn } from '../../lib/utils';
import type { CanvasEdge, CanvasThought } from '../../types/canvas';
import { normalizeCardType } from '../../types/canvas';
import { toast } from 'solid-sonner';
import { parseFileRefs } from '../chats/chats-types';
import type {
  SubtreeBuildProgress,
  ThoughtBuildSummary,
  ThoughtThreadSummary,
} from './graph-build-links';
import type { DoneCandidate } from './done-candidates';
import type { SwarmTarget, ThoughtSwarmSummary } from './graph-swarm-links';
import { GraphCardActions } from './graph-card-actions';
import { GraphCardStatus, SubtreeProgressPill } from './graph-card-status';
import { GraphNodeContextMenu, type GraphNodeMenuMove } from './graph-node-context-menu';
import {
  GraphNodeMultiContextMenu,
  type GraphNodeMultiContextMenuProps,
} from './graph-node-multi-context-menu';
import { hasIssue, kindIcon, providerOf, thoughtTitle } from './graph-card-meta';
import { collectSubtreeIds, recommendedPostBuildState } from './graph-tree-ops';
import { useRemotePermissions } from '../environments/use-remote-permissions';
import { Capability } from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';

export interface GraphCardProps {
  readonly thought: CanvasThought;
  readonly edges?: readonly CanvasEdge[];
  readonly selected?: boolean;
  readonly multiSelected?: boolean;
  readonly connectArmed?: boolean;
  readonly dragging?: boolean;
  readonly running?: boolean;
  readonly livePhase?: string;
  readonly hasChildren?: boolean;
  readonly foldedCount?: number;
  readonly chatCount?: number;
  readonly chatStreaming?: boolean;
  readonly buildSummary?: ThoughtBuildSummary;
  readonly threadSummary?: ThoughtThreadSummary;
  readonly subtreeProgress?: SubtreeBuildProgress;
  readonly doneCandidate?: DoneCandidate;
  readonly swarmSummary?: ThoughtSwarmSummary;
  readonly swarmDimmed?: boolean;
  readonly swarmLens?: boolean;
  readonly swarmTargets?: readonly SwarmTarget[];
  readonly onOpenSwarm?: (thoughtId: string) => void;
  readonly onRunWithSwarm?: (agentRef: string) => void;
  readonly onDismissDone?: (id: string) => void;
  readonly class?: string;
  readonly onSelect?: (id: string) => void;
  readonly onToggleSelect?: (id: string) => void;
  readonly onOpenChat?: (id: string) => void;
  readonly onDiscuss?: (id: string) => void;
  readonly onAddTask?: (id: string) => void;
  readonly onMakeFeature?: (id: string) => void;
  readonly onSplit?: (id: string) => void;
  readonly onRollup?: (id: string) => void;
  readonly onMaterialize?: (id: string) => void;
  readonly onBuild?: (id: string) => void;
  readonly onToggleFold?: (id: string) => void;
  readonly onVerify?: (id: string) => void;
  readonly onInspectDiff?: (job: CanvasQueueJob) => void;
  readonly onShipArchive?: (id: string) => void;
  readonly onArchiveTree?: (id: string) => void;
  readonly onDebugFailed?: (id: string) => void;
  readonly onOpenJob?: (jobId: string) => void;
  readonly onOpenThread?: (sessionId: string) => void;
  readonly onOpenIssue?: (issueId: string) => void;
  readonly onOpenGantt?: (id: string) => void;
  readonly onDelete?: (id: string) => void;
  readonly onSelectSubtree?: (ids: readonly string[]) => void;
  readonly moveMenu?: (id: string) => GraphNodeMenuMove | undefined;
  readonly multiMenu?: GraphNodeMultiContextMenuProps;
  readonly copyFeedback?: (message: string) => void;
}

/**
 * Polymorphic Loop Factory canvas node. Flat `border-card-line bg-card`
 * surface, zero `backdrop-filter`. Quick handles use `active:` 0ms
 * pointerdown feedback and commit on `click` — never double-click.
 */
export function GraphCard(props: GraphCardProps): JSX.Element {
  const perms = useRemotePermissions();
  const [local] = splitProps(props, [
    'thought',
    'edges',
    'selected',
    'multiSelected',
    'connectArmed',
    'dragging',
    'running',
    'livePhase',
    'hasChildren',
    'foldedCount',
    'chatCount',
    'chatStreaming',
    'buildSummary',
    'threadSummary',
    'subtreeProgress',
    'doneCandidate',
    'swarmSummary',
    'swarmDimmed',
    'swarmLens',
    'swarmTargets',
    'onOpenSwarm',
    'onRunWithSwarm',
    'onDismissDone',
    'class',
    'onSelect',
    'onToggleSelect',
    'onOpenChat',
    'onDiscuss',
    'onAddTask',
    'onMakeFeature',
    'onSplit',
    'onRollup',
    'onMaterialize',
    'onBuild',
    'onToggleFold',
    'onVerify',
    'onInspectDiff',
    'onShipArchive',
    'onArchiveTree',
    'onDebugFailed',
    'onOpenJob',
    'onOpenThread',
    'onOpenIssue',
    'onOpenGantt',
    'onDelete',
    'onSelectSubtree',
    'moveMenu',
    'multiMenu',
    'copyFeedback',
  ]);
  const kindValue = (): string => normalizeCardType(local.thought.kind);
  const title = (): string => thoughtTitle(local.thought);
  const provider = (): string | null => providerOf(local.thought);
  const multiActive = (): boolean => local.multiSelected === true;
  const highlighted = (): boolean => local.selected === true || multiActive();
  const latestJob = (): CanvasQueueJob | null => local.buildSummary?.latestJob ?? null;
  const issueStatus = (): string => local.buildSummary?.issueStatus ?? '';
  const postBuild = () => recommendedPostBuildState(local.buildSummary?.jobs ?? []);
  const isFolded = (): boolean => (local.foldedCount ?? 0) > 0;
  const swarmHighlight = (): boolean =>
    local.swarmLens === true &&
    local.swarmDimmed !== true &&
    local.swarmSummary !== undefined &&
    local.swarmSummary.activeCount +
      local.swarmSummary.queuedCount +
      local.swarmSummary.failedCount >
      0;
  const swarmFocusClass = (): string => {
    if (!swarmHighlight() || local.swarmSummary === undefined) {
      return '';
    }
    if (local.swarmSummary.failedCount > 0) {
      return 'border-danger/70 ring-1 ring-danger/30';
    }
    if (local.swarmSummary.activeCount > 0) {
      return 'border-purple/70 ring-1 ring-purple/30';
    }
    return 'border-warning/70 ring-1 ring-warning/30';
  };

  const handleSelect = (event: MouseEvent): void => {
    const additive = event.shiftKey || event.ctrlKey || event.metaKey;
    if (additive) {
      local.onToggleSelect?.(local.thought.id);
      return;
    }
    local.onSelect?.(local.thought.id);
  };

  const notifyCopy = (message: string): void => {
    if (local.copyFeedback !== undefined) {
      local.copyFeedback(message);
      return;
    }
    toast.success(message);
  };

  const handleCopyText = (text: string, successLabel: string): void => {
    if (text.trim() === '') {
      return;
    }
    void writeClipboardText(text)
      .then(() => notifyCopy(successLabel))
      .catch(() => toast.error('Copy failed'));
  };

  return (
    <ContextMenuRoot>
      <ContextMenuTrigger
        as="article"
        data-thought-id={local.thought.id}
        data-kind={kindValue()}
        data-dragging={local.dragging === true ? 'true' : 'false'}
        aria-label={title()}
        aria-selected={local.selected === true}
        tabIndex={0}
        class={cn(
          'flex w-60 select-none flex-col gap-1.5 rounded-card border border-card-line bg-card p-2.5 text-card-fg transition-fast',
          local.doneCandidate !== undefined &&
            local.selected !== true &&
            local.dragging !== true &&
            'opacity-60 hover:opacity-100 focus-within:opacity-100',
          local.swarmDimmed === true &&
            local.selected !== true &&
            local.dragging !== true &&
            'opacity-45 hover:opacity-100 focus-within:opacity-100',
          swarmFocusClass(),
          local.dragging === true
            ? 'cursor-grabbing border-accent ring-2 ring-accent/40 shadow-lg'
            : 'cursor-grab',
          highlighted() && local.dragging !== true && 'border-accent ring-1 ring-accent',
          multiActive() &&
            local.selected !== true &&
            local.dragging !== true &&
            'border-accent ring-2 ring-accent/60',
          local.running === true &&
            local.dragging !== true &&
            !highlighted() &&
            'border-success/70 ring-1 ring-success/30',
          local.connectArmed === true && 'border-dashed border-accent',
          local.class,
        )}
      >
        <div class="flex items-start gap-1.5">
          <Show
            when={multiActive() && local.selected !== true}
            fallback={<StatusDot tone={kindTone(kindValue())} class="mt-1" />}
          >
            <span
              class="i-mdi-check-circle mt-0.5 size-4 shrink-0 text-accent"
              aria-hidden="true"
            />
          </Show>
          <span
            class={cn('mt-0.5 size-4 shrink-0 text-muted', kindIcon(kindValue()))}
            aria-hidden="true"
          />
          <RowButton
            onClick={handleSelect}
            aria-label={`Select ${title()}`}
            class="min-w-0 flex-1 text-body-strong leading-snug hover:bg-transparent hover:text-accent-text active:text-accent-text"
          >
            <TruncateTooltip title={title()} triggerClass="block truncate">
              {title()}
            </TruncateTooltip>
          </RowButton>
          <Show when={local.running === true}>
            <FastTip label="Running">
              <span
                class="mt-1 size-2 shrink-0 animate-pulse rounded-pill bg-success"
                aria-label="Running"
              />
            </FastTip>
          </Show>
          <Show
            when={local.onToggleFold !== undefined && (local.hasChildren === true || isFolded())}
          >
            <IconButton
              size="sm"
              data-no-drag="true"
              label={isFolded() ? 'Expand subtree' : 'Fold subtree'}
              icon={isFolded() ? 'i-mdi-chevron-down' : 'i-mdi-chevron-up'}
              class={cn('shrink-0', isFolded() && 'bg-accent-bg text-accent-text hover:bg-panel')}
              onClick={(event: MouseEvent) => {
                event.stopPropagation();
                local.onToggleFold?.(local.thought.id);
              }}
            />
          </Show>
          <Show when={local.onDelete !== undefined}>
            <IconButton
              size="sm"
              variant="danger"
              data-no-drag="true"
              label="Remove node from canvas"
              disabled={!perms.can(Capability.CapEdit)}
              title={perms.deniedTitle(Capability.CapEdit)}
              icon="i-mdi-close"
              class="shrink-0 text-muted hover:bg-danger-bg hover:text-danger"
              onClick={(event: MouseEvent) => {
                event.stopPropagation();
                local.onDelete?.(local.thought.id);
              }}
            />
          </Show>
        </div>
        <div class="flex flex-wrap items-center gap-1">
          <Badge variant={toneBadgeVariant(kindTone(kindValue()))} class="shrink-0 capitalize">
            {kindValue()}
          </Badge>
          <Show when={provider() !== null}>
            <span class="inline-flex shrink-0 items-center gap-1 rounded-pill border border-line bg-panel px-1.5 py-px text-code text-muted">
              {provider()}
            </span>
          </Show>
          <Show when={hasIssue(local.thought)}>
            <FastTip
              label={
                (local.buildSummary?.issueTitle ?? '') !== ''
                  ? `${local.thought.issue_id ?? ''}: ${local.buildSummary?.issueTitle ?? ''}`
                  : `Open issue ${local.thought.issue_id ?? ''}`
              }
            >
              <Button
                size="sm"
                variant="outline"
                data-no-drag="true"
                onClick={(event: MouseEvent) => {
                  event.stopPropagation();
                  const iid = local.thought.issue_id ?? '';
                  if (iid !== '') {
                    local.onOpenIssue?.(iid);
                  }
                }}
                class="h-5 shrink-0 gap-1 rounded-pill border-line bg-panel px-1.5 py-px text-code text-accent-text hover:border-accent"
              >
                <span class="i-mdi-link-variant size-3" aria-hidden="true" />
                <span>{local.thought.issue_id ?? ''}</span>
                <Show when={issueStatus() !== ''}>
                  <span
                    class={cn(
                      'font-sans capitalize',
                      toneTextClass(issueStatusTone(issueStatus())),
                    )}
                  >
                    · {issueStatus()}
                  </span>
                </Show>
              </Button>
            </FastTip>
          </Show>
          <Show when={isFolded()}>
            <FastTip label="Expand folded child nodes">
              <Button
                size="sm"
                variant="outline"
                data-no-drag="true"
                aria-label="Expand folded child nodes"
                onClick={(event: MouseEvent) => {
                  event.stopPropagation();
                  local.onToggleFold?.(local.thought.id);
                }}
                class="tnum h-5 shrink-0 gap-1 rounded-pill border-accent/40 bg-accent-bg px-1.5 py-px text-body text-accent-text hover:border-accent"
              >
                <span class="i-mdi-source-branch size-3" aria-hidden="true" />+{local.foldedCount}{' '}
                folded
              </Button>
            </FastTip>
          </Show>
          <Show when={(local.chatCount ?? 0) > 0 || local.chatStreaming === true}>
            <span class="inline-flex shrink-0 items-center gap-1 rounded-pill border border-line bg-panel px-1.5 py-px text-dense text-muted">
              <Show when={local.chatStreaming === true}>
                <span class="size-1.5 animate-pulse rounded-pill bg-accent" aria-hidden="true" />
              </Show>
              <span class="i-mdi-forum-outline size-3" aria-hidden="true" />
              <Show when={(local.chatCount ?? 0) > 0}>
                <span class="tabular-nums">{local.chatCount}</span>
              </Show>
            </span>
          </Show>
          <SubtreeProgressPill progress={local.subtreeProgress} />
        </div>
        <GraphCardStatus
          thought={local.thought}
          latestJob={latestJob()}
          buildSummary={local.buildSummary}
          threadSummary={local.threadSummary}
          livePhase={local.livePhase}
          doneCandidate={local.doneCandidate}
          swarmSummary={local.swarmSummary}
          onOpenSwarm={local.onOpenSwarm}
          onOpenJob={local.onOpenJob}
          onOpenThread={local.onOpenThread}
          onShipArchive={local.onShipArchive}
          onArchiveTree={local.onArchiveTree}
          onDismissDone={local.onDismissDone}
        />
        <GraphCardActions
          thought={local.thought}
          kind={kindValue()}
          postBuild={postBuild()}
          latestJob={latestJob()}
          hasDoneCandidate={local.doneCandidate !== undefined}
          hasChildren={local.hasChildren}
          totalJobs={local.buildSummary?.totalJobs ?? 0}
          onOpenChat={local.onOpenChat}
          onDiscuss={local.onDiscuss}
          onAddTask={local.onAddTask}
          onMakeFeature={local.onMakeFeature}
          onSplit={local.onSplit}
          onRollup={local.onRollup}
          onMaterialize={local.onMaterialize}
          onBuild={local.onBuild}
          onVerify={local.onVerify}
          onInspectDiff={local.onInspectDiff}
          onShipArchive={local.onShipArchive}
          onArchiveTree={local.onArchiveTree}
          onDebugFailed={local.onDebugFailed}
          onOpenGantt={local.onOpenGantt}
          swarmTargets={local.swarmTargets}
          onRunWithSwarm={local.onRunWithSwarm}
        />
      </ContextMenuTrigger>
      <Show
        when={local.multiMenu}
        fallback={
          <GraphNodeContextMenu
            kind={kindValue()}
            callbacks={{
              onOpenChat:
                local.onOpenChat === undefined
                  ? undefined
                  : () => local.onOpenChat?.(local.thought.id),
              onDiscuss:
                local.onDiscuss === undefined
                  ? undefined
                  : () => local.onDiscuss?.(local.thought.id),
              onMakeFeature:
                local.onMakeFeature === undefined
                  ? undefined
                  : () => local.onMakeFeature?.(local.thought.id),
              onSplit:
                local.onSplit === undefined ? undefined : () => local.onSplit?.(local.thought.id),
              onRollup:
                local.onRollup === undefined ? undefined : () => local.onRollup?.(local.thought.id),
              onOpenIssue:
                local.onOpenIssue === undefined || !hasIssue(local.thought)
                  ? undefined
                  : () => local.onOpenIssue?.(local.thought.issue_id ?? ''),
              onMaterialize:
                local.onMaterialize === undefined
                  ? undefined
                  : () => local.onMaterialize?.(local.thought.id),
              onBuild:
                local.onBuild === undefined ? undefined : () => local.onBuild?.(local.thought.id),
              onVerify:
                local.onVerify === undefined ? undefined : () => local.onVerify?.(local.thought.id),
              onDebugFailed:
                local.onDebugFailed === undefined
                  ? undefined
                  : () => local.onDebugFailed?.(local.thought.id),
              onOpenGantt:
                local.onOpenGantt === undefined
                  ? undefined
                  : () => local.onOpenGantt?.(local.thought.id),
              onSelectSubtree:
                local.onSelectSubtree === undefined
                  ? undefined
                  : () =>
                      local.onSelectSubtree?.(
                        collectSubtreeIds(local.edges ?? [], local.thought.id),
                      ),
              onToggleFold:
                local.onToggleFold === undefined
                  ? undefined
                  : () => local.onToggleFold?.(local.thought.id),
              onCopyTitle:
                local.thought.title.trim() === ''
                  ? undefined
                  : () => handleCopyText(title(), 'Title copied'),
              onCopyId: () => handleCopyText(local.thought.id, 'Node ID copied'),
              onCopyFileRefs: () =>
                handleCopyText(
                  parseFileRefs(local.thought.file_refs_json).join('\n'),
                  'File refs copied',
                ),
              onShipArchive:
                local.onShipArchive === undefined
                  ? undefined
                  : () => local.onShipArchive?.(local.thought.id),
              onArchiveTree:
                local.onArchiveTree === undefined
                  ? undefined
                  : () => local.onArchiveTree?.(local.thought.id),
              onDelete:
                local.onDelete === undefined ? undefined : () => local.onDelete?.(local.thought.id),
            }}
            context={{
              hasIssue: hasIssue(local.thought),
              hasChildren: local.hasChildren,
              totalJobs: local.buildSummary?.totalJobs ?? 0,
              folded: isFolded(),
            }}
            move={local.moveMenu?.(local.thought.id)}
            swarmTargets={local.swarmTargets}
            onRunWithSwarm={local.onRunWithSwarm}
          />
        }
      >
        {(multi) => (
          <GraphNodeMultiContextMenu
            selectedIds={multi().selectedIds}
            capabilities={multi().capabilities}
            move={multi().move}
            onOpenChat={multi().onOpenChat}
            onConvertKind={multi().onConvertKind}
            onMaterialize={multi().onMaterialize}
            onBuild={multi().onBuild}
            onVerify={multi().onVerify}
            onFold={multi().onFold}
            onShip={multi().onShip}
            onArchive={multi().onArchive}
            onDelete={multi().onDelete}
            onClearSelection={multi().onClearSelection}
          />
        )}
      </Show>
    </ContextMenuRoot>
  );
}
