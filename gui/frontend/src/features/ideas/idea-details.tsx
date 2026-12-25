import { For, Show, createEffect, createSignal, on, type JSX } from 'solid-js';
import { Badge } from '../../components/ui/badge';
import { Button } from '../../components/ui/button';
import {
  Dialog,
  DialogBody,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '../../components/ui/dialog';
import { Input } from '../../components/ui/input';
import type { Idea } from '../../types/ideas';
import { aiSourceLabel } from './ai-label';
import type { IdeaNeighbour } from './idea-chat';
import { IdeaNudgeLists } from './idea-nudge-lists';
import type { IdeaNudgeState } from './use-idea-nudges';
import { ideaTitle, relationLabel } from './map/map-model';

export interface IdeaDetailsProps {
  readonly idea: Idea;
  readonly neighbours: readonly IdeaNeighbour[];
  /** Questions and directions for this idea; null while it is private. */
  readonly nudges: IdeaNudgeState | null;
  readonly onAskNudges: (id: string) => void;
  /** Starts an own paragraph after the idea, with the question in view. */
  readonly onAnswer: (id: string, question: string) => void;
  /** Takes a direction over as an own paragraph after the idea. */
  readonly onUseDirection: (id: string, direction: string) => void;
  readonly onOpenSheet: (id: string) => void;
  /** Hidden when the host provides its own chat (embedded mode). */
  readonly onThinkFurther?: (id: string) => void;
  readonly onTurnIntoTask: (id: string) => void;
  readonly onAddToCanvas: (id: string) => void;
  readonly onLink: (aId: string, bId: string) => void;
  readonly onUnlink: (aId: string, bId: string) => void;
  readonly onAddTag: (id: string, name: string) => void;
  readonly onRemoveTag: (id: string, name: string) => void;
  readonly onDismissQuestion: (id: string) => void;
  readonly onDelete: (id: string) => void;
}

/** Full text, tags, connections and actions for the selected idea. */
export function IdeaDetails(props: IdeaDetailsProps): JSX.Element {
  const [tagDraft, setTagDraft] = createSignal('');
  const [confirmPrivateChat, setConfirmPrivateChat] = createSignal(false);

  createEffect(
    on(
      () => props.idea.id,
      () => setTagDraft(''),
      { defer: true },
    ),
  );

  const submitTag = (): void => {
    const name = tagDraft().trim();
    if (name === '') {
      return;
    }
    props.onAddTag(props.idea.id, name);
    setTagDraft('');
  };

  const requestThinkFurther = (): void => {
    if (props.idea.private) {
      setConfirmPrivateChat(true);
      return;
    }
    props.onThinkFurther?.(props.idea.id);
  };

  return (
    <section
      aria-label="Selected idea"
      data-testid="idea-details"
      class="flex max-h-1/2 min-h-0 shrink-0 flex-col gap-3 overflow-y-auto border-t border-line bg-surface px-4 py-3 md:max-h-none md:w-80 md:border-t-0 md:border-l"
    >
      <div class="flex items-start justify-between gap-3">
        <p class="min-w-0 flex-1 whitespace-pre-wrap break-words text-body text-fg">
          {props.idea.body}
        </p>
        <Show when={props.idea.private}>
          <Badge variant="neutral" class="shrink-0">
            <span class="i-mdi-lock-outline mr-1 size-3.5" aria-hidden="true" />
            Private
          </Badge>
        </Show>
      </div>

      <div class="flex flex-wrap items-center gap-1.5" data-testid="idea-details-tags">
        <For each={props.idea.tags}>
          {(tag) => (
            <span class="inline-flex items-center gap-1 rounded-pill bg-fg/6 px-2 py-0.5 text-meta text-fg">
              <span>{tag.name}</span>
              <Button
                size="icon"
                variant="ghost"
                aria-label={`Remove tag ${tag.name}`}
                class="size-5 shrink-0"
                onClick={() => props.onRemoveTag(props.idea.id, tag.name)}
              >
                <span class="i-mdi-close size-3" aria-hidden="true" />
              </Button>
            </span>
          )}
        </For>
        <Input
          aria-label="Add tag"
          placeholder="Add tag"
          value={tagDraft()}
          class="h-control-sm w-32"
          onInput={(event) => setTagDraft(event.currentTarget.value)}
          onKeyDown={(event) => {
            if (event.key === 'Enter') {
              event.preventDefault();
              submitTag();
            }
          }}
        />
        <Button size="sm" variant="ghost" onClick={submitTag}>
          Add tag
        </Button>
      </div>

      <Show when={props.neighbours.length > 0}>
        <div>
          <h3 class="mb-1 text-label text-muted">Connections</h3>
          <ul class="flex flex-col gap-1.5" data-testid="idea-details-links">
            <For each={props.neighbours}>
              {(neighbour) => (
                <li class="text-body text-fg">
                  <span class="text-body-strong">{ideaTitle(neighbour.idea)}</span>
                  <Show when={relationLabel(neighbour.relation) !== ''}>
                    <span class="text-meta text-muted"> · {relationLabel(neighbour.relation)}</span>
                  </Show>
                  <Show when={neighbour.idea.private}>
                    <span
                      class="i-mdi-lock-outline ml-1 size-3.5 align-[-2px]"
                      aria-hidden="true"
                    />
                  </Show>
                  <Show when={neighbour.reason.trim() !== ''}>
                    <p class="text-meta text-muted">{neighbour.reason}</p>
                  </Show>
                  <div class="flex items-center gap-1">
                    <Show when={neighbour.state === 'suggested'}>
                      <span class="text-meta text-muted">Suggested</span>
                      <Button
                        size="sm"
                        variant="ghost"
                        aria-label={`Keep connection to ${ideaTitle(neighbour.idea)}`}
                        onClick={() => props.onLink(props.idea.id, neighbour.idea.id)}
                      >
                        Keep
                      </Button>
                    </Show>
                    <Button
                      size="sm"
                      variant="ghost"
                      aria-label={`Remove connection to ${ideaTitle(neighbour.idea)}`}
                      onClick={() => props.onUnlink(props.idea.id, neighbour.idea.id)}
                    >
                      Remove
                    </Button>
                  </div>
                </li>
              )}
            </For>
          </ul>
        </div>
      </Show>

      <Show when={props.idea.question !== ''}>
        <div class="rounded-card border border-line px-3 py-2">
          <h3 class="mb-1 text-label text-muted">Open question</h3>
          <p class="text-body text-fg">{props.idea.question}</p>
          <div class="mt-1 flex items-center gap-1">
            <Button
              size="sm"
              variant="ghost"
              onClick={() => props.onAnswer(props.idea.id, props.idea.question)}
            >
              Answer
            </Button>
            <Button
              size="sm"
              variant="ghost"
              onClick={() => props.onDismissQuestion(props.idea.id)}
            >
              Dismiss
            </Button>
          </div>
        </div>
      </Show>

      <Show when={props.nudges}>
        {(state) => (
          <section aria-label="Ways to go on">
            <h3 class="mb-1 text-body-strong text-fg">Ways to go on</h3>
            <IdeaNudgeLists
              nudges={state().nudges}
              asking={state().asking}
              onAsk={() => props.onAskNudges(props.idea.id)}
              onAnswer={(question) => props.onAnswer(props.idea.id, question)}
              onUse={(direction) => props.onUseDirection(props.idea.id, direction)}
            />
          </section>
        )}
      </Show>

      <div class="flex flex-wrap items-center gap-1.5">
        <Button size="sm" variant="default" onClick={() => props.onOpenSheet(props.idea.id)}>
          <span class="i-mdi-file-edit-outline size-3.5" aria-hidden="true" />
          Open sheet
        </Button>
        <Show when={props.onThinkFurther !== undefined}>
          <Button size="sm" variant="secondary" onClick={requestThinkFurther}>
            <span class="i-mdi-comment-processing-outline size-3.5" aria-hidden="true" />
            Think further
          </Button>
        </Show>
        <Button size="sm" variant="secondary" onClick={() => props.onTurnIntoTask(props.idea.id)}>
          <span class="i-mdi-checkbox-marked-circle-outline size-3.5" aria-hidden="true" />
          Turn into task
        </Button>
        <Button size="sm" variant="secondary" onClick={() => props.onAddToCanvas(props.idea.id)}>
          <span class="i-mdi-graph-outline size-3.5" aria-hidden="true" />
          Add to canvas
        </Button>
        <Button size="sm" variant="danger" onClick={() => props.onDelete(props.idea.id)}>
          <span class="i-mdi-trash-can-outline size-3.5" aria-hidden="true" />
          Delete
        </Button>
      </div>

      <Show when={!props.idea.private && props.idea.ai_model !== ''}>
        <p class="text-meta">
          Tags and links suggested by {aiSourceLabel(props.idea.ai_provider, props.idea.ai_model)}
        </p>
      </Show>

      <Dialog open={confirmPrivateChat()} onOpenChange={setConfirmPrivateChat}>
        <DialogContent size="sm">
          <DialogHeader>
            <DialogTitle>Start a chat with this private idea?</DialogTitle>
            <DialogDescription>
              This idea is marked private. Starting a chat sends it, and its non-private
              connections, to the chat model.
            </DialogDescription>
          </DialogHeader>
          <DialogBody>
            <p class="whitespace-pre-wrap break-words text-body text-fg">{props.idea.body}</p>
          </DialogBody>
          <DialogFooter>
            <Button variant="secondary" onClick={() => setConfirmPrivateChat(false)}>
              Cancel
            </Button>
            <Button
              variant="primary"
              onClick={() => {
                setConfirmPrivateChat(false);
                props.onThinkFurther?.(props.idea.id);
              }}
            >
              Start chat
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </section>
  );
}
