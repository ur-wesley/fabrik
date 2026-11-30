import { createMemo, createSignal, onCleanup, onMount, type Accessor, type JSX } from 'solid-js';
import {
  CHAT_THREAD_HOVER_CARD_GAP_PX,
  CHAT_THREAD_HOVER_CARD_WIDTH_PX,
  CHAT_THREAD_HOVER_DELAY_MS,
  shouldFlipHoverCard,
  shouldRaiseHoverCard,
  type ChatThreadItem,
} from './chats-types';

/**
 * Floating hover preview positioning and dismiss lifecycle for ChatThreadList.
 */
export function useThreadHoverPreview(threads: Accessor<readonly ChatThreadItem[]>) {
  const [hoveredId, setHoveredId] = createSignal<string | null>(null);
  const [hoverAnchor, setHoverAnchor] = createSignal<{
    readonly top: number;
    readonly left: number;
    readonly right: number;
    readonly bottom: number;
  } | null>(null);
  const [hoverFlipLeft, setHoverFlipLeft] = createSignal(false);
  const [hoverRaiseAbove, setHoverRaiseAbove] = createSignal(false);
  let hoverTimer = 0;

  const clearHoverTimer = (): void => {
    window.clearTimeout(hoverTimer);
    hoverTimer = 0;
  };

  const dismissHoverPreview = (): void => {
    clearHoverTimer();
    setHoveredId(null);
    setHoverAnchor(null);
  };

  const armHoverPreview = (row: HTMLElement, sessionId: string): void => {
    clearHoverTimer();
    hoverTimer = window.setTimeout(() => {
      const rect = row.getBoundingClientRect();
      setHoverAnchor({ top: rect.top, left: rect.left, right: rect.right, bottom: rect.bottom });
      setHoverFlipLeft(shouldFlipHoverCard(rect.right, window.innerWidth));
      setHoverRaiseAbove(shouldRaiseHoverCard(rect.bottom, window.innerHeight));
      setHoveredId(sessionId);
      hoverTimer = 0;
    }, CHAT_THREAD_HOVER_DELAY_MS);
  };

  const hoveredItem = createMemo<ChatThreadItem | undefined>(() => {
    const id = hoveredId();
    return id === null ? undefined : threads().find((entry) => entry.session.id === id);
  });

  const hoverCardStyle = createMemo<JSX.CSSProperties>(() => {
    const anchor = hoverAnchor();
    if (anchor === null) {
      return { left: '-9999px', top: '-9999px' };
    }
    const cardWidth = CHAT_THREAD_HOVER_CARD_WIDTH_PX;
    const gap = CHAT_THREAD_HOVER_CARD_GAP_PX;
    const rawLeft = hoverFlipLeft() ? anchor.left - cardWidth - gap : anchor.right + gap;
    const maxLeft = Math.max(8, window.innerWidth - cardWidth - 8);
    const left = Math.min(Math.max(8, rawLeft), maxLeft);
    const estimatedHeight = 280;
    const rawTop = hoverRaiseAbove() ? anchor.bottom - estimatedHeight : anchor.top - 12;
    const maxTop = Math.max(8, window.innerHeight - estimatedHeight);
    const top = Math.min(Math.max(8, rawTop), maxTop);
    return { left: `${left}px`, top: `${top}px` };
  });

  const handleDismiss = (): void => {
    if (hoveredId() !== null) {
      dismissHoverPreview();
    }
  };

  onMount(() => {
    window.addEventListener('scroll', handleDismiss, true);
    window.addEventListener('resize', handleDismiss);
    onCleanup(() => {
      window.removeEventListener('scroll', handleDismiss, true);
      window.removeEventListener('resize', handleDismiss);
      clearHoverTimer();
    });
  });

  return {
    hoveredId,
    hoveredItem,
    hoverFlipLeft,
    hoverRaiseAbove,
    hoverCardStyle,
    armHoverPreview,
    dismissHoverPreview,
  };
}
