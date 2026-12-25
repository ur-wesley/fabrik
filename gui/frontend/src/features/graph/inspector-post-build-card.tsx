import { Show, type JSX } from 'solid-js';
import type { CanvasQueueJob } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models.js';
import { FastTip } from '../../components/ui/action-tooltip';
import { Button } from '../../components/ui/button';
import { Checkbox } from '../../components/ui/checkbox';
import { StatusBadge } from '../../components/ui/status-badge';
import { cn } from '../../lib/utils';
import { isChatAvailable } from '../../lib/embed';
import type { CanvasThought } from '../../types/canvas';
import { recommendedPostBuildState } from './graph-tree-ops';

export interface InspectorPostBuildCardProps {
  readonly thought: CanvasThought;
  readonly jobs?: readonly CanvasQueueJob[];
  readonly hasChildren?: boolean;
  readonly isFolded?: boolean;
  readonly foldedCount?: number;
  readonly closeIssuesOnArchive: boolean;
  readonly onCloseIssuesOnArchiveChange: (next: boolean) => void;
  readonly archiveChatsOnArchive: boolean;
  readonly onArchiveChatsOnArchiveChange: (next: boolean) => void;
  readonly onVerify?: (thoughtId: string) => void;
  readonly onInspectDiff?: (job: CanvasQueueJob) => void;
  readonly onAddFollowUp?: (thoughtId: string) => void;
  readonly onEnqueue?: (thoughtId: string) => void;
  readonly onDebugFailed?: (thoughtId: string) => void;
  readonly onToggleFold?: (thoughtId: string) => void;
  readonly onArchive?: (
    thoughtId: string,
    opts: {
      readonly includeSubtree: boolean;
      readonly closeIssues: boolean;
      readonly archiveChats: boolean;
      readonly ship?: boolean;
    },
  ) => void;
}

export function InspectorPostBuildCard(props: InspectorPostBuildCardProps): JSX.Element {
  const postBuild = () => recommendedPostBuildState(props.jobs ?? []);
  const latestDiffJob = () => (props.jobs ?? []).find((job) => job.diff_text.trim() !== '') ?? null;

  return (
    <div class="mb-3 rounded-card border border-card-line bg-card p-2.5">
      <div class="mb-2 flex items-center gap-2">
        <span class="i-mdi-archive-cog-outline size-4 shrink-0 text-muted" aria-hidden="true" />
        <p class="flex-1 text-label">Post-Build &amp; Tree Handling</p>
        <Show when={postBuild() === 'done'}>
          <StatusBadge kind="run" value="done" label="Done" />
        </Show>
        <Show when={postBuild() === 'failed'}>
          <StatusBadge kind="run" value="failed" label="Needs attention" />
        </Show>
      </div>

      <div class="flex flex-wrap gap-1.5">
        <Show when={postBuild() === 'done'}>
          <Show when={props.onVerify !== undefined}>
            <FastTip label="Run Verify">
              <Button
                size="md"
                variant="outline"
                onClick={() => props.onVerify?.(props.thought.id)}
                class="text-body gap-1 border-success/40 bg-success-bg text-success hover:border-success"
              >
                <span class="i-mdi-check-decagram-outline size-4" aria-hidden="true" />
                Run Verify
              </Button>
            </FastTip>
          </Show>
          <Show when={props.onInspectDiff !== undefined && latestDiffJob() !== null}>
            <FastTip label="Inspect Diff">
              <Button
                size="md"
                variant="outline"
                onClick={() => {
                  const job = latestDiffJob();
                  if (job !== null) {
                    props.onInspectDiff?.(job);
                  }
                }}
                class="text-body gap-1 border-line bg-panel hover:border-accent"
              >
                <span class="i-mdi-file-compare size-4 text-accent-text" aria-hidden="true" />
                Inspect Diff
              </Button>
            </FastTip>
          </Show>
          <Show when={props.onArchive !== undefined}>
            <FastTip label="Ship & Archive Tree">
              <Button
                size="md"
                variant="outline"
                onClick={() =>
                  props.onArchive?.(props.thought.id, {
                    includeSubtree: true,
                    closeIssues: true,
                    archiveChats: props.archiveChatsOnArchive,
                    ship: true,
                  })
                }
                class="text-body gap-1 border-accent bg-accent-bg text-accent-text hover:bg-panel"
              >
                <span class="i-mdi-archive-check-outline size-4" aria-hidden="true" />
                Ship &amp; Archive Tree
              </Button>
            </FastTip>
          </Show>
          <Show when={props.onAddFollowUp !== undefined}>
            <FastTip label="Follow-up Task">
              <Button
                size="md"
                variant="outline"
                onClick={() => props.onAddFollowUp?.(props.thought.id)}
                class="text-body gap-1 border-line bg-panel hover:border-accent"
              >
                <span class="i-mdi-plus size-4" aria-hidden="true" />
                Follow-up Task
              </Button>
            </FastTip>
          </Show>
        </Show>

        <Show when={postBuild() === 'failed'}>
          <Show when={props.onEnqueue !== undefined}>
            <FastTip label="Retry Build">
              <Button
                size="md"
                variant="outline"
                onClick={() => props.onEnqueue?.(props.thought.id)}
                class="text-body gap-1 border-warning/40 bg-panel text-warning hover:border-warning"
              >
                <span class="i-mdi-refresh size-4" aria-hidden="true" />
                Retry Build
              </Button>
            </FastTip>
          </Show>
          <Show when={props.onDebugFailed !== undefined && isChatAvailable()}>
            <FastTip label="Debug in Chat">
              <Button
                size="md"
                variant="outline"
                onClick={() => props.onDebugFailed?.(props.thought.id)}
                class="text-body gap-1 border-line bg-panel hover:border-accent"
              >
                <span class="i-mdi-bug-outline size-4 text-danger" aria-hidden="true" />
                Debug in Chat
              </Button>
            </FastTip>
          </Show>
          <Show when={props.onInspectDiff !== undefined && latestDiffJob() !== null}>
            <FastTip label="Review Diff">
              <Button
                size="md"
                variant="outline"
                onClick={() => {
                  const job = latestDiffJob();
                  if (job !== null) {
                    props.onInspectDiff?.(job);
                  }
                }}
                class="text-body gap-1 border-line bg-panel hover:border-accent"
              >
                <span class="i-mdi-file-compare size-4 text-accent-text" aria-hidden="true" />
                Review Diff
              </Button>
            </FastTip>
          </Show>
        </Show>

        <Show
          when={
            props.onToggleFold !== undefined &&
            (props.hasChildren === true || props.isFolded === true)
          }
        >
          <FastTip label={props.isFolded === true ? 'Expand Tree' : 'Fold Tree'}>
            <Button
              size="md"
              variant="outline"
              onClick={() => props.onToggleFold?.(props.thought.id)}
              class="text-body gap-1 border-line bg-panel hover:border-accent"
            >
              <span
                class={cn(
                  'size-4',
                  props.isFolded === true
                    ? 'i-mdi-unfold-more-horizontal'
                    : 'i-mdi-unfold-less-horizontal',
                )}
                aria-hidden="true"
              />
              {props.isFolded === true
                ? `Expand Tree (+${String(props.foldedCount ?? 0)})`
                : 'Fold Tree'}
            </Button>
          </FastTip>
        </Show>

        <Show when={props.onArchive !== undefined && (props.thought.archived_at ?? '') === ''}>
          <FastTip label="Archive Node">
            <Button
              size="md"
              variant="outline"
              onClick={() =>
                props.onArchive?.(props.thought.id, {
                  includeSubtree: false,
                  closeIssues: props.closeIssuesOnArchive,
                  archiveChats: props.archiveChatsOnArchive,
                })
              }
              class="text-body gap-1 border-line bg-panel text-muted hover:border-accent hover:text-fg"
            >
              <span class="i-mdi-archive-outline size-4" aria-hidden="true" />
              Archive Node
            </Button>
          </FastTip>
          <FastTip label="Archive Tree">
            <Button
              size="md"
              variant="outline"
              onClick={() =>
                props.onArchive?.(props.thought.id, {
                  includeSubtree: true,
                  closeIssues: props.closeIssuesOnArchive,
                  archiveChats: props.archiveChatsOnArchive,
                })
              }
              class="text-body gap-1 border-line bg-panel hover:border-accent"
            >
              <span class="i-mdi-file-tree-outline size-4 text-muted" aria-hidden="true" />
              Archive Tree
            </Button>
          </FastTip>
        </Show>
      </div>

      <Show when={props.onArchive !== undefined && (props.thought.archived_at ?? '') === ''}>
        <div class="mt-2 flex flex-col gap-1 border-t border-line/70 pt-2">
          <Checkbox
            size="sm"
            checked={props.closeIssuesOnArchive}
            onChange={(checked) => props.onCloseIssuesOnArchiveChange(checked)}
            label="Close linked open issue(s) on archive"
            class="text-muted hover:text-fg"
          />
          <Checkbox
            size="sm"
            checked={props.archiveChatsOnArchive}
            onChange={(checked) => props.onArchiveChatsOnArchiveChange(checked)}
            label="Archive scoped node chats"
            class="text-muted hover:text-fg"
          />
        </div>
      </Show>
    </div>
  );
}
