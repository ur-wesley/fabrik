import { init } from 'ghostty-web';

export {
  clampTerminalFontSize,
  DEFAULT_TERMINAL_FONT_SIZE,
  MAX_TERMINAL_FONT_SIZE,
  MIN_TERMINAL_FONT_SIZE,
  resolveGhosttyTheme,
  TERMINAL_FONT_FAMILY,
} from '../../lib/terminal-theme';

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
