import { For, Show, type JSX } from 'solid-js';
import { Button } from '../../components/ui/button';
import { RowButton } from '../../components/ui/row-button';
import { cn } from '../../lib/utils';
import type { CanvasChatAgentId } from '../../types/canvas';

export interface ChatCenterEmptyStateProps {
  readonly provider: string;
  readonly model: string;
  readonly prompts: readonly string[];
  readonly onPickPrompt: (prompt: string) => void;
  readonly onPickMode?: (mode: CanvasChatAgentId) => void;
}

const MODE_STARTERS: readonly {
  readonly mode: CanvasChatAgentId;
  readonly label: string;
  readonly icon: string;
}[] = [
  { mode: 'general', label: 'Ask about this project', icon: 'i-mdi-chat-outline' },
  { mode: 'discuss', label: 'Bounce an idea', icon: 'i-mdi-chat-processing-outline' },
  { mode: 'architect', label: 'Plan a feature', icon: 'i-mdi-file-document-edit-outline' },
  { mode: 'build', label: 'Build something now', icon: 'i-mdi-hammer-wrench' },
];

/** What the focused chat shows before its first turn: the model and a few starter prompts. */
export function ChatCenterEmptyState(props: ChatCenterEmptyStateProps): JSX.Element {
  return (
    <div class="mx-auto flex w-full max-w-3xl flex-col items-center px-4 py-10 text-center">
      <span class="surface-toolbar inline-flex items-center gap-1 rounded-pill px-2.5 py-0.5 text-code text-muted">
        {props.provider} · {props.model === '' ? 'pick a model' : props.model}
      </span>
      <h2 class="mt-3 text-heading text-fg">What do you want to build or explore?</h2>
      <Show when={props.onPickMode !== undefined}>
        <div class="mt-4 flex w-full flex-wrap items-center justify-center gap-1.5">
          <For each={MODE_STARTERS}>
            {(starter) => (
              <Button
                type="button"
                variant="ghost"
                size="sm"
                data-testid={`mode-starter-${starter.mode}`}
                onClick={() => props.onPickMode?.(starter.mode)}
                class="rounded-pill border border-line bg-card text-card-fg hover:border-accent/40 hover:bg-accent/5"
              >
                <span class={cn(starter.icon, 'size-4 shrink-0 text-muted')} aria-hidden="true" />
                {starter.label}
              </Button>
            )}
          </For>
        </div>
      </Show>
      <div class="mt-4 flex w-full flex-col gap-2">
        <For each={props.prompts}>
          {(prompt) => (
            <RowButton
              onClick={() => props.onPickPrompt(prompt)}
              class="w-full cursor-pointer rounded-floating border border-card-line bg-card px-3 py-2 text-left text-body text-card-fg transition-colors hover:border-accent/40 hover:bg-accent/5"
            >
              {prompt}
            </RowButton>
          )}
        </For>
      </div>
    </div>
  );
}
