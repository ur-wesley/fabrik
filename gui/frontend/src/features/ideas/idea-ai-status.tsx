import { For, type JSX } from 'solid-js';
import { Button } from '../../components/ui/button';
import {
  PopoverBody,
  PopoverContent,
  PopoverFooter,
  PopoverHeader,
  PopoverRoot,
  PopoverTrigger,
} from '../../components/ui/popover';
import { acpProviderLabel } from '../../types/canvas';
import type { IdeaAIStatusView } from '../../types/ideas';
import { aiStatusLabel, aiStatusSentence } from './ai-label';

export interface IdeaAIStatusProps {
  readonly status: IdeaAIStatusView;
  /** Ideas the background AI has not read yet. */
  readonly waiting: number;
  readonly onRefresh: () => void;
  readonly onOpenSettings: () => void;
}

/** Toolbar chip naming the provider and model in use, with the details behind it. */
export function IdeaAIStatus(props: IdeaAIStatusProps): JSX.Element {
  const rows = (): readonly { readonly label: string; readonly value: string }[] => {
    const { status } = props;
    const all = [
      {
        label: 'Provider',
        value: status.resolved_provider === '' ? '' : acpProviderLabel(status.resolved_provider),
      },
      { label: 'Model', value: status.resolved_model },
      { label: 'Calls today', value: `${status.runs_today} of ${status.settings.daily_limit}` },
      { label: 'Ideas waiting', value: String(props.waiting) },
      { label: 'Last error', value: status.last_error },
    ];
    return all.filter((row) => row.value !== '');
  };

  return (
    <PopoverRoot
      placement="bottom-end"
      onOpenChange={(open) => {
        if (open) {
          props.onRefresh();
        }
      }}
    >
      <PopoverTrigger as={Button} size="sm" variant="ghost" class="max-w-64">
        <span class="i-mdi-creation-outline size-3.5 shrink-0" aria-hidden="true" />
        <span class="truncate">{aiStatusLabel(props.status)}</span>
      </PopoverTrigger>
      <PopoverContent size="md" aria-label="AI for ideas">
        <PopoverHeader title="AI for ideas" />
        <PopoverBody>
          <p class="mb-2 text-body text-fg">{aiStatusSentence(props.status)}</p>
          <dl class="grid grid-cols-[auto_1fr] gap-x-4 gap-y-1 text-meta">
            <For each={rows()}>
              {(row) => (
                <>
                  <dt>{row.label}</dt>
                  <dd class="min-w-0 text-right break-words text-fg tabular-nums">{row.value}</dd>
                </>
              )}
            </For>
          </dl>
        </PopoverBody>
        <PopoverFooter>
          <Button size="sm" variant="secondary" onClick={() => props.onOpenSettings()}>
            Change in Settings
          </Button>
        </PopoverFooter>
      </PopoverContent>
    </PopoverRoot>
  );
}
