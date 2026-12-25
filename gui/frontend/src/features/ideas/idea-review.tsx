import { For, Show, type JSX } from 'solid-js';
import { Button } from '../../components/ui/button';
import {
  Dialog,
  DialogBody,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from '../../components/ui/dialog';
import type { Idea } from '../../types/ideas';
import { ideaTitle } from './map/map-model';

export interface IdeaReviewProps {
  readonly open: boolean;
  readonly ideas: readonly Idea[];
  readonly onClose: () => void;
  readonly onKeep: (id: string) => void;
  /** Hidden when the host provides its own chat (embedded mode). */
  readonly onThinkFurther?: (id: string) => void;
  readonly onLetGo: (id: string) => void;
}

/** "Look back": the three ideas visited longest ago, with keep, open and let go. */
export function IdeaReview(props: IdeaReviewProps): JSX.Element {
  return (
    <Dialog
      open={props.open}
      onOpenChange={(open) => {
        if (!open) {
          props.onClose();
        }
      }}
    >
      <DialogContent size="md">
        <DialogHeader>
          <DialogTitle>Look back</DialogTitle>
          <DialogDescription>
            Three ideas you haven't visited in a while. Nothing else will remind you.
          </DialogDescription>
        </DialogHeader>
        <DialogBody>
          <Show
            when={props.ideas.length > 0}
            fallback={
              <p class="py-4 text-center text-body text-muted">No ideas to look back on.</p>
            }
          >
            <ul class="flex flex-col gap-3" data-testid="idea-review-list">
              <For each={props.ideas}>
                {(idea) => (
                  <li class="flex flex-col gap-2 rounded-card border border-line px-3 py-2.5">
                    <p class="text-body-strong text-fg">{ideaTitle(idea)}</p>
                    <p class="whitespace-pre-wrap break-words text-body text-fg">{idea.body}</p>
                    <div class="flex flex-wrap items-center gap-1.5">
                      <Button size="sm" variant="secondary" onClick={() => props.onKeep(idea.id)}>
                        Keep
                      </Button>
                      <Show when={props.onThinkFurther !== undefined}>
                        <Button
                          size="sm"
                          variant="default"
                          onClick={() => props.onThinkFurther?.(idea.id)}
                        >
                          Think further
                        </Button>
                      </Show>
                      <Button size="sm" variant="danger" onClick={() => props.onLetGo(idea.id)}>
                        Let go
                      </Button>
                    </div>
                  </li>
                )}
              </For>
            </ul>
          </Show>
        </DialogBody>
      </DialogContent>
    </Dialog>
  );
}
