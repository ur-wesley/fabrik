import { For, Show, type JSX } from 'solid-js';
import type { AppEntityRef } from '../../lib/entity-links';
import { EntityChip } from './entity-chip';

export interface CreatedEntitiesStripProps {
  readonly entities: readonly AppEntityRef[];
  readonly class?: string;
}

export function CreatedEntitiesStrip(props: CreatedEntitiesStripProps): JSX.Element {
  return (
    <Show when={props.entities.length > 0}>
      <div class={props.class ?? 'mt-2 flex flex-wrap items-center gap-1.5'}>
        <span class="text-meta font-medium text-muted">Created</span>
        <For each={props.entities}>{(item) => <EntityChip entity={item} />}</For>
      </div>
    </Show>
  );
}
