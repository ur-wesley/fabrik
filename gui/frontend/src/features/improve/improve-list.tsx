import { For, Show, type JSX } from 'solid-js';
import { TruncateTooltip } from '../../components/ui/action-tooltip';
import { Badge } from '../../components/ui/badge';
import { Button } from '../../components/ui/button';
import { EmptyState } from '../../components/ui/empty-state';
import { RowButton } from '../../components/ui/row-button';
import { SkeletonList } from '../../components/ui/skeleton';
import { improveCategoryTone, improveStatusTone, toneBadgeVariant } from '../../lib/status-tone';
import { cn } from '../../lib/utils';
import type { CanvasImproveItem } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import { improveCategoryLabel, rangeLabel, type ImproveStatusFilter } from './improve-helpers';

export interface ImproveListProps {
  readonly items: readonly CanvasImproveItem[];
  readonly totalCount: number;
  readonly selectedId: string | null;
  readonly statusFilter: ImproveStatusFilter;
  readonly loading: boolean;
  readonly hasActiveFilters: boolean;
  readonly onSelect: (id: string) => void;
  readonly onMoveSelection: (delta: number) => void;
  readonly onResetFilters: () => void;
}

function isEditableTarget(target: EventTarget | null): boolean {
  if (!(target instanceof HTMLElement)) {
    return false;
  }
  const tag = target.tagName;
  return tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT' || target.isContentEditable;
}

export function ImproveList(props: ImproveListProps): JSX.Element {
  const handleKeyDown = (event: KeyboardEvent): void => {
    if (isEditableTarget(event.target)) {
      return;
    }
    if (event.key === 'ArrowDown' || event.key === 'j') {
      event.preventDefault();
      props.onMoveSelection(1);
    } else if (event.key === 'ArrowUp' || event.key === 'k') {
      event.preventDefault();
      props.onMoveSelection(-1);
    }
  };

  return (
    <div class="min-h-0 flex-1 overflow-y-auto">
      <Show when={!props.loading} fallback={<SkeletonList count={6} variant="row" class="p-2" />}>
        <Show
          when={props.items.length > 0}
          fallback={
            <Show
              when={props.totalCount > 0 && props.hasActiveFilters}
              fallback={
                <EmptyState
                  icon="i-mdi-auto-fix"
                  title="No suggestions yet"
                  hint="Run Scan for fast static + graph checks, or AI Deep Scan for an architectural review."
                  class="h-full"
                />
              }
            >
              <div class="flex h-full flex-col items-center justify-center gap-2 px-4 py-8 text-center">
                <EmptyState
                  variant="compact"
                  icon="i-mdi-filter-off-outline"
                  title="No matching suggestions"
                  hint="Adjust filters or clear your search query."
                />
                <Button size="sm" variant="secondary" onClick={props.onResetFilters}>
                  Reset filters
                </Button>
              </div>
            </Show>
          }
        >
          <ul
            aria-label="Improve suggestions"
            tabIndex={0}
            onKeyDown={handleKeyDown}
            class="divide-y divide-line-subtle outline-none"
          >
            <For each={props.items}>
              {(item) => {
                const isSelected = (): boolean => props.selectedId === item.id;
                const loc = (): string => rangeLabel(item);
                return (
                  <li>
                    <RowButton
                      id={`improve-row-${item.id}`}
                      onClick={() => props.onSelect(item.id)}
                      aria-pressed={isSelected()}
                      aria-label={item.title}
                      class={cn(
                        'flex w-full cursor-pointer flex-col items-stretch gap-1 rounded-none border-l-2 px-3 py-2.5 text-left transition-fast outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-accent',
                        isSelected()
                          ? 'border-l-accent bg-accent/10 hover:bg-accent/14'
                          : 'border-l-transparent hover:bg-fg/5',
                      )}
                    >
                      <div class="flex w-full min-w-0 items-center justify-between gap-2">
                        <Badge
                          variant={toneBadgeVariant(improveCategoryTone(item.category))}
                          dot
                          class="shrink-0"
                        >
                          {improveCategoryLabel(item.category)}
                        </Badge>
                        <Show when={props.statusFilter === 'all'}>
                          <Badge
                            variant={toneBadgeVariant(improveStatusTone(item.status))}
                            class="shrink-0 capitalize"
                          >
                            {item.status}
                          </Badge>
                        </Show>
                      </div>
                      <TruncateTooltip
                        title={item.title}
                        triggerClass="block w-full truncate text-left text-body-strong text-fg"
                      >
                        {item.title}
                      </TruncateTooltip>
                      <div class="flex w-full min-w-0 items-center gap-1.5 text-left">
                        <span
                          class="i-mdi-file-code-outline size-3.5 shrink-0 text-muted"
                          aria-hidden="true"
                        />
                        <TruncateTooltip
                          title={loc()}
                          triggerClass="tnum block min-w-0 flex-1 truncate text-left text-code text-muted"
                        >
                          {loc()}
                        </TruncateTooltip>
                      </div>
                    </RowButton>
                  </li>
                );
              }}
            </For>
          </ul>
        </Show>
      </Show>
    </div>
  );
}
