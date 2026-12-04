import { For, type JSX, splitProps } from 'solid-js';
import { Button } from '../../components/ui/button';
import { cn } from '../../lib/utils';
import {
  TICKET_TEMPLATES,
  type TicketTemplateDefinition,
  type TicketTemplateId,
} from './ticket-templates';

export interface TicketTemplateStripProps {
  readonly activeId: TicketTemplateId;
  readonly onSelect: (template: TicketTemplateDefinition) => void;
}

export function TicketTemplateStrip(props: TicketTemplateStripProps): JSX.Element {
  const [local] = splitProps(props, ['activeId', 'onSelect']);

  return (
    <div class="flex flex-wrap items-center gap-1.5" role="group" aria-label="Ticket template">
      <span class="mr-1 text-label">Template:</span>
      <For each={TICKET_TEMPLATES}>
        {(tpl) => {
          const isActive = () => local.activeId === tpl.id;
          return (
            <Button
              type="button"
              variant={isActive() ? 'secondary' : 'outline'}
              size="sm"
              aria-pressed={isActive()}
              onClick={() => local.onSelect(tpl)}
              class={cn(
                'gap-1.5 px-2.5 text-meta',
                isActive()
                  ? 'border-accent bg-accent/15 text-accent-text'
                  : 'text-muted hover:text-fg',
              )}
            >
              <span class={cn(tpl.icon, 'size-3.5 shrink-0')} aria-hidden="true" />
              <span>{tpl.label}</span>
            </Button>
          );
        }}
      </For>
    </div>
  );
}
