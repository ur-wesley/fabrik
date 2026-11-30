import { For, Show, type JSX } from 'solid-js';
import type { HotkeyActionId } from '../../../lib/hotkey-format';
import { displayHotkey, hotkeyCapGroups } from '../../../lib/hotkey-display';
import { cn } from '../../../lib/utils';
import { useHotkeyPrefs } from '../../../stores/hotkey-prefs';

export type KbdVariant = 'cap' | 'inline';

export interface KbdProps {
  /** Raw combo such as `Mod+Shift+P`, `g c`, `Shift+Enter` or `Esc`. Formatted per platform. */
  readonly combo?: string;
  /** Hotkey catalog id. Resolves the user's effective binding, overrides included. */
  readonly hotkey?: HotkeyActionId;
  /** `cap` renders one key-cap per key (standalone hints); `inline` renders one text `kbd` (menus, tooltips). */
  readonly variant?: KbdVariant;
  readonly class?: string;
  /** Inline only: replaces the formatted label, e.g. with highlighted search text. */
  readonly children?: JSX.Element;
}

const CAP_CLASS =
  'inline-flex h-5 min-w-5 items-center justify-center rounded-control border border-line bg-panel px-1 text-code text-muted';
const INLINE_CLASS = 'text-code text-muted';

/**
 * Keyboard shortcut hint. Every label is produced by `lib/hotkey-format.ts`, so the
 * platform modifier (Ctrl / Cmd) and the user's rebinding are applied everywhere.
 * Renders nothing when the binding is empty (unbound).
 */
export function Kbd(props: KbdProps): JSX.Element {
  const hotkeys = useHotkeyPrefs();
  const binding = (): string =>
    props.hotkey !== undefined ? hotkeys.bindingFor(props.hotkey) : (props.combo ?? '');

  return (
    <Show when={binding() !== ''}>
      <Show
        when={props.variant === 'inline'}
        fallback={
          <span class={cn('inline-flex items-center gap-0.5', props.class)}>
            <For each={hotkeyCapGroups(binding())}>
              {(group, index) => (
                <>
                  <Show when={index() > 0}>
                    <span class="text-meta text-muted">then</span>
                  </Show>
                  <For each={group}>{(cap) => <kbd class={CAP_CLASS}>{cap}</kbd>}</For>
                </>
              )}
            </For>
          </span>
        }
      >
        <kbd class={cn(INLINE_CLASS, props.class)}>
          {props.children ?? displayHotkey(binding())}
        </kbd>
      </Show>
    </Show>
  );
}
