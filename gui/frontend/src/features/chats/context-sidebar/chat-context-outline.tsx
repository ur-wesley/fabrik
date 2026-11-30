import { For, Show, createMemo, createSignal, splitProps, type JSX } from 'solid-js';
import type {
  ChatOutlineHeading,
  ChatOutlineTurn,
} from '../../../components/agent-stream/chat-outline';
import {
  countOutlineHeadings,
  filterChatOutline,
} from '../../../components/agent-stream/chat-outline';
import { Input } from '../../../components/ui/input';
import { FormField } from '../../../components/ui/form-field';
import { SectionLabel } from '../../../components/ui/section-label';
import { cn } from '../../../lib/utils';
import { TruncateTip } from '../../../components/ui/action-tooltip';
import { Button } from '../../../components/ui/button';
import { IconButton } from '../../../components/ui/icon-button';
import { RowButton } from '../../../components/ui/row-button';
import { EmptyState } from '../../../components/ui/empty-state';

export interface ChatContextOutlineProps {
  readonly turns: readonly ChatOutlineTurn[];
  readonly activeAnchorId?: string | null;
  readonly onJump: (anchorId: string) => void;
}

const HEADING_INDENT_CLASSES: readonly string[] = ['pl-2', 'pl-4', 'pl-6', 'pl-8'];

function headingIndentClass(level: number, minLevel: number): string {
  const depth = Math.max(0, Math.min(HEADING_INDENT_CLASSES.length - 1, level - minLevel));
  return HEADING_INDENT_CLASSES[depth] ?? 'pl-2';
}

function minHeadingLevel(headings: readonly ChatOutlineHeading[]): number {
  let min = 4;
  for (const h of headings) {
    if (h.level < min) {
      min = h.level;
    }
  }
  return min;
}

export function ChatContextOutline(props: ChatContextOutlineProps): JSX.Element {
  const [local] = splitProps(props, ['turns', 'activeAnchorId', 'onJump']);

  const [query, setQuery] = createSignal('');
  const [collapsedTurns, setCollapsedTurns] = createSignal<ReadonlySet<string>>(new Set());

  const filteredTurns = createMemo(() => filterChatOutline(local.turns, query()));
  const totalHeadings = createMemo(() => countOutlineHeadings(local.turns));
  const hasCollapsibleTurns = createMemo(() =>
    local.turns.some((turn) => turn.headings.length > 0),
  );
  const allCollapsed = createMemo(() => {
    const withHeadings = local.turns.filter((turn) => turn.headings.length > 0);
    if (withHeadings.length === 0) {
      return false;
    }
    const collapsed = collapsedTurns();
    return withHeadings.every((turn) => collapsed.has(turn.anchorId));
  });

  const isFiltering = (): boolean => query().trim() !== '';

  const isTurnExpanded = (anchorId: string): boolean => {
    if (isFiltering()) {
      return true;
    }
    return !collapsedTurns().has(anchorId);
  };

  const toggleTurn = (anchorId: string): void => {
    setCollapsedTurns((prev) => {
      const next = new Set(prev);
      if (next.has(anchorId)) {
        next.delete(anchorId);
      } else {
        next.add(anchorId);
      }
      return next;
    });
  };

  const toggleAllTurns = (): void => {
    if (allCollapsed()) {
      setCollapsedTurns(new Set<string>());
      return;
    }
    const allIds = local.turns
      .filter((turn) => turn.headings.length > 0)
      .map((turn) => turn.anchorId);
    setCollapsedTurns(new Set(allIds));
  };

  const summaryLabel = (): string => {
    const t = local.turns.length;
    const h = totalHeadings();
    if (h === 0) {
      return `Outline · ${t} ${t === 1 ? 'turn' : 'turns'}`;
    }
    return `Outline · ${t}t · ${h}h`;
  };

  return (
    <section aria-label="Chat content outline" class="flex flex-col gap-2">
      <div class="flex items-center justify-between gap-1">
        <SectionLabel as="h4">{summaryLabel()}</SectionLabel>
        <Show when={hasCollapsibleTurns()}>
          <IconButton
            label={allCollapsed() ? 'Expand all turns' : 'Collapse all turns'}
            aria-label={allCollapsed() ? 'Expand all turns' : 'Collapse all turns'}
            onClick={() => toggleAllTurns()}
            class="inline-flex size-6 cursor-pointer items-center justify-center rounded-control text-muted transition-colors hover:bg-panel hover:text-fg"
          >
            <span
              class={cn(
                'size-3.5',
                allCollapsed() ? 'i-mdi-unfold-more-horizontal' : 'i-mdi-unfold-less-horizontal',
              )}
              aria-hidden="true"
            />
          </IconButton>
        </Show>
      </div>

      <Show
        when={local.turns.length > 0}
        fallback={
          <EmptyState
            variant="compact"
            title="No messages yet — send a prompt to build an outline"
          />
        }
      >
        <div class="relative">
          <span
            class="i-mdi-magnify pointer-events-none absolute left-2 top-1/2 size-3.5 -translate-y-1/2 text-muted"
            aria-hidden="true"
          />
          <FormField
            label="Filter outline"
            for="chat-outline-filter"
            labelClass="sr-only"
            class="contents"
          >
            <Input
              id="chat-outline-filter"
              type="search"
              value={query()}
              aria-label="Filter outline"
              placeholder="Filter outline…"
              onInput={(event) => setQuery(event.currentTarget.value)}
              class="h-7 pl-7 pr-7 text-meta"
            />
          </FormField>
          <Show when={query() !== ''}>
            <IconButton
              label="Clear outline filter"
              aria-label="Clear outline filter"
              onClick={() => setQuery('')}
              class="absolute right-1 top-1/2 flex size-5 -translate-y-1/2 cursor-pointer items-center justify-center rounded-control text-muted transition-colors hover:bg-panel hover:text-fg"
            >
              <span class="i-mdi-close size-3.5" aria-hidden="true" />
            </IconButton>
          </Show>
        </div>

        <Show
          when={filteredTurns().length > 0}
          fallback={
            <div class="px-1 py-4 text-center">
              <p class="text-meta text-muted">{`No outline items matching "${query().trim()}".`}</p>
              <Button variant="outline" size="sm" class="mt-2" onClick={() => setQuery('')}>
                Clear filter
              </Button>
            </div>
          }
        >
          <nav aria-label="Chat outline navigation">
            <ul class="flex flex-col gap-1">
              <For each={filteredTurns()}>
                {(turn) => {
                  const turnActive = (): boolean => local.activeAnchorId === turn.anchorId;
                  const expanded = (): boolean => isTurnExpanded(turn.anchorId);
                  const baseLevel = (): number => minHeadingLevel(turn.headings);
                  return (
                    <li class="flex flex-col gap-0.5">
                      <div
                        class={cn(
                          'flex items-center gap-1 rounded-control px-1 py-1 transition-colors',
                          turnActive() ? 'bg-accent-bg text-fg' : 'text-fg hover:bg-panel/70',
                        )}
                      >
                        <Show
                          when={turn.headings.length > 0}
                          fallback={<span class="size-5 shrink-0" aria-hidden="true" />}
                        >
                          <IconButton
                            label={expanded() ? 'Collapse turn headings' : 'Expand turn headings'}
                            aria-label={
                              expanded() ? 'Collapse turn headings' : 'Expand turn headings'
                            }
                            aria-expanded={expanded()}
                            onClick={() => toggleTurn(turn.anchorId)}
                            class="flex size-5 shrink-0 cursor-pointer items-center justify-center rounded-control text-muted transition-colors hover:bg-panel hover:text-fg"
                          >
                            <span
                              class={cn(
                                'i-mdi-chevron-right size-3.5 transition-transform',
                                expanded() && 'rotate-90',
                              )}
                              aria-hidden="true"
                            />
                          </IconButton>
                        </Show>
                        <RowButton
                          type="button"
                          aria-current={turnActive() ? 'location' : undefined}
                          onClick={() => local.onJump(turn.anchorId)}
                          class="flex min-w-0 flex-1 cursor-pointer items-center gap-1.5 text-left"
                        >
                          <span class="shrink-0 text-code tabular-nums text-muted">
                            {turn.index}
                          </span>
                          <Show when={turn.isLive}>
                            <span
                              class="size-1.5 shrink-0 animate-pulse rounded-pill bg-accent"
                              aria-hidden="true"
                            />
                          </Show>
                          <TruncateTip
                            title={turn.prompt}
                            triggerClass="min-w-0 flex-1 truncate text-meta font-medium text-fg"
                          >
                            {turn.prompt}
                          </TruncateTip>
                          <span class="shrink-0 text-code tabular-nums text-muted">
                            {turn.timeLabel}
                          </span>
                        </RowButton>
                      </div>

                      <Show when={turn.headings.length > 0 && expanded()}>
                        <ul class="ml-3 flex flex-col gap-0.5 border-l border-line/70 pl-1">
                          <For each={turn.headings}>
                            {(heading) => {
                              const headingActive = (): boolean =>
                                local.activeAnchorId === heading.anchorId;
                              return (
                                <li>
                                  <RowButton
                                    type="button"
                                    aria-current={headingActive() ? 'location' : undefined}
                                    onClick={() => local.onJump(heading.anchorId)}
                                    class={cn(
                                      'flex w-full cursor-pointer items-center gap-1.5 rounded-control py-1 pr-2 text-left text-meta transition-colors',
                                      headingIndentClass(heading.level, baseLevel()),
                                      headingActive()
                                        ? 'bg-accent-bg font-medium text-fg'
                                        : 'text-muted hover:bg-panel/70 hover:text-fg',
                                    )}
                                  >
                                    <span
                                      class="shrink-0 text-code text-muted/70"
                                      aria-hidden="true"
                                    >
                                      {`H${heading.level}`}
                                    </span>
                                    <TruncateTip
                                      title={heading.text}
                                      triggerClass="min-w-0 flex-1 truncate"
                                    >
                                      {heading.text}
                                    </TruncateTip>
                                  </RowButton>
                                </li>
                              );
                            }}
                          </For>
                        </ul>
                      </Show>
                    </li>
                  );
                }}
              </For>
            </ul>
          </nav>
        </Show>
      </Show>
    </section>
  );
}
