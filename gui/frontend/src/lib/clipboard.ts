import { Clipboard } from '@wailsio/runtime';
import { hasNativeWindow } from './api';

function browserClipboard(): Clipboard | undefined {
  if (typeof navigator === 'undefined') {
    return undefined;
  }
  return navigator.clipboard ?? undefined;
}

/**
 * Writes text to the clipboard. Inside the Wails desktop runtime the native
 * Wails Clipboard is preferred; everywhere else (browser debug, tests) the
 * Web Clipboard API is used. Rejects when neither is available.
 */
export async function writeClipboardText(text: string): Promise<void> {
  if (hasNativeWindow()) {
    try {
      await Clipboard.SetText(text);
      return;
    } catch {
      // The native bridge can be unreachable during startup; fall through to
      // the browser clipboard instead of failing outright.
    }
  }
  const clipboard = browserClipboard();
  if (clipboard?.writeText !== undefined) {
    await clipboard.writeText(text);
    return;
  }
  throw new Error('Clipboard write is unavailable in this environment.');
}

/**
 * Reads text from the clipboard. Inside the Wails desktop runtime the native
 * Wails Clipboard is preferred; everywhere else (browser debug, tests) the
 * Web Clipboard API is used. Rejects when neither is available or the read
 * is denied (clipboard reads need a user gesture / focus in browsers).
 */
export async function readClipboardText(): Promise<string> {
  if (hasNativeWindow()) {
    try {
      return await Clipboard.Text();
    } catch {
      // The native bridge can be unreachable during startup; fall through to
      // the browser clipboard instead of failing outright.
    }
  }
  const clipboard = browserClipboard();
  if (clipboard?.readText !== undefined) {
    return clipboard.readText();
  }
  throw new Error('Clipboard read is unavailable in this environment.');
}
