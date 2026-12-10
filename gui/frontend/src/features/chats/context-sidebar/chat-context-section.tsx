import { Show, splitProps, type JSX } from 'solid-js';
import {
  CollapsibleContent,
  CollapsibleRoot,
  CollapsibleTrigger,
} from '../../../components/ui/collapsible';
import { SectionLabel } from '../../../components/ui/section-label';
import { cn } from '../../../lib/utils';

export interface ChatContextSectionProps {
  readonly title: string;
  readonly summary?: string;
  readonly ariaLabel: string;
  readonly open: boolean;
  readonly onOpenChange: (open: boolean) => void;
  readonly actions?: JSX.Element;
  readonly testId?: string;
  readonly children: JSX.Element;
}

/**
 * One collapsible inspector section: chevron + `h3` title + right-aligned
 * summary, optional `actions`, and a body that mounts only while open.
 * The single place that owns a section header, so callers never stack a
 * second `SectionLabel` above their content.
 */
export function ChatContextSection(props: ChatContextSectionProps): JSX.Element {
  const [local] = splitProps(props, [
    'title',
    'summary',
    'ariaLabel',
    'open',
    'onOpenChange',
    'actions',
    'testId',
    'children',
  ]);

  return (
    <section aria-label={local.ariaLabel} data-testid={local.testId} class="flex flex-col gap-1">
      <CollapsibleRoot open={local.open} onOpenChange={local.onOpenChange}>
        <div class="flex items-center justify-between gap-1">
          <CollapsibleTrigger class="min-w-0 flex-1 py-0.5">
            <span
              class={cn(
                'i-mdi-chevron-right size-3.5 shrink-0 text-muted transition-transform duration-fast',
                local.open && 'rotate-90',
              )}
              aria-hidden="true"
            />
            <SectionLabel as="h3" class="truncate">
              {local.title}
            </SectionLabel>
            <Show when={(local.summary ?? '') !== ''}>
              <span class="shrink-0 text-code tabular-nums text-muted">{local.summary}</span>
            </Show>
          </CollapsibleTrigger>
          <Show when={local.actions !== undefined}>
            <div class="flex shrink-0 items-center gap-1">{local.actions}</div>
          </Show>
        </div>
        <CollapsibleContent class="pt-1.5">{local.children}</CollapsibleContent>
      </CollapsibleRoot>
    </section>
  );
}
