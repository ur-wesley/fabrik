import { For, Show, createMemo, splitProps, type JSX } from 'solid-js';
import type { CanvasQueueJob } from '../../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import { runStatusTone, type Tone } from '../../../lib/status-tone';
import { Button } from '../../../components/ui/button';
import { RowButton } from '../../../components/ui/row-button';
import { StatusDot } from '../../../components/ui/status-dot';
import { cn } from '../../../lib/utils';
import type { CanvasThought } from '../../../types/canvas';
import type { ThreadBuildState } from '../build-flow/build-flow-model';
import { thoughtKindIcon } from '../chats-types';

export interface ChatContextPlanProps {
  readonly state: ThreadBuildState;
  readonly onOpenThought: (thoughtId: string) => void;
  readonly onOpenGantt: () => void;
}

// Latest job status per thought id, picked by greatest created_at.
function latestStatusByThought(jobs: readonly CanvasQueueJob[]): Map<string, string> {
  const latest = new Map<string, CanvasQueueJob>();
  for (const job of jobs) {
    if (typeof job.thought_id !== 'string' || job.thought_id === '') {
      continue;
    }
    const current = latest.get(job.thought_id);
    if (current === undefined || job.created_at > current.created_at) {
      latest.set(job.thought_id, job);
    }
  }
  const statuses = new Map<string, string>();
  for (const [thoughtId, job] of latest) {
    statuses.set(thoughtId, job.status);
  }
  return statuses;
}

function planDotTone(status: string | undefined): Tone | null {
  if (status === 'running' || status === 'failed' || status === 'done') {
    return runStatusTone(status);
  }
  return null;
}

export function ChatContextPlan(props: ChatContextPlanProps): JSX.Element {
  const [local] = splitProps(props, ['state', 'onOpenThought', 'onOpenGantt']);

  const statuses = createMemo(() => latestStatusByThought(local.state.jobs));
  const hasRoot = (): boolean => local.state.rootId !== null;

  const openRoot = (): void => {
    const rootId = local.state.rootId;
    if (rootId !== null) {
      local.onOpenThought(rootId);
    }
  };

  return (
    <div class="flex flex-col gap-2">
      <div class="flex items-center gap-1.5">
        <Button
          type="button"
          size="sm"
          variant="secondary"
          class="h-8 flex-1"
          disabled={!hasRoot()}
          onClick={openRoot}
        >
          <span class="i-mdi-graph-outline size-4" aria-hidden="true" />
          <span>Show on Canvas</span>
        </Button>
        <Button
          type="button"
          size="sm"
          variant="secondary"
          class="h-8 flex-1"
          disabled={!hasRoot()}
          onClick={() => local.onOpenGantt()}
        >
          <span class="i-mdi-chart-gantt size-4" aria-hidden="true" />
          <span>Gantt</span>
        </Button>
      </div>

      <Show
        when={local.state.subtree.length > 0}
        fallback={
          <p class="px-1 text-meta text-muted">
            No plan yet. Type /plan or ask the agent to draft one.
          </p>
        }
      >
        <ul aria-label="Plan nodes" class="flex flex-col gap-0.5">
          <For each={local.state.subtree}>
            {(node: CanvasThought) => {
              const status = (): string | undefined => statuses().get(node.id);
              const dot = (): Tone | null => planDotTone(status());
              return (
                <li>
                  <RowButton
                    onClick={() => local.onOpenThought(node.id)}
                    class="gap-1.5 px-1.5 py-1 text-body text-fg hover:bg-panel"
                  >
                    <span
                      class={cn(thoughtKindIcon(node.kind), 'size-3.5 shrink-0 text-muted')}
                      aria-hidden="true"
                    />
                    <span class="min-w-0 flex-1 truncate">{node.title || node.id}</span>
                    <Show when={node.issue_id}>
                      {(issueId) => <span class="shrink-0 text-code text-muted">{issueId()}</span>}
                    </Show>
                    <Show when={dot() !== null}>
                      <StatusDot tone={dot() ?? 'neutral'} pulse={status() === 'running'} />
                    </Show>
                  </RowButton>
                </li>
              );
            }}
          </For>
        </ul>
      </Show>
    </div>
  );
}
