import { createEffect, createSignal, onCleanup, untrack } from 'solid-js';

export type SidebarPresencePhase = 'closed' | 'entering' | 'open' | 'closing';

export interface SidebarPresenceOptions {
  readonly open: () => boolean;
  readonly element: () => HTMLElement | undefined;
  readonly durationMs?: number;
  readonly animate?: () => boolean;
}

export interface SidebarPresenceResult {
  readonly phase: () => SidebarPresencePhase;
  readonly mounted: () => boolean;
  readonly expandedVisual: () => boolean;
  readonly animating: () => boolean;
}

const DEFAULT_DURATION_MS = 200;

export function prefersReducedMotion(): boolean {
  if (typeof window === 'undefined' || typeof window.matchMedia !== 'function') {
    return false;
  }
  return window.matchMedia('(prefers-reduced-motion: reduce)').matches;
}

function parseDurationTokenMs(raw: string): number {
  const trimmed = raw.trim();
  if (trimmed === '') {
    return 0;
  }
  if (trimmed.endsWith('ms')) {
    const n = Number.parseFloat(trimmed.slice(0, -2));
    return Number.isFinite(n) && n > 0 ? n : 0;
  }
  if (trimmed.endsWith('s')) {
    const n = Number.parseFloat(trimmed.slice(0, -1));
    return Number.isFinite(n) && n > 0 ? n * 1000 : 0;
  }
  return 0;
}

export function maxTransitionDurationMs(el: HTMLElement | undefined): number {
  if (el === undefined || typeof window === 'undefined') {
    return 0;
  }
  const inlineRaw = el.style.transitionDuration;
  const computedRaw =
    typeof window.getComputedStyle === 'function'
      ? window.getComputedStyle(el).transitionDuration
      : '';
  const raw = computedRaw !== '' ? computedRaw : inlineRaw;
  if (raw === '') {
    return 0;
  }
  let maxMs = 0;
  for (const part of raw.split(',')) {
    const ms = parseDurationTokenMs(part);
    if (ms > maxMs) {
      maxMs = ms;
    }
  }
  return maxMs;
}

/**
 * Coordinates mount/unmount and CSS transition phases (`closed` -> `entering` -> `open` -> `closing` -> `closed`)
 * for animated collapsible sidebars and overlays. Respects `prefers-reduced-motion` and settles
 * immediately when computed transition duration is `0s` (including headless DOM tests).
 */
export function createSidebarPresence(options: SidebarPresenceOptions): SidebarPresenceResult {
  const durationMs = options.durationMs ?? DEFAULT_DURATION_MS;
  const [phase, setPhase] = createSignal<SidebarPresencePhase>(
    untrack(options.open) ? 'open' : 'closed',
  );

  let rafId = 0;
  let timerId: ReturnType<typeof setTimeout> | undefined;
  let activeEl: HTMLElement | undefined;
  let activeListener: ((e: TransitionEvent) => void) | undefined;

  const clearScheduled = (): void => {
    if (
      rafId !== 0 &&
      typeof window !== 'undefined' &&
      typeof window.cancelAnimationFrame === 'function'
    ) {
      window.cancelAnimationFrame(rafId);
      rafId = 0;
    }
    if (timerId !== undefined) {
      clearTimeout(timerId);
      timerId = undefined;
    }
    if (activeEl !== undefined && activeListener !== undefined) {
      activeEl.removeEventListener('transitionend', activeListener);
      activeEl = undefined;
      activeListener = undefined;
    }
  };

  onCleanup(clearScheduled);

  createEffect(() => {
    const isOpen = options.open();
    const animateEnabled = options.animate?.() ?? true;
    const currentPhase = untrack(phase);
    clearScheduled();

    if (isOpen) {
      if (currentPhase === 'open') {
        return;
      }
      if (!animateEnabled || prefersReducedMotion()) {
        setPhase('open');
        return;
      }
      const preEl = options.element();
      if (preEl !== undefined && maxTransitionDurationMs(preEl) <= 0) {
        setPhase('open');
        return;
      }
      setPhase('entering');
      const mountedEl = options.element();
      if (
        maxTransitionDurationMs(mountedEl) <= 0 ||
        typeof window === 'undefined' ||
        typeof window.requestAnimationFrame !== 'function'
      ) {
        setPhase('open');
        return;
      }
      rafId = window.requestAnimationFrame(() => {
        rafId = 0;
        // Force a style flush so the browser commits the `entering` frame before transitioning to `open`.
        options.element()?.getBoundingClientRect();
        setPhase('open');
      });
      return;
    }

    if (currentPhase === 'closed') {
      return;
    }
    if (!animateEnabled || prefersReducedMotion()) {
      setPhase('closed');
      return;
    }
    const el = options.element();
    const activeDuration = maxTransitionDurationMs(el);
    if (el === undefined || activeDuration <= 0) {
      setPhase('closed');
      return;
    }

    setPhase('closing');
    const finishClose = (): void => {
      clearScheduled();
      setPhase('closed');
    };
    const onTransitionEnd = (event: TransitionEvent): void => {
      if (event.target !== el) {
        return;
      }
      finishClose();
    };
    activeEl = el;
    activeListener = onTransitionEnd;
    el.addEventListener('transitionend', onTransitionEnd);
    timerId = setTimeout(finishClose, Math.max(durationMs, activeDuration) + 60);
  });

  return {
    phase,
    mounted: () => phase() !== 'closed',
    expandedVisual: () => phase() === 'open',
    animating: () => phase() === 'entering' || phase() === 'closing',
  };
}
