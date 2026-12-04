import type { ILink, ILinkProvider, Terminal } from 'ghostty-web';
import { readClipboardText, writeClipboardText } from '../../lib/clipboard';
import { matchesHotkeyEvent } from '../../lib/hotkey-format';
import { useHotkeyPrefs } from '../../stores/hotkey-prefs';
import type { TerminalStore } from '../../stores/terminal-store';

const FILE_REF_REGEX =
  /(?:^|[\s(['"])((?:[A-Za-z]:)?(?:[.\w-]+[/\\])+[.\w-]+\.[A-Za-z0-9]{1,8}(?::\d+(?::\d+)?)?)/gu;

const EXTERNAL_URL_REGEX = /\b(?:https?:\/\/|mailto:)[^\s<>[\]()"'`]+/giu;
const TRAILING_URL_PUNCTUATION = /[.,;:!?)'"\]}>]+$/u;

export function stripTrailingUrlPunctuation(raw: string): string {
  let clean = raw;
  while (clean.length > 0) {
    const next = clean.replace(TRAILING_URL_PUNCTUATION, '');
    if (next === clean) {
      break;
    }
    // Keep balanced closing parens in Wikipedia-style URLs like https://en.wikipedia.org/wiki/Foo_(bar).
    if (clean.endsWith(')')) {
      const opens = (clean.match(/\(/gu) ?? []).length;
      const closes = (clean.match(/\)/gu) ?? []).length;
      if (closes <= opens) {
        break;
      }
    }
    clean = next;
  }
  return clean;
}

export function isAllowedExternalUrl(raw: string): boolean {
  const lower = raw.trim().toLowerCase();
  return lower.startsWith('https://') || lower.startsWith('http://') || lower.startsWith('mailto:');
}

function shouldActivateLink(event: MouseEvent, terminal: Terminal): boolean {
  if (event.button !== 0) {
    return false;
  }
  if (event.ctrlKey || event.metaKey) {
    return true;
  }
  return !terminal.hasSelection();
}

export function createRepoFileLinkProvider(
  terminal: Terminal,
  onOpenFile: ((fileRef: string) => void) | undefined,
): ILinkProvider {
  return {
    provideLinks(y: number, callback: (links: ILink[] | undefined) => void): void {
      if (onOpenFile === undefined) {
        callback(undefined);
        return;
      }
      const line = terminal.buffer.active.getLine(y);
      if (line === undefined) {
        callback(undefined);
        return;
      }
      const text = line.translateToString(true);
      FILE_REF_REGEX.lastIndex = 0;
      const links: ILink[] = [];
      let match = FILE_REF_REGEX.exec(text);
      while (match !== null) {
        const ref = match[1];
        if (ref !== undefined && !ref.startsWith('http')) {
          const offset = match[0].indexOf(ref);
          const startX = match.index + Math.max(0, offset);
          const endX = startX + ref.length - 1;
          links.push({
            text: ref,
            range: {
              start: { x: startX, y },
              end: { x: endX, y },
            },
            activate: (event: MouseEvent) => {
              if (shouldActivateLink(event, terminal)) {
                onOpenFile(ref);
              }
            },
          });
        }
        match = FILE_REF_REGEX.exec(text);
      }
      callback(links.length > 0 ? links : undefined);
    },
  };
}

export function createExternalUrlLinkProvider(
  terminal: Terminal,
  onOpenExternalUrl: (url: string) => void,
): ILinkProvider {
  return {
    provideLinks(y: number, callback: (links: ILink[] | undefined) => void): void {
      const line = terminal.buffer.active.getLine(y);
      if (line === undefined) {
        callback(undefined);
        return;
      }
      const text = line.translateToString(true);
      EXTERNAL_URL_REGEX.lastIndex = 0;
      const links: ILink[] = [];
      let match = EXTERNAL_URL_REGEX.exec(text);
      while (match !== null) {
        const cleanUrl = stripTrailingUrlPunctuation(match[0]);
        if (cleanUrl.length > 7 && isAllowedExternalUrl(cleanUrl)) {
          const startX = match.index;
          const endX = startX + cleanUrl.length - 1;
          links.push({
            text: cleanUrl,
            range: {
              start: { x: startX, y },
              end: { x: endX, y },
            },
            activate: (event: MouseEvent) => {
              if (shouldActivateLink(event, terminal)) {
                onOpenExternalUrl(cleanUrl);
              }
            },
          });
        }
        match = EXTERNAL_URL_REGEX.exec(text);
      }
      callback(links.length > 0 ? links : undefined);
    },
  };
}

export function createOsc8ExternalLinkProvider(
  terminal: Terminal,
  onOpenExternalUrl: (url: string) => void,
): ILinkProvider {
  return {
    provideLinks(y: number, callback: (links: ILink[] | undefined) => void): void {
      const line = terminal.buffer.active.getLine(y);
      const wasmTerm = terminal.wasmTerm;
      if (line === undefined || wasmTerm === undefined) {
        callback(undefined);
        return;
      }
      const links: ILink[] = [];
      let col = 0;
      while (col < line.length) {
        const cell = line.getCell(col);
        const linkId = cell?.getHyperlinkId() ?? 0;
        if (linkId <= 0) {
          col += 1;
          continue;
        }
        let endCol = col;
        while (endCol + 1 < line.length) {
          const next = line.getCell(endCol + 1);
          if ((next?.getHyperlinkId() ?? 0) !== linkId) {
            break;
          }
          endCol += 1;
        }
        const uri = wasmTerm.getHyperlinkUri(linkId);
        if (uri !== null && isAllowedExternalUrl(uri)) {
          links.push({
            text: uri,
            range: {
              start: { x: col, y },
              end: { x: endCol, y },
            },
            activate: (event: MouseEvent) => {
              if (shouldActivateLink(event, terminal)) {
                onOpenExternalUrl(uri);
              }
            },
          });
        }
        col = endCol + 1;
      }
      callback(links.length > 0 ? links : undefined);
    },
  };
}

interface InternalLinkDetector {
  providers?: ILinkProvider[];
  invalidateCache?: () => void;
}

function isLinkDetector(raw: unknown): raw is InternalLinkDetector {
  return typeof raw === 'object' && raw !== null;
}

/**
 * Replaces ghostty-web's default window.open link providers so URLs always open
 * in the user's OS external browser and repo files open in the configured editor.
 */
function hasLinkDetectorProp(val: unknown): val is { readonly linkDetector?: unknown } {
  return typeof val === 'object' && val !== null && 'linkDetector' in val;
}

export function installTerminalLinkProviders(
  terminal: Terminal,
  handlers: {
    readonly onOpenExternalUrl: (url: string) => void;
    readonly onOpenFile?: (fileRef: string) => void;
  },
): void {
  const termUnknown: unknown = terminal;
  const detector = hasLinkDetectorProp(termUnknown) ? termUnknown.linkDetector : undefined;
  if (isLinkDetector(detector) && Array.isArray(detector.providers)) {
    detector.providers.length = 0;
    detector.invalidateCache?.();
  }
  terminal.registerLinkProvider(
    createOsc8ExternalLinkProvider(terminal, handlers.onOpenExternalUrl),
  );
  terminal.registerLinkProvider(
    createExternalUrlLinkProvider(terminal, handlers.onOpenExternalUrl),
  );
  terminal.registerLinkProvider(createRepoFileLinkProvider(terminal, handlers.onOpenFile));
}

/**
 * Handles terminal-specific keyboard shortcuts for ghostty-web's
 * `attachCustomKeyEventHandler`.
 *
 * Returns `true` to prevent Ghostty from encoding/sending the key (shortcut
 * handled here or reserved for global dock toggle), and `false` to let Ghostty
 * process the keystroke normally.
 */
export interface TerminalClipboardCallbacks {
  readonly onOpenSearch: () => void;
  readonly onClipboardError?: (message: string) => void;
}

/**
 * Returns `true` for terminal-emulator tab-management shortcuts so Ghostty does
 * not encode them into the PTY, allowing `@solid-primitives/keyboard` to
 * handle them via bubble-phase listeners on `window`.
 *
 * Bare `Ctrl+W` and `Ctrl+T` intentionally return `false` so shells keep `^W`
 * (backward-kill-word) and `^T`.
 */
export function isTerminalTabShortcut(event: KeyboardEvent): boolean {
  const key = event.key.toLowerCase();
  if (
    (event.ctrlKey || event.metaKey) &&
    event.altKey &&
    !event.shiftKey &&
    (key === 'arrowleft' || key === 'arrowright' || key === 'arrowup' || key === 'arrowdown')
  ) {
    return true;
  }
  if (event.metaKey && !event.altKey) {
    if (key === 't' || key === 'w' || key === 'tab' || key === 'pagedown' || key === 'pageup') {
      return true;
    }
    if (event.shiftKey && (key === '[' || key === ']' || key === '{' || key === '}')) {
      return true;
    }
    return key >= '1' && key <= '8';
  }
  if (event.altKey && !event.ctrlKey && !event.metaKey) {
    return key >= '1' && key <= '8';
  }
  if (event.ctrlKey && !event.altKey && !event.metaKey) {
    if (key === 'tab' || key === 'pagedown' || key === 'pageup') {
      return true;
    }
    if (event.shiftKey && (key === 't' || key === 'w')) {
      return true;
    }
  }
  return false;
}

export function copyTerminalSelection(
  term: Pick<Terminal, 'getSelection' | 'clearSelection'>,
): boolean {
  const sel = term.getSelection();
  if (sel === '') {
    return false;
  }
  void writeClipboardText(sel);
  term.clearSelection();
  return true;
}

export function pasteIntoTerminal(
  term: Pick<Terminal, 'paste'>,
  onClipboardError?: (message: string) => void,
): void {
  void readClipboardText()
    .then((text) => {
      if (text !== '') {
        term.paste(text);
      }
    })
    .catch(() => {
      onClipboardError?.('Clipboard read blocked');
    });
}

export function handleTerminalClipboardKey(
  event: KeyboardEvent,
  term: Pick<Terminal, 'clear' | 'hasSelection' | 'getSelection' | 'clearSelection' | 'paste'>,
  store: Pick<TerminalStore, 'zoomFont' | 'resetFont'>,
  callbacks: (() => void) | TerminalClipboardCallbacks,
): boolean {
  if (isTerminalTabShortcut(event)) {
    return true;
  }
  const hotkeys = useHotkeyPrefs();
  if (
    matchesHotkeyEvent(event, hotkeys.bindingFor('workspace.toggleTerminal')) ||
    matchesHotkeyEvent(event, hotkeys.bindingFor('workspace.newTerminalTab'))
  ) {
    return true;
  }
  const onOpenSearch = typeof callbacks === 'function' ? callbacks : callbacks.onOpenSearch;
  const onClipboardError = typeof callbacks === 'function' ? undefined : callbacks.onClipboardError;
  const mod = event.ctrlKey || event.metaKey;
  if (!mod) {
    return false;
  }
  const key = event.key.toLowerCase();
  if (key === 'f' && !event.shiftKey && !event.altKey) {
    event.preventDefault();
    event.stopPropagation();
    onOpenSearch();
    return true;
  }
  if (key === 'l' && !event.shiftKey && !event.altKey) {
    event.preventDefault();
    event.stopPropagation();
    term.clear();
    return true;
  }
  if ((key === '=' || key === '+') && !event.altKey) {
    event.preventDefault();
    event.stopPropagation();
    store.zoomFont(1);
    return true;
  }
  if (key === '-' && !event.altKey) {
    event.preventDefault();
    event.stopPropagation();
    store.zoomFont(-1);
    return true;
  }
  if (key === '0' && !event.altKey) {
    event.preventDefault();
    event.stopPropagation();
    store.resetFont();
    return true;
  }
  if (key === 'c' && !event.altKey && (event.shiftKey || term.hasSelection())) {
    if (copyTerminalSelection(term)) {
      event.preventDefault();
      event.stopPropagation();
      return true;
    }
    if (event.shiftKey) {
      return true;
    }
  }
  if (key === 'v' && event.shiftKey && !event.altKey) {
    event.preventDefault();
    event.stopPropagation();
    pasteIntoTerminal(term, onClipboardError);
    return true;
  }
  return false;
}
