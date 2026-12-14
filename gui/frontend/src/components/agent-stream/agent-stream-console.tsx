/* oxlint-disable eslint/max-lines -- AgentStreamConsole owns the scroll controller, virtual metrics and observer wiring; splitting them would scatter one tightly coupled lifecycle. */
import {
  createEffect,
  createMemo,
  createRenderEffect,
  createSignal,
  on,
  onCleanup,
  Show,
  splitProps,
  untrack,
} from 'solid-js';
import type { JSX } from 'solid-js';
import { createStore, reconcile } from 'solid-js/store';
import { cn } from '../../lib/utils';
import type { CanvasSuggestedAction } from '../../types/canvas';
import { EntityHoverPortal } from '../entity-links';
import { GlassSurface } from '../ui/glass-surface';
import { AgentStreamListBody } from './agent-stream-list-body';
import { STREAM_VIRTUAL_THRESHOLD } from './agent-stream-virtual';
import { ChatTurnRail, type ConversationTurn } from './chat-turn-rail';
import { createSmoothScrollController } from './smooth-auto-scroll';
import {
  coalesceStreamItemsShared,
  groupAssistantTurns,
  type StreamDisplayItem,
  type TurnDisplayItem,
} from './stream-coalescer';
import {
  buildConversationTurns,
  buildTurnAnchorIndexMap,
  findOutlineTarget,
  isUserStart,
  type AgentStreamEvent,
  type AgentStreamKind,
} from './stream-console-helpers';
import { JumpToBottomButton } from './stream-display-rows';
import type { TurnActions } from './turn-actions';
import {
  createOutlineIntersectionObserver,
  createTurnIntersectionObserver,
  measureTurnViewportState,
  pickOutlineAnchorByProximity,
  sameNumberSet,
  type OutlineObserverHandle,
} from './stream-scroll-observers';
import { collectTurnSuggestedActions } from './suggested-actions';

export type { AgentStreamEvent, AgentStreamKind };

export interface AgentStreamConsoleProps {
  readonly events: readonly AgentStreamEvent[];
  readonly scrollKey?: string;
  readonly streaming?: boolean;
  readonly class?: string;
  readonly variant?: 'chat' | 'terminal';
  readonly showTurnRail?: boolean;
  readonly centeredLayout?: boolean;
  readonly emptyState?: JSX.Element;
  readonly modelLabel?: string;
  readonly sessionId?: string;
  readonly boardId?: string | null;
  readonly provider?: string;
  readonly repoPath?: string | null;
  readonly onSuggestedAction?: (action: CanvasSuggestedAction, mode: 'send' | 'draft') => void;
  readonly onFrameChatAction?: (prompt: string, mode: 'send' | 'draft') => void;
  readonly onApplyPatch?: (rawPatchJSON: string, eventId: string) => Promise<string | null>;
  readonly onRefinePatch?: (prompt: string) => void;
  readonly onReviewTurn?: (userMessageId: string) => void;
  readonly appliedPatchIds?: ReadonlySet<string>;
  readonly actionsDisabled?: boolean;
  readonly chatActionsDisabled?: boolean;
  readonly disabledMcpServers?: ReadonlySet<string>;
  /** Edit / rewind / retry / fork offered for the messages in this stream. */
  readonly turnActions?: TurnActions;
  readonly onJumpAnchorReady?: (jump: (anchorId: string) => void) => void;
  readonly onActiveOutlineChange?: (anchorId: string | null) => void;
}

/**
 * Flat live log + chat renderer. Streams tokens, tool-call rows, subagent traces,
 * collapsible thinking blocks and live telemetry HUD with Markdown inside `.canvas-chat-prose`.
 * Synthetic rows only — zero `backdrop-filter` on this scroll plane.
 */
export function AgentStreamConsole(props: AgentStreamConsoleProps): JSX.Element {
  const [local, others] = splitProps(props, [
    'events',
    'scrollKey',
    'streaming',
    'class',
    'variant',
    'showTurnRail',
    'centeredLayout',
    'emptyState',
    'modelLabel',
    'provider',
    'repoPath',
    'sessionId',
    'boardId',
    'onSuggestedAction',
    'onFrameChatAction',
    'onApplyPatch',
    'onRefinePatch',
    'onReviewTurn',
    'appliedPatchIds',
    'actionsDisabled',
    'chatActionsDisabled',
    'disabledMcpServers',
    'turnActions',
    'onJumpAnchorReady',
    'onActiveOutlineChange',
  ]);
  let scrollRef: HTMLDivElement | undefined;
  let contentHostRef: HTMLDivElement | undefined;
  const centered = (): boolean => local.centeredLayout === true;
  const terminalMode = (): boolean => local.variant === 'terminal' && !centered();
  const [followTail, setFollowTail] = createSignal(true);
  const [jumpBelowPending, setJumpBelowPending] = createSignal(false);
  const [activeTurn, setActiveTurn] = createSignal(1);
  const [visibleIndices, setVisibleIndices] = createSignal<ReadonlySet<number>>(new Set([1]));
  const [virtualScrollTop, setVirtualScrollTop] = createSignal(0);
  const [virtualViewportHeight, setVirtualViewportHeight] = createSignal(0);
  const syncVirtualMetrics = (): void => {
    if (scrollRef === undefined) return;
    setVirtualScrollTop(scrollRef.scrollTop);
    if (scrollRef.clientHeight > 0) setVirtualViewportHeight(scrollRef.clientHeight);
  };
  let prevFirstId: string | null = null;
  let prevScrollKey: string | undefined = untrack(() => local.scrollKey);

  const scrollController = createSmoothScrollController({
    getElement: () => scrollRef,
    onPinChange: (pinned) => {
      setFollowTail(pinned);
    },
    onContentBelowChange: (hasBelow) => {
      setJumpBelowPending(hasBelow);
    },
  });

  // One coalesce pass per events array, shared with the chat center state and
  // the context sidebar (same array reference).
  const displayItems = createMemo((): readonly StreamDisplayItem[] =>
    coalesceStreamItemsShared(local.events, { streaming: local.streaming }),
  );

  const turnDisplayItems = createMemo((): readonly TurnDisplayItem[] =>
    groupAssistantTurns(displayItems(), { streaming: local.streaming }),
  );

  // Reconcile by stable id so streaming deltas update active turns in-place
  // instead of remounting historical turns and collapsing user-expanded sections.
  // Only the store the active layout renders is reconciled; the other stays empty
  // until the layout switches.
  const [displayStore, setDisplayStore] = createStore<{ items: StreamDisplayItem[] }>({
    items: [],
  });
  const [turnStore, setTurnStore] = createStore<{ items: TurnDisplayItem[] }>({ items: [] });

  const activeListVirtualized = (): boolean =>
    (centered() ? turnStore.items.length : displayStore.items.length) >= STREAM_VIRTUAL_THRESHOLD;
  const activeItemCount = (): number =>
    centered() ? turnStore.items.length : displayStore.items.length;

  createRenderEffect(() => {
    const items = displayItems();
    if (centered()) {
      return;
    }
    setDisplayStore('items', reconcile([...items], { key: 'id' }));
  });

  createRenderEffect(() => {
    const items = turnDisplayItems();
    if (!centered()) {
      return;
    }
    setTurnStore('items', reconcile([...items], { key: 'id' }));
  });

  const latestAssistantActionState = createMemo(
    (): {
      readonly eventId: string | null;
      readonly actions: readonly CanvasSuggestedAction[];
    } => {
      const list = local.events;
      for (let i = list.length - 1; i >= 0; i -= 1) {
        const entry = list[i];
        if (entry !== undefined && entry.kind === 'text' && !isUserStart(entry)) {
          return {
            eventId: entry.id,
            actions: collectTurnSuggestedActions(list, i),
          };
        }
      }
      return { eventId: null, actions: [] };
    },
  );

  const turns = createMemo((): readonly ConversationTurn[] =>
    buildConversationTurns(displayItems()),
  );

  const showRail = (): boolean => local.showTurnRail === true && turns().length > 0;

  const turnAnchorMap = createMemo((): ReadonlyMap<string, number> =>
    buildTurnAnchorIndexMap(displayItems(), turnDisplayItems(), centered()),
  );

  const canonicalTurnAnchorMap = createMemo((): ReadonlyMap<string, string> => {
    const map = new Map<string, string>();
    const list = turns();
    for (const [anchorId, idx] of turnAnchorMap()) {
      const turn = list[idx - 1];
      if (turn !== undefined) {
        map.set(anchorId, turn.anchorId);
      }
    }
    return map;
  });

  const jumpToTurn = (anchorId: string): void => {
    const root = scrollRef;
    if (root === undefined) {
      return;
    }
    const target = findOutlineTarget(root, anchorId);
    if (target !== null) {
      scrollController.scrollToElementSmooth(target);
    }
  };

  const jumpToOutlineAnchor = (anchorId: string): void => {
    const root = scrollRef;
    if (root === undefined) {
      return;
    }
    const target = findOutlineTarget(root, anchorId);
    if (target !== null) {
      local.onActiveOutlineChange?.(anchorId);
      scrollController.scrollToElementSmooth(target);
    }
  };

  let turnObserverHandle: OutlineObserverHandle | null = null;
  let outlineObserverHandle: OutlineObserverHandle | null = null;
  let outlineMutationObserver: MutationObserver | undefined;
  let lastOutlineAnchorId: string | null = null;
  let viewportSyncRaf = 0;

  const emitActiveOutline = (anchorId: string | null): void => {
    if (anchorId === lastOutlineAnchorId) {
      return;
    }
    lastOutlineAnchorId = anchorId;
    local.onActiveOutlineChange?.(anchorId);
  };

  const syncViewportIndicators = (): void => {
    if (showRail()) {
      const next = measureTurnViewportState({
        root: scrollRef,
        anchorToIndex: turnAnchorMap(),
        totalTurns: turns().length,
        pinnedToBottom: followTail(),
      });
      if (!sameNumberSet(visibleIndices(), next.visibleIndices)) {
        setVisibleIndices(next.visibleIndices);
      }
      if (next.activeTurn !== activeTurn()) {
        setActiveTurn(next.activeTurn);
      }
    }
    if (local.onActiveOutlineChange !== undefined) {
      const canonical = canonicalTurnAnchorMap();
      emitActiveOutline(
        turns().length === 0 ? null : pickOutlineAnchorByProximity(scrollRef, canonical),
      );
    }
  };

  const scheduleViewportIndicatorSync = (): void => {
    if (typeof window === 'undefined' || typeof window.requestAnimationFrame !== 'function') {
      syncViewportIndicators();
      return;
    }
    if (viewportSyncRaf !== 0) {
      return;
    }
    viewportSyncRaf = window.requestAnimationFrame(() => {
      viewportSyncRaf = 0;
      syncViewportIndicators();
    });
  };

  const setupOutlineObserver = (): void => {
    outlineObserverHandle?.disconnect();
    outlineObserverHandle = null;
    if (local.onActiveOutlineChange === undefined) {
      return;
    }
    const canonical = canonicalTurnAnchorMap();
    const handle = createOutlineIntersectionObserver(() => scrollRef, emitActiveOutline, canonical);
    if (handle === null) {
      emitActiveOutline(pickOutlineAnchorByProximity(scrollRef, canonical));
      return;
    }
    outlineObserverHandle = handle;
  };

  const setupTurnObserver = (): void => {
    turnObserverHandle?.disconnect();
    turnObserverHandle = null;
    if (!showRail()) {
      return;
    }
    turnObserverHandle = createTurnIntersectionObserver({
      getRoot: () => scrollRef,
      turns: turns(),
      anchorToIndex: turnAnchorMap(),
      isPinnedToBottom: () => followTail(),
      getActiveTurn: () => activeTurn(),
      getVisibleIndices: () => visibleIndices(),
      onActiveTurn: (index) => {
        setActiveTurn(index);
      },
      onVisibleIndices: (indices) => {
        setVisibleIndices(indices);
      },
    });
  };

  let observerRebuildTimer = 0;
  const scheduleObserverRebuild = (): void => {
    if (typeof window === 'undefined') {
      setupTurnObserver();
      setupOutlineObserver();
      scheduleViewportIndicatorSync();
      return;
    }
    if (observerRebuildTimer !== 0) {
      return;
    }
    observerRebuildTimer = window.setTimeout(() => {
      observerRebuildTimer = 0;
      setupTurnObserver();
      setupOutlineObserver();
      scheduleViewportIndicatorSync();
    }, 200);
  };

  createEffect(() => {
    local.onJumpAnchorReady?.(jumpToOutlineAnchor);
  });

  createEffect(() => {
    turns();
    displayItems();
    if (local.streaming === true) {
      scheduleObserverRebuild();
      return;
    }
    setupTurnObserver();
    setupOutlineObserver();
    scheduleViewportIndicatorSync();
  });

  createEffect(() => {
    const host = contentHostRef;
    const onOutline = local.onActiveOutlineChange;
    outlineMutationObserver?.disconnect();
    outlineMutationObserver = undefined;
    if (host === undefined || onOutline === undefined || typeof MutationObserver === 'undefined') {
      return;
    }
    outlineMutationObserver = new MutationObserver(() => {
      scheduleObserverRebuild();
    });
    outlineMutationObserver.observe(host, { childList: true, subtree: true });
    onCleanup(() => {
      outlineMutationObserver?.disconnect();
      outlineMutationObserver = undefined;
    });
  });

  onCleanup(() => {
    if (observerRebuildTimer !== 0 && typeof window !== 'undefined') {
      window.clearTimeout(observerRebuildTimer);
      observerRebuildTimer = 0;
    }
    if (viewportSyncRaf !== 0 && typeof window !== 'undefined') {
      window.cancelAnimationFrame(viewportSyncRaf);
      viewportSyncRaf = 0;
    }
    turnObserverHandle?.disconnect();
    turnObserverHandle = null;
    outlineObserverHandle?.disconnect();
    outlineObserverHandle = null;
    outlineMutationObserver?.disconnect();
    outlineMutationObserver = undefined;
    scrollController.dispose();
  });

  createEffect(() => {
    const host = contentHostRef;
    const scroller = scrollRef;
    if (typeof ResizeObserver === 'undefined') {
      return;
    }
    if (host === undefined && scroller === undefined) {
      return;
    }
    const ro = new ResizeObserver(() => {
      // Virtualizer height adjustments during manual scrolling must not be
      // treated as new content below the viewport.
      if (scrollController.isPinned()) {
        scrollController.smoothFollowToBottom();
      }
      syncVirtualMetrics();
      scheduleViewportIndicatorSync();
    });
    if (host !== undefined) {
      ro.observe(host);
    }
    if (scroller !== undefined) {
      ro.observe(scroller);
    }
    onCleanup(() => {
      ro.disconnect();
    });
  });

  createEffect(
    on(
      [displayItems, () => local.streaming, () => local.events.length, () => local.scrollKey],
      ([list, _streaming, _rawCount, scrollKey]) => {
        const first = list.length > 0 ? (list[0]?.id ?? null) : null;
        const keyChanged = scrollKey !== undefined && scrollKey !== prevScrollKey;
        const firstChanged = first !== prevFirstId;
        prevScrollKey = scrollKey;
        prevFirstId = first;

        if (list.length === 0) {
          if (keyChanged || firstChanged) {
            scrollController.markPinned();
          }
          setActiveTurn(1);
          setVisibleIndices(new Set<number>());
          emitActiveOutline(null);
          return;
        }
        if (keyChanged || firstChanged) {
          scrollController.snapToBottom();
          syncVirtualMetrics();
        } else {
          scrollController.noteContentChange();
          scrollController.smoothFollowToBottom();
        }
        scheduleViewportIndicatorSync();
      },
      { defer: false },
    ),
  );

  const listClass = (): string => {
    if (centered()) {
      return showRail()
        ? 'mx-auto flex w-full max-w-3xl flex-col gap-4 pb-32 pl-8 pr-4 pt-3'
        : 'mx-auto flex w-full max-w-3xl flex-col gap-4 px-4 pb-32 pt-3';
    }
    if (terminalMode()) {
      return 'flex min-w-0 flex-col gap-2 px-3 py-2.5';
    }
    return showRail() ? 'flex min-w-0 flex-col gap-1 p-2 pl-8' : 'flex min-w-0 flex-col gap-1 p-2';
  };

  return (
    <div class={cn('relative flex min-h-0 flex-1 flex-col overflow-hidden', local.class)}>
      <div
        ref={(el) => {
          scrollRef = el;
          syncVirtualMetrics();
        }}
        aria-label="Agent stream"
        aria-live="polite"
        onScroll={() => {
          scrollController.handleScroll();
          syncVirtualMetrics();
          scheduleViewportIndicatorSync();
        }}
        onWheel={(event) => {
          scrollController.handleWheel(event);
        }}
        onPointerDown={(event) => {
          scrollController.handlePointerDown(event);
        }}
        onTouchStart={() => {
          scrollController.handleTouchStart();
        }}
        onKeyDown={(event) => {
          scrollController.handleKeyDown(event);
        }}
        class={cn(
          // The shell body is `select-none` so chrome never drags; the stream
          // plane opts back in so messages, code and tool output can be copied.
          'min-h-0 flex-1 select-text overflow-y-auto overflow-x-hidden bg-transparent',
          followTail() || activeListVirtualized()
            ? '[overflow-anchor:none]'
            : '[overflow-anchor:auto]',
        )}
        {...others}
      >
        <div
          ref={(el) => {
            contentHostRef = el;
          }}
          class="min-w-0"
        >
          <EntityHoverPortal getContainer={() => contentHostRef}>
            <AgentStreamListBody
              displayItems={displayStore.items}
              turnItems={turnStore.items}
              centered={centered()}
              listClass={listClass()}
              resetKey={local.scrollKey}
              emptyState={local.emptyState}
              streaming={local.streaming}
              terminalMode={terminalMode()}
              modelLabel={local.modelLabel}
              sessionId={local.sessionId}
              boardId={local.boardId ?? null}
              provider={local.provider}
              repoPath={local.repoPath}
              appliedPatchIds={local.appliedPatchIds}
              actionsDisabled={local.actionsDisabled}
              chatActionsDisabled={local.chatActionsDisabled}
              disabledMcpServers={local.disabledMcpServers}
              scrollTop={virtualScrollTop()}
              viewportHeight={virtualViewportHeight()}
              pinnedToBottom={followTail()}
              getScrollElement={() => scrollRef}
              latestAssistantActionState={latestAssistantActionState()}
              onSuggestedAction={local.onSuggestedAction}
              onFrameChatAction={local.onFrameChatAction}
              onApplyPatch={local.onApplyPatch}
              onRefinePatch={local.onRefinePatch}
              onReviewTurn={local.onReviewTurn}
              turnActions={local.turnActions}
            />
          </EntityHoverPortal>
        </div>
      </div>
      <Show when={showRail()}>
        <ChatTurnRail
          turns={turns()}
          activeIndex={activeTurn()}
          visibleIndices={visibleIndices()}
          onJumpToTurn={jumpToTurn}
        />
      </Show>
      <Show when={showRail()}>
        <GlassSurface
          tag="p"
          radius="pill"
          class="absolute right-3 top-2 z-20 px-2 py-0.5 text-code tabular-nums text-muted"
        >
          {activeTurn()} of {turns().length} turns
        </GlassSurface>
      </Show>
      <Show when={!followTail() && jumpBelowPending() && activeItemCount() > 0}>
        <JumpToBottomButton
          centered={centered()}
          onClick={() => {
            scrollController.scrollToBottomSmooth();
          }}
        />
      </Show>
    </div>
  );
}
