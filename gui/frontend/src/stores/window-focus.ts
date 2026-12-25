/**
 * Shared reactive desktop-window focus state.
 *
 * Wails pushes `desktop:window-focus-changed`; the browser build falls back to
 * `focus` / `blur` / `visibilitychange`. Consumers (alert coordinator, shell
 * auto-read effect) read `isWindowFocused()` and stay reactive.
 */

import { createRoot, createSignal } from 'solid-js';
import { Events } from '@wailsio/runtime';
import { api, hasNativeWindow } from '../lib/api';
import { EVENT_WINDOW_FOCUS_CHANGED } from '../lib/alert-coordinator/alert-types';

function readDocumentFocus(): boolean {
  if (typeof document === 'undefined') {
    return true;
  }
  return document.visibilityState === 'visible' && document.hasFocus();
}

function readFocusedFlag(value: unknown): boolean | null {
  if (typeof value !== 'object' || value === null || !('focused' in value)) {
    return null;
  }
  const flag = value.focused;
  return typeof flag === 'boolean' ? flag : null;
}

interface WindowFocusRuntime {
  readonly isWindowFocused: () => boolean;
  readonly setWindowFocusedForTest: (focused: boolean | null) => void;
  readonly disposeWindowFocusForTest: () => void;
}

function createWindowFocusRuntime(): WindowFocusRuntime {
  const [focused, setFocused] = createSignal(readDocumentFocus());
  let testOverride: boolean | null = null;
  let started = false;
  let offWails: (() => void) | null = null;

  const apply = (value: boolean): void => {
    if (testOverride !== null) {
      return;
    }
    setFocused(value);
  };

  const handleFocus = (): void => apply(readDocumentFocus());
  const handleBlur = (): void => apply(false);
  const handleVisibilityChange = (): void => apply(readDocumentFocus());

  const removeBrowserListeners = (): void => {
    if (typeof window === 'undefined' || typeof document === 'undefined') {
      return;
    }
    window.removeEventListener('focus', handleFocus);
    window.removeEventListener('blur', handleBlur);
    document.removeEventListener('visibilitychange', handleVisibilityChange);
  };

  const start = (): void => {
    if (started) {
      return;
    }
    started = true;
    if (hasNativeWindow()) {
      void api.isWindowFocused().then((res) => {
        if (res.isOk()) {
          apply(res.value);
        }
      });
      try {
        offWails = Events.On(EVENT_WINDOW_FOCUS_CHANGED, (payload) => {
          const next = readFocusedFlag(payload.data);
          if (next !== null) {
            apply(next);
          }
        });
      } catch {
        offWails = null;
      }
    }
    if (typeof window !== 'undefined' && typeof document !== 'undefined') {
      window.addEventListener('focus', handleFocus);
      window.addEventListener('blur', handleBlur);
      document.addEventListener('visibilitychange', handleVisibilityChange);
    }
  };

  const stop = (): void => {
    started = false;
    try {
      offWails?.();
    } catch {
      /* already unsubscribed */
    }
    offWails = null;
    removeBrowserListeners();
  };

  const isWindowFocusedAccessor = (): boolean => {
    start();
    return focused();
  };

  const applyTestFocus = (value: boolean | null): void => {
    testOverride = value;
    setFocused(value === null ? readDocumentFocus() : value);
  };

  const resetRuntime = (): void => {
    testOverride = null;
    stop();
    setFocused(readDocumentFocus());
  };

  return {
    isWindowFocused: isWindowFocusedAccessor,
    setWindowFocusedForTest: applyTestFocus,
    disposeWindowFocusForTest: resetRuntime,
  };
}

const windowFocusRuntime = createRoot(createWindowFocusRuntime);

export function isWindowFocused(): boolean {
  return windowFocusRuntime.isWindowFocused();
}

/** Deterministic focus control for unit tests (`null` restores document focus). */
export function setWindowFocusedForTest(focused: boolean | null): void {
  windowFocusRuntime.setWindowFocusedForTest(focused);
}

/** Removes listeners registered by the shared runtime (tests tear down here). */
export function disposeWindowFocusForTest(): void {
  windowFocusRuntime.disposeWindowFocusForTest();
}
