/**
 * Shared search-input geometry: icon `absolute left-2.5 top-1/2
 * -translate-y-1/2 size-3.5 pointer-events-none
 * text-field-ph` over an Input `pl-9 pr-2 h-6 text-body`.
 *
 * Search inputs in active views (Tasks, Chats, Memory, Lookup, Settings) carry
 * `data-search-input`; Mod+F and `/` focus and select the visible
 * screen search input.
 *
 * Keyboard map — egui parity (`gui/src/app.rs` `handle_keyboard_ctx`).
 *
 * Global workspace chords (Mod = Ctrl on Windows, Cmd on macOS):
 * - Mod+P ............ toggle project picker
 * - Mod+Tab / Shift .... step tabs next / previous
 * - Mod+PgDn / PgUp .... step tabs next / previous (alt pair)
 * - Mod+W ............ close current tab
 * - Mod+Shift+T ...... reopen last closed tab
 * - Mod+1..8 ......... select tab slot (8 clamps to last)
 * - Mod+D ............ toggle Drop drawer
 * - Mod+Alt+B ........ toggle right workbench sidebar
 * - Mod+B ............ toggle chats thread list (chats screen)
 * - Mod+. ............ toggle chats context sidebar (chats screen)
 * - Mod+K ............ toggle CommandPalette
 * - Mod+N ............ new Root-Node (switches to Graph)
 * - Mod+R / F5 ....... reload app
 * - Mod+F ........ focus active view search + select content
 *
 * Board-local (when the board column has focus):
 * - ↑ / ↓ ............. move selection (wraps)
 * - Enter ............. open selected issue
 *
 * Global ladder (Esc, highest priority first):
 *   picker → (Kobalte dialogs self-close: delete confirm, forms,
 *   detail modal) → clear search → (settings: back to board)
 * `/` focuses the active view search (Tasks, Chats, Memory, Lookup).
 *
 * Navigation (Gmail-style `g then key` go-to screens):
 * - g then c ....... go to Canvas (graph)
 * - g then f ....... go to Flows
 * - g then n ....... go to Next
 * - g then t ....... go to Tasks
 * - g then h ....... go to Chats
 * - g then r ....... go to Tracker
 * - g then i ....... go to Improve
 * - g then m ....... go to Memory
 * - g then l ....... go to Lookup
 * - g then s ....... go to Settings
 * Pending `g` expires after NAVIGATION_TIMEOUT_MS (see
 * lib/navigation-hotkeys.ts); Esc cancels it. Ignored while
 * typing in an editable, with modifiers held, or while a
 * palette/picker/dialog is open.
 *
 * Wails notes:
 * - Kobalte `Dialog` owns Esc for open modals, so the app-level
 *   ladder only handles picker + search clearing.
 * - `/`, arrows and Enter are ignored while typing in an editable
 *   element (input / textarea / select / contenteditable).
 */

export type ShortcutGroup = 'Workspace' | 'Navigation' | 'Search' | 'Board';

export interface ShortcutEntry {
  readonly group: ShortcutGroup;
  readonly keys: string;
  readonly action: string;
}

export const SHORTCUT_GROUPS: readonly ShortcutGroup[] = [
  'Workspace',
  'Navigation',
  'Search',
  'Board',
];

const SHORTCUT_SOURCES: readonly ShortcutEntry[] = [
  { group: 'Workspace', keys: 'Mod+P', action: 'Toggle project picker' },
  { group: 'Workspace', keys: 'Mod+D', action: 'Toggle Drop drawer' },
  {
    group: 'Workspace',
    // guard-allow no-raw-kbd: literal default binding avoids circular chunk eval with hotkey-catalog
    keys: 'Ctrl+Alt+B',
    action: 'Toggle right workbench sidebar',
  },
  { group: 'Workspace', keys: 'Mod+B', action: 'Toggle chats thread list (chats screen)' },
  { group: 'Workspace', keys: 'Mod+.', action: 'Toggle chats context sidebar (chats screen)' },
  { group: 'Workspace', keys: 'Mod+`', action: 'Toggle Project Terminal dock' },
  { group: 'Workspace', keys: 'Mod+Shift+`', action: 'New Terminal tab' },
  {
    group: 'Workspace',
    keys: 'Mod+Shift+T / Mod+Shift+W',
    action: 'New / close focused terminal tab or pane (Cmd+T / Cmd+W on macOS)',
  },
  {
    group: 'Workspace',
    keys: 'Alt+1…8',
    action: 'Select terminal tab slot when terminal focused (Cmd+1…8 on macOS)',
  },
  { group: 'Workspace', keys: 'Mod+K', action: 'Toggle CommandPalette' },
  { group: 'Workspace', keys: 'Mod+N', action: 'New Root-Node (switches to Graph)' },
  { group: 'Workspace', keys: 'Mod+R / F5', action: 'Reload app' },
  {
    group: 'Workspace',
    keys: 'Mod+Tab / Mod+Shift+Tab',
    action: 'Next / previous tab in focused tab strip',
  },
  {
    group: 'Workspace',
    keys: 'Mod+PgDn / Mod+PgUp',
    action: 'Next / previous tab in focused tab strip (alt)',
  },
  { group: 'Workspace', keys: 'Mod+T', action: 'New tab in focused panel (e.g. Canvas chats)' },
  {
    group: 'Workspace',
    keys: 'Mod+W',
    action: 'Close active tab or collapse focused sidebar (shell ^W in terminal)',
  },
  { group: 'Workspace', keys: 'Mod+Shift+T', action: 'Reopen last closed tab (browser strips)' },
  {
    group: 'Workspace',
    keys: 'Mod+1…8',
    action: 'Select tab slot in focused tab strip (8 = last)',
  },
  { group: 'Workspace', keys: 'Esc', action: 'Close picker, dialogs, then search' },
  { group: 'Navigation', keys: 'g then c', action: 'Go to Canvas' },
  { group: 'Navigation', keys: 'g then f', action: 'Go to Flows' },
  { group: 'Navigation', keys: 'g then n', action: 'Go to Next' },
  { group: 'Navigation', keys: 'g then t', action: 'Go to Tasks' },
  { group: 'Navigation', keys: 'g then h', action: 'Go to Chats' },
  { group: 'Navigation', keys: 'g then r', action: 'Go to Tracker' },
  { group: 'Navigation', keys: 'g then i', action: 'Go to Improve' },
  { group: 'Navigation', keys: 'g then m', action: 'Go to Memory' },
  { group: 'Navigation', keys: 'g then l', action: 'Go to Lookup' },
  { group: 'Navigation', keys: 'g then s', action: 'Go to Settings' },
  { group: 'Search', keys: 'Mod+F', action: 'Focus search and select its text' },
  { group: 'Search', keys: '/', action: 'Focus search' },
  { group: 'Board', keys: '↑ / ↓', action: 'Move the selected issue' },
  { group: 'Board', keys: 'Enter', action: 'Open the selected issue' },
];

function formatPlatformMod(text: string): string {
  const isMac =
    typeof navigator !== 'undefined' && /mac|iphone|ipad|ipod/iu.test(navigator.platform ?? '');
  return text.replace(/\bMod\b/gu, isMac ? 'Cmd' : 'Ctrl');
}

export const SHORTCUTS: readonly ShortcutEntry[] = SHORTCUT_SOURCES.map((entry) => ({
  ...entry,
  keys: formatPlatformMod(entry.keys),
}));

export const SEARCH_INPUT_SELECTOR = '[data-search-input]';

function isElementVisible(el: HTMLElement): boolean {
  if (el.closest('[inert], .hidden') !== null) {
    return false;
  }
  const style = typeof getComputedStyle === 'function' ? getComputedStyle(el) : null;
  if (style !== null && (style.display === 'none' || style.visibility === 'hidden')) {
    return false;
  }
  return true;
}

export function findVisibleSearchInput(): HTMLInputElement | null {
  const candidates = document.querySelectorAll<HTMLInputElement>(SEARCH_INPUT_SELECTOR);
  for (const el of candidates) {
    if (isElementVisible(el)) {
      return el;
    }
  }
  return null;
}

export function focusSearch(): boolean {
  const el = findVisibleSearchInput();
  if (el) {
    el.focus();
    el.select();
    return true;
  }
  return false;
}

export function isEditable(target: EventTarget | null): boolean {
  if (!(target instanceof HTMLElement)) {
    return false;
  }
  if (target.isContentEditable) {
    return true;
  }
  const tag = target.tagName;
  return tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT';
}

export interface BuiltinShortcutGroup {
  readonly title: string;
  readonly entries: readonly { readonly keys: string; readonly action: string }[];
}

const BUILTIN_SHORTCUT_GROUP_SOURCES: readonly BuiltinShortcutGroup[] = [
  {
    title: 'Tabs',
    entries: [
      { keys: 'Mod+Tab / Mod+Shift+Tab', action: 'Next / previous tab in focused tab strip' },
      { keys: 'Mod+PgDn / Mod+PgUp', action: 'Next / previous tab in focused tab strip (alt)' },
      { keys: 'Mod+T', action: 'New tab in focused panel (e.g. Canvas chats)' },
      {
        keys: 'Mod+W',
        action: 'Close active tab or collapse focused sidebar (shell ^W in terminal)',
      },
      { keys: 'Mod+Shift+T', action: 'Reopen last closed tab (browser strips)' },
      { keys: 'Mod+1…8', action: 'Select tab slot in focused tab strip (8 = last)' },
      {
        keys: 'Mod+Shift+T / Mod+Shift+W',
        action: 'New / close focused terminal tab or pane (Cmd+T / Cmd+W on macOS)',
      },
      {
        keys: 'Alt+1…8',
        action: 'Select terminal tab slot when terminal focused (Cmd+1…8 on macOS)',
      },
    ],
  },
  {
    title: 'Graph',
    entries: [
      { keys: 'Delete / Backspace', action: 'Dismiss selected triage item' },
      { keys: '↑ / ↓', action: 'Move graph focus' },
    ],
  },
  {
    title: 'Tasks',
    entries: [
      { keys: 'J / K / ↑ / ↓', action: 'Move selected task' },
      { keys: 'Enter', action: 'Open selected task' },
    ],
  },
  {
    title: 'System',
    entries: [
      { keys: 'Mod+R / F5', action: 'Reload app' },
      { keys: 'Esc', action: 'Close picker, dialogs, then search' },
    ],
  },
];

/** Display text for the builtin tables: `Mod` tokens become the platform modifier. */
export const BUILTIN_SHORTCUT_GROUPS: readonly BuiltinShortcutGroup[] =
  BUILTIN_SHORTCUT_GROUP_SOURCES.map((group) => ({
    title: group.title,
    entries: group.entries.map((entry) => ({ ...entry, keys: formatPlatformMod(entry.keys) })),
  }));
