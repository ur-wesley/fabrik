import { afterEach, describe, expect, test } from 'bun:test';
import {
  EMBED_CONFIG_KEY,
  isChatAvailable,
  isEmbedded,
  matchKnownProject,
  normalizeEmbedOrigin,
  parseEmbedConfig,
  parseEmbedContextMessage,
  sendEmbedOpenThread,
  sendEmbedProject,
  startEmbedBridge,
  type EmbedBridgeHost,
  type EmbedContextUpdate,
  type EmbedMessageEvent,
  type EmbedParent,
} from './embed';

interface TestWindow {
  [EMBED_CONFIG_KEY]?: unknown;
}

const testWindow = globalThis as unknown as { window?: TestWindow & Record<string, unknown> };

function setEmbedConfig(value: unknown): void {
  const win = testWindow.window;
  if (win === undefined) {
    throw new Error('expected happy-dom window');
  }
  if (value === undefined) {
    Reflect.deleteProperty(win, EMBED_CONFIG_KEY);
  } else {
    Reflect.set(win, EMBED_CONFIG_KEY, value);
  }
}

const validConfig = {
  host: 't3',
  v: 1,
  parentOrigins: ['t3code://app'],
};

afterEach(() => {
  setEmbedConfig(undefined);
});

interface FakeBridge {
  readonly host: EmbedBridgeHost;
  readonly parent: EmbedParent;
  readonly sent: readonly { readonly message: unknown; readonly targetOrigin: string }[];
  emit(event: EmbedMessageEvent): void;
  listenerCount(): number;
}

function createFakeBridge(): FakeBridge {
  const listeners = new Set<(event: EmbedMessageEvent) => void>();
  const sent: { message: unknown; targetOrigin: string }[] = [];
  const parent: EmbedParent = {
    postMessage: (message, targetOrigin) => {
      sent.push({ message, targetOrigin });
    },
  };
  const host: EmbedBridgeHost = {
    addEventListener: (_type, listener) => {
      listeners.add(listener);
    },
    removeEventListener: (_type, listener) => {
      listeners.delete(listener);
    },
    parent,
  };
  return {
    host,
    parent,
    sent,
    emit: (event) => {
      for (const listener of listeners) {
        listener(event);
      }
    },
    listenerCount: () => listeners.size,
  };
}

function contextMessage(overrides: Record<string, unknown> = {}): Record<string, unknown> {
  return {
    source: 't3code',
    v: 1,
    type: 'context',
    theme: 'dark',
    projectPath: 'C:\\repo',
    ...overrides,
  };
}

describe('embed config parsing', () => {
  test('accepts the contract config and normalises origins', () => {
    const parsed = parseEmbedConfig({
      host: 't3',
      v: 1,
      parentOrigins: ['T3CODE://App/', 't3code://app'],
    });
    expect(parsed).toEqual({ host: 't3', v: 1, parentOrigins: ['t3code://app'] });
  });

  test('malformed config means not embedded', () => {
    expect(parseEmbedConfig(null)).toBeNull();
    expect(parseEmbedConfig('t3')).toBeNull();
    expect(parseEmbedConfig({ v: 1, parentOrigins: ['t3code://app'] })).toBeNull();
    expect(parseEmbedConfig({ host: 'other', v: 1, parentOrigins: ['t3code://app'] })).toBeNull();
    expect(parseEmbedConfig({ host: 't3', v: 2, parentOrigins: ['t3code://app'] })).toBeNull();
    expect(parseEmbedConfig({ host: 't3', v: 1, parentOrigins: [] })).toBeNull();
    expect(parseEmbedConfig({ host: 't3', v: 1, parentOrigins: 't3code://app' })).toBeNull();
    expect(parseEmbedConfig({ host: 't3', v: 1, parentOrigins: ['*'] })).toBeNull();
    expect(parseEmbedConfig({ host: 't3', v: 1, parentOrigins: ['t3code://app/path'] })).toBeNull();
    expect(parseEmbedConfig({ host: 't3', v: 1, parentOrigins: [42] })).toBeNull();
  });

  test('normalizeEmbedOrigin rejects wildcard, paths and non-strings', () => {
    expect(normalizeEmbedOrigin('*')).toBeNull();
    expect(normalizeEmbedOrigin('null')).toBeNull();
    expect(normalizeEmbedOrigin('https://x.test/a')).toBeNull();
    expect(normalizeEmbedOrigin(1)).toBeNull();
    expect(normalizeEmbedOrigin('http://localhost:5173')).toBe('http://localhost:5173');
  });

  test('isEmbedded reads window.__FABRIK_EMBED__ and isChatAvailable mirrors it', () => {
    setEmbedConfig(undefined);
    expect(isEmbedded()).toBe(false);
    expect(isChatAvailable()).toBe(true);

    setEmbedConfig(validConfig);
    expect(isEmbedded()).toBe(true);
    expect(isChatAvailable()).toBe(false);

    setEmbedConfig({ host: 't3', v: 1, parentOrigins: ['bad'] });
    expect(isEmbedded()).toBe(false);
    expect(isChatAvailable()).toBe(true);
  });
});

describe('embed context message shape', () => {
  test('accepts a valid context', () => {
    expect(parseEmbedContextMessage(contextMessage())).toEqual({
      theme: 'dark',
      projectPath: 'C:\\repo',
    });
    expect(parseEmbedContextMessage(contextMessage({ projectPath: null }))).toEqual({
      theme: 'dark',
      projectPath: null,
    });
  });

  test('rejects wrong source, version, type and shape', () => {
    expect(parseEmbedContextMessage(null)).toBeNull();
    expect(parseEmbedContextMessage([])).toBeNull();
    expect(parseEmbedContextMessage(contextMessage({ source: 'fabrik' }))).toBeNull();
    expect(parseEmbedContextMessage(contextMessage({ v: 2 }))).toBeNull();
    expect(parseEmbedContextMessage(contextMessage({ type: 'ready' }))).toBeNull();
    expect(parseEmbedContextMessage(contextMessage({ theme: 'system' }))).toBeNull();
    expect(parseEmbedContextMessage(contextMessage({ projectPath: 42 }))).toBeNull();
    expect(parseEmbedContextMessage(contextMessage({ projectPath: undefined }))).toBeNull();
  });
});

describe('embed bridge', () => {
  test('does nothing when not embedded', () => {
    setEmbedConfig(undefined);
    const bridge = createFakeBridge();
    let calls = 0;
    const stop = startEmbedBridge({
      onContext: () => {
        calls += 1;
      },
      host: bridge.host,
    });
    expect(bridge.listenerCount()).toBe(0);
    expect(bridge.sent).toEqual([]);
    bridge.emit({ data: contextMessage(), origin: 't3code://app', source: bridge.parent });
    expect(calls).toBe(0);
    stop();
  });

  test('sends ready once with an explicit target origin and cleans up', () => {
    setEmbedConfig(validConfig);
    const bridge = createFakeBridge();
    const stop = startEmbedBridge({ onContext: () => {}, host: bridge.host });
    expect(bridge.listenerCount()).toBe(1);
    expect(bridge.sent).toEqual([
      {
        message: { source: 'fabrik', v: 1, type: 'ready' },
        targetOrigin: 't3code://app',
      },
    ]);
    for (const entry of bridge.sent) {
      expect(entry.targetOrigin).not.toBe('*');
    }
    stop();
    expect(bridge.listenerCount()).toBe(0);
  });

  test('applies valid parent contexts and ignores wrong origin, source or shape', () => {
    setEmbedConfig(validConfig);
    const bridge = createFakeBridge();
    const seen: EmbedContextUpdate[] = [];
    const stop = startEmbedBridge({ onContext: (ctx) => seen.push(ctx), host: bridge.host });

    // Wrong origin
    bridge.emit({ data: contextMessage(), origin: 'https://evil.example', source: bridge.parent });
    // Wrong source (not the parent window)
    bridge.emit({ data: contextMessage(), origin: 't3code://app', source: {} });
    // Wrong shape
    bridge.emit({
      data: contextMessage({ source: 'fabrik' }),
      origin: 't3code://app',
      source: bridge.parent,
    });
    bridge.emit({
      data: contextMessage({ theme: 'neon' }),
      origin: 't3code://app',
      source: bridge.parent,
    });
    expect(seen).toEqual([]);

    // Valid message
    bridge.emit({
      data: contextMessage({ theme: 'light', projectPath: '/repo/a' }),
      origin: 't3code://app',
      source: bridge.parent,
    });
    expect(seen).toEqual([{ theme: 'light', projectPath: '/repo/a' }]);

    // Repeated identical context is ignored
    bridge.emit({
      data: contextMessage({ theme: 'light', projectPath: '/repo/a' }),
      origin: 't3code://app',
      source: bridge.parent,
    });
    // Same context with different Windows case/slashes is also identical
    bridge.emit({
      data: contextMessage({ theme: 'light', projectPath: '/repo/a/' }),
      origin: 't3code://app',
      source: bridge.parent,
    });
    expect(seen).toEqual([{ theme: 'light', projectPath: '/repo/a' }]);

    // A theme-only change carries the theme and never re-sends the project
    bridge.emit({
      data: contextMessage({ theme: 'dark', projectPath: '/repo/a' }),
      origin: 't3code://app',
      source: bridge.parent,
    });
    expect(seen).toHaveLength(2);
    expect(seen[1]).toEqual({ theme: 'dark' });

    // A project-only change carries the path and never re-sends the theme
    bridge.emit({
      data: contextMessage({ theme: 'dark', projectPath: '/repo/b' }),
      origin: 't3code://app',
      source: bridge.parent,
    });
    expect(seen).toHaveLength(3);
    expect(seen[2]).toEqual({ projectPath: '/repo/b' });

    // Clearing the project is delivered once; repeating it is ignored
    bridge.emit({
      data: contextMessage({ theme: 'dark', projectPath: null }),
      origin: 't3code://app',
      source: bridge.parent,
    });
    bridge.emit({
      data: contextMessage({ theme: 'dark', projectPath: null }),
      origin: 't3code://app',
      source: bridge.parent,
    });
    expect(seen).toHaveLength(4);
    expect(seen[3]).toEqual({ projectPath: null });

    // Theme and project changing together are delivered together
    bridge.emit({
      data: contextMessage({ theme: 'light', projectPath: '/repo/c' }),
      origin: 't3code://app',
      source: bridge.parent,
    });
    expect(seen).toHaveLength(5);
    expect(seen[4]).toEqual({ theme: 'light', projectPath: '/repo/c' });

    stop();
  });

  test('stops delivering after cleanup', () => {
    setEmbedConfig(validConfig);
    const bridge = createFakeBridge();
    let calls = 0;
    const stop = startEmbedBridge({
      onContext: () => {
        calls += 1;
      },
      host: bridge.host,
    });
    stop();
    bridge.emit({ data: contextMessage(), origin: 't3code://app', source: bridge.parent });
    expect(calls).toBe(0);
  });

  test('sendEmbedOpenThread posts with explicit origin and validates the id', () => {
    setEmbedConfig(validConfig);
    const bridge = createFakeBridge();
    expect(sendEmbedOpenThread('  thread-1  ', bridge.host)).toBe(true);
    expect(bridge.sent).toEqual([
      {
        message: { source: 'fabrik', v: 1, type: 'open-thread', threadId: 'thread-1' },
        targetOrigin: 't3code://app',
      },
    ]);
    expect(sendEmbedOpenThread('   ', bridge.host)).toBe(false);
    setEmbedConfig(undefined);
    expect(sendEmbedOpenThread('thread-1', bridge.host)).toBe(false);
  });
});

describe('sendEmbedProject', () => {
  test('posts project with explicit parent origin only when embedded and non-empty', () => {
    setEmbedConfig(validConfig);
    const bridge = createFakeBridge();
    expect(sendEmbedProject(' C:\\Repo ', bridge.host)).toBe(true);
    expect(bridge.sent).toEqual([
      {
        message: { source: 'fabrik', v: 1, type: 'project', projectPath: 'C:\\Repo' },
        targetOrigin: 't3code://app',
      },
    ]);
    expect(sendEmbedProject('  ', bridge.host)).toBe(false);
    setEmbedConfig(undefined);
    expect(sendEmbedProject('C:\\Repo', bridge.host)).toBe(false);
  });
});

describe('project matching', () => {
  test('matches known project ignoring Windows case and slash direction', () => {
    const known = ['C:\\Arbeit\\Fabrik', '/home/me/repo'];
    expect(matchKnownProject('c:/arbeit/fabrik', known)).toBe('C:\\Arbeit\\Fabrik');
    expect(matchKnownProject('C:\\Arbeit\\FABRIK\\', known)).toBe('C:\\Arbeit\\Fabrik');
    expect(matchKnownProject('/home/me/repo', known)).toBe('/home/me/repo');
    expect(matchKnownProject('/HOME/me/repo', known)).toBeNull();
  });

  test('returns null for unknown or empty paths', () => {
    expect(matchKnownProject('C:\\unknown', ['C:\\Arbeit\\Fabrik'])).toBeNull();
    expect(matchKnownProject(null, ['C:\\Arbeit\\Fabrik'])).toBeNull();
    expect(matchKnownProject('', ['C:\\Arbeit\\Fabrik'])).toBeNull();
  });
});
