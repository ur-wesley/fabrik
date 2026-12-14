import {
  createEffect,
  createMemo,
  For,
  on,
  onCleanup,
  Show,
  splitProps,
  untrack,
  type JSX,
} from 'solid-js';
import { cn } from '../../lib/utils';
import { anchorScrollDelta } from '../../lib/virtual-list';
import type { CanvasSuggestedAction } from '../../types/canvas';
import { createStreamVirtualizer } from './agent-stream-virtual';
import { isAssistantTurn, type StreamDisplayItem, type TurnDisplayItem } from './stream-coalescer';
import {
  CenteredAssistantTurnView,
  CenteredUserTurnBubble,
  TerminalStreamItemRow,
} from './stream-display-rows';
import { TruncateTooltip } from '../ui/action-tooltip';
import { Badge } from '../ui/badge';
import { EmptyState } from '../ui/empty-state';
import type { TurnActions } from './turn-actions';

export interface AgentStreamListBodyProps {
  readonly displayItems: readonly StreamDisplayItem[];
  readonly turnItems: readonly TurnDisplayItem[];
  readonly centered: boolean;
  readonly listClass: string;
  readonly resetKey?: string;
  readonly emptyState?: JSX.Element;
  readonly streaming?: boolean;
  readonly terminalMode: boolean;
  readonly modelLabel?: string;
  readonly sessionId?: string;
  readonly boardId?: string | null;
  readonly provider?: string;
  readonly appliedPatchIds?: ReadonlySet<string>;
  readonly actionsDisabled?: boolean;
  readonly chatActionsDisabled?: boolean;
  readonly disabledMcpServers?: ReadonlySet<string>;
  readonly scrollTop?: number;
  readonly viewportHeight?: number;
  readonly pinnedToBottom?: boolean;
  readonly getScrollElement?: () => HTMLElement | undefined;
  readonly latestAssistantActionState: {
    readonly eventId: string | null;
    readonly actions: readonly CanvasSuggestedAction[];
  };
  readonly onSuggestedAction?: (action: CanvasSuggestedAction, mode: 'send' | 'draft') => void;
  readonly onWidgetChatAction?: (prompt: string, mode: 'send' | 'draft') => void;
  readonly onApplyPatch?: (rawPatchJSON: string, eventId: string) => Promise<string | null>;
  readonly onRefinePatch?: (prompt: string) => void;
  readonly onReviewTurn?: (userMessageId: string) => void;
  /** Edit / rewind / retry / fork offered by the pane for this thread. */
  readonly turnActions?: TurnActions;
}

function topSpacerHeight(slice: { readonly topSpacerPx: number }, gapPx: number): number {
  return slice.topSpacerPx > 0 ? Math.max(0, slice.topSpacerPx - gapPx) : 0;
}

export function AgentStreamListBody(props: AgentStreamListBodyProps): JSX.Element {
  const [local] = splitProps(props, [
    'displayItems',
    'turnItems',
    'centered',
    'listClass',
    'resetKey',
    'emptyState',
    'streaming',
    'terminalMode',
    'modelLabel',
    'sessionId',
    'boardId',
    'provider',
    'appliedPatchIds',
    'actionsDisabled',
    'chatActionsDisabled',
    'disabledMcpServers',
    'scrollTop',
    'viewportHeight',
    'pinnedToBottom',
    'getScrollElement',
    'latestAssistantActionState',
    'onSuggestedAction',
    'onWidgetChatAction',
    'onApplyPatch',
    'onRefinePatch',
    'onReviewTurn',
    'turnActions',
  ]);
  const virtualizer = createStreamVirtualizer();
  createEffect(
    on(
      () => local.resetKey,
      () => {
        virtualizer.reset();
      },
      { defer: true },
    ),
  );
  const virtualDisplay = createMemo(() =>
    virtualizer.computeSlice(local.displayItems, {
      scrollTop: local.scrollTop ?? 0,
      viewportHeight: local.viewportHeight ?? 0,
      pinnedToBottom: local.pinnedToBottom ?? true,
      gapPx: local.terminalMode ? 8 : 4,
    }),
  );
  const virtualTurns = createMemo(() =>
    virtualizer.computeSlice(local.turnItems, {
      scrollTop: local.scrollTop ?? 0,
      viewportHeight: local.viewportHeight ?? 0,
      pinnedToBottom: local.pinnedToBottom ?? true,
      gapPx: 16,
    }),
  );
  const displayGapPx = (): number => (local.terminalMode ? 8 : 4);
  const turnGapPx = 16;
  const attachRowMeasure = (
    id: string,
    el: HTMLElement,
    getIndex: () => number,
    gapPx: number,
  ): void => {
    const apply = (): void => {
      const height = el.getBoundingClientRect().height;
      if (height <= 0) {
        return;
      }
      const prevHeight = virtualizer.getHeight(id);
      virtualizer.measure(id, height);
      const nextHeight = virtualizer.getHeight(id);
      if (nextHeight === prevHeight) {
        return;
      }
      if (local.pinnedToBottom !== false) {
        return;
      }
      const scrollEl = local.getScrollElement?.();
      if (scrollEl === undefined) {
        return;
      }
      const items: readonly { readonly id: string }[] = local.centered
        ? local.turnItems
        : local.displayItems;
      const offsets = virtualizer.getOffsets(items, gapPx);
      const delta = anchorScrollDelta(offsets, scrollEl.scrollTop, {
        index: getIndex(),
        prevHeight,
        nextHeight,
      });
      if (delta !== 0) {
        scrollEl.scrollTop += delta;
      }
    };
    apply();
    if (typeof ResizeObserver === 'undefined') {
      return;
    }
    const observer = new ResizeObserver(apply);
    observer.observe(el);
    onCleanup(() => {
      observer.disconnect();
    });
  };
  const showPendingStartingRow = createMemo(() => {
    if (!local.centered || local.streaming !== true || local.turnItems.length === 0) {
      return false;
    }
    const lastTurn = local.turnItems[local.turnItems.length - 1];
    return lastTurn !== undefined && !isAssistantTurn(lastTurn);
  });

  return (
    <Show
      when={(local.centered ? local.turnItems.length : local.displayItems.length) > 0}
      fallback={
        local.emptyState ?? (
          <EmptyState icon="i-mdi-message-outline" title="No agent activity yet" />
        )
      }
    >
      <ul class={cn('min-w-0 select-text', local.listClass)}>
        <Show
          when={local.centered}
          fallback={
            <>
              <Show when={virtualDisplay().topSpacerPx > 0}>
                <li
                  aria-hidden="true"
                  data-virtual-spacer="top"
                  class="shrink-0 list-none"
                  style={{ height: `${topSpacerHeight(virtualDisplay(), displayGapPx())}px` }}
                />
              </Show>
              <For each={virtualDisplay().items}>
                {(item) => (
                  <TerminalStreamItemRow
                    item={item}
                    provider={local.provider}
                    streaming={local.streaming}
                    terminalMode={local.terminalMode}
                    appliedPatchIds={local.appliedPatchIds}
                    actionsDisabled={local.actionsDisabled}
                    onApplyPatch={local.onApplyPatch}
                    onRefinePatch={local.onRefinePatch}
                    itemRef={(el) => {
                      if (!el) {
                        return;
                      }
                      attachRowMeasure(
                        item.id,
                        el,
                        () =>
                          untrack(() =>
                            local.displayItems.findIndex((entry) => entry.id === item.id),
                          ),
                        untrack(displayGapPx),
                      );
                    }}
                  />
                )}
              </For>
              <Show when={virtualDisplay().bottomSpacerPx > 0}>
                <li
                  aria-hidden="true"
                  data-virtual-spacer="bottom"
                  class="shrink-0 list-none"
                  style={{ height: `${virtualDisplay().bottomSpacerPx}px` }}
                />
              </Show>
            </>
          }
        >
          <>
            <Show when={virtualTurns().topSpacerPx > 0}>
              <li
                aria-hidden="true"
                data-virtual-spacer="top"
                class="shrink-0 list-none"
                style={{ height: `${topSpacerHeight(virtualTurns(), turnGapPx)}px` }}
              />
            </Show>
            <For each={virtualTurns().items}>
              {(item) => (
                <li
                  ref={(el) => {
                    if (!el) {
                      return;
                    }
                    attachRowMeasure(
                      item.id,
                      el,
                      () =>
                        untrack(() => local.turnItems.findIndex((entry) => entry.id === item.id)),
                      turnGapPx,
                    );
                  }}
                  data-turn-anchor={item.id}
                  class="flex scroll-mt-20 flex-col"
                >
                  <Show
                    when={isAssistantTurn(item) ? item : undefined}
                    fallback={
                      <CenteredUserTurnBubble
                        event={
                          isAssistantTurn(item) ? { id: item.id, kind: 'text', body: '' } : item
                        }
                        actionsDisabled={local.chatActionsDisabled}
                        turnActions={local.turnActions}
                      />
                    }
                  >
                    {(turn) => (
                      <CenteredAssistantTurnView
                        turn={turn()}
                        sessionId={local.sessionId}
                        boardId={local.boardId ?? null}
                        modelLabel={local.modelLabel}
                        provider={local.provider}
                        streaming={local.streaming}
                        appliedPatchIds={local.appliedPatchIds}
                        actionsDisabled={local.actionsDisabled}
                        chatActionsDisabled={local.chatActionsDisabled}
                        disabledMcpServers={local.disabledMcpServers}
                        latestAssistantActionState={local.latestAssistantActionState}
                        onSuggestedAction={local.onSuggestedAction}
                        onWidgetChatAction={local.onWidgetChatAction}
                        onApplyPatch={local.onApplyPatch}
                        onRefinePatch={local.onRefinePatch}
                        onReviewTurn={local.onReviewTurn}
                        turnActions={local.turnActions}
                      />
                    )}
                  </Show>
                </li>
              )}
            </For>
            <Show when={showPendingStartingRow()}>
              <li
                data-testid="turn-starting-row"
                aria-live="polite"
                class="flex scroll-mt-20 flex-col py-1 text-fg"
              >
                <div class="flex items-center gap-1.5 text-meta">
                  <span
                    class="i-mdi-robot-happy-outline size-3.5 shrink-0 text-accent"
                    aria-hidden="true"
                  />
                  <span class="font-semibold text-fg">Assistant</span>
                  <Show when={(local.modelLabel ?? '').trim() !== ''}>
                    <span>·</span>
                    <TruncateTooltip
                      title={local.modelLabel ?? ''}
                      triggerClass="max-w-48 truncate font-mono"
                    >
                      {local.modelLabel}
                    </TruncateTooltip>
                  </Show>
                  <Badge variant="info" class="ml-1 gap-1.5" data-testid="turn-starting-badge">
                    <span
                      class="size-1.5 animate-pulse rounded-pill bg-accent"
                      aria-hidden="true"
                    />
                    <span>Starting</span>
                  </Badge>
                </div>
              </li>
            </Show>
            <Show when={virtualTurns().bottomSpacerPx > 0}>
              <li
                aria-hidden="true"
                data-virtual-spacer="bottom"
                class="shrink-0 list-none"
                style={{ height: `${virtualTurns().bottomSpacerPx}px` }}
              />
            </Show>
          </>
        </Show>
      </ul>
    </Show>
  );
}
