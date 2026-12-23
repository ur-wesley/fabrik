import { afterEach, beforeEach, describe, expect, it, spyOn } from 'bun:test';
import { createRoot, createSignal } from 'solid-js';
import { errAsync, ok, okAsync, ResultAsync, type Result } from '@ur-wesley/ts-prelude/result';
import { api } from '../../lib/api';
import { fabrikKeys, fetchCanvasModels, invalidateCanvasACPQueries } from '../../lib/queries';
import { queryClient } from '../../lib/query-client';
import {
  CANVAS_ACP_CONFIG_CHANGED_EVENT,
  type CanvasACPDiscovery,
  type CanvasACPProvider,
  type CanvasModel,
} from '../../types/canvas';
import { createChatAcpCatalog } from './use-chat-acp-catalog';
import { useChatCenterState } from './use-chat-center-state';
import { useChatStream } from './use-chat-stream';

const activeSpies: { mockRestore: () => void }[] = [];
const activeDisposers: (() => void)[] = [];

/**
 * The ACP catalog reads config, discovery and models through the query cache. Cancel first:
 * a fetch still in flight from this test would otherwise land in the next test's cache.
 */
async function resetCanvasQueries(): Promise<void> {
  await queryClient.cancelQueries({ queryKey: fabrikKeys.canvas.all });
  queryClient.removeQueries({ queryKey: fabrikKeys.canvas.all });
}

beforeEach(async () => {
  // `bun test` shares one process and one query client across files. A canvas entry cached by a
  // previous file (e.g. a provider's model list) is inside the 30 s stale window and would answer
  // this file's reads instead of its spies, so start every test from an empty canvas cache.
  await resetCanvasQueries();
});

afterEach(async () => {
  for (const dispose of activeDisposers.splice(0)) {
    dispose();
  }
  for (const spy of activeSpies.splice(0)) {
    spy.mockRestore();
  }
  await resetCanvasQueries();
});

async function flushMicrotasks(): Promise<void> {
  await Promise.resolve();
  await new Promise((resolve) => setTimeout(resolve, 10));
}

function discoveryCard(
  provider: CanvasACPProvider,
  defaultModel: string,
  overrides: Partial<CanvasACPDiscovery> = {},
): CanvasACPDiscovery {
  return {
    provider,
    enabled: true,
    is_default: provider === 'opencode',
    default_model: defaultModel,
    ...overrides,
  } as CanvasACPDiscovery;
}

function backendModels(ids: readonly string[]): CanvasModel[] {
  return ids.map((id) => ({ id, label: `${id} label` }));
}

/** An api read the test settles by hand. */
function deferred<T>(): {
  readonly resultAsync: ResultAsync<T, Error>;
  readonly resolve: (value: Result<T, Error>) => void;
} {
  let resolve!: (value: Result<T, Error>) => void;
  const promise = new Promise<Result<T, Error>>((settle) => {
    resolve = settle;
  });
  return { resultAsync: new ResultAsync(promise), resolve };
}

function mountCatalog(): {
  readonly state: ReturnType<typeof useChatCenterState>;
  readonly catalog: ReturnType<typeof createChatAcpCatalog>;
  readonly dispose: () => void;
} {
  let stateRef!: ReturnType<typeof useChatCenterState>;
  let catalogRef!: ReturnType<typeof createChatAcpCatalog>;
  const dispose = createRoot((rootDispose) => {
    const [sessionId] = createSignal<string | null>(null);
    const state = useChatCenterState({
      sessionId,
      sessionTitle: () => 'Test Chat',
      onDelete: () => undefined,
      onAutoTitle: () => undefined,
      onStreamingChange: () => undefined,
    });
    catalogRef = createChatAcpCatalog(state, sessionId, () => 'general');
    stateRef = state;
    return rootDispose;
  });
  activeDisposers.push(dispose);
  return {
    get state() {
      return stateRef;
    },
    get catalog() {
      return catalogRef;
    },
    dispose,
  };
}

describe('useChatAcpCatalog provider-keyed models', () => {
  it('shows no leaked models and a loading flag while the new provider fetch is pending', async () => {
    const cursorGate = deferred<CanvasModel[]>();
    activeSpies.push(
      spyOn(api, 'canvasListModels').mockImplementation((provider: string) =>
        provider === 'cursor'
          ? (cursorGate.resultAsync as never)
          : okAsync(backendModels(['opencode-a'])),
      ),
    );
    const h = mountCatalog();
    h.state.setDiscovery([
      discoveryCard('opencode', 'opencode-a'),
      discoveryCard('cursor', 'cursor-a'),
    ]);

    await h.catalog.fetchModels('opencode');
    await flushMicrotasks();
    expect(h.state.models().map((entry) => entry.id)).toEqual(['opencode-a']);
    expect(h.state.model()).toBe('opencode-a');

    h.state.setProvider('cursor');
    const pending = h.catalog.fetchModels('cursor');
    // The cursor list has not arrived: the picker must show nothing, never opencode's models.
    expect(h.state.models()).toEqual([]);
    expect(h.state.modelsLoading()).toBe(true);

    cursorGate.resolve(ok(backendModels(['cursor-a'])));
    await pending;
    await flushMicrotasks();

    expect(h.state.modelsLoading()).toBe(false);
    expect(h.state.modelsLoaded()).toBe(true);
    expect(h.state.models().map((entry) => entry.id)).toEqual(['cursor-a']);
    expect(h.state.model()).toBe('cursor-a');
  });

  it('ignores a slower earlier-provider response after switching to another provider', async () => {
    const opencodeGate = deferred<CanvasModel[]>();
    activeSpies.push(
      spyOn(api, 'canvasListModels').mockImplementation((provider: string) =>
        provider === 'opencode'
          ? (opencodeGate.resultAsync as never)
          : okAsync(backendModels(['claude-x'])),
      ),
    );
    const h = mountCatalog();
    h.state.setDiscovery([
      discoveryCard('opencode', 'opencode-a'),
      discoveryCard('claude', 'claude-x'),
    ]);

    const slow = h.catalog.fetchModels('opencode');
    h.state.setProvider('claude');
    await h.catalog.fetchModels('claude');
    await flushMicrotasks();
    expect(h.state.models().map((entry) => entry.id)).toEqual(['claude-x']);
    const settledModel = h.state.model();
    expect(settledModel).toBe('claude-x');

    opencodeGate.resolve(ok(backendModels(['opencode-a'])));
    await slow;
    await flushMicrotasks();

    expect(h.state.provider()).toBe('claude');
    expect(h.state.model()).toBe(settledModel);
    expect(h.state.models().map((entry) => entry.id)).toEqual(['claude-x']);
  });

  it('shows the previous provider models again immediately when switching back', async () => {
    activeSpies.push(
      spyOn(api, 'canvasListModels').mockImplementation((provider: string) =>
        provider === 'cursor'
          ? okAsync(backendModels(['cursor-a']))
          : okAsync(backendModels(['opencode-a'])),
      ),
    );
    const h = mountCatalog();
    h.state.setDiscovery([
      discoveryCard('opencode', 'opencode-a'),
      discoveryCard('cursor', 'cursor-a'),
    ]);

    await h.catalog.fetchModels('opencode');
    h.state.setProvider('cursor');
    await h.catalog.fetchModels('cursor');
    await flushMicrotasks();
    expect(h.state.models().map((entry) => entry.id)).toEqual(['cursor-a']);

    h.state.setProvider('opencode');
    expect(h.state.models().map((entry) => entry.id)).toEqual(['opencode-a']);
    expect(h.state.modelsLoading()).toBe(false);
  });
});

describe('useChatAcpCatalog dynamic t3 providers', () => {
  it('keeps every enabled discovery provider, including dynamic t3 providers', async () => {
    activeSpies.push(
      spyOn(api, 'canvasACPDiscovery').mockImplementation(() =>
        okAsync([
          discoveryCard('opencode', 'opencode-a', { enabled: false }),
          discoveryCard('codex', 'gpt-5-codex', { is_default: true }),
          discoveryCard('zed-agent', 'zed-1'),
          discoveryCard('disabled-x', 'x', { enabled: false }),
        ]),
      ),
    );
    const h = mountCatalog();
    await h.catalog.fetchDiscovery();
    await flushMicrotasks();

    expect(h.state.discovery().map((entry) => entry.provider)).toEqual([
      'opencode',
      'codex',
      'zed-agent',
      'disabled-x',
    ]);
    expect(h.state.provider()).toBe('codex');
    expect(h.state.providerOptions()).toEqual([
      { value: 'codex', label: 'Codex' },
      { value: 'zed-agent', label: 'Zed Agent' },
    ]);
  });

  it('fetches models for a dynamic provider and uses its discovery default', async () => {
    const listed: string[] = [];
    activeSpies.push(
      spyOn(api, 'canvasListModels').mockImplementation((provider: string) => {
        listed.push(provider);
        return provider === 'zed-agent'
          ? okAsync(backendModels(['zed-second', 'zed-default']))
          : okAsync(backendModels(['opencode-a']));
      }),
    );
    const h = mountCatalog();
    h.state.setDiscovery([discoveryCard('zed-agent', 'zed-default')]);
    h.state.setProvider('zed-agent');

    await h.catalog.fetchModels('zed-agent');
    await flushMicrotasks();

    expect(listed).toEqual(['zed-agent']);
    expect(h.state.models().map((entry) => entry.id)).toEqual(['zed-second', 'zed-default']);
    expect(h.state.model()).toBe('zed-default');
  });

  it('matches discovery cards through provider aliases such as claudeAgent', async () => {
    const listed: string[] = [];
    activeSpies.push(
      spyOn(api, 'canvasListModels').mockImplementation((provider: string) => {
        listed.push(provider);
        return okAsync(backendModels(['claude-first', 'claude-default']));
      }),
    );
    const h = mountCatalog();
    h.state.setDiscovery([discoveryCard('claudeAgent', 'claude-default')]);
    h.state.setProvider('claude');

    await h.catalog.fetchModels('claude');
    await flushMicrotasks();

    expect(listed).toEqual(['claude']);
    expect(h.state.model()).toBe('claude-default');
  });

  it('normalizes aliases when auto-selecting the default provider', () => {
    const h = mountCatalog();
    const list = [
      discoveryCard('opencode', 'opencode-a', { enabled: false }),
      discoveryCard('claudeAgent', 'claude-a', { is_default: true }),
    ];
    h.catalog.applyDiscovery(list);

    expect(h.state.discovery().map((entry) => entry.provider)).toEqual(['opencode', 'claudeAgent']);
    expect(h.state.provider()).toBe('claude');
    expect(h.state.providerOptions().map((entry) => entry.label)).toEqual(['Claude Code']);
  });
});

function mountStreamHarness(): {
  readonly state: ReturnType<typeof useChatCenterState>;
  readonly setScreen: (next: string) => void;
  readonly dispose: () => void;
} {
  let stateRef!: ReturnType<typeof useChatCenterState>;
  let setScreenRef!: (next: string) => void;
  const dispose = createRoot((rootDispose) => {
    const [sessionId] = createSignal<string | null>(null);
    const [screen, setScreen] = createSignal<string>('chats');
    const state = useChatCenterState({
      sessionId,
      sessionTitle: () => 'Test Chat',
      onDelete: () => undefined,
      onAutoTitle: () => undefined,
      onStreamingChange: () => undefined,
    });
    useChatStream({
      state,
      boardId: () => 'cb-1',
      repoPath: () => 'C:\\Arbeit\\fabrik',
      thoughtId: () => undefined,
      sessionId,
      sessionTitle: () => 'Test Chat',
      screen,
      scopeThoughtIds: () => undefined,
      initialAgent: () => 'general',
      onSessionCreated: () => undefined,
      onAutoTitle: () => undefined,
      onBoardMutated: () => undefined,
      onEventsSnapshot: () => undefined,
      onThinkingChange: async () => undefined,
      onAgentChange: async () => undefined,
    });
    stateRef = state;
    setScreenRef = setScreen;
    return rootDispose;
  });
  activeDisposers.push(dispose);
  return {
    get state() {
      return stateRef;
    },
    get setScreen() {
      return setScreenRef;
    },
    dispose,
  };
}

describe('useChatStream ACP config changed', () => {
  it('invalidates the ACP query cache and refetches models fresh, deferring while hidden', async () => {
    const listModels = spyOn(api, 'canvasListModels').mockImplementation(() =>
      okAsync(backendModels(['opencode-a'])),
    );
    activeSpies.push(
      listModels,
      spyOn(api, 'canvasGetConfig').mockImplementation(
        () => okAsync({ acp: { default_agent: 'general' } }) as never,
      ),
      spyOn(api, 'canvasACPDiscovery').mockImplementation(() =>
        okAsync([discoveryCard('opencode', 'opencode-a')]),
      ),
    );
    const h = mountStreamHarness();
    await flushMicrotasks();
    await flushMicrotasks();
    const baseline = listModels.mock.calls.length;
    expect(baseline).toBeGreaterThan(0);
    expect(h.state.models().map((entry) => entry.id)).toEqual(['opencode-a']);

    window.dispatchEvent(new CustomEvent<null>(CANVAS_ACP_CONFIG_CHANGED_EVENT, { detail: null }));
    await flushMicrotasks();
    await flushMicrotasks();
    expect(listModels.mock.calls.length).toBeGreaterThan(baseline);
    expect(h.state.models().map((entry) => entry.id)).toEqual(['opencode-a']);

    h.setScreen('graph');
    await flushMicrotasks();
    const whileHidden = listModels.mock.calls.length;
    window.dispatchEvent(new CustomEvent<null>(CANVAS_ACP_CONFIG_CHANGED_EVENT, { detail: null }));
    await flushMicrotasks();
    expect(listModels.mock.calls.length).toBe(whileHidden);

    h.setScreen('chats');
    await flushMicrotasks();
    await flushMicrotasks();
    expect(listModels.mock.calls.length).toBeGreaterThan(whileHidden);
  });
});

describe('useChatAcpCatalog failure handling', () => {
  it('leaves a provider unloaded after a failed read so a retry reloads it', async () => {
    let fail = true;
    activeSpies.push(
      spyOn(api, 'canvasListModels').mockImplementation(() =>
        fail ? errAsync(new Error('probe failed')) : okAsync(backendModels(['cursor-a'])),
      ),
    );
    const h = mountCatalog();
    h.state.setDiscovery([discoveryCard('cursor', 'cursor-a')]);
    h.state.setProvider('cursor');

    await h.catalog.fetchModels('cursor');
    await flushMicrotasks();
    expect(h.state.models()).toEqual([]);
    expect(h.state.modelsLoading()).toBe(false);
    expect(h.state.modelsLoaded()).toBe(false);

    fail = false;
    await h.catalog.fetchModels('cursor');
    await flushMicrotasks();
    expect(h.state.models().map((entry) => entry.id)).toEqual(['cursor-a']);
    expect(h.state.modelsLoaded()).toBe(true);
  });

  it('keeps the previous models when a refresh read fails', async () => {
    let fail = false;
    activeSpies.push(
      spyOn(api, 'canvasListModels').mockImplementation(() =>
        fail ? errAsync(new Error('probe failed')) : okAsync(backendModels(['cursor-a'])),
      ),
    );
    const h = mountCatalog();
    h.state.setDiscovery([discoveryCard('cursor', 'cursor-a')]);
    h.state.setProvider('cursor');

    await h.catalog.fetchModels('cursor');
    await flushMicrotasks();
    expect(h.state.models().map((entry) => entry.id)).toEqual(['cursor-a']);

    fail = true;
    await h.catalog.fetchModels('cursor', { fresh: true });
    await flushMicrotasks();
    expect(h.state.models().map((entry) => entry.id)).toEqual(['cursor-a']);
  });
});

describe('invalidateCanvasACPQueries', () => {
  it('evicts cached model lists so the next read is a fresh backend call', async () => {
    const listModels = spyOn(api, 'canvasListModels').mockImplementation(() =>
      okAsync(backendModels(['fresh-model'])),
    );
    activeSpies.push(listModels);
    queryClient.setQueryData(fabrikKeys.canvas.acpModels('cursor'), backendModels(['stale-model']));

    invalidateCanvasACPQueries();

    expect(queryClient.getQueryData(fabrikKeys.canvas.acpModels('cursor'))).toBeUndefined();
    const models = await fetchCanvasModels('cursor');
    expect(models.map((entry) => entry.id)).toEqual(['fresh-model']);
    expect(listModels.mock.calls.length).toBe(1);
  });
});
