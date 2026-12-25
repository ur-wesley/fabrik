import { createEffect, onCleanup } from 'solid-js';
import { createShortcut, useKeyDownEvent } from '@solid-primitives/keyboard';
import { isChatAvailable } from './embed';
import { ideasMapActive } from '../stores/ideas-focus';
import { useHotkeyPrefs } from '../stores/hotkey-prefs';
import type { Screen } from '../types/workspace';
import { NAV_ACTION_FOR_SCREEN, parseHotkey } from './hotkey-format';
import {
  chordToKbdKeyLists,
  isHotkeyEventConsumed,
  isHotkeyRecording,
  markHotkeyEventConsumed,
} from './hotkeys';
import { isEditable } from './shortcuts';

/** How long (ms) the pending sequence prefix waits for its second key. */
export const NAVIGATION_TIMEOUT_MS = 800;

export const NAV_KEY_FOR_SCREEN: Record<Screen, string> = {
  overview: 'o',
  graph: 'c',
  flows: 'f',
  next: 'n',
  tasks: 't',
  team: 'e',
  chats: 'h',
  improve: 'i',
  ideas: 'd',
  memory: 'm',
  lookup: 'l',
  settings: 's',
};

const ALL_SCREENS: readonly Screen[] = [
  'overview',
  'graph',
  'flows',
  'next',
  'tasks',
  'team',
  'chats',
  'improve',
  'ideas',
  'memory',
  'lookup',
  'settings',
];

function availableScreens(): readonly Screen[] {
  return isChatAvailable() ? ALL_SCREENS : ALL_SCREENS.filter((screen) => screen !== 'chats');
}

export function navigationHint(screen: Screen): string {
  return useHotkeyPrefs().format(NAV_ACTION_FOR_SCREEN[screen], { emptyAsBlank: true });
}

/**
 * While the Ideas map owns the keyboard, `/` (Quick focus search) must not fire.
 * The listener is installed at module load so it runs before the shared
 * `useKeyDownEvent` listener and can mark the event consumed. Modifier chords
 * are left alone; Shift is not one, because `/` is Shift+7 on German keyboards.
 */
function markMapSlashConsumed(event: KeyboardEvent): void {
  if (!ideasMapActive()) {
    return;
  }
  if (event.key !== '/' || event.ctrlKey || event.metaKey || event.altKey) {
    return;
  }
  if (isEditable(event.target)) {
    return;
  }
  markHotkeyEventConsumed(event);
}

if (typeof window !== 'undefined') {
  window.addEventListener('keydown', markMapSlashConsumed, true);
}

/**
 * Gmail-style `g then key` go-to-screen hotkeys, plus custom chord bindings
 * configured in `useHotkeyPrefs()`. Pending sequence prefix expires after
 * NAVIGATION_TIMEOUT_MS; Esc cancels it. Ignored while typing, recording
 * hotkeys, with modifiers held, on key repeat, or while blocked/modal.
 */
export function createNavigationHotkeys(
  onNavigate: (screen: Screen) => void,
  isBlocked: () => boolean,
): void {
  const hotkeyStore = useHotkeyPrefs();
  const event = useKeyDownEvent();
  let pendingFirst: string | null = null;
  let timer: number | undefined;

  const clear = (): void => {
    pendingFirst = null;
    if (timer !== undefined) {
      window.clearTimeout(timer);
      timer = undefined;
    }
  };

  const arm = (firstKey: string): void => {
    pendingFirst = firstKey;
    if (timer !== undefined) {
      window.clearTimeout(timer);
    }
    timer = window.setTimeout(clear, NAVIGATION_TIMEOUT_MS);
  };

  createEffect(() => {
    const e = event();
    if (e === null || e.repeat) {
      return;
    }
    if (isHotkeyRecording() || isHotkeyEventConsumed(e)) {
      clear();
      return;
    }
    if (e.key === 'Escape') {
      clear();
      return;
    }
    if (e.ctrlKey || e.metaKey || e.altKey) {
      clear();
      return;
    }
    if (isBlocked() || ideasMapActive() || document.querySelector('[role="dialog"]') !== null) {
      clear();
      return;
    }
    if (isEditable(e.target)) {
      clear();
      return;
    }

    const sequencesByPrefix = new Map<string, Map<string, Screen>>();
    for (const screen of availableScreens()) {
      const parsed = parseHotkey(hotkeyStore.bindingFor(NAV_ACTION_FOR_SCREEN[screen]));
      if (parsed === null || parsed.kind !== 'sequence') {
        continue;
      }
      let inner = sequencesByPrefix.get(parsed.first);
      if (inner === undefined) {
        inner = new Map<string, Screen>();
        sequencesByPrefix.set(parsed.first, inner);
      }
      if (!inner.has(parsed.second)) {
        inner.set(parsed.second, screen);
      }
    }

    const k = e.key.toLowerCase();
    if (pendingFirst === null) {
      if (sequencesByPrefix.has(k)) {
        arm(k);
      }
      return;
    }

    const target = sequencesByPrefix.get(pendingFirst)?.get(k);
    if (target !== undefined) {
      e.preventDefault();
      clear();
      onNavigate(target);
      return;
    }
    if (sequencesByPrefix.has(k)) {
      arm(k);
      return;
    }
    clear();
  });

  for (const screen of availableScreens()) {
    createEffect(() => {
      const parsed = parseHotkey(hotkeyStore.bindingFor(NAV_ACTION_FOR_SCREEN[screen]));
      if (parsed === null || parsed.kind !== 'chord') {
        return;
      }
      const handled = new WeakSet<KeyboardEvent>();
      for (const keys of chordToKbdKeyLists(parsed)) {
        createShortcut(
          [...keys],
          (e) => {
            if (isHotkeyRecording() || isHotkeyEventConsumed(e)) {
              return;
            }
            if (e !== null && handled.has(e)) {
              return;
            }
            if (isBlocked() || document.querySelector('[role="dialog"]') !== null) {
              return;
            }
            if (e !== null) {
              handled.add(e);
              e.preventDefault();
            }
            onNavigate(screen);
          },
          { preventDefault: false },
        );
      }
    });
  }

  onCleanup(clear);
}
