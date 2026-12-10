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
import { cn } from '../../../lib/utils';
import { TruncateTip } from '../../../components/ui/action-tooltip';
import { Button } from '../../../components/ui/button';
import { IconButton } from '../../../components/ui/icon-button';
import { RowButton } from '../../../components/ui/row-button';
import { EmptyState } from '../../../components/ui/empty-state';
import { ChatContextSection } from './chat-context-section';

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
  const [userOpen, setUserOpen] = createSignal<boolean | null>(null);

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

  // An empty outline stays closed so it does not push the thread state down;
  // an explicit user toggle always wins.
  const isOpen = (): boolean => userOpen() ?? local.turns.length > 0;
  const handleOpenChange = (next: boolean): void => {
    setUserOpen(next);
  };

  const summaryText = (): string => {
    const t = local.turns.length;
    if (t === 0) {
      return '0';
    }
    const h = totalHeadings();
    if (h === 0) {
      return `${t} ${t === 1 ? 'turn' : 'turns'}`;
    }
    return `${t}t · ${h}h`;
  };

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

  return (
    <ChatContextSection
      title="Outline"
      summary={summaryText()}
      ariaLabel="Chat content outline"
      open={isOpen()}
      onOpenChange={handleOpenChange}
      actions={
        <Show when={hasCollapsibleTurns()}>
          <IconButton
            icon={allCollapsed() ? 'i-mdi-unfold-more-horizontal' : 'i-mdi-unfold-less-horizontal'}
            label={allCollapsed() ? 'Expand all turns' : 'Collapse all turns'}
            size="sm"
            onClick={() => toggleAllTurns()}
          />
        </Show>
      }
    >
      <Show
        when={local.turns.length > 0}
        fallback={
          <EmptyState
            variant="compact"
            title="No messages yet — send a prompt to build an outline"
          />
        }
      >
        <div class="flex flex-col gap-2">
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
                size="sm"
                class="pl-7 pr-7"
              />
            </FormField>
            <Show when={query() !== ''}>
              <IconButton
                icon="i-mdi-close"
                label="Clear outline filter"
                size="sm"
                onClick={() => setQuery('')}
                class="absolute right-0 top-1/2 -translate-y-1/2"
              />
            </Show>
          </div>

          <Show
            when={filteredTurns().length > 0}
            fallback={
              <EmptyState
                variant="compact"
                title={`No outline items matching "${query().trim()}".`}
                action={
                  <Button variant="outline" size="sm" onClick={() => setQuery('')}>
                    Clear filter
                  </Button>
                }
              />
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
                            fallback={<span class="size-control-sm shrink-0" aria-hidden="true" />}
                          >
                            <IconButton
                              icon={expanded() ? 'i-mdi-chevron-down' : 'i-mdi-chevron-right'}
                              label={expanded() ? 'Collapse turn headings' : 'Expand turn headings'}
                              size="sm"
                              aria-expanded={expanded()}
                              onClick={() => toggleTurn(turn.anchorId)}
                              class="shrink-0"
                            />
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
        </div>
      </Show>
    </ChatContextSection>
  );
}
