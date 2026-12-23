import { For, Show, type JSX } from 'solid-js';
import { Badge } from '../../components/ui/badge';
import { Button } from '../../components/ui/button';
import { RowButton } from '../../components/ui/row-button';
import type { Idea, IdeaLink } from '../../types/ideas';
import { ideaConnections, type IdeaNeighbour } from './idea-chat';
import { ideaTitle, relationLabel } from './map/map-model';

export interface IdeaListProps {
  readonly ideas: readonly Idea[];
  readonly allIdeas: readonly Idea[];
  readonly links: readonly IdeaLink[];
  readonly selectedId: string | null;
  readonly onSelect: (id: string) => void;
  readonly onOpenSheet: (id: string) => void;
}

/** The same ideas, tags and links as the map, as an accessible list. */
export function IdeaList(props: IdeaListProps): JSX.Element {
  return (
    <div class="min-h-0 flex-1 overflow-y-auto bg-surface" data-testid="idea-list">
      <Show
        when={props.ideas.length > 0}
        fallback={
          <p class="px-4 py-8 text-center text-body text-muted">No ideas match this view.</p>
        }
      >
        <ul class="divide-y divide-line">
          <For each={props.ideas}>
            {(idea) => {
              const connections = (): readonly IdeaNeighbour[] =>
                ideaConnections(idea.id, { ideas: props.allIdeas, links: props.links });
              return (
                <li
                  class="flex flex-col gap-1.5 px-4 py-3"
                  aria-current={props.selectedId === idea.id ? 'true' : undefined}
                >
                  <div class="flex items-center gap-2">
                    <RowButton
                      class="min-w-0 flex-1"
                      aria-label={`Select idea: ${ideaTitle(idea)}`}
                      onClick={() => props.onSelect(idea.id)}
                    >
                      <span class="truncate text-body-strong text-fg">{ideaTitle(idea)}</span>
                    </RowButton>
                    <Show when={idea.private}>
                      <Badge variant="neutral">
                        <span class="i-mdi-lock-outline mr-1 size-3.5" aria-hidden="true" />
                        Private
                      </Badge>
                    </Show>
                    <Button
                      size="sm"
                      variant="ghost"
                      aria-label={`Open sheet for ${ideaTitle(idea)}`}
                      onClick={() => props.onOpenSheet(idea.id)}
                    >
                      Open sheet
                    </Button>
                  </div>
                  <p class="whitespace-pre-wrap break-words text-body text-fg">{idea.body}</p>
                  <Show when={idea.tags.length > 0}>
                    <div class="flex flex-wrap items-center gap-1.5">
                      <For each={idea.tags}>
                        {(tag) => (
                          <Badge variant="neutral">
                            {tag.name}
                            <span class="sr-only">
                              {tag.source === 'ai' ? ' (suggested tag)' : ' (your tag)'}
                            </span>
                          </Badge>
                        )}
                      </For>
                    </div>
                  </Show>
                  <Show when={connections().length > 0}>
                    <ul
                      class="flex flex-col gap-1"
                      aria-label={`Connections of ${ideaTitle(idea)}`}
                    >
                      <For each={connections()}>
                        {(neighbour) => (
                          <li class="text-meta text-muted">
                            <span class="text-fg">{ideaTitle(neighbour.idea)}</span>
                            <Show when={relationLabel(neighbour.relation) !== ''}>
                              <span> · {relationLabel(neighbour.relation)}</span>
                            </Show>
                            <Show when={neighbour.state === 'suggested'}>
                              <span> · suggested</span>
                            </Show>
                            <Show when={neighbour.reason.trim() !== ''}>
                              <span> — {neighbour.reason}</span>
                            </Show>
                          </li>
                        )}
                      </For>
                    </ul>
                  </Show>
                  <Show when={idea.question !== ''}>
                    <p class="text-body text-fg">
                      <span class="text-label text-muted">Open question: </span>
                      {idea.question}
                    </p>
                  </Show>
                </li>
              );
            }}
          </For>
        </ul>
      </Show>
    </div>
  );
}
