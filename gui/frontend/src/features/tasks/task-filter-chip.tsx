import { For, Show, type JSX } from 'solid-js';
import { Button } from '../../components/ui/button';
import {
  DropdownMenuCheckboxItem,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuRoot,
  DropdownMenuTrigger,
} from '../../components/ui/dropdown-menu';
import { IconButton } from '../../components/ui/icon-button';
import { cn } from '../../lib/utils';
import { chipSummary } from './task-list-model';

export interface TaskFilterChipOption {
  readonly value: string;
  readonly label: string;
  readonly iconClass?: string;
}

export interface TaskFilterChipProps {
  readonly label: string;
  readonly iconClass: string;
  readonly options: readonly TaskFilterChipOption[];
  readonly selected: ReadonlySet<string>;
  readonly onToggle: (value: string) => void;
  readonly onClear: () => void;
}

const INACTIVE_CLASS = 'border border-dashed border-line text-muted';
const ACTIVE_CLASS = 'border border-solid border-line bg-raised text-fg';

/** Linear-style dashed filter chip: a multi-select dropdown plus a clear button once active. */
export function TaskFilterChip(props: TaskFilterChipProps): JSX.Element {
  const active = (): boolean => props.selected.size > 0;
  // Selections that vanished from `options` (e.g. a label removed by a refetch) stay visible
  // and untickable: they are listed after the real options, labelled with their raw value.
  const menuOptions = (): readonly TaskFilterChipOption[] => {
    const known = new Set(props.options.map((option) => option.value));
    const stale = [...props.selected]
      .filter((value) => !known.has(value))
      .map((value) => ({ value, label: value }));
    return [...props.options, ...stale];
  };
  const selectedLabels = (): readonly string[] =>
    menuOptions()
      .filter((option) => props.selected.has(option.value))
      .map((option) => option.label);
  const triggerText = (): string =>
    active() ? `${props.label}: ${chipSummary(selectedLabels())}` : props.label;

  return (
    <span class="inline-flex max-w-full items-center gap-0.5">
      <DropdownMenuRoot placement="bottom-start">
        <DropdownMenuTrigger
          as={Button}
          variant="ghost"
          size="sm"
          data-filter-chip={props.label}
          class={cn('rounded-pill', active() ? ACTIVE_CLASS : INACTIVE_CLASS)}
        >
          <span class={cn(props.iconClass, 'size-3.5 shrink-0')} aria-hidden="true" />
          <span class="max-w-40 truncate">{triggerText()}</span>
        </DropdownMenuTrigger>
        <DropdownMenuContent class="min-w-44">
          <Show
            when={menuOptions().length > 0}
            fallback={<DropdownMenuItem disabled>No options</DropdownMenuItem>}
          >
            <For each={menuOptions()}>
              {(option) => (
                <DropdownMenuCheckboxItem
                  checked={props.selected.has(option.value)}
                  onChange={() => props.onToggle(option.value)}
                  iconClass={option.iconClass}
                >
                  {option.label}
                </DropdownMenuCheckboxItem>
              )}
            </For>
          </Show>
        </DropdownMenuContent>
      </DropdownMenuRoot>
      <Show when={active()}>
        <IconButton
          size="sm"
          label={'Clear '.concat(props.label)}
          icon="i-mdi-close"
          onClick={() => props.onClear()}
        />
      </Show>
    </span>
  );
}
