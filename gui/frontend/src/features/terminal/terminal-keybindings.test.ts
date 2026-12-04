import { describe, expect, test } from 'bun:test';
import {
  handleTerminalClipboardKey,
  isAllowedExternalUrl,
  stripTrailingUrlPunctuation,
} from './terminal-keybindings';

function fakeKeyEvent(init: Partial<KeyboardEvent> & { readonly key: string }): KeyboardEvent {
  let prevented = false;
  let stopped = false;
  return {
    key: init.key,
    code: init.code ?? '',
    ctrlKey: init.ctrlKey ?? false,
    metaKey: init.metaKey ?? false,
    shiftKey: init.shiftKey ?? false,
    altKey: init.altKey ?? false,
    preventDefault: () => {
      prevented = true;
    },
    stopPropagation: () => {
      stopped = true;
    },
    get defaultPrevented() {
      return prevented;
    },
    get propagationStopped() {
      return stopped;
    },
  } as unknown as KeyboardEvent;
}

describe('terminal-keybindings', () => {
  const noopStore = {
    zoomFont: () => {},
    resetFont: () => {},
  };

  test('passes normal typing and control keys through to Ghostty (returns false)', () => {
    const term = {
      clear: () => {},
      hasSelection: () => false,
      getSelection: () => '',
      clearSelection: () => {},
      paste: () => {},
    };
    expect(handleTerminalClipboardKey(fakeKeyEvent({ key: 'a' }), term, noopStore, () => {})).toBe(
      false,
    );
    expect(
      handleTerminalClipboardKey(fakeKeyEvent({ key: 'Enter' }), term, noopStore, () => {}),
    ).toBe(false);
    expect(
      handleTerminalClipboardKey(
        fakeKeyEvent({ key: 'c', ctrlKey: true }),
        term,
        noopStore,
        () => {},
      ),
    ).toBe(false);
    expect(
      handleTerminalClipboardKey(
        fakeKeyEvent({ key: 'v', ctrlKey: true }),
        term,
        noopStore,
        () => {},
      ),
    ).toBe(false);
    expect(
      handleTerminalClipboardKey(
        fakeKeyEvent({ key: 'w', ctrlKey: true }),
        term,
        noopStore,
        () => {},
      ),
    ).toBe(false);
    expect(
      handleTerminalClipboardKey(
        fakeKeyEvent({ key: 't', ctrlKey: true }),
        term,
        noopStore,
        () => {},
      ),
    ).toBe(false);
  });

  test('reserves terminal-emulator tab chords from Ghostty without stopping propagation', () => {
    const term = {
      clear: () => {},
      hasSelection: () => false,
      getSelection: () => '',
      clearSelection: () => {},
      paste: () => {},
    };
    const tabEvents = [
      fakeKeyEvent({ key: 'T', ctrlKey: true, shiftKey: true }),
      fakeKeyEvent({ key: 'W', ctrlKey: true, shiftKey: true }),
      fakeKeyEvent({ key: 'Tab', ctrlKey: true }),
      fakeKeyEvent({ key: 'Tab', ctrlKey: true, shiftKey: true }),
      fakeKeyEvent({ key: 'PageDown', ctrlKey: true }),
      fakeKeyEvent({ key: 'PageUp', ctrlKey: true }),
      fakeKeyEvent({ key: '1', altKey: true }),
      fakeKeyEvent({ key: 'w', metaKey: true }),
      fakeKeyEvent({ key: 't', metaKey: true }),
      fakeKeyEvent({ key: '3', metaKey: true }),
      fakeKeyEvent({ key: 'ArrowLeft', ctrlKey: true, altKey: true }),
      fakeKeyEvent({ key: 'ArrowRight', ctrlKey: true, altKey: true }),
      fakeKeyEvent({ key: 'ArrowUp', ctrlKey: true, altKey: true }),
      fakeKeyEvent({ key: 'ArrowDown', ctrlKey: true, altKey: true }),
      fakeKeyEvent({ key: 'ArrowRight', metaKey: true, altKey: true }),
    ];
    for (const ev of tabEvents) {
      expect(handleTerminalClipboardKey(ev, term, noopStore, () => {})).toBe(true);
      expect((ev as unknown as { propagationStopped: boolean }).propagationStopped).toBe(false);
    }
  });

  test('intercepts terminal shortcuts and dock toggle chords (returns true)', () => {
    let searched = false;
    let cleared = false;
    let zoomed = 0;
    const term = {
      clear: () => {
        cleared = true;
      },
      hasSelection: () => false,
      getSelection: () => '',
      clearSelection: () => {},
      paste: () => {},
    };
    const store = {
      zoomFont: (d: number) => {
        zoomed += d;
      },
      resetFont: () => {
        zoomed = 0;
      },
    };

    expect(
      handleTerminalClipboardKey(fakeKeyEvent({ key: 'f', ctrlKey: true }), term, store, () => {
        searched = true;
      }),
    ).toBe(true);
    expect(searched).toBe(true);

    expect(
      handleTerminalClipboardKey(fakeKeyEvent({ key: 'l', ctrlKey: true }), term, store, () => {}),
    ).toBe(true);
    expect(cleared).toBe(true);

    expect(
      handleTerminalClipboardKey(fakeKeyEvent({ key: '=', ctrlKey: true }), term, store, () => {}),
    ).toBe(true);
    expect(zoomed).toBe(1);

    expect(
      handleTerminalClipboardKey(
        fakeKeyEvent({ key: '`', code: 'Backquote', ctrlKey: true }),
        term,
        store,
        () => {},
      ),
    ).toBe(true);
  });

  test('validates external URL schemes and cleans trailing punctuation', () => {
    expect(isAllowedExternalUrl('https://github.com/coder/ghostty-web')).toBe(true);
    expect(isAllowedExternalUrl('http://localhost:9245')).toBe(true);
    expect(isAllowedExternalUrl('mailto:dev@example.com')).toBe(true);
    expect(isAllowedExternalUrl('javascript:alert(1)')).toBe(false);
    expect(isAllowedExternalUrl('file:///C:/foo')).toBe(false);

    expect(stripTrailingUrlPunctuation('https://example.com/path).')).toBe(
      'https://example.com/path',
    );
    expect(stripTrailingUrlPunctuation('https://en.wikipedia.org/wiki/Foo_(bar)')).toBe(
      'https://en.wikipedia.org/wiki/Foo_(bar)',
    );
  });
});
