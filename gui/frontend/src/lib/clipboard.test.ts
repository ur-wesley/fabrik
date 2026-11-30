import { describe, expect, test } from 'bun:test';
import { readClipboardText, writeClipboardText } from './clipboard';

interface FakeClipboard {
  readonly readText: () => Promise<string>;
  readonly writeText: (text: string) => Promise<void>;
}

function installFakeClipboard(next: {
  readonly value: string;
  readonly written: (text: string) => void;
  readonly failWrite?: boolean;
  readonly failRead?: boolean;
}): () => void {
  const fake: FakeClipboard = {
    readText: () =>
      next.failRead === true ? Promise.reject(new Error('denied')) : Promise.resolve(next.value),
    writeText: (text: string) => {
      if (next.failWrite === true) {
        return Promise.reject(new Error('denied'));
      }
      next.written(text);
      return Promise.resolve();
    },
  };
  const nav = globalThis.navigator as unknown as Record<string, unknown>;
  const descriptor = Object.getOwnPropertyDescriptor(nav, 'clipboard');
  Object.defineProperty(nav, 'clipboard', {
    value: fake,
    configurable: true,
    writable: true,
  });
  return () => {
    if (descriptor === undefined) {
      delete nav['clipboard'];
    } else {
      Object.defineProperty(nav, 'clipboard', descriptor);
    }
  };
}

function removeBrowserClipboard(): () => void {
  const nav = globalThis.navigator as unknown as Record<string, unknown>;
  const descriptor = Object.getOwnPropertyDescriptor(nav, 'clipboard');
  Object.defineProperty(nav, 'clipboard', {
    value: undefined,
    configurable: true,
    writable: true,
  });
  return () => {
    if (descriptor === undefined) {
      delete nav['clipboard'];
    } else {
      Object.defineProperty(nav, 'clipboard', descriptor);
    }
  };
}

describe('clipboard with browser fallback', () => {
  test('writeClipboardText delegates to the browser clipboard outside Wails', async () => {
    let written: string | undefined;
    const restore = installFakeClipboard({
      value: '',
      written: (text) => {
        written = text;
      },
    });
    try {
      await writeClipboardText('hello');
      expect(written).toBe('hello');
    } finally {
      restore();
    }
  });

  test('readClipboardText returns the browser clipboard text outside Wails', async () => {
    const restore = installFakeClipboard({
      value: 'from-clipboard',
      written: () => {},
    });
    try {
      expect(await readClipboardText()).toBe('from-clipboard');
    } finally {
      restore();
    }
  });

  test('writeClipboardText propagates browser clipboard failures', async () => {
    const restore = installFakeClipboard({
      value: '',
      written: () => {},
      failWrite: true,
    });
    try {
      let failure: unknown;
      try {
        await writeClipboardText('hello');
      } catch (err: unknown) {
        failure = err;
      }
      expect(failure).toBeInstanceOf(Error);
    } finally {
      restore();
    }
  });

  test('writeClipboardText rejects when no clipboard is available', async () => {
    const restore = removeBrowserClipboard();
    try {
      let failure: unknown;
      try {
        await writeClipboardText('hello');
      } catch (err: unknown) {
        failure = err;
      }
      expect(String(failure)).toMatch(/unavailable/);
    } finally {
      restore();
    }
  });

  test('readClipboardText rejects when no clipboard is available', async () => {
    const restore = removeBrowserClipboard();
    try {
      let failure: unknown;
      try {
        await readClipboardText();
      } catch (err: unknown) {
        failure = err;
      }
      expect(String(failure)).toMatch(/unavailable/);
    } finally {
      restore();
    }
  });
});
