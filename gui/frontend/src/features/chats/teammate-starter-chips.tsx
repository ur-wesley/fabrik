import { For, Show, createEffect, createSignal, type JSX } from 'solid-js';
import { Button } from '../../components/ui/button';
import { api } from '../../lib/api';
import { parseTeammateRef } from './agent-picker-popover';

export interface TeammateStarterChipsProps {
  readonly teammateRef: string | null;
  readonly draftEmpty: boolean;
  readonly onFill: (text: string) => void;
}

/** Conversation-starter chips for the picked teammate or squad lead. */
export function TeammateStarterChips(props: TeammateStarterChipsProps): JSX.Element {
  const [starters, setStarters] = createSignal<readonly string[]>([]);

  createEffect(() => {
    const parsed = parseTeammateRef(props.teammateRef);
    let cancelled = false;
    const apply = (next: readonly (string | null | undefined)[]): void => {
      if (!cancelled) {
        setStarters(next.filter((s): s is string => typeof s === 'string' && s !== ''));
      }
    };
    if (parsed === null) {
      setStarters([]);
    } else if (parsed.kind === 'agent') {
      void api.getAgent(parsed.slug).then((result) => {
        apply(result.isOk() ? (result.value.conversation_starters ?? []) : []);
      });
    } else {
      void api.getSquad(parsed.slug).then((squad) => {
        if (squad.isErr() || squad.value.leader_id === '') {
          apply([]);
          return;
        }
        void api.getAgent(squad.value.leader_id).then((lead) => {
          apply(lead.isOk() ? (lead.value.conversation_starters ?? []) : []);
        });
      });
    }
    return (): void => {
      cancelled = true;
    };
  });

  return (
    <Show when={props.draftEmpty && starters().length > 0}>
      <div class="flex flex-wrap items-center gap-1 px-1 pb-1" data-testid="teammate-starters">
        <For each={starters()}>
          {(starter) => (
            <Button
              type="button"
              variant="ghost"
              size="sm"
              class="rounded-pill border border-line"
              onClick={() => props.onFill(starter)}
            >
              <span class="i-mdi-chat-plus-outline size-3.5" aria-hidden="true" />
              <span>{starter}</span>
            </Button>
          )}
        </For>
      </div>
    </Show>
  );
}
