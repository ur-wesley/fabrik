export interface SmoothScrollControllerOptions {
  readonly getElement: () => HTMLElement | undefined;
  readonly nearBottomPx?: number;
  readonly dampingSpeed?: number;
  readonly snapThresholdPx?: number;
  readonly onPinChange?: (pinned: boolean) => void;
  readonly onContentBelowChange?: (hasBelow: boolean) => void;
}

export interface SmoothScrollController {
  readonly isPinned: () => boolean;
  readonly hasContentBelow: () => boolean;
  readonly shouldStickToBottom: () => boolean;
  readonly markPinned: () => void;
  readonly markUnpinned: () => void;
  readonly snapToBottom: () => void;
  readonly smoothFollowToBottom: () => void;
  readonly scrollToBottomSmooth: () => void;
  readonly scrollToElementSmooth: (target: HTMLElement) => void;
  readonly noteContentChange: () => void;
  readonly handleScroll: () => void;
  readonly handleWheel: (event: WheelEvent) => void;
  readonly handlePointerDown: (event: PointerEvent) => void;
  readonly handleTouchStart: () => void;
  readonly handleKeyDown: (event: KeyboardEvent) => void;
  readonly dispose: () => void;
}

const DEFAULT_NEAR_BOTTOM_PX = 48;
const DEFAULT_DAMPING_SPEED = 14;
const DEFAULT_SNAP_THRESHOLD_PX = 0.75;
const ELEMENT_SCROLL_SETTLE_MS = 160;
const ELEMENT_SCROLL_MAX_MS = 750;
const MIN_STEP_PX = 0.5;
const UPWARD_KEYS = new Set(['ArrowUp', 'PageUp', 'Home']);

export function maxScrollTopFor(element: HTMLElement): number {
  return Math.max(0, element.scrollHeight - element.clientHeight);
}

export function gapToBottom(element: HTMLElement): number {
  return Math.max(0, maxScrollTopFor(element) - element.scrollTop);
}

function prefersReducedMotion(): boolean {
  if (typeof window === 'undefined' || typeof window.matchMedia !== 'function') {
    return false;
  }
  return window.matchMedia('(prefers-reduced-motion: reduce)').matches;
}

function nowMs(): number {
  return typeof performance !== 'undefined' ? performance.now() : Date.now();
}

export function createSmoothScrollController(
  options: SmoothScrollControllerOptions,
): SmoothScrollController {
  const nearBottomPx = options.nearBottomPx ?? DEFAULT_NEAR_BOTTOM_PX;
  const dampingSpeed = options.dampingSpeed ?? DEFAULT_DAMPING_SPEED;
  const snapThresholdPx = options.snapThresholdPx ?? DEFAULT_SNAP_THRESHOLD_PX;

  let pinned = true;
  let contentBelow = false;
  let unpinContentHeight = 0;
  let lastScrollTop = 0;
  let virtualScrollTop = 0;
  let activeTarget: 'bottom' | 'element' | null = null;
  let glideRafId = 0;
  let snapGuardRafId = 0;
  let elementSettleTimer = 0;
  let elementMaxTimer = 0;
  let lastFrameTime = 0;
  let userInterruptCooldownUntil = 0;

  const setPinned = (next: boolean): void => {
    if (pinned !== next) {
      pinned = next;
      options.onPinChange?.(next);
    }
  };

  const setContentBelow = (next: boolean): void => {
    if (contentBelow !== next) {
      contentBelow = next;
      options.onContentBelowChange?.(next);
    }
  };

  const clearElementTimers = (): void => {
    if (elementSettleTimer !== 0) {
      window.clearTimeout(elementSettleTimer);
      elementSettleTimer = 0;
    }
    if (elementMaxTimer !== 0) {
      window.clearTimeout(elementMaxTimer);
      elementMaxTimer = 0;
    }
  };

  const cancelAnimation = (): void => {
    if (glideRafId !== 0) {
      window.cancelAnimationFrame(glideRafId);
      glideRafId = 0;
    }
    if (snapGuardRafId !== 0) {
      window.cancelAnimationFrame(snapGuardRafId);
      snapGuardRafId = 0;
    }
    clearElementTimers();
    activeTarget = null;
    lastFrameTime = 0;
  };

  const markPinned = (): void => {
    setPinned(true);
    unpinContentHeight = 0;
    setContentBelow(false);
  };

  const markUnpinned = (): void => {
    setPinned(false);
    const element = options.getElement();
    unpinContentHeight = element === undefined ? 0 : element.scrollHeight;
    setContentBelow(false);
  };

  const noteContentChange = (): void => {
    if (pinned) {
      return;
    }
    const element = options.getElement();
    if (element === undefined) {
      return;
    }
    if (element.scrollHeight > unpinContentHeight + 1) {
      setContentBelow(true);
    }
  };

  const shouldStickToBottom = (): boolean => {
    if (pinned) {
      return true;
    }
    if (nowMs() < userInterruptCooldownUntil) {
      return false;
    }
    const element = options.getElement();
    if (element === undefined) {
      return false;
    }
    return gapToBottom(element) <= nearBottomPx;
  };

  const snapToBottom = (): void => {
    cancelAnimation();
    markPinned();
    const element = options.getElement();
    if (element === undefined) {
      return;
    }
    const target = maxScrollTopFor(element);
    element.scrollTop = target;
    lastScrollTop = element.scrollTop;
    virtualScrollTop = element.scrollTop;
    snapGuardRafId = window.requestAnimationFrame(() => {
      snapGuardRafId = 0;
      const current = options.getElement();
      if (current !== undefined) {
        lastScrollTop = current.scrollTop;
      }
    });
  };

  const stepGlide = (timestamp: number): void => {
    glideRafId = 0;
    if (activeTarget !== 'bottom') {
      return;
    }
    const element = options.getElement();
    if (element === undefined) {
      activeTarget = null;
      return;
    }
    const target = maxScrollTopFor(element);
    if (Math.abs(element.scrollTop - virtualScrollTop) > 3) {
      virtualScrollTop = element.scrollTop;
    }
    const remaining = target - virtualScrollTop;
    if (Math.abs(remaining) <= snapThresholdPx) {
      element.scrollTop = target;
      lastScrollTop = element.scrollTop;
      virtualScrollTop = element.scrollTop;
      activeTarget = null;
      lastFrameTime = 0;
      return;
    }
    const dtSec =
      lastFrameTime === 0
        ? 1 / 60
        : Math.min(0.05, Math.max(0.001, (timestamp - lastFrameTime) / 1000));
    lastFrameTime = timestamp;
    const alpha = 1 - Math.exp(-dampingSpeed * dtSec);
    let delta = remaining * alpha;
    if (Math.abs(delta) < MIN_STEP_PX) {
      delta = Math.sign(remaining) * Math.min(Math.abs(remaining), MIN_STEP_PX);
    }
    virtualScrollTop += delta;
    if (
      (remaining > 0 && virtualScrollTop >= target) ||
      (remaining < 0 && virtualScrollTop <= target)
    ) {
      virtualScrollTop = target;
    }
    element.scrollTop = virtualScrollTop;
    lastScrollTop = element.scrollTop;
    if (Math.abs(target - virtualScrollTop) <= snapThresholdPx) {
      element.scrollTop = target;
      lastScrollTop = element.scrollTop;
      virtualScrollTop = element.scrollTop;
      activeTarget = null;
      lastFrameTime = 0;
      return;
    }
    glideRafId = window.requestAnimationFrame(stepGlide);
  };

  const smoothFollowToBottom = (): void => {
    noteContentChange();
    if (!shouldStickToBottom()) {
      return;
    }
    const element = options.getElement();
    if (element === undefined) {
      return;
    }
    const target = maxScrollTopFor(element);
    const remaining = target - element.scrollTop;
    if (prefersReducedMotion() || Math.abs(remaining) <= snapThresholdPx) {
      snapToBottom();
      return;
    }
    if (activeTarget === 'element') {
      clearElementTimers();
    }
    markPinned();
    if (activeTarget !== 'bottom') {
      virtualScrollTop = element.scrollTop;
      lastFrameTime = 0;
    }
    activeTarget = 'bottom';
    if (glideRafId === 0) {
      glideRafId = window.requestAnimationFrame(stepGlide);
    }
  };

  const scrollToBottomSmooth = (): void => {
    userInterruptCooldownUntil = 0;
    markPinned();
    smoothFollowToBottom();
  };

  const finishElementScroll = (): void => {
    clearElementTimers();
    if (activeTarget === 'element') {
      activeTarget = null;
    }
    const element = options.getElement();
    if (element !== undefined) {
      lastScrollTop = element.scrollTop;
    }
  };

  const scheduleElementSettle = (): void => {
    if (elementSettleTimer !== 0) {
      window.clearTimeout(elementSettleTimer);
    }
    elementSettleTimer = window.setTimeout(finishElementScroll, ELEMENT_SCROLL_SETTLE_MS);
  };

  const scrollToElementSmooth = (target: HTMLElement): void => {
    cancelAnimation();
    markUnpinned();
    activeTarget = 'element';
    const behavior: ScrollBehavior = prefersReducedMotion() ? 'auto' : 'smooth';
    target.scrollIntoView({ behavior, block: 'start' });
    scheduleElementSettle();
    elementMaxTimer = window.setTimeout(finishElementScroll, ELEMENT_SCROLL_MAX_MS);
  };

  const interruptByUser = (unpinIfScrollable: boolean): void => {
    userInterruptCooldownUntil = nowMs() + 250;
    if (activeTarget !== null) {
      cancelAnimation();
    }
    const element = options.getElement();
    if (unpinIfScrollable && element !== undefined && maxScrollTopFor(element) > 0) {
      markUnpinned();
    }
  };

  const handleScroll = (): void => {
    const element = options.getElement();
    if (element === undefined) {
      return;
    }
    if (activeTarget === 'bottom' || snapGuardRafId !== 0) {
      lastScrollTop = element.scrollTop;
      return;
    }
    if (activeTarget === 'element') {
      lastScrollTop = element.scrollTop;
      scheduleElementSettle();
      return;
    }
    const currentTop = element.scrollTop;
    const distance = gapToBottom(element);
    const movedUp = currentTop < lastScrollTop - 1;
    const movedDown = currentTop > lastScrollTop + 0.5;
    if (movedUp) {
      userInterruptCooldownUntil = nowMs() + 250;
      if (distance > 4) {
        markUnpinned();
      }
    } else if (distance <= nearBottomPx && (movedDown || distance <= 4)) {
      markPinned();
    }
    lastScrollTop = currentTop;
  };

  const handleWheel = (event: WheelEvent): void => {
    if (event.deltaY < 0) {
      interruptByUser(true);
    }
  };

  const handlePointerDown = (event: PointerEvent): void => {
    const element = options.getElement();
    if (element === undefined) {
      return;
    }
    if (event.target === element && event.offsetX >= element.clientWidth) {
      interruptByUser(false);
    }
  };

  const handleTouchStart = (): void => {
    if (activeTarget !== null) {
      cancelAnimation();
    }
  };

  const handleKeyDown = (event: KeyboardEvent): void => {
    if (UPWARD_KEYS.has(event.key)) {
      interruptByUser(true);
    }
  };

  return {
    isPinned: () => pinned,
    hasContentBelow: () => contentBelow,
    shouldStickToBottom,
    markPinned,
    markUnpinned,
    snapToBottom,
    smoothFollowToBottom,
    scrollToBottomSmooth,
    scrollToElementSmooth,
    noteContentChange,
    handleScroll,
    handleWheel,
    handlePointerDown,
    handleTouchStart,
    handleKeyDown,
    dispose: cancelAnimation,
  };
}
