/**
 * Shared Linear-style tooltip timing coordinator.
 *
 * State machine:
 * - `cold`: first hover waits `openDelayMs` before opening.
 * - `active`: a tooltip is currently shown; hovering another opens immediately (`0ms`).
 * - `warm`: after closing, hovering another tooltip within `cooldownMs` opens immediately (`0ms`);
 *   once `cooldownMs` elapses with no active tooltip, state resets to `cold`.
 */
export type TooltipWarmState = 'cold' | 'active' | 'warm';

export const DEFAULT_TOOLTIP_OPEN_DELAY_MS = 400;
export const DEFAULT_TOOLTIP_COOLDOWN_MS = 500;

export interface TooltipTimerApi {
  readonly setTimeout: (fn: () => void, ms: number) => ReturnType<typeof setTimeout>;
  readonly clearTimeout: (id: ReturnType<typeof setTimeout>) => void;
}

export interface TooltipEntryCallbacks {
  readonly delayMs?: number;
  /** Returns `false` if a gated tooltip refuses to open. */
  readonly onOpen: () => boolean;
  readonly onClose: () => void;
}

export interface TooltipCoordinatorOptions {
  readonly openDelayMs?: number;
  readonly cooldownMs?: number;
  readonly timer?: TooltipTimerApi;
}

export interface TooltipCoordinator {
  readonly state: () => TooltipWarmState;
  readonly activeId: () => string | undefined;
  readonly hoverEnter: (id: string, callbacks: TooltipEntryCallbacks) => void;
  readonly focusOpen: (id: string, callbacks: TooltipEntryCallbacks) => void;
  readonly cancelPending: (id: string) => void;
  readonly hide: (id: string) => void;
  readonly unregister: (id: string) => void;
  readonly reset: () => void;
}

const DEFAULT_TIMER: TooltipTimerApi = {
  setTimeout: (fn, ms) => globalThis.setTimeout(fn, ms),
  clearTimeout: (id) => globalThis.clearTimeout(id),
};

export function createTooltipCoordinator(
  options: TooltipCoordinatorOptions = {},
): TooltipCoordinator {
  const defaultOpenDelayMs = options.openDelayMs ?? DEFAULT_TOOLTIP_OPEN_DELAY_MS;
  const cooldownMs = options.cooldownMs ?? DEFAULT_TOOLTIP_COOLDOWN_MS;
  const timer = options.timer ?? DEFAULT_TIMER;

  let currentState: TooltipWarmState = 'cold';
  let activeEntry: { readonly id: string; readonly onClose: () => void } | undefined;
  let pendingEntry:
    | { readonly id: string; readonly handle: ReturnType<typeof setTimeout> }
    | undefined;
  let cooldownHandle: ReturnType<typeof setTimeout> | undefined;

  const clearPending = (): void => {
    if (pendingEntry !== undefined) {
      timer.clearTimeout(pendingEntry.handle);
      pendingEntry = undefined;
    }
  };

  const clearCooldown = (): void => {
    if (cooldownHandle !== undefined) {
      timer.clearTimeout(cooldownHandle);
      cooldownHandle = undefined;
    }
  };

  const startCooldown = (): void => {
    clearCooldown();
    if (cooldownMs <= 0) {
      currentState = 'cold';
      return;
    }
    currentState = 'warm';
    cooldownHandle = timer.setTimeout(() => {
      cooldownHandle = undefined;
      if (activeEntry === undefined) {
        currentState = 'cold';
      }
    }, cooldownMs);
  };

  const activate = (id: string, callbacks: TooltipEntryCallbacks): boolean => {
    const hadActive = activeEntry !== undefined;
    if (activeEntry !== undefined && activeEntry.id !== id) {
      const prev = activeEntry;
      activeEntry = undefined;
      prev.onClose();
    }
    if (!callbacks.onOpen()) {
      if (hadActive && activeEntry === undefined) {
        startCooldown();
      }
      return false;
    }
    clearCooldown();
    currentState = 'active';
    activeEntry = { id, onClose: callbacks.onClose };
    return true;
  };

  const hoverEnter = (id: string, callbacks: TooltipEntryCallbacks): void => {
    if (activeEntry?.id === id) {
      return;
    }
    clearPending();
    const delay = callbacks.delayMs ?? defaultOpenDelayMs;
    if (currentState === 'active' || currentState === 'warm' || delay <= 0) {
      activate(id, callbacks);
      return;
    }
    const handle = timer.setTimeout(() => {
      if (pendingEntry?.id !== id) {
        return;
      }
      pendingEntry = undefined;
      activate(id, callbacks);
    }, delay);
    pendingEntry = { id, handle };
  };

  const focusOpen = (id: string, callbacks: TooltipEntryCallbacks): void => {
    clearPending();
    if (activeEntry?.id === id) {
      return;
    }
    activate(id, callbacks);
  };

  const cancelPending = (id: string): void => {
    if (pendingEntry?.id === id) {
      clearPending();
    }
  };

  const hide = (id: string): void => {
    cancelPending(id);
    if (activeEntry?.id !== id) {
      return;
    }
    const current = activeEntry;
    activeEntry = undefined;
    current.onClose();
    startCooldown();
  };

  const unregister = (id: string): void => {
    cancelPending(id);
    if (activeEntry?.id === id) {
      activeEntry = undefined;
      startCooldown();
    }
  };

  const reset = (): void => {
    clearPending();
    clearCooldown();
    activeEntry = undefined;
    currentState = 'cold';
  };

  return {
    state: () => currentState,
    activeId: () => activeEntry?.id,
    hoverEnter,
    focusOpen,
    cancelPending,
    hide,
    unregister,
    reset,
  };
}

export const tooltipCoordinator = createTooltipCoordinator();
