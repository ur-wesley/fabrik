import { fromPromise } from '@ur-wesley/ts-prelude/result';
import { afterEach, beforeEach, describe, expect, spyOn, test } from 'bun:test';
import { createRoot } from 'solid-js';
import { api } from './api';
import { queryClient } from './query-client';
import { fabrikKeys, fetchCanvasModels } from './queries';
import { createACPModelSelection, type ACPModelSelection } from './use-acp-model-selection';
import {
  CANVAS_ACP_CONFIG_CHANGED_EVENT,
  type CanvasACPDiscovery,
  type CanvasModel,
} from '../types/canvas';

function okResult<T>(value: T) {
  return fromPromise(Promise.resolve(value), (err) =>
    err instanceof Error ? err : new Error(String(err)),
  );
}

function makeDiscoveryEntry(
  provider: string,
  overrides: Partial<CanvasACPDiscovery> = {},
): CanvasACPDiscovery {
  return {
    provider,
    binary: provider,
    installed: true,
    version: '1.0',
    models_count: 1,
    total_models_count: 1,
    fallback: false,
    enabled: true,
    is_default: false,
    thinking_enabled: true,
    thinking_level: 'auto',
    model_access: 'all',
    capabilities: {
      queued_messages: true,
      active_steering: true,
      interrupt_turn: true,
      interactive_ask: true,
      interactive_questions: true,
      native_fork: false,
      compact: true,
      non_code_tool_boundary: true,
      strong_terminal_status: false,
      resume_session: true,
    },
    available_models: [],
    ...overrides,
  };
}

function makeModel(id: string, label?: string): CanvasModel {
  return { id, label: label ?? id } as CanvasModel;
}

async function waitFor<T>(probe: () => T | null | undefined, timeoutMs = 3000): Promise<T> {
  const started = Date.now();
  for (;;) {
    const value = probe();
    if (value !== null && value !== undefined) {
      return value;
    }
    if (Date.now() - started > timeoutMs) {
      throw new Error('Timed out waiting for condition');
    }
    await new Promise((resolve) => setTimeout(resolve, 10));
  }
}

const spies: { mockRestore: () => void }[] = [];
const disposers: (() => void)[] = [];
let storageSeq = 0;

function uniqueStorageKey(prefix: string): string {
  storageSeq += 1;
  return `test.acp.${prefix}.${storageSeq}.v1`;
}

function mountSelection(storageKey: string): ACPModelSelection {
  let captured: ACPModelSelection | undefined;
  const dispose = createRoot((d) => {
    captured = createACPModelSelection(storageKey === '' ? { storageKey: '' } : { storageKey });
    return d;
  });
  if (captured === undefined) {
    throw new Error('failed to create ACP selection');
  }
  disposers.push(dispose);
  return captured;
}

function writeEnvelope(storageKey: string, provider: string, model: string): void {
  localStorage.setItem(
    storageKey,
    JSON.stringify({
      version: 1,
      status: 'ready',
      context: { provider, model },
      savedAt: Date.now(),
    }),
  );
}

function readEnvelope(storageKey: string): { provider: string; model: string } | null {
  const raw = localStorage.getItem(storageKey);
  if (raw === null) {
    return null;
  }
  try {
    const parsed = JSON.parse(raw) as {
      context?: { provider?: unknown; model?: unknown };
    };
    const provider = parsed.context?.provider;
    const model = parsed.context?.model;
    if (typeof provider === 'string' && typeof model === 'string') {
      return { provider, model };
    }
    return null;
  } catch {
    return null;
  }
}

beforeEach(() => {
  queryClient.clear();
});

afterEach(() => {
  for (const dispose of disposers.splice(0)) {
    dispose();
  }
  for (const spy of spies.splice(0)) {
    spy.mockRestore();
  }
  queryClient.clear();
});

describe('use-acp-model-selection shared cache contract', () => {
  test('stores raw CanvasModel[] in the shared cache while exposing mapped options', async () => {
    const storageKey = uniqueStorageKey('shared');
    const claudeModels = [makeModel('claude-a', 'Claude A'), makeModel('claude-b', 'Claude B')];
    const opencodeModels = [makeModel('opencode-a', 'OpenCode A')];
    spies.push(
      spyOn(api, 'canvasACPDiscovery').mockImplementation(() =>
        okResult([
          makeDiscoveryEntry('opencode', {
            is_default: true,
            default_model: 'opencode-a',
          }),
          makeDiscoveryEntry('claude', { default_model: 'claude-a' }),
        ]),
      ),
      spyOn(api, 'canvasListModels').mockImplementation((provider: string) =>
        okResult(provider === 'claude' ? claudeModels : opencodeModels),
      ),
    );

    const acp = mountSelection(storageKey);
    const cached = await waitFor(() =>
      queryClient.getQueryData<readonly CanvasModel[]>(fabrikKeys.canvas.acpModels('claude')),
    );
    expect(cached.length).toBe(2);
    const first = cached[0];
    expect(first).toBeDefined();
    expect(first?.id).toBe('claude-a');
    expect((first as unknown as Record<string, unknown>)['value']).toBeUndefined();

    acp.setProvider('claude');
    const options = await waitFor(() =>
      acp.modelOptions().length > 0 ? acp.modelOptions() : null,
    );
    expect(options[0]?.value).toBe('claude-a');

    const listed = await fetchCanvasModels('claude');
    expect(listed[0]?.id).toBe('claude-a');
  });

  test('reads pre-populated shared cache without refetching opencode models', async () => {
    const storageKey = uniqueStorageKey('reverse');
    const opencodeModels = [makeModel('opencode-a', 'OpenCode A')];
    const calls: string[] = [];
    spies.push(
      spyOn(api, 'canvasACPDiscovery').mockImplementation(() =>
        okResult([
          makeDiscoveryEntry('opencode', {
            is_default: true,
            default_model: 'opencode-a',
          }),
        ]),
      ),
      spyOn(api, 'canvasListModels').mockImplementation((provider: string) => {
        calls.push(provider);
        if (provider === 'opencode') {
          return okResult(opencodeModels);
        }
        return okResult([]);
      }),
    );

    await fetchCanvasModels('opencode');
    const opencodeCallsBefore = calls.filter((entry) => entry === 'opencode').length;
    expect(opencodeCallsBefore).toBe(1);

    const acp = mountSelection(storageKey);
    const options = await waitFor(() =>
      acp.modelOptions().length > 0 ? acp.modelOptions() : null,
    );
    expect(options[0]?.value).toBe('opencode-a');

    const opencodeCallsAfter = calls.filter((entry) => entry === 'opencode').length;
    expect(opencodeCallsAfter).toBe(1);
  });

  test('falls back to claude without persisting the opencode model id', async () => {
    const storageKey = uniqueStorageKey('fallback');
    writeEnvelope(storageKey, 'opencode', 'opencode-model-1');
    spies.push(
      spyOn(api, 'canvasACPDiscovery').mockImplementation(() =>
        okResult([
          makeDiscoveryEntry('opencode', { enabled: false }),
          makeDiscoveryEntry('claude', {
            enabled: true,
            is_default: true,
            default_model: 'claude-model-1',
          }),
        ]),
      ),
      spyOn(api, 'canvasListModels').mockImplementation((provider: string) => {
        if (provider === 'claude') {
          return okResult([makeModel('claude-model-1'), makeModel('claude-model-2')]);
        }
        return okResult([makeModel('opencode-model-1')]);
      }),
    );

    const acp = mountSelection(storageKey);
    await waitFor(() => (acp.provider() === 'claude' ? true : null));
    const finalModel = await waitFor(() => (acp.model() !== '' ? acp.model() : null));
    expect(finalModel).not.toBe('opencode-model-1');
    expect(finalModel).toBe('claude-model-1');

    const stored = readEnvelope(storageKey);
    expect(stored?.provider).toBe('claude');
    expect(stored?.model).not.toBe('opencode-model-1');
  });

  test('a failed model read is retried instead of being cached as empty', async () => {
    const storageKey = uniqueStorageKey('retry');
    let failOpencode = true;
    spies.push(
      spyOn(api, 'canvasACPDiscovery').mockImplementation(() =>
        okResult([
          makeDiscoveryEntry('opencode', {
            is_default: true,
            default_model: 'opencode-a',
          }),
          makeDiscoveryEntry('claude', { default_model: 'claude-a' }),
        ]),
      ),
      spyOn(api, 'canvasListModels').mockImplementation((provider: string) => {
        if (provider === 'claude') {
          return okResult([makeModel('claude-a')]);
        }
        return failOpencode
          ? fromPromise(Promise.reject(new Error('probe failed')), (err) =>
              err instanceof Error ? err : new Error(String(err)),
            )
          : okResult([makeModel('opencode-a')]);
      }),
    );

    const acp = mountSelection(storageKey);
    await waitFor(() => (!acp.isProviderLoading('opencode') ? true : null));
    await waitFor(() => (acp.providerOptions().length === 2 ? true : null));
    expect(acp.modelOptions()).toEqual([]);

    // The failure left the provider empty but not "loaded": switching to it later refetches.
    acp.setProvider('claude');
    const claude = await waitFor(() => (acp.modelOptions().length > 0 ? acp.modelOptions() : null));
    expect(claude[0]?.value).toBe('claude-a');

    failOpencode = false;
    acp.setProvider('opencode');
    const opencode = await waitFor(() =>
      acp.modelOptions().length > 0 ? acp.modelOptions() : null,
    );
    expect(opencode[0]?.value).toBe('opencode-a');
  });

  test('config-changed event invalidates cached models and reloads fresh models', async () => {
    const storageKey = uniqueStorageKey('config');
    let version: 'v1' | 'v2' = 'v1';
    spies.push(
      spyOn(api, 'canvasACPDiscovery').mockImplementation(() =>
        okResult([
          makeDiscoveryEntry('opencode', {
            is_default: true,
            default_model: version === 'v1' ? 'fresh-v1' : 'fresh-v2',
          }),
        ]),
      ),
      spyOn(api, 'canvasListModels').mockImplementation(() =>
        okResult(version === 'v1' ? [makeModel('fresh-v1')] : [makeModel('fresh-v2')]),
      ),
    );

    const acp = mountSelection(storageKey);
    await waitFor(() => {
      const cached = queryClient.getQueryData<readonly CanvasModel[]>(
        fabrikKeys.canvas.acpModels('opencode'),
      );
      return cached?.[0]?.id === 'fresh-v1' ? true : null;
    });
    expect(acp.modelOptions()[0]?.value).toBe('fresh-v1');

    version = 'v2';
    window.dispatchEvent(new CustomEvent(CANVAS_ACP_CONFIG_CHANGED_EVENT));
    await waitFor(() => {
      const cached = queryClient.getQueryData<readonly CanvasModel[]>(
        fabrikKeys.canvas.acpModels('opencode'),
      );
      return cached?.[0]?.id === 'fresh-v2' ? true : null;
    });
    await waitFor(() => (acp.modelOptions()[0]?.value === 'fresh-v2' ? true : null));
    expect(acp.modelOptions()[0]?.value).toBe('fresh-v2');
  });
});
