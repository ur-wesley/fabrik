import { For, Show, type JSX } from 'solid-js';
import { CommandGroup, CommandItem, CommandList } from '../../components/ui/command';
import {
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuRoot,
  DropdownMenuTrigger,
} from '../../components/ui/dropdown-menu';
import { Kbd } from '../../components/ui/kbd';
import { EmptyState } from '../../components/ui/empty-state';
import { Spinner } from '../../components/ui/spinner';
import { cn } from '../../lib/utils';
import { TruncateTip } from '../../components/ui/action-tooltip';
import { IconButton } from '../../components/ui/icon-button';
import {
  pickerShortcutBinding,
  reasoningLevelLabel,
  type ParsedModelEntry,
} from './model-picker-data';
import type { ModelPickerRailTab } from './model-picker-provider-tabs';

export interface ModelPickerListProps {
  readonly query: string;
  readonly loading?: boolean;
  readonly railTab?: ModelPickerRailTab;
  /** Provider whose models are listed; named in the empty state so the rail switch is obvious. */
  readonly provider: string;
  /** Row key of the row holding the current model (drawn as selected). */
  readonly currentKey: string;
  /** Row key cmdk currently highlights; arrow keys step this row's level. */
  readonly highlightedKey: string;
  readonly visibleItems: readonly ParsedModelEntry[];
  readonly isFavorite: (rowKey: string) => boolean;
  readonly onSelectRow: (row: ParsedModelEntry) => void;
  readonly onToggleFavorite: (rowKey: string, event: MouseEvent) => void;
  readonly showReasoning: boolean;
  /** The row's current level (already resolved and clamped). */
  readonly levelFor: (row: ParsedModelEntry) => string;
  readonly onLevelChange: (row: ParsedModelEntry, level: string) => void;
  /** delta is -1 (previous level) or +1 (next level). */
  readonly onStepLevel: (row: ParsedModelEntry, delta: number) => void;
}

const REASONING_COLUMN_CLASS = 'grid-cols-[minmax(0,1fr)_6.75rem_auto]';
const PLAIN_COLUMN_CLASS = 'grid-cols-[minmax(0,1fr)_auto]';
// 9px token (--text-2xs) keeps the hint well below the 12px model name; the
// font-mono and leading-none utilities are restored because cn() drops the
// text-code base class when a font-size token overrides it.
const HOTKEY_HINT_CLASS = 'text-2xs font-mono leading-none text-muted/70';

export function ModelPickerList(props: ModelPickerListProps): JSX.Element {
  return (
    <>
      <CommandList class="max-h-none min-h-0 flex-1 overflow-y-auto p-0">
        <Show
          when={props.visibleItems.length > 0}
          fallback={
            <Show
              when={props.loading === true}
              fallback={
                <Show
                  when={props.query.trim() !== ''}
                  fallback={
                    <Show
                      when={props.railTab === 'favorites'}
                      fallback={
                        <EmptyState
                          variant="compact"
                          icon="i-mdi-tune-variant"
                          title={`No enabled models for ${props.provider}`}
                          hint="Enable them in Settings › Providers."
                        />
                      }
                    >
                      <EmptyState variant="compact" title="No favorite models for this provider" />
                    </Show>
                  }
                >
                  <EmptyState variant="compact" title={<>No models matching "{props.query}"</>} />
                </Show>
              }
            >
              <div class="flex items-center gap-2 px-3 py-2 text-meta text-muted" role="status">
                <Spinner size="xs" />
                <span>Loading models…</span>
              </div>
            </Show>
          }
        >
          <CommandGroup>
            <For each={props.visibleItems}>
              {(item, index) => {
                const selected = (): boolean => item.value === props.currentKey;
                const highlighted = (): boolean => item.value === props.highlightedKey;
                const fav = (): boolean => props.isFavorite(item.value);
                const shortcut = (): string | null => pickerShortcutBinding(index());
                const hasLevels = (): boolean => item.levels.length > 0;
                const levelText = (): string => reasoningLevelLabel(props.levelFor(item));
                const chevronClass = (): string =>
                  cn('size-3', selected() || highlighted() ? 'text-fg' : 'text-muted/40');
                return (
                  <CommandItem
                    value={item.value}
                    onSelect={() => props.onSelectRow(item)}
                    class={cn(
                      'grid w-full cursor-pointer items-center gap-2 rounded-none px-2 py-1.5 text-left text-meta',
                      props.showReasoning ? REASONING_COLUMN_CLASS : PLAIN_COLUMN_CLASS,
                      selected() && 'bg-panel/80 text-fg',
                    )}
                  >
                    <span class="flex min-w-0 flex-col gap-0.5">
                      <span class="min-w-0 truncate text-code text-fg">
                        <TruncateTip
                          title={item.label}
                          placement="right"
                          triggerClass="block truncate"
                        >
                          {item.shortName}
                        </TruncateTip>
                      </span>
                      <Show when={shortcut() !== null}>
                        <Kbd variant="inline" combo={shortcut() ?? ''} class={HOTKEY_HINT_CLASS} />
                      </Show>
                    </span>
                    <Show when={props.showReasoning}>
                      <Show when={hasLevels()} fallback={<span aria-hidden="true" />}>
                        <div class="flex min-w-0 items-center justify-center gap-0.5">
                          <IconButton
                            label={`Lower reasoning for ${item.shortName}`}
                            placement="top"
                            onClick={(event) => {
                              event.stopPropagation();
                              event.preventDefault();
                              props.onStepLevel(item, -1);
                            }}
                            onPointerDown={(event) => event.stopPropagation()}
                            onKeyDown={(event) => event.stopPropagation()}
                            class="inline-flex size-4 shrink-0 cursor-pointer items-center justify-center rounded-control transition-colors hover:bg-panel"
                          >
                            <span
                              class={cn('i-mdi-chevron-left', chevronClass())}
                              aria-hidden="true"
                            />
                          </IconButton>
                          <DropdownMenuRoot>
                            <DropdownMenuTrigger
                              as="button"
                              type="button"
                              aria-label={`Reasoning for ${item.shortName}`}
                              onClick={(event) => event.stopPropagation()}
                              onPointerDown={(event) => event.stopPropagation()}
                              onKeyDown={(event) => event.stopPropagation()}
                              class={cn(
                                'inline-flex h-6 min-w-0 flex-1 cursor-pointer items-center justify-center rounded-control px-1 text-code text-muted transition-colors hover:bg-panel hover:text-fg',
                                selected() && 'text-fg',
                              )}
                            >
                              <span class="truncate">{levelText()}</span>
                            </DropdownMenuTrigger>
                            <DropdownMenuContent class="min-w-36">
                              <For each={item.levels}>
                                {(level) => (
                                  <DropdownMenuItem
                                    onSelect={() => props.onLevelChange(item, level)}
                                  >
                                    {reasoningLevelLabel(level)}
                                  </DropdownMenuItem>
                                )}
                              </For>
                            </DropdownMenuContent>
                          </DropdownMenuRoot>
                          <IconButton
                            label={`Higher reasoning for ${item.shortName}`}
                            placement="top"
                            onClick={(event) => {
                              event.stopPropagation();
                              event.preventDefault();
                              props.onStepLevel(item, 1);
                            }}
                            onPointerDown={(event) => event.stopPropagation()}
                            onKeyDown={(event) => event.stopPropagation()}
                            class="inline-flex size-4 shrink-0 cursor-pointer items-center justify-center rounded-control transition-colors hover:bg-panel"
                          >
                            <span
                              class={cn('i-mdi-chevron-right', chevronClass())}
                              aria-hidden="true"
                            />
                          </IconButton>
                        </div>
                      </Show>
                    </Show>
                    <IconButton
                      label={fav() ? 'Remove from favorites' : 'Pin to favorites'}
                      aria-label={fav() ? 'Unpin model' : 'Pin model'}
                      placement="left"
                      onClick={(event) => props.onToggleFavorite(item.value, event)}
                      onKeyDown={(event) => event.stopPropagation()}
                      class={cn(
                        'flex size-5 shrink-0 cursor-pointer items-center justify-center rounded-control transition-colors hover:bg-panel',
                        fav() ? 'text-warning' : 'text-muted/50 hover:text-fg',
                      )}
                    >
                      <span
                        class={cn(fav() ? 'i-mdi-star' : 'i-mdi-star-outline', 'size-3.5')}
                        aria-hidden="true"
                      />
                    </IconButton>
                  </CommandItem>
                );
              }}
            </For>
          </CommandGroup>
        </Show>
      </CommandList>
      <div class="flex items-center gap-1.5 border-t border-line px-3 py-1.5 text-code text-muted">
        <Kbd combo="ArrowUp" />
        <Kbd combo="ArrowDown" />
        <span>model</span>
        <Show when={props.showReasoning}>
          <span aria-hidden="true">·</span>
          <Kbd combo="ArrowLeft" />
          <Kbd combo="ArrowRight" />
          <span>reasoning</span>
        </Show>
        <span aria-hidden="true">·</span>
        <Kbd combo="Enter" />
        <span>select</span>
      </div>
    </>
  );
}
