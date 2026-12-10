import { For, Show, type JSX } from 'solid-js';
import { displayHotkey, hotkeyCapGroups } from '../../../lib/hotkey-display';
import { cn } from '../../../lib/utils';

export type KbdVariant = 'cap' | 'inline';

export interface KbdProps {
  /** Raw combo such as `Mod+Shift+P`, `g c`, `Shift+Enter` or `Esc`. Formatted per platform. */
  readonly combo?: string;
  /** `cap` renders one key-cap per key (standalone hints); `inline` renders one text `kbd` (menus, tooltips). */
  readonly variant?: KbdVariant;
  readonly class?: string;
  /** Inline only: replaces the formatted label, e.g. with highlighted search text. */
  readonly children?: JSX.Element;
}

const CAP_CLASS =
  'inline-flex h-5 min-w-5 items-center justify-center rounded-control border border-line bg-panel px-1 text-code text-muted';
const INLINE_CLASS = 'text-code text-muted';

interface CapIcon {
  readonly iconClass: string;
  readonly label: string;
}

/**
 * Navigation and action keys get an MDI icon instead of their name, keyed by every spelling
 * that reaches a cap or an inline token: canonical names (`ArrowLeft`), short labels from
 * `formatHotkeyLabel` (`Left`), and the glyphs `hotkeyCapGroups`/`displayHotkey` emit (`←`, `↵`).
 */
const CAP_ICONS: Readonly<Record<string, CapIcon>> = {
  arrowup: { iconClass: 'i-mdi-arrow-up', label: 'Up' },
  up: { iconClass: 'i-mdi-arrow-up', label: 'Up' },
  '↑': { iconClass: 'i-mdi-arrow-up', label: 'Up' },
  arrowdown: { iconClass: 'i-mdi-arrow-down', label: 'Down' },
  down: { iconClass: 'i-mdi-arrow-down', label: 'Down' },
  '↓': { iconClass: 'i-mdi-arrow-down', label: 'Down' },
  arrowleft: { iconClass: 'i-mdi-arrow-left', label: 'Left' },
  left: { iconClass: 'i-mdi-arrow-left', label: 'Left' },
  '←': { iconClass: 'i-mdi-arrow-left', label: 'Left' },
  arrowright: { iconClass: 'i-mdi-arrow-right', label: 'Right' },
  right: { iconClass: 'i-mdi-arrow-right', label: 'Right' },
  '→': { iconClass: 'i-mdi-arrow-right', label: 'Right' },
  enter: { iconClass: 'i-mdi-keyboard-return', label: 'Enter' },
  return: { iconClass: 'i-mdi-keyboard-return', label: 'Enter' },
  '↵': { iconClass: 'i-mdi-keyboard-return', label: 'Enter' },
  backspace: { iconClass: 'i-mdi-keyboard-backspace', label: 'Backspace' },
  tab: { iconClass: 'i-mdi-keyboard-tab', label: 'Tab' },
};

function capIcon(token: string): CapIcon | undefined {
  return CAP_ICONS[token.toLowerCase()];
}

/** One key cap: an MDI icon for navigation/action keys, the plain token otherwise. */
function KbdCap(props: { readonly cap: string }): JSX.Element {
  const icon = (): CapIcon | undefined => capIcon(props.cap);

  return (
    <Show when={icon()} fallback={<kbd class={CAP_CLASS}>{props.cap}</kbd>}>
      {(resolved) => (
        <kbd class={CAP_CLASS} aria-label={resolved().label}>
          <span class={cn(resolved().iconClass, 'size-3.5 shrink-0')} aria-hidden="true" />
        </kbd>
      )}
    </Show>
  );
}

/**
 * One inline label. Combos containing an icon token (`Alt+Left`, `Shift+Enter`, `ArrowUp`)
 * render text tokens joined by `+` with icons in place of the key names; everything else
 * renders the formatted label as plain text.
 */
function KbdInline(props: {
  readonly binding: () => string;
  readonly class?: string;
  readonly children?: JSX.Element;
}): JSX.Element {
  const label = (): string => displayHotkey(props.binding());
  const tokens = (): string[] => label().split('+');
  const hasIcon = (): boolean => tokens().some((token) => capIcon(token) !== undefined);
  const spoken = (): string =>
    tokens()
      .map((token) => capIcon(token)?.label ?? token)
      .join('+');

  return (
    <Show
      when={props.children === undefined && hasIcon()}
      fallback={<kbd class={cn(INLINE_CLASS, props.class)}>{props.children ?? label()}</kbd>}
    >
      <kbd
        class={cn(INLINE_CLASS, props.class, 'inline-flex items-center gap-0.5')}
        aria-label={spoken()}
      >
        <For each={tokens()}>
          {(token, index) => (
            <>
              <Show when={index() > 0}>
                <span aria-hidden="true">+</span>
              </Show>
              <Show when={capIcon(token)} fallback={<span aria-hidden="true">{token}</span>}>
                {(resolved) => (
                  <span class={cn(resolved().iconClass, 'size-3 shrink-0')} aria-hidden="true" />
                )}
              </Show>
            </>
          )}
        </For>
      </kbd>
    </Show>
  );
}

/**
 * Keyboard shortcut hint for a raw combo. Every label is produced by `lib/hotkey-format.ts`, so
 * the platform modifier (Ctrl / Cmd) is applied everywhere. Catalog hotkeys (rebindable actions)
 * are resolved by the app-level `HotkeyKbd` wrapper, which feeds this component a combo.
 * Renders nothing when the combo is empty.
 */
export function Kbd(props: KbdProps): JSX.Element {
  const binding = (): string => props.combo ?? '';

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
                  <For each={group}>{(cap) => <KbdCap cap={cap} />}</For>
                </>
              )}
            </For>
          </span>
        }
      >
        <KbdInline binding={binding} class={props.class}>
          {props.children}
        </KbdInline>
      </Show>
    </Show>
  );
}
