import { createEffect, createSignal, createUniqueId, onCleanup } from 'solid-js';
import {
  type TooltipCoordinator,
  type TooltipEntryCallbacks,
  tooltipCoordinator,
} from './tooltip-timing';

export interface TooltipControlOptions {
  readonly coordinator?: TooltipCoordinator;
  readonly delayMs: () => number;
  readonly disabled: () => boolean;
  readonly controlledOpen?: () => boolean | undefined;
  readonly onControlledOpenChange?: (open: boolean) => void;
}

export interface TooltipControl {
  readonly visible: () => boolean;
  readonly handleOpenChange: (open: boolean) => void;
  readonly handlePointerDown: () => void;
  readonly handlePointerLeave: () => void;
  readonly handleFocus: () => void;
  readonly handleBlur: () => void;
}

export function createTooltipControl(opts: TooltipControlOptions): TooltipControl {
  const id = createUniqueId();
  const coordinator = opts.coordinator ?? tooltipCoordinator;
  const [internalOpen, setInternalOpen] = createSignal(false);

  let pointerDown = false;
  let focusTriggered = false;

  const visible = (): boolean => opts.controlledOpen?.() ?? internalOpen();

  const handlePointerUp = (): void => {
    pointerDown = false;
  };

  const onOpen = (): boolean => {
    if (opts.disabled()) {
      return false;
    }
    const controlled = opts.controlledOpen?.();
    if (controlled !== undefined) {
      opts.onControlledOpenChange?.(true);
      return opts.controlledOpen?.() === true;
    }
    setInternalOpen(true);
    opts.onControlledOpenChange?.(true);
    return true;
  };

  const onClose = (): void => {
    if (opts.controlledOpen?.() === undefined) {
      setInternalOpen(false);
    }
    opts.onControlledOpenChange?.(false);
  };

  const callbacks = (): TooltipEntryCallbacks => ({
    delayMs: opts.delayMs(),
    onOpen,
    onClose,
  });

  const handleOpenChange = (next: boolean): void => {
    if (next) {
      if (opts.disabled()) {
        focusTriggered = false;
        return;
      }
      if (focusTriggered) {
        focusTriggered = false;
        coordinator.focusOpen(id, callbacks());
      } else {
        coordinator.hoverEnter(id, callbacks());
      }
      return;
    }
    focusTriggered = false;
    coordinator.hide(id);
  };

  const handlePointerDown = (): void => {
    pointerDown = true;
    focusTriggered = false;
    coordinator.cancelPending(id);
    if (typeof document !== 'undefined') {
      document.addEventListener('pointerup', handlePointerUp, { once: true });
    }
  };

  const handlePointerLeave = (): void => {
    if (!visible()) {
      coordinator.cancelPending(id);
    }
  };

  const handleFocus = (): void => {
    if (!pointerDown && !opts.disabled()) {
      focusTriggered = true;
    }
  };

  const handleBlur = (): void => {
    focusTriggered = false;
    if (!visible()) {
      coordinator.cancelPending(id);
    }
  };

  createEffect(() => {
    if (opts.disabled()) {
      coordinator.hide(id);
    }
  });

  onCleanup(() => {
    if (typeof document !== 'undefined') {
      document.removeEventListener('pointerup', handlePointerUp);
    }
    coordinator.unregister(id);
  });

  return {
    visible,
    handleOpenChange,
    handlePointerDown,
    handlePointerLeave,
    handleFocus,
    handleBlur,
  };
}
