export {
  BUILTIN_HOTKEYS,
  DEFAULT_HOTKEYS,
  HOTKEY_DEFINITIONS,
  HOTKEY_DEFINITION_MAP,
  HOTKEY_GROUPS,
  NAV_ACTION_FOR_SCREEN,
  SCREEN_FOR_NAV_ACTION,
  isHotkeyActionId,
  scopesOverlap,
  type BuiltinHotkeyCategory,
  type BuiltinHotkeyEntry,
  type HotkeyActionId,
  type HotkeyDefinition,
  type HotkeyGroup,
  type HotkeyScope,
} from './hotkey-catalog';

export interface ParsedChord {
  readonly kind: 'chord';
  readonly mod: boolean;
  readonly ctrl: boolean;
  readonly meta: boolean;
  readonly alt: boolean;
  readonly shift: boolean;
  readonly key: string;
}

export interface ParsedSequence {
  readonly kind: 'sequence';
  readonly first: string;
  readonly second: string;
}

export type ParsedHotkey = ParsedChord | ParsedSequence;

const PURE_MODIFIER_KEYS = new Set([
  'control',
  'ctrl',
  'shift',
  'alt',
  'option',
  'meta',
  'cmd',
  'command',
  'os',
  'altgraph',
  'capslock',
  'numlock',
  'scrolllock',
  'dead',
  'unidentified',
]);

const SPECIAL_KEY_ALIASES: Readonly<Record<string, string>> = {
  arrowleft: 'ArrowLeft',
  left: 'ArrowLeft',
  arrowright: 'ArrowRight',
  right: 'ArrowRight',
  arrowup: 'ArrowUp',
  up: 'ArrowUp',
  arrowdown: 'ArrowDown',
  down: 'ArrowDown',
  enter: 'Enter',
  return: 'Enter',
  space: 'Space',
  ' ': 'Space',
  spacebar: 'Space',
  tab: 'Tab',
  home: 'Home',
  end: 'End',
  pageup: 'PageUp',
  pgup: 'PageUp',
  pagedown: 'PageDown',
  pgdn: 'PageDown',
  backquote: '`',
  '`': '`',
  '~': '`',
};

const PUNCTUATION_KEYS = new Set(['`', '.', '/', ',', ';', "'", '[', ']', '\\', '-', '=']);

const UNMODIFIED_ALLOWED_KEYS = new Set([
  ...PUNCTUATION_KEYS,
  'F1',
  'F2',
  'F3',
  'F4',
  'F5',
  'F6',
  'F7',
  'F8',
  'F9',
  'F10',
  'F11',
  'F12',
]);

function canonicalMainKey(raw: string): string | null {
  const trimmed = raw.trim();
  if (trimmed === '') {
    return null;
  }
  const lower = trimmed.toLowerCase();
  if (PURE_MODIFIER_KEYS.has(lower) || lower === 'escape' || lower === 'esc') {
    return null;
  }
  if (/^[a-z]$/u.test(lower)) {
    return lower.toUpperCase();
  }
  if (/^[0-9]$/u.test(lower)) {
    return lower;
  }
  if (/^f([1-9]|1[0-2])$/u.test(lower)) {
    return lower.toUpperCase();
  }
  const alias = SPECIAL_KEY_ALIASES[lower];
  if (alias !== undefined) {
    return alias;
  }
  if (PUNCTUATION_KEYS.has(trimmed)) {
    return trimmed;
  }
  return null;
}

export function parseHotkey(binding: string): ParsedHotkey | null {
  const trimmed = binding.trim();
  if (trimmed === '') {
    return null;
  }

  const seqMatch = /^([a-z0-9])\s+(?:then\s+)?([a-z0-9])$/iu.exec(trimmed);
  if (seqMatch !== null) {
    const first = seqMatch[1];
    const second = seqMatch[2];
    if (first !== undefined && second !== undefined) {
      return {
        kind: 'sequence',
        first: first.toLowerCase(),
        second: second.toLowerCase(),
      };
    }
  }

  const parts = trimmed
    .split('+')
    .map((p) => p.trim())
    .filter((p) => p.length > 0);
  if (parts.length === 0) {
    return null;
  }

  let mod = false;
  let ctrl = false;
  let meta = false;
  let alt = false;
  let shift = false;
  let mainKey: string | null = null;

  for (let i = 0; i < parts.length; i += 1) {
    const part = parts[i];
    if (part === undefined) {
      continue;
    }
    const lower = part.toLowerCase();
    const isLast = i === parts.length - 1;

    if (!isLast) {
      if (lower === 'mod') {
        mod = true;
      } else if (lower === 'ctrl' || lower === 'control') {
        ctrl = true;
      } else if (lower === 'meta' || lower === 'cmd' || lower === 'command') {
        meta = true;
      } else if (lower === 'alt' || lower === 'option') {
        alt = true;
      } else if (lower === 'shift') {
        shift = true;
      } else {
        return null;
      }
      continue;
    }

    mainKey = canonicalMainKey(part);
    if (mainKey === null) {
      return null;
    }
  }

  if (mainKey === null) {
    return null;
  }

  const hasAnyModifier = mod || ctrl || meta || alt || shift;
  if (!hasAnyModifier && !UNMODIFIED_ALLOWED_KEYS.has(mainKey)) {
    return null;
  }

  return {
    kind: 'chord',
    mod,
    ctrl,
    meta,
    alt,
    shift,
    key: mainKey,
  };
}

export function serializeHotkey(parsed: ParsedHotkey): string {
  if (parsed.kind === 'sequence') {
    return `${parsed.first.toLowerCase()} ${parsed.second.toLowerCase()}`;
  }
  const tokens: string[] = [];
  if (parsed.mod) {
    tokens.push('Mod');
  }
  if (parsed.ctrl) {
    tokens.push('Ctrl');
  }
  if (parsed.meta) {
    tokens.push('Meta');
  }
  if (parsed.alt) {
    tokens.push('Alt');
  }
  if (parsed.shift) {
    tokens.push('Shift');
  }
  tokens.push(parsed.key);
  return tokens.join('+');
}

export function normalizeHotkey(binding: string): string | null {
  const trimmed = binding.trim();
  if (trimmed === '') {
    return '';
  }
  const parsed = parseHotkey(trimmed);
  if (parsed === null) {
    return null;
  }
  return serializeHotkey(parsed);
}

export function isMacPlatform(): boolean {
  if (typeof navigator === 'undefined') {
    return false;
  }
  return /Mac|iPhone|iPad|iPod/iu.test(navigator.platform ?? '');
}

const DISPLAY_KEY_LABELS: Readonly<Record<string, string>> = {
  ArrowLeft: 'Left',
  ArrowRight: 'Right',
  ArrowUp: 'Up',
  ArrowDown: 'Down',
};

export function formatHotkeyLabel(
  binding: string,
  opts?: {
    readonly compact?: boolean;
    readonly emptyAsBlank?: boolean;
    readonly mac?: boolean;
  },
): string {
  const parsed = parseHotkey(binding);
  if (parsed === null) {
    return opts?.emptyAsBlank === true ? '' : 'Unbound';
  }
  if (parsed.kind === 'sequence') {
    return opts?.compact === true
      ? `${parsed.first} ${parsed.second}`
      : `${parsed.first} then ${parsed.second}`;
  }
  const mac = opts?.mac ?? isMacPlatform();
  const tokens: string[] = [];
  if (parsed.mod) {
    tokens.push(mac ? 'Cmd' : 'Ctrl');
  }
  if (parsed.ctrl) {
    tokens.push('Ctrl');
  }
  if (parsed.meta) {
    tokens.push('Cmd');
  }
  if (parsed.alt) {
    tokens.push('Alt');
  }
  if (parsed.shift) {
    tokens.push('Shift');
  }
  tokens.push(DISPLAY_KEY_LABELS[parsed.key] ?? parsed.key);
  return tokens.join('+');
}

export type CapturedHotkeyResult =
  | { readonly kind: 'ignore' }
  | { readonly kind: 'cancel' }
  | { readonly kind: 'clear' }
  | { readonly kind: 'sequence-start'; readonly key: string }
  | { readonly kind: 'chord'; readonly binding: string };

function resolveEventMainKey(event: KeyboardEvent): string | null {
  if (event.code === 'Backquote') {
    return '`';
  }
  const hasModifier = event.ctrlKey || event.metaKey || event.altKey;
  if (hasModifier) {
    const keyMatch = /^Key([A-Z])$/u.exec(event.code);
    if (keyMatch !== null && keyMatch[1] !== undefined) {
      return keyMatch[1];
    }
    const digitMatch = /^Digit([0-9])$/u.exec(event.code);
    if (digitMatch !== null && digitMatch[1] !== undefined) {
      return digitMatch[1];
    }
  }
  return canonicalMainKey(event.key);
}

export function captureHotkeyFromEvent(
  event: KeyboardEvent,
  opts?: { readonly mac?: boolean },
): CapturedHotkeyResult {
  const rawLower = event.key.toLowerCase();
  const anyMod = event.ctrlKey || event.metaKey || event.altKey || event.shiftKey;

  if (!anyMod && (rawLower === 'escape' || rawLower === 'esc')) {
    return { kind: 'cancel' };
  }
  if (!anyMod && (rawLower === 'backspace' || rawLower === 'delete')) {
    return { kind: 'clear' };
  }
  if (event.code !== 'Backquote' && PURE_MODIFIER_KEYS.has(rawLower)) {
    return { kind: 'ignore' };
  }

  const mainKey = resolveEventMainKey(event);
  if (mainKey === null) {
    return { kind: 'ignore' };
  }

  if (!anyMod) {
    if (/^[A-Z]$/u.test(mainKey)) {
      return { kind: 'sequence-start', key: mainKey.toLowerCase() };
    }
    if (!UNMODIFIED_ALLOWED_KEYS.has(mainKey)) {
      return { kind: 'ignore' };
    }
    return { kind: 'chord', binding: mainKey };
  }

  const mac = opts?.mac ?? isMacPlatform();
  let mod = false;
  let ctrl = false;
  let meta = false;

  if (mac) {
    if (event.metaKey && !event.ctrlKey && !event.altKey) {
      mod = true;
    } else {
      ctrl = event.ctrlKey;
      meta = event.metaKey;
    }
  } else if (event.ctrlKey && !event.metaKey && !event.altKey) {
    mod = true;
  } else {
    ctrl = event.ctrlKey;
    meta = event.metaKey;
  }

  const candidate: ParsedChord = {
    kind: 'chord',
    mod,
    ctrl,
    meta,
    alt: event.altKey,
    shift: event.shiftKey,
    key: mainKey,
  };
  const serialized = serializeHotkey(candidate);
  const validated = parseHotkey(serialized);
  if (validated === null) {
    return { kind: 'ignore' };
  }
  return { kind: 'chord', binding: serializeHotkey(validated) };
}

export function matchesHotkeyEvent(event: KeyboardEvent, binding: string): boolean {
  const parsed = parseHotkey(binding);
  if (parsed === null || parsed.kind !== 'chord') {
    return false;
  }

  if (parsed.mod) {
    if (!event.ctrlKey && !event.metaKey) {
      return false;
    }
  } else {
    if (event.ctrlKey !== parsed.ctrl) {
      return false;
    }
    if (event.metaKey !== parsed.meta) {
      return false;
    }
  }

  if (event.altKey !== parsed.alt || event.shiftKey !== parsed.shift) {
    return false;
  }

  if (parsed.key === '`') {
    return event.code === 'Backquote' || event.key === '`' || (parsed.shift && event.key === '~');
  }

  const eventKey = resolveEventMainKey(event);
  return eventKey === parsed.key;
}

function primaryModStates(chord: ParsedChord): {
  readonly none: boolean;
  readonly ctrlOnly: boolean;
  readonly metaOnly: boolean;
  readonly ctrlAndMeta: boolean;
} {
  return {
    none: !chord.mod && !chord.ctrl && !chord.meta,
    ctrlOnly: chord.mod || (chord.ctrl && !chord.meta),
    metaOnly: chord.mod || (chord.meta && !chord.ctrl),
    ctrlAndMeta: chord.mod || (chord.ctrl && chord.meta),
  };
}

export function hotkeysOverlap(a: string, b: string): boolean {
  const pa = parseHotkey(a);
  const pb = parseHotkey(b);
  if (pa === null || pb === null || pa.kind !== pb.kind) {
    return false;
  }
  if (pa.kind === 'sequence' && pb.kind === 'sequence') {
    return pa.first === pb.first && pa.second === pb.second;
  }
  if (pa.kind !== 'chord' || pb.kind !== 'chord') {
    return false;
  }
  if (pa.key !== pb.key || pa.alt !== pb.alt || pa.shift !== pb.shift) {
    return false;
  }
  const ma = primaryModStates(pa);
  const mb = primaryModStates(pb);
  return (
    (ma.none && mb.none) ||
    (ma.ctrlOnly && mb.ctrlOnly) ||
    (ma.metaOnly && mb.metaOnly) ||
    (ma.ctrlAndMeta && mb.ctrlAndMeta)
  );
}

export function formatHeldKeysPreview(
  heldKeys: readonly string[],
  opts?: { readonly mac?: boolean },
): string {
  const mac = opts?.mac ?? isMacPlatform();
  const held = new Set(heldKeys.map((k) => k.toUpperCase()));
  const mods: string[] = [];
  const hasCtrl = held.has('CONTROL') || held.has('CTRL');
  const hasMeta = held.has('META') || held.has('CMD') || held.has('COMMAND');
  const hasAlt = held.has('ALT') || held.has('OPTION');
  const hasShift = held.has('SHIFT');
  if (mac && hasMeta) mods.push('Cmd');
  if (hasCtrl) mods.push('Ctrl');
  if (!mac && hasMeta) mods.push('Cmd');
  if (hasAlt) mods.push('Alt');
  if (hasShift) mods.push('Shift');

  let mainKey = '';
  for (const raw of heldKeys) {
    const lower = raw.toLowerCase();
    if (lower === 'backspace' || lower === 'delete') continue;
    const canonical = canonicalMainKey(raw);
    if (canonical !== null) {
      mainKey = DISPLAY_KEY_LABELS[canonical] ?? canonical;
    }
  }
  if (mods.length > 0) {
    return mainKey !== '' ? `${mods.join('+')}+${mainKey}` : `${mods.join('+')}+…`;
  }
  return mainKey;
}
