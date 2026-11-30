import { For, Show, createMemo, splitProps, type JSX } from 'solid-js';
import type { CanvasQueueJob } from '../../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import { Button } from '../../../components/ui/button';
import { RowButton } from '../../../components/ui/row-button';
import type { ThreadBuildState } from '../build-flow/build-flow-model';
import { formatTokens } from '../chat-center-helpers';

export interface ChatContextBuildsProps {
  readonly state: ThreadBuildState;
  readonly onOpenJob: (jobId: string) => void;
  readonly onRetry: () => void;
}

function newestFirst(a: CanvasQueueJob, b: CanvasQueueJob): number {
  if (a.created_at === b.created_at) {
    return 0;
  }
  return a.created_at > b.created_at ? -1 : 1;
}

export function ChatContextBuilds(props: ChatContextBuildsProps): JSX.Element {
  const [local] = splitProps(props, ['state', 'onOpenJob', 'onRetry']);

  const sortedJobs = createMemo(() => local.state.jobs.toSorted(newestFirst));

  return (
    <div class="flex flex-col gap-2">
      <p class="px-1 text-meta text-muted tabular-nums">
        {local.state.activeCount} running · {local.state.failedCount} failed ·{' '}
        {local.state.jobs.length} jobs
      </p>

      <Show when={local.state.failedCount > 0}>
        <Button
          type="button"
          size="sm"
          variant="secondary"
          class="h-8 w-full"
          onClick={() => local.onRetry()}
        >
          <span class="i-mdi-replay size-4" aria-hidden="true" />
          <span>Retry failed</span>
        </Button>
      </Show>

      <Show
        when={sortedJobs().length > 0}
        fallback={<p class="px-1 text-meta text-muted">No builds yet.</p>}
      >
        <ul aria-label="Thread builds" class="flex flex-col gap-0.5">
          <For each={sortedJobs()}>
            {(job: CanvasQueueJob) => (
              <li>
                <RowButton
                  onClick={() => local.onOpenJob(job.id)}
                  class="flex-col items-start gap-0.5 px-1.5 py-1.5 hover:bg-panel"
                >
                  <span class="block w-full truncate text-body text-fg">{job.title || job.id}</span>
                  <span class="flex w-full items-center gap-1.5 text-code text-muted tabular-nums">
                    <span>{job.kind}</span>
                    <span>·</span>
                    <span>{job.status}</span>
                    <span>·</span>
                    <span>{formatTokens(job.tokens_in + job.tokens_out)} tok</span>
                  </span>
                </RowButton>
              </li>
            )}
          </For>
        </ul>
      </Show>
    </div>
  );
}
