import { For, Show, type JSX } from 'solid-js';
import { Button } from '../../components/ui/button';
import { Spinner } from '../../components/ui/spinner';
import { cn } from '../../lib/utils';
import type { IdeaNudges } from '../../types/ideas';
import { aiSourceLabel } from './ai-label';
import { hasNudges } from './use-idea-nudges';

interface NudgeListProps {
  readonly title: string;
  readonly items: readonly string[];
  readonly action: string;
  readonly onPick: (text: string) => void;
}

function NudgeList(props: NudgeListProps): JSX.Element {
  return (
    <Show when={props.items.length > 0}>
      <div class="min-w-0 flex-1">
        <h4 class="mb-1 text-label text-muted">{props.title}</h4>
        <ul class="flex flex-col gap-2">
          <For each={props.items}>
            {(item) => (
              <li class="flex items-start gap-2">
                <p class="min-w-0 flex-1 text-body text-fg">{item}</p>
                <Button
                  size="sm"
                  variant="ghost"
                  class="shrink-0"
                  aria-label={`${props.action}: ${item}`}
                  onClick={() => props.onPick(item)}
                >
                  {props.action}
                </Button>
              </li>
            )}
          </For>
        </ul>
      </div>
    </Show>
  );
}

export interface IdeaNudgeListsProps {
  readonly nudges: IdeaNudges;
  readonly asking: boolean;
  /** Side by side when there is room, for the writing sheet. */
  readonly wide?: boolean;
  readonly onAsk: () => void;
  readonly onAnswer: (question: string) => void;
  readonly onUse: (direction: string) => void;
}

/** Questions to answer and directions to take over, with the model they came from. */
export function IdeaNudgeLists(props: IdeaNudgeListsProps): JSX.Element {
  const filled = (): boolean => hasNudges(props.nudges);

  return (
    <div class="flex flex-col gap-3">
      <Show when={filled()}>
        <div class={cn('flex flex-col gap-3', props.wide === true && 'md:flex-row md:gap-8')}>
          <NudgeList
            title="Questions"
            items={props.nudges.questions}
            action="Answer"
            onPick={(question) => props.onAnswer(question)}
          />
          <NudgeList
            title="Directions"
            items={props.nudges.directions}
            action="Use"
            onPick={(direction) => props.onUse(direction)}
          />
        </div>
      </Show>
      <Show when={props.nudges.problem !== ''}>
        <p role="status" class="text-body text-muted">
          {props.nudges.problem}
        </p>
      </Show>
      <div class="flex flex-wrap items-center gap-2">
        <Show
          when={!props.asking}
          fallback={
            <p role="status" class="flex items-center gap-2 text-meta">
              <Spinner size="sm" /> Thinking about this idea…
            </p>
          }
        >
          <Button size="sm" variant="secondary" onClick={() => props.onAsk()}>
            <span class="i-mdi-lightbulb-on-outline size-3.5" aria-hidden="true" />
            {filled() ? 'Show me others' : 'Help me go on'}
          </Button>
        </Show>
        <Show when={filled() && props.nudges.model !== ''}>
          <span class="text-meta">
            From {aiSourceLabel(props.nudges.provider, props.nudges.model)}
          </span>
        </Show>
      </div>
    </div>
  );
}
