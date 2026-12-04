import { type JSX, Show } from 'solid-js';
import { Badge } from '../../components/ui/badge';
import { Button } from '../../components/ui/button';
import { FastTip, TruncateTooltip } from '../../components/ui/action-tooltip';
import { SectionLabel } from '../../components/ui/section-label';
import type { DepNode } from '../../types/issue';
import { cn } from '../../lib/utils';

export function SectionTitle(props: {
  readonly icon: string;
  readonly label: string;
  readonly count?: number;
  readonly quiet?: boolean;
}): JSX.Element {
  return (
    <div class="mb-2 flex items-center gap-1.5">
      <span class={cn(props.icon, 'size-3.5 text-muted')} aria-hidden="true" />
      <Show
        when={props.quiet === true}
        fallback={<SectionLabel as="h4">{props.label}</SectionLabel>}
      >
        <h4 class="m-0 text-title text-fg">{props.label}</h4>
      </Show>
      <Show when={props.count !== undefined}>
        <Badge variant="neutral" class="tabular-nums">
          {props.count}
        </Badge>
      </Show>
    </div>
  );
}

export function MetaRow(props: {
  readonly label: string;
  readonly children: JSX.Element;
}): JSX.Element {
  return (
    <div class="grid grid-cols-[6.5rem_minmax(0,1fr)] items-baseline gap-x-3 gap-y-0.5 py-1 text-body">
      <span class="text-muted">{props.label}</span>
      <span class="min-w-0 text-fg">{props.children}</span>
    </div>
  );
}

/** Click-through dep card (egui dep_card_row parity): opens the issue in-modal. */
export function DepCard(props: {
  readonly dep: DepNode;
  readonly onOpen: (id: string) => void;
}): JSX.Element {
  return (
    <FastTip label={`Open ${props.dep.id}`} triggerClass="w-full">
      <Button
        variant="ghost"
        size="sm"
        onClick={() => props.onOpen(props.dep.id)}
        class="h-auto w-full justify-start gap-2 border border-line bg-panel/60 px-2 py-1.5 text-left text-body"
      >
        <Show when={props.dep.status !== undefined && props.dep.status !== ''}>
          <Badge variant="neutral" class="shrink-0 capitalize">
            {props.dep.status ?? ''}
          </Badge>
        </Show>
        <span class="shrink-0 text-code text-muted">{props.dep.id}</span>
        <TruncateTooltip title={props.dep.title} triggerClass="min-w-0 flex-1 truncate text-pop-fg">
          {props.dep.title}
        </TruncateTooltip>
        <Show when={props.dep.kind !== undefined}>
          <Badge variant="purple" class="shrink-0 capitalize">
            {props.dep.kind ?? ''}
          </Badge>
        </Show>
        <span class="i-mdi-arrow-top-right size-3.5 shrink-0 text-muted" aria-hidden="true" />
      </Button>
    </FastTip>
  );
}
