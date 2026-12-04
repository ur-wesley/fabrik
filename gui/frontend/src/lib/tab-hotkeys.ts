import { createShortcut, type KbdKey } from '@solid-primitives/keyboard';
import { isHotkeyEventConsumed, isHotkeyRecording } from './hotkeys';

export const TAB_SCOPE_ATTR = 'data-tab-scope';
export const MAX_TAB_HOTKEY_SLOT = 8;

export type TabHotkeyMode = 'browser' | 'terminal';

export interface TabHotkeysOptions {
  readonly mode?: TabHotkeyMode;
  readonly isEnabled: (event: KeyboardEvent | null) => boolean;
  readonly onNewTab?: () => void;
  readonly onCloseTab?: () => void;
  readonly onReopenTab?: () => void;
  readonly onStepTab?: (delta: 1 | -1) => void;
  readonly onStepPane?: (delta: 1 | -1) => void;
  readonly onSelectSlot?: (slot: number) => void;
}

function resolveTargetElement(target?: EventTarget | null): HTMLElement | null {
  if (target instanceof HTMLElement) {
    return target;
  }
  if (typeof document !== 'undefined' && document.activeElement instanceof HTMLElement) {
    return document.activeElement;
  }
  return null;
}

/**
 * Returns the `data-tab-scope` identifier of the innermost active/focused tab container,
 * or `null` when focus is outside any nested tab scope.
 */
export function activeTabScope(target?: EventTarget | null): string | null {
  const el = resolveTargetElement(target);
  if (el === null) {
    return null;
  }
  const scopeEl = el.closest(`[${TAB_SCOPE_ATTR}]`);
  return scopeEl?.getAttribute(TAB_SCOPE_ATTR) ?? null;
}

/**
 * True when focus currently belongs to `scope` as the deepest nested tab scope,
 * and no modal dialog blocks non-modal scopes.
 */
export function isDeepestTabScope(
  scope: string,
  target?: EventTarget | null,
  options?: { readonly allowInDialog?: boolean },
): boolean {
  if (
    options?.allowInDialog !== true &&
    typeof document !== 'undefined' &&
    document.querySelector('[role="dialog"]') !== null
  ) {
    return false;
  }
  return activeTabScope(target) === scope;
}

export function hasActiveTabScope(target?: EventTarget | null): boolean {
  return activeTabScope(target) !== null;
}

export function stepIndex(currentIndex: number, count: number, delta: 1 | -1): number {
  if (count <= 0) {
    return -1;
  }
  if (currentIndex < 0) {
    return delta > 0 ? 0 : count - 1;
  }
  return (((currentIndex + delta) % count) + count) % count;
}

export function slotToIndex(slot: number, count: number): number {
  if (count <= 0 || slot < 1) {
    return -1;
  }
  if (slot === MAX_TAB_HOTKEY_SLOT) {
    return count - 1;
  }
  return slot - 1 < count ? slot - 1 : -1;
}

function registerScopedShortcut(
  keys: KbdKey[],
  isEnabled: (event: KeyboardEvent | null) => boolean,
  handler: (() => void) | undefined,
): void {
  if (handler === undefined) {
    return;
  }
  createShortcut(
    keys,
    (e) => {
      if (isHotkeyRecording() || isHotkeyEventConsumed(e) || !isEnabled(e)) {
        return;
      }
      if (e !== null) {
        e.preventDefault();
        e.stopPropagation();
      }
      handler();
    },
    { preventDefault: false },
  );
}

/**
 * Registers browser-style or terminal-emulator-style tab hotkeys powered by
 * `@solid-primitives/keyboard`, scoped dynamically by `options.isEnabled`.
 */
export function createTabHotkeys(options: TabHotkeysOptions): void {
  const mode = options.mode ?? 'browser';

  if (mode === 'terminal') {
    // Standard cross-platform terminal emulator chords (Ctrl+Shift+T / Ctrl+Shift+W / Ctrl+Tab / Alt+1..8)
    // leaving bare Ctrl+W and Ctrl+T untouched for the shell PTY.
    registerScopedShortcut(['CONTROL', 'SHIFT', 'T'], options.isEnabled, options.onNewTab);
    registerScopedShortcut(['SHIFT', 'CONTROL', 'T'], options.isEnabled, options.onNewTab);
    registerScopedShortcut(['CONTROL', 'SHIFT', 'W'], options.isEnabled, options.onCloseTab);
    registerScopedShortcut(['SHIFT', 'CONTROL', 'W'], options.isEnabled, options.onCloseTab);
    registerScopedShortcut(
      ['CONTROL', 'TAB'],
      options.isEnabled,
      options.onStepTab ? () => options.onStepTab?.(1) : undefined,
    );
    registerScopedShortcut(
      ['CONTROL', 'SHIFT', 'TAB'],
      options.isEnabled,
      options.onStepTab ? () => options.onStepTab?.(-1) : undefined,
    );
    registerScopedShortcut(
      ['SHIFT', 'CONTROL', 'TAB'],
      options.isEnabled,
      options.onStepTab ? () => options.onStepTab?.(-1) : undefined,
    );
    registerScopedShortcut(
      ['CONTROL', 'PAGEDOWN'],
      options.isEnabled,
      options.onStepTab ? () => options.onStepTab?.(1) : undefined,
    );
    registerScopedShortcut(
      ['CONTROL', 'PAGEUP'],
      options.isEnabled,
      options.onStepTab ? () => options.onStepTab?.(-1) : undefined,
    );
    for (let slot = 1; slot <= MAX_TAB_HOTKEY_SLOT; slot++) {
      registerScopedShortcut(
        ['ALT', String(slot)],
        options.isEnabled,
        options.onSelectSlot ? () => options.onSelectSlot?.(slot) : undefined,
      );
    }

    // macOS Cmd equivalents (Cmd is not forwarded to the PTY).
    registerScopedShortcut(['META', 'T'], options.isEnabled, options.onNewTab);
    registerScopedShortcut(['META', 'W'], options.isEnabled, options.onCloseTab);
    registerScopedShortcut(['META', 'SHIFT', 'T'], options.isEnabled, options.onReopenTab);
    registerScopedShortcut(['SHIFT', 'META', 'T'], options.isEnabled, options.onReopenTab);
    registerScopedShortcut(
      ['META', 'SHIFT', '}'],
      options.isEnabled,
      options.onStepTab ? () => options.onStepTab?.(1) : undefined,
    );
    registerScopedShortcut(
      ['SHIFT', 'META', '}'],
      options.isEnabled,
      options.onStepTab ? () => options.onStepTab?.(1) : undefined,
    );
    registerScopedShortcut(
      ['META', 'SHIFT', ']'],
      options.isEnabled,
      options.onStepTab ? () => options.onStepTab?.(1) : undefined,
    );
    registerScopedShortcut(
      ['SHIFT', 'META', ']'],
      options.isEnabled,
      options.onStepTab ? () => options.onStepTab?.(1) : undefined,
    );
    registerScopedShortcut(
      ['META', 'SHIFT', '{'],
      options.isEnabled,
      options.onStepTab ? () => options.onStepTab?.(-1) : undefined,
    );
    registerScopedShortcut(
      ['SHIFT', 'META', '{'],
      options.isEnabled,
      options.onStepTab ? () => options.onStepTab?.(-1) : undefined,
    );
    registerScopedShortcut(
      ['META', 'SHIFT', '['],
      options.isEnabled,
      options.onStepTab ? () => options.onStepTab?.(-1) : undefined,
    );
    registerScopedShortcut(
      ['SHIFT', 'META', '['],
      options.isEnabled,
      options.onStepTab ? () => options.onStepTab?.(-1) : undefined,
    );
    for (let slot = 1; slot <= MAX_TAB_HOTKEY_SLOT; slot++) {
      registerScopedShortcut(
        ['META', String(slot)],
        options.isEnabled,
        options.onSelectSlot ? () => options.onSelectSlot?.(slot) : undefined,
      );
    }

    if (options.onStepPane !== undefined) {
      const stepNext = () => options.onStepPane?.(1);
      const stepPrev = () => options.onStepPane?.(-1);
      for (const nextKey of [
        ['CONTROL', 'ALT', 'ARROWRIGHT'],
        ['ALT', 'CONTROL', 'ARROWRIGHT'],
        ['CONTROL', 'ALT', 'ARROWDOWN'],
        ['ALT', 'CONTROL', 'ARROWDOWN'],
        ['META', 'ALT', 'ARROWRIGHT'],
        ['ALT', 'META', 'ARROWRIGHT'],
        ['META', 'ALT', 'ARROWDOWN'],
        ['ALT', 'META', 'ARROWDOWN'],
      ] satisfies KbdKey[][]) {
        registerScopedShortcut(nextKey, options.isEnabled, stepNext);
      }
      for (const prevKey of [
        ['CONTROL', 'ALT', 'ARROWLEFT'],
        ['ALT', 'CONTROL', 'ARROWLEFT'],
        ['CONTROL', 'ALT', 'ARROWUP'],
        ['ALT', 'CONTROL', 'ARROWUP'],
        ['META', 'ALT', 'ARROWLEFT'],
        ['ALT', 'META', 'ARROWLEFT'],
        ['META', 'ALT', 'ARROWUP'],
        ['ALT', 'META', 'ARROWUP'],
      ] satisfies KbdKey[][]) {
        registerScopedShortcut(prevKey, options.isEnabled, stepPrev);
      }
    }
    return;
  }

  for (const mod of ['CONTROL', 'META'] as const) {
    registerScopedShortcut([mod, 'T'], options.isEnabled, options.onNewTab);
    registerScopedShortcut([mod, 'W'], options.isEnabled, options.onCloseTab);
    registerScopedShortcut([mod, 'SHIFT', 'T'], options.isEnabled, options.onReopenTab);
    registerScopedShortcut(
      [mod, 'TAB'],
      options.isEnabled,
      options.onStepTab ? () => options.onStepTab?.(1) : undefined,
    );
    registerScopedShortcut(
      [mod, 'SHIFT', 'TAB'],
      options.isEnabled,
      options.onStepTab ? () => options.onStepTab?.(-1) : undefined,
    );
    registerScopedShortcut(
      [mod, 'PAGEDOWN'],
      options.isEnabled,
      options.onStepTab ? () => options.onStepTab?.(1) : undefined,
    );
    registerScopedShortcut(
      [mod, 'SHIFT', 'PAGEDOWN'],
      options.isEnabled,
      options.onStepTab ? () => options.onStepTab?.(1) : undefined,
    );
    registerScopedShortcut(
      [mod, 'PAGEUP'],
      options.isEnabled,
      options.onStepTab ? () => options.onStepTab?.(-1) : undefined,
    );
    registerScopedShortcut(
      [mod, 'SHIFT', 'PAGEUP'],
      options.isEnabled,
      options.onStepTab ? () => options.onStepTab?.(-1) : undefined,
    );
    for (let slot = 1; slot <= MAX_TAB_HOTKEY_SLOT; slot++) {
      registerScopedShortcut(
        [mod, String(slot)],
        options.isEnabled,
        options.onSelectSlot ? () => options.onSelectSlot?.(slot) : undefined,
      );
    }
  }
}
