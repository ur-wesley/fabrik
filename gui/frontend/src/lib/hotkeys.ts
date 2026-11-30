import { createEffect, createSignal, onCleanup } from 'solid-js';
import { createShortcut, useKeyDownEvent, type KbdKey } from '@solid-primitives/keyboard';
import { useHotkeyPrefs } from '../stores/hotkey-prefs';
import {
  matchesHotkeyEvent,
  parseHotkey,
  type HotkeyActionId,
  type ParsedChord,
} from './hotkey-format';
import { isEditable } from './shortcuts';

/** How long (ms) a pending 2-key sequence waits for its second key. */
export const HOTKEY_SEQUENCE_TIMEOUT_MS = 800;

const [hotkeyRecording, setHotkeyRecordingSignal] = createSignal(false);
const consumedEvents = new WeakSet<KeyboardEvent>();

export function isHotkeyRecording(): boolean {
  return hotkeyRecording();
}

export function setHotkeyRecording(active: boolean): void {
  setHotkeyRecordingSignal(active);
}

export function markHotkeyEventConsumed(event: KeyboardEvent | null): void {
  if (event !== null) {
    consumedEvents.add(event);
  }
}

export function isHotkeyEventConsumed(event: KeyboardEvent | null): boolean {
  return event !== null && consumedEvents.has(event);
}

function buildModifierVariants(chord: ParsedChord): readonly (readonly KbdKey[])[] {
  const modVariants: readonly KbdKey[][] = chord.mod
    ? [['CONTROL'], ['META']]
    : [[...(chord.meta ? (['META'] as const) : []), ...(chord.ctrl ? (['CONTROL'] as const) : [])]];

  const tailModifiers: KbdKey[] = [];
  if (chord.alt) {
    tailModifiers.push('ALT');
  }
  if (chord.shift) {
    tailModifiers.push('SHIFT');
  }

  const mainKeys: KbdKey[] = [chord.key.toUpperCase()];
  if (chord.key === '`' && chord.shift) {
    mainKeys.push('~');
  }

  const out: KbdKey[][] = [];
  const seen = new Set<string>();
  const pushUnique = (list: KbdKey[]): void => {
    const sig = list.join('+');
    if (!seen.has(sig)) {
      seen.add(sig);
      out.push(list);
    }
  };

  for (const baseMods of modVariants) {
    const combinedMods = [...baseMods, ...tailModifiers];
    for (const key of mainKeys) {
      pushUnique([...combinedMods, key]);
      if (combinedMods.length === 2) {
        const [firstMod, secondMod] = combinedMods;
        if (firstMod !== undefined && secondMod !== undefined) {
          pushUnique([secondMod, firstMod, key]);
        }
      }
    }
  }

  return out;
}

export function chordToKbdKeyLists(chord: ParsedChord): readonly (readonly KbdKey[])[] {
  return buildModifierVariants(chord);
}

export interface CreateAppHotkeyOptions {
  readonly preventDefault?: boolean;
  readonly stopPropagation?: boolean;
  readonly allowInEditable?: boolean;
  readonly isEnabled?: (event: KeyboardEvent | null) => boolean;
}

/**
 * Registers a reactive global/scoped hotkey powered by `@solid-primitives/keyboard`
 * and backed by the user's `useHotkeyPrefs()` overrides.
 */
export function createAppHotkey(
  actionId: HotkeyActionId,
  handler: (event: KeyboardEvent | null) => void,
  options?: CreateAppHotkeyOptions,
): void {
  const hotkeyStore = useHotkeyPrefs();
  const keyDownEvent = useKeyDownEvent();

  createEffect(() => {
    const binding = hotkeyStore.bindingFor(actionId);
    const parsed = parseHotkey(binding);
    if (parsed === null) {
      return;
    }

    const handledEvents = new WeakSet<KeyboardEvent>();
    const hasModifier =
      parsed.kind === 'chord' &&
      (parsed.mod || parsed.ctrl || parsed.meta || parsed.alt || parsed.shift);
    const allowInEditable = options?.allowInEditable ?? hasModifier;

    const canFire = (e: KeyboardEvent | null): boolean => {
      if (isHotkeyRecording() || isHotkeyEventConsumed(e)) {
        return false;
      }
      if (e !== null && handledEvents.has(e)) {
        return false;
      }
      if (!allowInEditable && e !== null && isEditable(e.target)) {
        return false;
      }
      if (options?.isEnabled !== undefined && !options.isEnabled(e)) {
        return false;
      }
      return true;
    };

    const fire = (e: KeyboardEvent | null): void => {
      if (!canFire(e)) {
        return;
      }
      if (e !== null) {
        handledEvents.add(e);
        if (options?.preventDefault !== false) {
          e.preventDefault();
        }
        if (options?.stopPropagation === true) {
          e.stopPropagation();
        }
      }
      handler(e);
    };

    if (parsed.kind === 'chord') {
      for (const keys of chordToKbdKeyLists(parsed)) {
        createShortcut([...keys], fire, { preventDefault: false });
      }
      if (parsed.key === '`' || (parsed.shift && /^[0-9]$/u.test(parsed.key))) {
        createEffect(() => {
          const e = keyDownEvent();
          if (e === null || e.repeat) {
            return;
          }
          if (matchesHotkeyEvent(e, binding)) {
            fire(e);
          }
        });
      }
      return;
    }

    let pending = false;
    let timer: number | undefined;

    const clear = (): void => {
      pending = false;
      if (timer !== undefined) {
        window.clearTimeout(timer);
        timer = undefined;
      }
    };

    const arm = (): void => {
      pending = true;
      if (timer !== undefined) {
        window.clearTimeout(timer);
      }
      timer = window.setTimeout(clear, HOTKEY_SEQUENCE_TIMEOUT_MS);
    };

    createEffect(() => {
      const e = keyDownEvent();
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
      if (!allowInEditable && isEditable(e.target)) {
        clear();
        return;
      }
      if (options?.isEnabled !== undefined && !options.isEnabled(e)) {
        clear();
        return;
      }
      const k = e.key.toLowerCase();
      if (!pending) {
        if (k === parsed.first) {
          arm();
        }
        return;
      }
      if (k === parsed.second) {
        clear();
        fire(e);
        return;
      }
      if (k === parsed.first) {
        arm();
        return;
      }
      clear();
    });

    onCleanup(clear);
  });
}
