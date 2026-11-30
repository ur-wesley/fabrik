import { init, type ITheme } from 'ghostty-web';

export const TERMINAL_FONT_FAMILY =
  "'JetBrains Mono Variable', ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace";

export const MIN_TERMINAL_FONT_SIZE = 10;
export const MAX_TERMINAL_FONT_SIZE = 24;
export const DEFAULT_TERMINAL_FONT_SIZE = 13;

let initPromise: Promise<void> | null = null;

/**
 * Loads the embedded libghostty-vt WASM module once per application lifetime.
 */
export function ensureGhosttyReady(): Promise<void> {
  if (initPromise === null) {
    initPromise = init().catch((err) => {
      initPromise = null;
      throw err;
    });
  }
  return initPromise;
}

export function clampTerminalFontSize(size: number): number {
  if (!Number.isFinite(size)) {
    return DEFAULT_TERMINAL_FONT_SIZE;
  }
  return Math.min(MAX_TERMINAL_FONT_SIZE, Math.max(MIN_TERMINAL_FONT_SIZE, Math.round(size)));
}

/**
 * Returns a Cupertino-calibrated 16-color ANSI + surface theme for Ghostty.
 */
export function resolveGhosttyTheme(isDark: boolean): ITheme {
  if (isDark) {
    return {
      background: '#1c1d22',
      foreground: '#eef0f6',
      cursor: '#7cb7ff',
      cursorAccent: '#1c1d22',
      selectionBackground: '#314b70',
      selectionForeground: '#ffffff',
      black: '#2c2f3a',
      red: '#f2726f',
      green: '#57cc8a',
      yellow: '#e6b450',
      blue: '#6cb2ff',
      magenta: '#c994ff',
      cyan: '#5ad1d6',
      white: '#d5d8e2',
      brightBlack: '#686d80',
      brightRed: '#ff8e8b',
      brightGreen: '#7be0a5',
      brightYellow: '#f5cb6e',
      brightBlue: '#94c7ff',
      brightMagenta: '#dcb4ff',
      brightCyan: '#84e4e8',
      brightWhite: '#ffffff',
    };
  }
  return {
    background: '#f8f9fb',
    foreground: '#232429',
    cursor: '#1d6fe8',
    cursorAccent: '#ffffff',
    selectionBackground: '#cfe2ff',
    selectionForeground: '#181a20',
    black: '#232429',
    red: '#cf342b',
    green: '#16874b',
    yellow: '#a86800',
    blue: '#1a66d8',
    magenta: '#7f3fd1',
    cyan: '#0d7e8a',
    white: '#686c78',
    brightBlack: '#8d92a0',
    brightRed: '#e24940',
    brightGreen: '#1ea35c',
    brightYellow: '#c47b05',
    brightBlue: '#307ff0',
    brightMagenta: '#995ae6',
    brightCyan: '#1497a5',
    brightWhite: '#14151a',
  };
}
