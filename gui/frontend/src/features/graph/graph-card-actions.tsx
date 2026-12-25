import { Show, type JSX } from 'solid-js';
import type { CanvasQueueJob } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import { FastTip } from '../../components/ui/action-tooltip';
import { Button } from '../../components/ui/button';
import { isChatAvailable } from '../../lib/embed';
import type { CanvasThought } from '../../types/canvas';
import { hasIssue } from './graph-card-meta';
import type { SwarmTarget } from './graph-swarm-links';
import type { PostBuildState } from './graph-tree-ops';
import { SwarmRunMenu } from './swarm-run-menu';
import { useRemotePermissions } from '../environments/use-remote-permissions';
import { Capability } from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';

export interface GraphCardActionsProps {
  readonly thought: CanvasThought;
  readonly kind: string;
  readonly postBuild: PostBuildState;
  readonly latestJob: CanvasQueueJob | null;
  readonly hasDoneCandidate: boolean;
  readonly hasChildren?: boolean;
  readonly totalJobs: number;
  readonly onOpenChat?: (id: string) => void;
  readonly onDiscuss?: (id: string) => void;
  readonly onAddTask?: (id: string) => void;
  readonly onMakeFeature?: (id: string) => void;
  readonly onSplit?: (id: string) => void;
  readonly onRollup?: (id: string) => void;
  readonly onMaterialize?: (id: string) => void;
  readonly onBuild?: (id: string) => void;
  readonly onVerify?: (id: string) => void;
  readonly onInspectDiff?: (job: CanvasQueueJob) => void;
  readonly onShipArchive?: (id: string) => void;
  readonly onArchiveTree?: (id: string) => void;
  readonly onDebugFailed?: (id: string) => void;
  readonly onOpenGantt?: (id: string) => void;
  readonly swarmTargets?: readonly SwarmTarget[];
  readonly onRunWithSwarm?: (agentRef: string) => void;
}

export function GraphCardActions(props: GraphCardActionsProps): JSX.Element {
  const perms = useRemotePermissions();
  return (
    <>
      <Show when={props.postBuild !== 'none'}>
        <div
          class="flex flex-wrap items-center gap-1 border-t border-line/70 pt-1.5"
          aria-label="Post-build actions"
        >
          <Show when={props.postBuild === 'done'}>
            <Show when={props.onVerify !== undefined}>
              <FastTip label="Start a Verify chat for this card">
                <Button
                  size="sm"
                  variant="outline"
                  data-no-drag="true"
                  aria-label="Run Verify"
                  onClick={(event: MouseEvent) => {
                    event.stopPropagation();
                    props.onVerify?.(props.thought.id);
                  }}
                  class="text-body gap-1 border-success/40 bg-success-bg text-success hover:border-success"
                >
                  <span class="i-mdi-check-decagram-outline size-3.5" aria-hidden="true" />
                  Verify
                </Button>
              </FastTip>
            </Show>
            <Show
              when={
                props.onInspectDiff !== undefined &&
                props.latestJob !== null &&
                props.latestJob.diff_text.trim() !== ''
              }
            >
              <FastTip label="Review build diff">
                <Button
                  size="sm"
                  variant="outline"
                  data-no-drag="true"
                  aria-label="Inspect Diff"
                  onClick={(event: MouseEvent) => {
                    event.stopPropagation();
                    if (props.latestJob !== null) {
                      props.onInspectDiff?.(props.latestJob);
                    }
                  }}
                  class="text-body gap-1 border-line bg-panel text-fg hover:border-accent"
                >
                  <span class="i-mdi-file-compare size-3.5 text-accent-text" aria-hidden="true" />
                  Diff
                </Button>
              </FastTip>
            </Show>
            <Show when={props.onShipArchive !== undefined && !props.hasDoneCandidate}>
              <FastTip label="Close open issues and archive tree">
                <Button
                  size="sm"
                  variant="outline"
                  data-no-drag="true"
                  aria-label="Ship and archive tree"
                  onClick={(event: MouseEvent) => {
                    event.stopPropagation();
                    props.onShipArchive?.(props.thought.id);
                  }}
                  class="text-body gap-1 border-line bg-panel text-fg hover:border-accent"
                >
                  <span
                    class="i-mdi-archive-check-outline size-3.5 text-success"
                    aria-hidden="true"
                  />
                  Ship
                </Button>
              </FastTip>
            </Show>
          </Show>
          <Show when={props.postBuild === 'failed'}>
            <Show when={props.onBuild !== undefined}>
              <FastTip label="Start a new Build chat for this card (retry)">
                <Button
                  size="sm"
                  variant="outline"
                  data-no-drag="true"
                  aria-label="Retry Build"
                  onClick={(event: MouseEvent) => {
                    event.stopPropagation();
                    props.onBuild?.(props.thought.id);
                  }}
                  class="text-body gap-1 border-warning/40 bg-panel text-warning hover:border-warning"
                >
                  <span class="i-mdi-refresh size-3.5" aria-hidden="true" />
                  Retry
                </Button>
              </FastTip>
            </Show>
            <Show when={props.onDebugFailed !== undefined && isChatAvailable()}>
              <FastTip label="Debug failed build in chat">
                <Button
                  size="sm"
                  variant="outline"
                  data-no-drag="true"
                  aria-label="Debug in Chat"
                  onClick={(event: MouseEvent) => {
                    event.stopPropagation();
                    props.onDebugFailed?.(props.thought.id);
                  }}
                  class="text-body gap-1 border-line bg-panel text-fg hover:border-accent"
                >
                  <span class="i-mdi-bug-outline size-3.5 text-danger" aria-hidden="true" />
                  Debug
                </Button>
              </FastTip>
            </Show>
            <Show when={props.onArchiveTree !== undefined}>
              <FastTip label="Archive node and downstream tree">
                <Button
                  size="sm"
                  variant="outline"
                  data-no-drag="true"
                  aria-label="Archive Tree"
                  onClick={(event: MouseEvent) => {
                    event.stopPropagation();
                    props.onArchiveTree?.(props.thought.id);
                  }}
                  class="text-meta gap-1 border-line bg-panel hover:text-fg"
                >
                  <span class="i-mdi-archive-outline size-3.5" aria-hidden="true" />
                  Archive
                </Button>
              </FastTip>
            </Show>
          </Show>
        </div>
      </Show>
      <div class="flex flex-wrap items-center gap-1 pt-0.5" aria-label="Quick handles">
        <Show when={props.onOpenChat !== undefined && isChatAvailable()}>
          <FastTip label="Open Chat (Ping-Pong)">
            <Button
              size="sm"
              variant="outline"
              aria-label="Open Chat"
              onClick={() => props.onOpenChat?.(props.thought.id)}
              class="text-body gap-1 border-line bg-panel text-fg hover:border-accent"
            >
              <span class="i-mdi-forum-outline size-3.5 text-accent" aria-hidden="true" />
              Chat
            </Button>
          </FastTip>
        </Show>
        <FastTip label="Spin up Discuss">
          <Button
            size="sm"
            variant="outline"
            aria-label="Spin up Discuss"
            onClick={() => props.onDiscuss?.(props.thought.id)}
            class="text-meta gap-1 border-line bg-panel hover:text-fg"
          >
            <span class="i-mdi-call-split size-3.5" aria-hidden="true" />
            Discuss
          </Button>
        </FastTip>
        <Show
          when={
            (props.kind === 'root' ||
              props.kind === 'feature' ||
              props.kind === 'spec' ||
              props.kind === 'discuss') &&
            props.onAddTask !== undefined
          }
        >
          <FastTip label="Add child Task">
            <Button
              size="sm"
              variant="outline"
              aria-label="Add Task"
              disabled={!perms.can(Capability.CapEdit)}
              title={perms.deniedTitle(Capability.CapEdit)}
              onClick={() => props.onAddTask?.(props.thought.id)}
              class="text-meta gap-1 border-line bg-panel hover:text-fg"
            >
              <span class="i-mdi-plus size-3.5" aria-hidden="true" />
              Task
            </Button>
          </FastTip>
        </Show>
        <Show
          when={
            (props.kind === 'note' || props.kind === 'idea') && props.onMakeFeature !== undefined
          }
        >
          <FastTip label="Form into Feature">
            <Button
              size="sm"
              variant="outline"
              aria-label="Form Feature"
              onClick={() => props.onMakeFeature?.(props.thought.id)}
              class="text-meta gap-1 border-line bg-panel hover:text-fg"
            >
              <span class="i-mdi-star-four-points size-3.5 text-success" aria-hidden="true" />
              Feature
            </Button>
          </FastTip>
        </Show>
        <Show
          when={
            (props.kind === 'feature' || props.kind === 'spec' || props.kind === 'root') &&
            props.onSplit !== undefined
          }
        >
          <FastTip label="Split into Buildable Tasks">
            <Button
              size="sm"
              variant="outline"
              aria-label="Split into Tasks"
              onClick={() => props.onSplit?.(props.thought.id)}
              class="text-meta gap-1 border-line bg-panel hover:text-fg"
            >
              <span class="i-mdi-source-branch size-3.5" aria-hidden="true" />
              Split
            </Button>
          </FastTip>
        </Show>
        <Show
          when={
            (props.kind === 'root' ||
              props.kind === 'feature' ||
              props.kind === 'spec' ||
              props.hasChildren === true ||
              props.totalJobs > 0) &&
            props.onOpenGantt !== undefined
          }
        >
          <FastTip label="View feature build integration Gantt timeline">
            <Button
              size="sm"
              variant="outline"
              data-no-drag="true"
              aria-label="Open Build Gantt"
              onClick={(event: MouseEvent) => {
                event.stopPropagation();
                props.onOpenGantt?.(props.thought.id);
              }}
              class="text-meta gap-1 border-line bg-panel hover:border-accent hover:text-fg"
            >
              <span class="i-mdi-chart-gantt size-3.5 text-accent" aria-hidden="true" />
              Gantt
            </Button>
          </FastTip>
        </Show>
        <Show when={props.kind === 'discuss' || props.kind === 'thread'}>
          <FastTip label="Roll up Outcome">
            <Button
              size="sm"
              variant="outline"
              aria-label="Roll up Outcome"
              onClick={() => props.onRollup?.(props.thought.id)}
              class="text-meta gap-1 border-line bg-panel hover:text-fg"
            >
              <span class="i-mdi-call-merge size-3.5" aria-hidden="true" />
              Roll up
            </Button>
          </FastTip>
        </Show>
        <Show
          when={
            (props.kind === 'task' || props.kind === 'todo-draft' || props.kind === 'build') &&
            !hasIssue(props.thought) &&
            props.onMaterialize !== undefined
          }
        >
          <FastTip label="Create Fabrik Issue">
            <Button
              size="sm"
              variant="outline"
              aria-label="Materialize Issue"
              onClick={() => props.onMaterialize?.(props.thought.id)}
              class="text-meta gap-1 border-line bg-panel hover:text-fg"
            >
              <span class="i-mdi-checkbox-marked-outline size-3.5" aria-hidden="true" />
              Issue
            </Button>
          </FastTip>
        </Show>
        <Show
          when={
            props.kind === 'idea' ||
            props.kind === 'feature' ||
            props.kind === 'spec' ||
            props.kind === 'task' ||
            props.kind === 'todo-draft' ||
            props.kind === 'note' ||
            props.kind === 'root' ||
            props.kind === 'build'
          }
        >
          <FastTip label="Start a new Build chat for this card">
            <Button
              size="sm"
              variant="outline"
              aria-label="Build"
              onClick={() => props.onBuild?.(props.thought.id)}
              class="text-meta gap-1 border-line bg-panel hover:text-fg"
            >
              <span class="i-mdi-hammer-wrench size-3.5" aria-hidden="true" />
              Build
            </Button>
          </FastTip>
        </Show>
        <Show when={(props.swarmTargets?.length ?? 0) > 0 && props.onRunWithSwarm !== undefined}>
          <SwarmRunMenu
            targets={props.swarmTargets ?? []}
            onRunWithSwarm={(agentRef) => props.onRunWithSwarm?.(agentRef)}
            label="Run with"
            triggerClass="text-meta gap-1 border-line bg-panel hover:text-fg"
          />
        </Show>
      </div>
    </>
  );
}
