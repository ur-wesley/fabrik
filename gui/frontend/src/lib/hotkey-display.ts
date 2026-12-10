import { formatHotkeyLabel, isMacPlatform, parseHotkey } from './hotkey-format';

/** Platform label for the app's primary modifier: `Cmd` on macOS, `Ctrl` elsewhere. */
export function hotkeyModifierLabel(opts?: { readonly mac?: boolean }): string {
  return (opts?.mac ?? isMacPlatform()) ? 'Cmd' : 'Ctrl';
}

/**
 * Formats a display string that may contain `Mod` tokens (e.g. `Mod+Shift+T / Mod+1…8`)
 * by swapping `Mod` for the platform modifier label. Non-combo text passes through.
 */
export function formatHotkeyText(text: string, opts?: { readonly mac?: boolean }): string {
  const mod = hotkeyModifierLabel(opts);
  return text.replace(/\bMod\b/gu, mod);
}

/** Human label for a binding, or the raw text when it is not a parseable combo (e.g. `Esc`, `Del`). */
export function displayHotkey(binding: string, opts?: { readonly mac?: boolean }): string {
  const trimmed = binding.trim();
  if (trimmed === '') {
    return '';
  }
  if (parseHotkey(trimmed) === null) {
    return trimmed;
  }
  return formatHotkeyLabel(trimmed, opts);
}

const CAP_MODIFIER_GLYPHS: Readonly<Record<string, string>> = {
  Cmd: '⌘',
  Ctrl: '⌃',
  Alt: '⌥',
  Shift: '⇧',
};

/**
 * Key-cap tokens for a binding, one inner array per key group. A chord is one group
 * (`Mod+Shift+P` -> `[Ctrl, Shift, P]`); a sequence is two groups (`g c` -> `[g], [c]`).
 * On macOS modifiers become glyphs; arrows always become glyphs. Standalone navigation
 * keys (`ArrowUp`, `Up`, `Enter`, …) are not valid chords but still resolve to their
 * glyph so hints show a key symbol instead of the raw key name. Other unparseable text
 * is returned as a single raw cap.
 */
export function hotkeyCapGroups(
  binding: string,
  opts?: { readonly mac?: boolean },
): readonly (readonly string[])[] {
  const trimmed = binding.trim();
  if (trimmed === '') {
    return [];
  }
  const parsed = parseHotkey(trimmed);
  if (parsed === null) {
    return [[STANDALONE_CAP_TOKENS[trimmed.toLowerCase()] ?? trimmed]];
  }
  if (parsed.kind === 'sequence') {
    return [[parsed.first], [parsed.second]];
  }
  const mac = opts?.mac ?? isMacPlatform();
  const labels = formatHotkeyLabel(trimmed, { mac }).split('+');
  return [
    labels.map((token) => {
      if (mac && CAP_MODIFIER_GLYPHS[token] !== undefined) {
        return CAP_MODIFIER_GLYPHS[token];
      }
      return ARROW_CAP_GLYPHS[token] ?? token;
    }),
  ];
}

const ARROW_CAP_GLYPHS: Readonly<Record<string, string>> = {
  Left: '←',
  Right: '→',
  Up: '↑',
  Down: '↓',
};

/**
 * Glyphs for unmodified keys `parseHotkey` rejects on purpose (global hotkey recording
 * must not steal arrows, Enter, Backspace or Tab), plus their short and glyph aliases.
 */
const STANDALONE_CAP_TOKENS: Readonly<Record<string, string>> = {
  arrowup: '↑',
  up: '↑',
  '↑': '↑',
  arrowdown: '↓',
  down: '↓',
  '↓': '↓',
  arrowleft: '←',
  left: '←',
  '←': '←',
  arrowright: '→',
  right: '→',
  '→': '→',
  enter: '↵',
  return: '↵',
  '↵': '↵',
  backspace: 'Backspace',
  tab: 'Tab',
};
