import { describe, expect, test } from 'bun:test';
import {
  captureHotkeyFromEvent,
  formatHeldKeysPreview,
  formatHotkeyLabel,
  hotkeysOverlap,
  matchesHotkeyEvent,
  normalizeHotkey,
  parseHotkey,
  scopesOverlap,
} from './hotkey-format';

function makeKeyEvent(init: Partial<KeyboardEvent> & { readonly key: string }): KeyboardEvent {
  return new KeyboardEvent('keydown', {
    key: init.key,
    code: init.code ?? '',
    ctrlKey: init.ctrlKey ?? false,
    metaKey: init.metaKey ?? false,
    altKey: init.altKey ?? false,
    shiftKey: init.shiftKey ?? false,
    bubbles: true,
    cancelable: true,
  });
}

describe('hotkey-format', () => {
  test('parses and normalizes chords and 2-key sequences', () => {
    expect(parseHotkey('')).toBeNull();
    expect(parseHotkey('   ')).toBeNull();
    expect(parseHotkey('Control')).toBeNull();
    expect(parseHotkey('Escape')).toBeNull();
    expect(parseHotkey('g')).toBeNull();

    expect(parseHotkey('mod+p')).toEqual({
      kind: 'chord',
      mod: true,
      ctrl: false,
      meta: false,
      alt: false,
      shift: false,
      key: 'P',
    });

    expect(parseHotkey('g then c')).toEqual({
      kind: 'sequence',
      first: 'g',
      second: 'c',
    });
    expect(parseHotkey('G O')).toEqual({
      kind: 'sequence',
      first: 'g',
      second: 'o',
    });

    expect(normalizeHotkey('ctrl+alt+b')).toBe('Ctrl+Alt+B');
    expect(normalizeHotkey('mod+shift+`')).toBe('Mod+Shift+`');
    expect(normalizeHotkey('g then t')).toBe('g t');
    expect(normalizeHotkey('')).toBe('');
    expect(normalizeHotkey('invalid+key+foo')).toBeNull();
  });

  test('formats labels cleanly for Mac, non-Mac, compact, and empty bindings', () => {
    expect(formatHotkeyLabel('Mod+P', { mac: false })).toBe('Ctrl+P');
    expect(formatHotkeyLabel('Mod+P', { mac: true })).toBe('Cmd+P');
    expect(formatHotkeyLabel('Alt+ArrowLeft', { mac: false })).toBe('Alt+Left');
    expect(formatHotkeyLabel('Mod+Shift+`', { mac: false })).toBe('Ctrl+Shift+`');
    expect(formatHotkeyLabel('Mod+.', { mac: false })).toBe('Ctrl+.');
    expect(formatHotkeyLabel('g o')).toBe('g then o');
    expect(formatHotkeyLabel('g o', { compact: true })).toBe('g o');
    expect(formatHotkeyLabel('')).toBe('Unbound');
    expect(formatHotkeyLabel('', { emptyAsBlank: true })).toBe('');
  });

  test('captures chords, Backquote, shifted digits, sequence-starts, cancel, clear, and ignores modifiers', () => {
    expect(captureHotkeyFromEvent(makeKeyEvent({ key: 'Control', ctrlKey: true }))).toEqual({
      kind: 'ignore',
    });
    expect(captureHotkeyFromEvent(makeKeyEvent({ key: 'Shift', shiftKey: true }))).toEqual({
      kind: 'ignore',
    });
    expect(captureHotkeyFromEvent(makeKeyEvent({ key: 'Escape' }))).toEqual({
      kind: 'cancel',
    });
    expect(captureHotkeyFromEvent(makeKeyEvent({ key: 'Backspace' }))).toEqual({
      kind: 'clear',
    });
    expect(captureHotkeyFromEvent(makeKeyEvent({ key: 'Delete' }))).toEqual({
      kind: 'clear',
    });
    expect(captureHotkeyFromEvent(makeKeyEvent({ key: 'g' }))).toEqual({
      kind: 'sequence-start',
      key: 'g',
    });
    expect(captureHotkeyFromEvent(makeKeyEvent({ key: '/' }))).toEqual({
      kind: 'chord',
      binding: '/',
    });
    expect(
      captureHotkeyFromEvent(makeKeyEvent({ key: 'k', code: 'KeyK', ctrlKey: true }), {
        mac: false,
      }),
    ).toEqual({
      kind: 'chord',
      binding: 'Mod+K',
    });
    expect(
      captureHotkeyFromEvent(makeKeyEvent({ key: 'k', code: 'KeyK', metaKey: true }), {
        mac: true,
      }),
    ).toEqual({
      kind: 'chord',
      binding: 'Mod+K',
    });
    expect(
      captureHotkeyFromEvent(makeKeyEvent({ key: 'Dead', code: 'Backquote', ctrlKey: true }), {
        mac: false,
      }),
    ).toEqual({
      kind: 'chord',
      binding: 'Mod+`',
    });
    expect(
      captureHotkeyFromEvent(
        makeKeyEvent({ key: '!', code: 'Digit1', ctrlKey: true, shiftKey: true }),
        { mac: false },
      ),
    ).toEqual({
      kind: 'chord',
      binding: 'Mod+Shift+1',
    });
    expect(
      captureHotkeyFromEvent(
        makeKeyEvent({ key: 'b', code: 'KeyB', ctrlKey: true, altKey: true }),
        { mac: false },
      ),
    ).toEqual({
      kind: 'chord',
      binding: 'Ctrl+Alt+B',
    });
  });

  test('matches KeyboardEvents and checks scope overlap', () => {
    expect(
      matchesHotkeyEvent(makeKeyEvent({ key: '`', code: 'Backquote', ctrlKey: true }), 'Mod+`'),
    ).toBe(true);
    expect(
      matchesHotkeyEvent(
        makeKeyEvent({ key: '~', code: 'Backquote', ctrlKey: true, shiftKey: true }),
        'Mod+Shift+`',
      ),
    ).toBe(true);
    expect(
      matchesHotkeyEvent(
        makeKeyEvent({ key: 'p', code: 'KeyP', ctrlKey: true, shiftKey: true }),
        'Mod+P',
      ),
    ).toBe(false);

    expect(scopesOverlap('global', 'chats')).toBe(true);
    expect(scopesOverlap('chats', 'global')).toBe(true);
    expect(scopesOverlap('chats', 'chats')).toBe(true);
  });

  test('detects semantic chord and sequence overlaps', () => {
    expect(hotkeysOverlap('Mod+K', 'Ctrl+K')).toBe(true);
    expect(hotkeysOverlap('Mod+K', 'Meta+K')).toBe(true);
    expect(hotkeysOverlap('Ctrl+Alt+B', 'Mod+Alt+B')).toBe(true);
    expect(hotkeysOverlap('Ctrl+K', 'Meta+K')).toBe(false);
    expect(hotkeysOverlap('Mod+K', 'Mod+Shift+K')).toBe(false);
    expect(hotkeysOverlap('g t', 'g then t')).toBe(true);
    expect(hotkeysOverlap('g t', 'g s')).toBe(false);
    expect(hotkeysOverlap('', 'Mod+K')).toBe(false);
  });

  test('formats live held-key previews', () => {
    expect(formatHeldKeysPreview([])).toBe('');
    expect(formatHeldKeysPreview(['CONTROL'], { mac: false })).toBe('Ctrl+…');
    expect(formatHeldKeysPreview(['SHIFT', 'CONTROL'], { mac: false })).toBe('Ctrl+Shift+…');
    expect(formatHeldKeysPreview(['META', 'ALT'], { mac: true })).toBe('Cmd+Alt+…');
    expect(formatHeldKeysPreview(['META', 'ALT'], { mac: false })).toBe('Cmd+Alt+…');
    expect(formatHeldKeysPreview(['CONTROL', 'SHIFT', 'K'], { mac: false })).toBe('Ctrl+Shift+K');
    expect(formatHeldKeysPreview(['G'])).toBe('G');
    expect(formatHeldKeysPreview(['ESCAPE'])).toBe('');
    expect(formatHeldKeysPreview(['BACKSPACE'])).toBe('');
  });
});
