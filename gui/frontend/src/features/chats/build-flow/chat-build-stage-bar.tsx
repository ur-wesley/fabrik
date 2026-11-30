import { For, Show, type JSX } from 'solid-js';
import { Button } from '../../../components/ui/button';
import { IconButton } from '../../../components/ui/icon-button';
import { cn } from '../../../lib/utils';
import {
  BUILD_STAGE_LABEL,
  BUILD_STAGE_ORDER,
  type BuildNextActionId,
  type ThreadBuildState,
} from './build-flow-model';

export interface ChatBuildStageBarProps {
  readonly state: ThreadBuildState;
  readonly busy?: boolean;
  readonly onNext: (id: BuildNextActionId) => void;
  readonly onOpenCanvas: () => void;
  readonly onOpenTracker: () => void;
}

type StageStatus = 'complete' | 'current' | 'upcoming';

const PILL_BASE =
  'inline-flex shrink-0 items-center gap-1 rounded-pill px-2 py-0.5 whitespace-nowrap';

const PILL_CLASS: Readonly<Record<StageStatus, string>> = {
  complete: 'text-muted',
  current: 'bg-accent/10 font-medium text-accent-text',
  upcoming: 'text-muted/60',
};

/**
 * Slim stage row under the chat header: Shape > Plan > Approve > Build > Verify > Ship,
 * with the next action as the primary button.
 */
export function ChatBuildStageBar(props: ChatBuildStageBarProps): JSX.Element {
  // A `done` stage is not in BUILD_STAGE_ORDER, so every stage counts as completed.
  const currentIndex = (): number =>
    props.state.stage === 'done'
      ? BUILD_STAGE_ORDER.length
      : BUILD_STAGE_ORDER.indexOf(props.state.stage);

  const statusOf = (index: number): StageStatus => {
    const current = currentIndex();
    if (index < current) {
      return 'complete';
    }
    if (index === current) {
      return 'current';
    }
    return 'upcoming';
  };

  return (
    <div class="flex shrink-0 items-center gap-2 border-b border-line px-3 py-1.5 text-meta">
      <div class="flex min-w-0 flex-1 items-center gap-1 overflow-x-auto">
        <For each={BUILD_STAGE_ORDER}>
          {(stage, index) => {
            const status = (): StageStatus => statusOf(index());
            return (
              <>
                <Show when={index() > 0}>
                  <span class="shrink-0 text-muted/60" aria-hidden="true">
                    ›
                  </span>
                </Show>
                <span
                  class={cn(PILL_BASE, PILL_CLASS[status()])}
                  aria-current={status() === 'current' ? 'step' : undefined}
                >
                  <Show when={status() === 'complete'}>
                    <span class="i-mdi-check size-3" aria-hidden="true" />
                  </Show>
                  {BUILD_STAGE_LABEL[stage]}
                </span>
              </>
            );
          }}
        </For>
        <Show when={props.state.activeCount > 0}>
          <span class="ml-1 inline-flex shrink-0 items-center gap-1.5 text-muted">
            <span
              class="size-1.5 shrink-0 animate-pulse rounded-pill bg-accent"
              aria-hidden="true"
            />
            {props.state.activeCount} building
          </span>
        </Show>
      </div>
      <div class="flex shrink-0 items-center gap-1">
        <Show when={props.state.next.id !== 'none'}>
          <Button
            type="button"
            size="sm"
            variant="primary"
            disabled={props.busy === true}
            onClick={() => props.onNext(props.state.next.id)}
          >
            {props.state.next.label}
          </Button>
        </Show>
        <IconButton
          label="Show on Canvas"
          icon="i-mdi-graph-outline"
          size="sm"
          onClick={() => props.onOpenCanvas()}
        />
        <IconButton
          label="Open Tracker"
          icon="i-mdi-format-list-checks"
          size="sm"
          onClick={() => props.onOpenTracker()}
        />
      </div>
    </div>
  );
}
