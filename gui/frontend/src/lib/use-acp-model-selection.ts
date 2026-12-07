/**
 * Shared ACP provider + model discovery and persisted selection hook.
 * Reused by Build Queue (`TrackerView`) and enqueue flows without duplicating
 * discovery/model loading logic.
 */

import { createEffect, createMemo, createSignal, on, onCleanup, onMount } from 'solid-js';
import { STORAGE_BUILD_QUEUE_PREFS_KEY } from '../core/constants';
import { readString, writeString } from '../core/storage';
import type { ModelPickerOption } from '../features/chats/model-picker-popover';
import {
  CANVAS_ACP_CONFIG_CHANGED_EVENT,
  CANVAS_ACP_PROVIDERS,
  acpProviderLabel,
  isCanvasACPProvider,
  normalizeCanvasACPProvider,
  type CanvasACPDiscovery,
  type CanvasACPProvider,
} from '../types/canvas';
import { api } from './api';
import { queryClient } from './query-client';

export interface StoredACPModelSelection {
  readonly provider: string;
  readonly model: string;
}

export interface ACPModelSelection {
  readonly provider: () => CanvasACPProvider;
  readonly setProvider: (next: string) => void;
  readonly model: () => string;
  readonly setModel: (next: string) => void;
  readonly discovery: () => readonly CanvasACPDiscovery[];
  readonly providerOptions: () => readonly ModelPickerOption[];
  readonly modelOptions: () => readonly ModelPickerOption[];
  readonly modelsForProvider: (provider: string) => readonly ModelPickerOption[];
  readonly allProvidersDisabled: () => boolean;
  readonly noModels: () => boolean;
}

function normalizeProvider(value: string): CanvasACPProvider {
  return normalizeCanvasACPProvider(value);
}

function providerLabel(value: CanvasACPProvider): string {
  return acpProviderLabel(value);
}

/** Persisted envelope written by `saveZodPersisted`: `{version, status, context, savedAt}`. */
const ACP_SELECTION_VERSION = 1;
const ACP_DISCOVERY_STALE_MS = 30_000;
const ACP_DISCOVERY_QUERY_KEY = ['canvas', 'acpDiscovery'] as const;
const ACP_MODELS_QUERY_ROOT = ['canvas', 'models'] as const;

function modelsQueryKey(provider: CanvasACPProvider): readonly [string, string, CanvasACPProvider] {
  return ['canvas', 'models', provider];
}

function isRecord(value: unknown): value is Readonly<Record<string, unknown>> {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}

/**
 * Plain-JS read of the persisted selection. Same storage key, same envelope shape and same
 * legacy fallback as `loadZodPersistedOrLegacy`, without building Zod schemas on hot mount.
 */
function parseACPSelectionEnvelope(
  parsed: Readonly<Record<string, unknown>>,
): StoredACPModelSelection | null {
  const version = parsed['version'];
  const savedAt = parsed['savedAt'];
  const context = parsed['context'];
  if (typeof version !== 'number' || !Number.isInteger(version) || version < 1) {
    return null;
  }
  // Unknown versions have no migration path on this key, matching the Zod loader.
  if (version !== ACP_SELECTION_VERSION || parsed['status'] !== 'ready') {
    return null;
  }
  if (typeof savedAt !== 'number' || !Number.isFinite(savedAt) || !isRecord(context)) {
    return null;
  }
  const provider = context['provider'];
  const model = context['model'];
  if (typeof provider !== 'string' || typeof model !== 'string') {
    return null;
  }
  return { provider, model };
}

function parseLegacyACPSelection(
  raw: unknown,
  fallbackProvider: string,
): StoredACPModelSelection | null {
  if (!isRecord(raw)) {
    return null;
  }
  const provider =
    typeof raw['provider'] === 'string' && isCanvasACPProvider(raw['provider'])
      ? raw['provider']
      : fallbackProvider;
  const model = typeof raw['model'] === 'string' ? raw['model'].trim() : '';
  return { provider, model };
}

function readStoredACPSelection(
  storageKey: string,
  fallback: StoredACPModelSelection,
): StoredACPModelSelection {
  const raw = readString(storageKey, null);
  if (raw === null || raw.trim() === '') {
    return fallback;
  }
  let parsed: unknown;
  try {
    parsed = JSON.parse(raw);
  } catch {
    return fallback;
  }
  if (isRecord(parsed) && 'version' in parsed && 'context' in parsed) {
    return parseACPSelectionEnvelope(parsed) ?? fallback;
  }
  return parseLegacyACPSelection(parsed, fallback.provider) ?? fallback;
}

function writeStoredACPSelection(storageKey: string, value: StoredACPModelSelection): void {
  writeString(
    storageKey,
    JSON.stringify({
      version: ACP_SELECTION_VERSION,
      status: 'ready',
      context: value,
      savedAt: Date.now(),
    }),
  );
}

async function fetchDiscovery(): Promise<readonly CanvasACPDiscovery[]> {
  return queryClient.fetchQuery({
    queryKey: ACP_DISCOVERY_QUERY_KEY,
    queryFn: async (): Promise<readonly CanvasACPDiscovery[]> => {
      const res = await api.canvasACPDiscovery();
      if (res.isErr()) {
        throw new Error(res.error.message);
      }
      return res.value;
    },
    staleTime: ACP_DISCOVERY_STALE_MS,
    retry: false,
  });
}

async function fetchProviderModels(
  provider: CanvasACPProvider,
): Promise<readonly ModelPickerOption[]> {
  return queryClient.fetchQuery({
    queryKey: modelsQueryKey(provider),
    queryFn: async (): Promise<readonly ModelPickerOption[]> => {
      const res = await api.canvasListModels(provider);
      if (res.isErr()) {
        throw new Error(res.error.message);
      }
      return res.value.map((entry) => ({
        value: entry.id,
        label: entry.label,
        reasoningMode: entry.reasoning_mode,
        reasoningLevels: entry.reasoning_levels ?? undefined,
        family: entry.family,
        familyLabel: entry.family_label,
        reasoning: entry.reasoning,
      }));
    },
    staleTime: ACP_DISCOVERY_STALE_MS,
    retry: false,
  });
}

/** Drops cached discovery/models so the next `fetchQuery` re-reads the ACP config. */
function invalidateACPQueries(): void {
  void queryClient.invalidateQueries({ queryKey: ACP_DISCOVERY_QUERY_KEY });
  void queryClient.invalidateQueries({ queryKey: ACP_MODELS_QUERY_ROOT });
}

export function readPreferredBuildModel(): StoredACPModelSelection {
  const loaded = readStoredACPSelection(STORAGE_BUILD_QUEUE_PREFS_KEY, {
    provider: '',
    model: '',
  });
  return {
    provider: isCanvasACPProvider(loaded.provider) ? loaded.provider : '',
    model: loaded.model.trim(),
  };
}

export function writePreferredBuildModel(provider: string, model: string): void {
  writeStoredACPSelection(STORAGE_BUILD_QUEUE_PREFS_KEY, {
    provider: normalizeProvider(provider),
    model: model.trim(),
  });
}

export function createACPModelSelection(options?: {
  readonly storageKey?: string;
}): ACPModelSelection {
  const storageKey = options?.storageKey ?? STORAGE_BUILD_QUEUE_PREFS_KEY;
  const saved =
    storageKey !== ''
      ? readStoredACPSelection(storageKey, { provider: 'opencode', model: '' })
      : { provider: 'opencode', model: '' };
  const initialProvider: CanvasACPProvider = isCanvasACPProvider(saved.provider)
    ? saved.provider
    : 'opencode';
  const initialModel = saved.model.trim();

  const [provider, setProviderSignal] = createSignal<CanvasACPProvider>(initialProvider);
  const [model, setModelSignal] = createSignal<string>(initialModel);
  const [discovery, setDiscovery] = createSignal<readonly CanvasACPDiscovery[]>([]);
  const [modelsByProvider, setModelsByProvider] = createSignal<
    Readonly<Record<string, readonly ModelPickerOption[]>>
  >({});

  // Per-provider sequence: a fetch a newer one superseded can never commit its models.
  const modelsSeq = new Map<string, number>();
  const nextModelsSeq = (target: CanvasACPProvider): number => {
    const seq = (modelsSeq.get(target) ?? 0) + 1;
    modelsSeq.set(target, seq);
    return seq;
  };
  const isModelsStale = (target: CanvasACPProvider, seq: number): boolean =>
    (modelsSeq.get(target) ?? 0) !== seq;

  const persist = (prov: CanvasACPProvider, mod: string): void => {
    if (storageKey !== '') {
      writeStoredACPSelection(storageKey, { provider: prov, model: mod });
    }
  };

  const enabledProviders = createMemo<readonly CanvasACPDiscovery[]>(() =>
    discovery().filter((entry) => entry.enabled),
  );

  const allProvidersDisabled = createMemo<boolean>(
    () => discovery().length > 0 && enabledProviders().length === 0,
  );

  const providerOptions = createMemo<readonly ModelPickerOption[]>(() => {
    if (discovery().length === 0) {
      return CANVAS_ACP_PROVIDERS.map((entry) => ({
        value: entry,
        label: providerLabel(entry),
      }));
    }
    return enabledProviders()
      .filter((entry) => isCanvasACPProvider(entry.provider))
      .map((entry) => ({
        value: entry.provider,
        label: providerLabel(normalizeProvider(entry.provider)),
      }));
  });

  const modelsForProvider = (target: string): readonly ModelPickerOption[] =>
    modelsByProvider()[normalizeProvider(target)] ?? [];

  const modelOptions = createMemo<readonly ModelPickerOption[]>(() =>
    modelsForProvider(provider()),
  );

  const noModels = createMemo<boolean>(() => modelOptions().length === 0);

  const fetchModels = async (target: CanvasACPProvider): Promise<void> => {
    const seq = nextModelsSeq(target);
    const card = discovery().find((entry) => entry.provider === target);
    if (card !== undefined && !card.enabled) {
      if (isModelsStale(target, seq)) {
        return;
      }
      setModelsByProvider((prev) => ({ ...prev, [target]: [] }));
      if (provider() === target) {
        setModelSignal('');
      }
      return;
    }
    const listed = await fetchProviderModels(target).catch(() => null);
    if (isModelsStale(target, seq)) {
      return;
    }
    if (listed === null) {
      setModelsByProvider((prev) => ({ ...prev, [target]: [] }));
      return;
    }
    const mapped = listed;
    setModelsByProvider((prev) => ({ ...prev, [target]: mapped }));
    if (provider() === target) {
      const current = model();
      if (!mapped.some((entry) => entry.value === current)) {
        const def = card?.default_model ?? '';
        const hasDefault = def !== '' && mapped.some((entry) => entry.value === def);
        const nextModel = hasDefault ? def : (mapped[0]?.value ?? '');
        setModelSignal(nextModel);
        persist(target, nextModel);
      }
    }
  };

  const applyDiscovery = (list: readonly CanvasACPDiscovery[]): void => {
    setDiscovery(list);
    const enabled = list.filter((entry) => entry.enabled);
    const current = provider();
    const currentEnabled = enabled.some((entry) => entry.provider === current);
    if (enabled.length > 0 && !currentEnabled) {
      const fallback = enabled.find((entry) => entry.is_default) ?? enabled[0];
      if (fallback !== undefined && isCanvasACPProvider(fallback.provider)) {
        const next = normalizeProvider(fallback.provider);
        setProviderSignal(next);
        persist(next, model());
      }
    }
  };

  const refreshAll = async (): Promise<void> => {
    const discovered = await fetchDiscovery().catch(() => null);
    if (discovered !== null) {
      applyDiscovery(discovered);
    }
    const active = provider();
    // The active provider is fetched once: it is filtered out of the full provider sweep.
    const rest = CANVAS_ACP_PROVIDERS.filter((entry) => entry !== active);
    await Promise.all([fetchModels(active), ...rest.map((entry) => fetchModels(entry))]);
  };

  onMount(() => {
    void refreshAll();
    const onConfigChanged = (event: Event): void => {
      if (event instanceof CustomEvent && Array.isArray(event.detail)) {
        const entries = event.detail.filter(
          (entry): entry is CanvasACPDiscovery =>
            typeof entry === 'object' && entry !== null && 'provider' in entry,
        );
        applyDiscovery(entries);
        invalidateACPQueries();
        void Promise.all(CANVAS_ACP_PROVIDERS.map((entry) => fetchModels(entry)));
        return;
      }
      invalidateACPQueries();
      void refreshAll();
    };
    window.addEventListener(CANVAS_ACP_CONFIG_CHANGED_EVENT, onConfigChanged);
    onCleanup(() => {
      window.removeEventListener(CANVAS_ACP_CONFIG_CHANGED_EVENT, onConfigChanged);
    });
  });

  // `onMount` -> `refreshAll` owns the initial model load; this only reacts to later provider
  // changes, so a mount no longer fetches the active provider a second time.
  createEffect(
    on(
      provider,
      (active) => {
        if ((modelsByProvider()[active] ?? []).length === 0) {
          void fetchModels(active);
        }
      },
      { defer: true },
    ),
  );

  const setProvider = (next: string): void => {
    if (!isCanvasACPProvider(next)) {
      return;
    }
    setProviderSignal(next);
    const list = modelsForProvider(next);
    const card = discovery().find((entry) => entry.provider === next);
    const def = card?.default_model ?? '';
    const hasDefault = def !== '' && list.some((entry) => entry.value === def);
    const nextModel = hasDefault ? def : (list[0]?.value ?? '');
    setModelSignal(nextModel);
    persist(next, nextModel);
  };

  const setModel = (next: string): void => {
    const trimmed = next.trim();
    setModelSignal(trimmed);
    persist(provider(), trimmed);
  };

  return {
    provider,
    setProvider,
    model,
    setModel,
    discovery,
    providerOptions,
    modelOptions,
    modelsForProvider,
    allProvidersDisabled,
    noModels,
  };
}
