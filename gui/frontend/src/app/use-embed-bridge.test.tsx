import { afterEach, describe, expect, spyOn, test } from 'bun:test';
import { createSignal } from 'solid-js';
import { render } from 'solid-js/web';
import { AppContext, type AppActions, type AppState } from '../context/app-context';
import { EMBED_CONFIG_KEY, type EmbedBridgeOptions, type EmbedContextUpdate } from '../lib/embed';
import { useEmbedBridge, type EmbedBridgeState } from './use-embed-bridge';

const testWindow = globalThis as unknown as { window: Record<string, unknown> };

function setEmbedded(embedded: boolean): void {
  if (embedded) {
    Reflect.set(testWindow.window, EMBED_CONFIG_KEY, {
      host: 't3',
      v: 1,
      parentOrigins: ['t3code://app'],
    });
  } else {
    Reflect.deleteProperty(testWindow.window, EMBED_CONFIG_KEY);
  }
}

afterEach(() => {
  setEmbedded(false);
});

const flush = (): Promise<void> => new Promise((resolve) => setTimeout(resolve, 0));

interface BridgeHarness {
  readonly emit: (update: EmbedContextUpdate) => void;
  readonly bridge: () => EmbedBridgeState;
  readonly currentRepo: () => string | null;
  readonly notice: () => string | null;
  readonly setCurrentRepoCalls: readonly string[];
  readonly pickByHand: (repo: string) => void;
  readonly hydrate: (repos: readonly string[]) => void;
  readonly dispose: () => void;
}

function mountBridge(initial: {
  readonly currentRepo?: string | null;
  readonly openTabs?: readonly string[];
  readonly recentRepos?: readonly string[];
  readonly hydrated?: boolean;
}): BridgeHarness {
  setEmbedded(true);
  const [currentRepo, setCurrentRepoSignal] = createSignal<string | null>(
    initial.currentRepo ?? null,
  );
  const [recentRepos, setRecentReposSignal] = createSignal<readonly { path: string }[]>(
    (initial.recentRepos ?? []).map((path) => ({ path })),
  );
  const [openTabs, setOpenTabsSignal] = createSignal<readonly string[]>(initial.openTabs ?? []);
  const [reposHydrated, setReposHydratedSignal] = createSignal(initial.hydrated ?? false);
  const [repoPickSeq, setRepoPickSeqSignal] = createSignal(0);
  const setCurrentRepoCalls: string[] = [];

  const state = {
    get currentRepo() {
      return currentRepo();
    },
    get recentRepos() {
      return recentRepos();
    },
    get openTabs() {
      return openTabs();
    },
    get reposHydrated() {
      return reposHydrated();
    },
    get repoPickSeq() {
      return repoPickSeq();
    },
  } as unknown as AppState;

  const actions = {
    setCurrentRepo: (repo: string): void => {
      setCurrentRepoCalls.push(repo);
      setCurrentRepoSignal(repo);
      setRepoPickSeqSignal((n) => n + 1);
    },
  } as unknown as AppActions;

  let onContext: ((update: EmbedContextUpdate) => void) | null = null;
  let bridge: EmbedBridgeState | undefined;

  function Probe() {
    bridge = useEmbedBridge({
      start: (options: EmbedBridgeOptions) => {
        onContext = options.onContext as (update: EmbedContextUpdate) => void;
        return () => {};
      },
    });
    return <div />;
  }

  const host = document.createElement('div');
  document.body.appendChild(host);
  const dispose = render(
    () => (
      <AppContext.Provider value={[state, actions] as const}>
        <Probe />
      </AppContext.Provider>
    ),
    host,
  );

  return {
    emit: (update) => onContext?.(update),
    bridge: () => {
      if (bridge === undefined) {
        throw new Error('bridge did not mount');
      }
      return bridge;
    },
    currentRepo,
    notice: () => bridge?.notice() ?? null,
    setCurrentRepoCalls,
    pickByHand: (repo) => {
      actions.setCurrentRepo(repo);
    },
    hydrate: (repos) => {
      setRecentReposSignal(repos.map((path) => ({ path })));
      setOpenTabsSignal((prev) => [...prev, ...repos]);
      setReposHydratedSignal(true);
    },
    dispose: () => {
      dispose();
      host.remove();
    },
  };
}

describe('useEmbedBridge project handling', () => {
  test('a theme-only context never touches the project the user picked by hand', async () => {
    const h = mountBridge({
      currentRepo: 'C:\\repo\\manual',
      openTabs: ['C:\\repo\\manual', 'C:\\repo\\a'],
      hydrated: true,
    });
    try {
      h.emit({ theme: 'dark', projectPath: 'C:\\repo\\a' });
      await flush();
      expect(h.currentRepo()).toBe('C:\\repo\\a');

      h.pickByHand('C:\\repo\\manual');
      const callsBefore = h.setCurrentRepoCalls.length;

      // Theme-only update: no projectPath field at all.
      h.emit({ theme: 'light' });
      await flush();

      expect(h.currentRepo()).toBe('C:\\repo\\manual');
      expect(h.setCurrentRepoCalls).toHaveLength(callsBefore);
    } finally {
      h.dispose();
    }
  });

  test('holds a pending project until repo hydration finishes, then switches once', async () => {
    const h = mountBridge({ hydrated: false });
    try {
      h.emit({ theme: 'dark', projectPath: 'C:\\repo\\late' });
      await flush();
      expect(h.notice()).toBeNull();
      expect(h.currentRepo()).toBeNull();
      expect(h.setCurrentRepoCalls).toEqual([]);

      h.hydrate(['C:\\repo\\late']);
      await flush();

      expect(h.currentRepo()).toBe('C:\\repo\\late');
      expect(h.notice()).toBeNull();
      expect(h.setCurrentRepoCalls).toEqual(['C:\\repo\\late']);
    } finally {
      h.dispose();
    }
  });

  test('a manual pick while hydrating drops the pending project', async () => {
    const h = mountBridge({ hydrated: false });
    try {
      h.emit({ theme: 'dark', projectPath: 'C:\\repo\\late' });
      await flush();

      h.pickByHand('C:\\repo\\manual');
      h.hydrate(['C:\\repo\\late', 'C:\\repo\\manual']);
      await flush();

      expect(h.currentRepo()).toBe('C:\\repo\\manual');
      expect(h.notice()).toBeNull();
      expect(h.setCurrentRepoCalls).toEqual(['C:\\repo\\manual']);
    } finally {
      h.dispose();
    }
  });

  test('a new projectPath from the host replaces the pending one', async () => {
    const h = mountBridge({ hydrated: false });
    try {
      h.emit({ theme: 'dark', projectPath: 'C:\\repo\\first' });
      h.emit({ theme: 'dark', projectPath: 'C:\\repo\\second' });
      await flush();

      h.hydrate(['C:\\repo\\first', 'C:\\repo\\second']);
      await flush();

      expect(h.currentRepo()).toBe('C:\\repo\\second');
      expect(h.notice()).toBeNull();
    } finally {
      h.dispose();
    }
  });

  test('null clears a pending project and any unknown-project notice', async () => {
    const h = mountBridge({ hydrated: false });
    try {
      h.emit({ theme: 'dark', projectPath: 'C:\\repo\\first' });
      h.emit({ theme: 'dark', projectPath: null });
      h.hydrate(['C:\\repo\\first']);
      await flush();
      expect(h.currentRepo()).toBeNull();
      expect(h.notice()).toBeNull();
    } finally {
      h.dispose();
    }

    const h2 = mountBridge({ hydrated: true, recentRepos: ['C:\\repo\\known'] });
    try {
      h2.emit({ theme: 'dark', projectPath: 'C:\\repo\\unknown' });
      await flush();
      expect(h2.notice()).toContain('C:\\repo\\unknown');
      h2.emit({ theme: 'dark', projectPath: null });
      await flush();
      expect(h2.notice()).toBeNull();
    } finally {
      h2.dispose();
    }
  });

  test('shows the unknown notice once hydration is complete and the path is not known', async () => {
    const h = mountBridge({ hydrated: true, recentRepos: ['C:\\repo\\known'] });
    try {
      h.emit({ theme: 'dark', projectPath: 'C:\\repo\\unknown' });
      await flush();
      expect(h.notice()).toContain('C:\\repo\\unknown');
      expect(h.setCurrentRepoCalls).toEqual([]);
    } finally {
      h.dispose();
    }
  });
});

describe('useEmbedBridge project messages', () => {
  test('a manual pick sends { type: "project" } and a host-driven switch does not', async () => {
    const post = spyOn(window, 'postMessage').mockImplementation(() => undefined);
    const h = mountBridge({ hydrated: true, recentRepos: ['C:\\repo\\a'] });
    try {
      h.emit({ theme: 'dark', projectPath: 'C:\\repo\\a' });
      await flush();
      expect(post).not.toHaveBeenCalledWith(
        { source: 'fabrik', v: 1, type: 'project', projectPath: 'C:\\repo\\a' },
        't3code://app',
      );

      h.pickByHand('C:\\repo\\manual');
      await flush();
      expect(post).toHaveBeenCalledWith(
        { source: 'fabrik', v: 1, type: 'project', projectPath: 'C:\\repo\\manual' },
        't3code://app',
      );
    } finally {
      post.mockRestore();
      h.dispose();
    }
  });
});
