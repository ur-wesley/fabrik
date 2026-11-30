/**
 * Shared ACP provider + model discovery and persisted selection hook.
 * Reused by Build Queue (`TrackerView`) and enqueue flows without duplicating
 * discovery/model loading logic.
 */

import { createEffect, createMemo, createSignal, onCleanup, onMount } from 'solid-js';
import { z } from 'zod';
import { STORAGE_BUILD_QUEUE_PREFS_KEY } from '../core/constants';
import {
  loadZodPersistedOrLegacy,
  saveZodPersisted,
  type PersistenceConfig,
} from './decision-machine';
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

const ACPSelectionSchema = z.object({
  provider: z.string(),
  model: z.string(),
});

function acpSelectionConfig(
  storageKey: string,
): PersistenceConfig<'ready', StoredACPModelSelection> {
  return {
    storageKey,
    version: 1,
    statusSchema: z.literal('ready'),
    contextSchema: ACPSelectionSchema,
  };
}

const UnknownRecordSchema = z.record(z.string(), z.unknown());

function parseLegacyACPSelection(
  raw: unknown,
  fallbackProvider: CanvasACPProvider | '',
): StoredACPModelSelection | null {
  const parsed = UnknownRecordSchema.safeParse(raw);
  if (!parsed.success) {
    return null;
  }
  const rec = parsed.data;
  const provider =
    typeof rec['provider'] === 'string' && isCanvasACPProvider(rec['provider'])
      ? rec['provider']
      : fallbackProvider;
  const model = typeof rec['model'] === 'string' ? rec['model'].trim() : '';
  return { provider, model };
}

export function readPreferredBuildModel(): StoredACPModelSelection {
  const loaded = loadZodPersistedOrLegacy<StoredACPModelSelection>({
    config: acpSelectionConfig(STORAGE_BUILD_QUEUE_PREFS_KEY),
    fallback: () => ({ provider: '', model: '' }),
    parseLegacy: (raw) => parseLegacyACPSelection(raw, ''),
  });
  return {
    provider: isCanvasACPProvider(loaded.provider) ? loaded.provider : '',
    model: loaded.model.trim(),
  };
}

export function writePreferredBuildModel(provider: string, model: string): void {
  saveZodPersisted(acpSelectionConfig(STORAGE_BUILD_QUEUE_PREFS_KEY), {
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
      ? loadZodPersistedOrLegacy<StoredACPModelSelection>({
          config: acpSelectionConfig(storageKey),
          fallback: () => ({ provider: 'opencode', model: '' }),
          parseLegacy: (raw) => parseLegacyACPSelection(raw, 'opencode'),
        })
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

  const persist = (prov: CanvasACPProvider, mod: string): void => {
    if (storageKey !== '') {
      saveZodPersisted(acpSelectionConfig(storageKey), { provider: prov, model: mod });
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
    const card = discovery().find((entry) => entry.provider === target);
    if (card !== undefined && !card.enabled) {
      setModelsByProvider((prev) => ({ ...prev, [target]: [] }));
      if (provider() === target) {
        setModelSignal('');
      }
      return;
    }
    const res = await api.canvasListModels(target);
    if (!res.isOk()) {
      setModelsByProvider((prev) => ({ ...prev, [target]: [] }));
      return;
    }
    const mapped: readonly ModelPickerOption[] = res.value.map((entry) => ({
      value: entry.id,
      label: entry.label,
      reasoningMode: entry.reasoning_mode,
      reasoningLevels: entry.reasoning_levels ?? undefined,
      family: entry.family,
      familyLabel: entry.family_label,
      reasoning: entry.reasoning,
    }));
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
    const res = await api.canvasACPDiscovery();
    if (res.isOk()) {
      applyDiscovery(res.value);
    }
    await Promise.all([
      fetchModels(provider()),
      ...CANVAS_ACP_PROVIDERS.map((entry) => fetchModels(entry)),
    ]);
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
        void Promise.all(CANVAS_ACP_PROVIDERS.map((entry) => fetchModels(entry)));
        return;
      }
      void refreshAll();
    };
    window.addEventListener(CANVAS_ACP_CONFIG_CHANGED_EVENT, onConfigChanged);
    onCleanup(() => {
      window.removeEventListener(CANVAS_ACP_CONFIG_CHANGED_EVENT, onConfigChanged);
    });
  });

  createEffect(() => {
    const active = provider();
    if ((modelsByProvider()[active] ?? []).length === 0) {
      void fetchModels(active);
    }
  });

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
