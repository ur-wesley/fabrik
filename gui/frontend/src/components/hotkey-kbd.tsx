import type { JSX } from 'solid-js';
import type { HotkeyActionId } from '../lib/hotkey-format';
import { useHotkeyPrefs } from '../stores/hotkey-prefs';
import { Kbd, type KbdVariant } from './ui/kbd';

export interface HotkeyKbdProps {
  /** Hotkey catalog id. Resolves the user's effective binding, overrides included. */
  readonly hotkey: HotkeyActionId;
  /** `cap` renders one key-cap per key (standalone hints); `inline` renders one text `kbd` (menus, tooltips). */
  readonly variant?: KbdVariant;
  readonly class?: string;
  /** Inline only: replaces the formatted label, e.g. with highlighted search text. */
  readonly children?: JSX.Element;
}

/**
 * App-level keyboard hint for a rebindable catalog hotkey. Resolves the user's effective binding
 * through `stores/hotkey-prefs` and delegates formatting and markup to the domain-agnostic `Kbd`.
 */
export function HotkeyKbd(props: HotkeyKbdProps): JSX.Element {
  const hotkeys = useHotkeyPrefs();
  return (
    <Kbd
      combo={hotkeys.bindingFor(props.hotkey)}
      variant={props.variant}
      class={props.class}
      children={props.children}
    />
  );
}
