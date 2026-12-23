import { Show, type JSX } from 'solid-js';
import { IconButton } from '../../../components/ui/icon-button';
import { Spinner } from '../../../components/ui/spinner';
import { cn } from '../../../lib/utils';
import { IdeaNudgeLists } from '../idea-nudge-lists';
import type { IdeaNudgeState } from '../use-idea-nudges';

export interface SheetHelpProps {
  readonly open: boolean;
  /** Why this paragraph gets no help; empty when it does. */
  readonly hint: string;
  readonly state: IdeaNudgeState | null;
  /** The question being answered; empty when there is none. */
  readonly question: string;
  readonly onAsk: () => void;
  readonly onAnswer: (question: string) => void;
  readonly onUse: (direction: string) => void;
  readonly onClose: () => void;
  readonly onCloseQuestion: () => void;
}

const STRIP_CLASS =
  'mx-auto flex w-full max-w-4xl shrink-0 items-start gap-3 border-t border-line px-6 py-3';

/** Help the user asked for while writing, or the question they are answering right now. */
export function SheetHelp(props: SheetHelpProps): JSX.Element {
  return (
    <Show
      when={props.open}
      fallback={
        <Show when={props.question !== ''}>
          <section aria-label="Question you are answering" class={STRIP_CLASS}>
            <p class="min-w-0 flex-1 text-body text-muted">{props.question}</p>
            <IconButton icon="i-mdi-close" label="Hide question" onClick={props.onCloseQuestion} />
          </section>
        </Show>
      }
    >
      <section aria-label="Ways to go on" class={cn(STRIP_CLASS, 'max-h-1/2 overflow-y-auto')}>
        <div class="min-w-0 flex-1">
          <Show
            when={props.hint === ''}
            fallback={
              <p role="status" class="text-body text-muted">
                {props.hint}
              </p>
            }
          >
            <Show when={props.state} fallback={<Spinner size="sm" />}>
              {(state) => (
                <IdeaNudgeLists
                  wide
                  nudges={state().nudges}
                  asking={state().asking}
                  onAsk={props.onAsk}
                  onAnswer={props.onAnswer}
                  onUse={props.onUse}
                />
              )}
            </Show>
          </Show>
        </div>
        <IconButton icon="i-mdi-close" label="Close help" onClick={props.onClose} />
      </section>
    </Show>
  );
}
