import { type JSX, Show } from 'solid-js';
import { cn } from '../../../lib/utils';
import { FormField } from '../form-field';

export const glassSheetPopoverClass =
  'glass-sheet z-50 w-80 max-w-[min(20rem,92vw)] rounded-card border border-line p-3 text-fg shadow-lg outline-hidden';

export const glassSheetHintClass =
  'glass-sheet z-50 w-72 max-w-[min(18rem,92vw)] rounded-card border border-line p-2.5 text-fg shadow-lg';

export interface GlassSheetMetaProps {
  readonly iconClass?: string;
  readonly title: string;
  readonly purpose: string;
  readonly command: string;
}

export function GlassSheetHeader(props: {
  readonly iconClass?: string;
  readonly title: string;
  readonly class?: string;
}): JSX.Element {
  return (
    <div class={cn('flex items-center gap-2', props.class)}>
      <Show when={props.iconClass}>
        {(icon) => <span class={cn(icon(), 'size-4 shrink-0 text-accent-fg')} aria-hidden="true" />}
      </Show>
      <p class="m-0 text-title text-fg">{props.title}</p>
    </div>
  );
}

export function GlassSheetPurpose(props: {
  readonly children: JSX.Element;
  readonly class?: string;
}): JSX.Element {
  return (
    <p class={cn('m-0 mt-1.5 text-sm leading-snug text-muted', props.class)}>{props.children}</p>
  );
}

export function GlassSheetCommand(props: {
  readonly command: string;
  readonly class?: string;
}): JSX.Element {
  return (
    <p class={cn('m-0 mt-2 text-code leading-relaxed text-muted', props.class)}>{props.command}</p>
  );
}

export function GlassSheetFields(props: {
  readonly children: JSX.Element;
  readonly class?: string;
}): JSX.Element {
  return <div class={cn('mt-3 flex flex-col gap-2.5', props.class)}>{props.children}</div>;
}

export function GlassSheetField(props: {
  readonly label: string;
  readonly for?: string;
  readonly children: JSX.Element;
}): JSX.Element {
  return (
    <FormField
      label={props.label}
      for={props.for}
      class="flex flex-col gap-1"
      labelClass="mb-0 text-xs text-muted"
    >
      {props.children}
    </FormField>
  );
}

export function GlassSheetFooter(props: {
  readonly children: JSX.Element;
  readonly class?: string;
}): JSX.Element {
  return <div class={cn('mt-3 border-t border-line pt-3', props.class)}>{props.children}</div>;
}
