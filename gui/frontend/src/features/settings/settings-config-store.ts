import { Events } from '@wailsio/runtime';
import { createRoot, createSignal } from 'solid-js';
import { toast } from 'solid-sonner';
import { api } from '../../lib/api';
import { invalidateCanvasACPQueries } from '../../lib/queries';
import { createAsyncDecisionPreset } from '../../lib/decision-machine';
import {
  dispatchCanvasACPConfigChanged,
  type CanvasACPDiscovery,
  type CanvasConfigPublic,
} from '../../types/canvas';
import type { BuildOrchestrationSavePatch } from './build-orchestration-card';
import type { DecisionModelSavePatch } from './decision-models-card';
import { HOME_EVENT_CHANGED } from '../../types/home';
import { createSerializedSaveMachine } from './providers-machines';
import {
  PROVIDERS,
  buildProviderList,
  createDefaultCanvasConfig,
  discoveryFor,
  toSaveRequest,
  type SaveRequestShape,
} from './settings-config-schema';

export { PROVIDERS, buildProviderList, createDefaultCanvasConfig, discoveryFor };

export interface CompressionSavePatch {
  readonly in_enabled: boolean;
  readonly in_mode: string;
  readonly out_enabled: boolean;
  readonly out_mode: string;
}

export interface RtkSavePatch {
  readonly enabled: boolean;
  readonly auto_rewrite_workflows: boolean;
  readonly ultra_compact: boolean;
  readonly binary_path: string;
}

export interface SettingsConfigStore {
  readonly config: () => CanvasConfigPublic;
  readonly discovery: () => readonly CanvasACPDiscovery[] | null;
  readonly discovering: () => boolean;
  readonly loadError: () => string | null;
  readonly saveError: () => string | null;
  readonly saving: () => boolean;
  readonly setSaveError: (error: string | null) => void;
  readonly ensureLoaded: () => void;
  readonly refreshConfig: () => Promise<void>;
  readonly refreshDiscovery: () => Promise<void>;
  readonly persistAcp: (
    mutate: (acp: SaveRequestShape['config']['acp']) => SaveRequestShape['config']['acp'],
  ) => Promise<boolean>;
  readonly persistBuild: (patch: BuildOrchestrationSavePatch) => Promise<boolean>;
  readonly persistDecision: (patch: DecisionModelSavePatch) => Promise<boolean>;
  readonly persistCompression: (patch: CompressionSavePatch) => Promise<boolean>;
  readonly persistRtk: (patch: RtkSavePatch) => Promise<boolean>;
  readonly resetDefaults: () => Promise<boolean>;
}

function createSettingsConfigStore(): SettingsConfigStore {
  let latestConfig = createDefaultCanvasConfig();
  const [config, setConfigSignal] = createSignal<CanvasConfigPublic>(latestConfig);
  const [discovery, setDiscovery] = createSignal<readonly CanvasACPDiscovery[] | null>(null);
  let loadedOnce = false;

  const setConfig = (next: CanvasConfigPublic): void => {
    latestConfig = next;
    setConfigSignal(next);
  };

  // The backend can mutate the config on its own (e.g. seeding model_access on first
  // model listing), so every full-config save must start from the backend's current
  // state rather than the cache. Falls back to the cache when the fetch fails
  // (offline / mock mode). Must be called inside saveMachine.enqueue.
  const freshConfigForSave = async (): Promise<CanvasConfigPublic> => {
    const res = await api.canvasGetConfig();
    if (res.isErr()) {
      return latestConfig;
    }
    setConfig(res.value);
    return res.value;
  };

  const configLoadMachine = createAsyncDecisionPreset<void, CanvasConfigPublic>({
    id: 'settings-config:load',
    run: async () => {
      const res = await api.canvasGetConfig();
      if (res.isErr()) {
        throw new Error(res.error.message);
      }
      return res.value;
    },
    onTransition: (entry, snap) => {
      if (entry.eventType === '$OK' && snap.context.data !== null) {
        setConfig(snap.context.data);
      }
    },
  });

  const discoveryMachine = createAsyncDecisionPreset<void, readonly CanvasACPDiscovery[]>({
    id: 'settings-config:discovery',
    run: async () => {
      const res = await api.canvasACPDiscovery();
      if (res.isErr()) {
        throw new Error(res.error.message);
      }
      return res.value;
    },
    onTransition: (entry, snap) => {
      if (entry.eventType === '$OK' && snap.context.data !== null) {
        setDiscovery(snap.context.data);
      }
    },
  });

  const saveMachine = createSerializedSaveMachine('settings-config:save');

  const refreshConfig = async (): Promise<void> => {
    configLoadMachine.send({ type: 'LOAD', input: undefined });
    await configLoadMachine.tryWaitFor(
      (snap) => snap.status !== 'loading' && snap.status !== 'revalidating',
    );
  };

  const refreshDiscovery = async (): Promise<void> => {
    discoveryMachine.send({ type: 'LOAD', input: undefined });
    await discoveryMachine.tryWaitFor(
      (snap) => snap.status !== 'loading' && snap.status !== 'revalidating',
    );
  };

  const ensureLoaded = (): void => {
    if (loadedOnce) return;
    loadedOnce = true;
    void refreshConfig();
    void refreshDiscovery();
  };

  const persistAcp: SettingsConfigStore['persistAcp'] = (mutate) =>
    saveMachine.enqueue(async () => {
      const base = toSaveRequest(await freshConfigForSave());
      const nextAcp = mutate(base.config.acp);
      const req = {
        config: {
          ...base.config,
          acp: nextAcp,
        },
        api_key_updates: {},
        clear_api_keys: {},
      };
      const res = await api.canvasSaveConfig(req);
      if (res.isErr()) {
        throw new Error(res.error.message);
      }
      setConfig(res.value);
      let nextDiscoverySnapshot: readonly CanvasACPDiscovery[] | null = null;
      setDiscovery((prev) => {
        if (prev === null) return prev;
        nextDiscoverySnapshot = prev.map((d) => {
          const prov = nextAcp.providers[d.provider];
          if (prov === undefined) return d;
          return {
            ...d,
            enabled: prov.enabled,
            is_default: nextAcp.default_provider === d.provider,
            default_model: prov.default_model !== '' ? prov.default_model : d.default_model,
            thinking_enabled: prov.thinking_enabled,
            thinking_level: prov.thinking_level,
            model_access: prov.model_access ?? d.model_access,
          };
        });
        return nextDiscoverySnapshot;
      });
      invalidateCanvasACPQueries();
      dispatchCanvasACPConfigChanged(nextDiscoverySnapshot);
    });

  const persistDecision: SettingsConfigStore['persistDecision'] = (patch) =>
    saveMachine.enqueue(async () => {
      const base = toSaveRequest(await freshConfigForSave());
      const models = { ...base.config.decision.models };
      if (patch.modelUpdate !== undefined) {
        const upd = patch.modelUpdate;
        const prev = models[upd.key] ?? {
          enabled: true,
          model_id: '',
          endpoint: '',
          api_key_env: '',
          api_key: '',
          noul_type1_threshold: 0.65,
          confidence_floor: 0.7,
          timeout_ms: 15000,
        };
        models[upd.key] = {
          enabled: upd.enabled ?? prev.enabled,
          model_id: upd.model_id ?? prev.model_id,
          endpoint: upd.endpoint ?? prev.endpoint,
          api_key_env: upd.api_key_env ?? prev.api_key_env,
          api_key: prev.api_key,
          noul_type1_threshold: upd.noul_type1_threshold ?? prev.noul_type1_threshold,
          confidence_floor: upd.confidence_floor ?? prev.confidence_floor,
          timeout_ms: upd.timeout_ms ?? prev.timeout_ms,
        };
      }
      const req = {
        config: {
          ...base.config,
          decision: {
            default_model: patch.default_model ?? base.config.decision.default_model,
            auto_fallback_to_local:
              patch.auto_fallback_to_local ?? base.config.decision.auto_fallback_to_local,
            models,
          },
          rubric: {
            ...base.config.rubric,
            auto_score_options_with_model:
              patch.auto_score_options_with_model ??
              base.config.rubric.auto_score_options_with_model,
          },
        },
        api_key_updates: patch.apiKeyUpdates ? { ...patch.apiKeyUpdates } : {},
        clear_api_keys: patch.clearApiKeys ? { ...patch.clearApiKeys } : {},
      };
      const res = await api.canvasSaveConfig(req);
      if (res.isErr()) {
        throw new Error(res.error.message);
      }
      setConfig(res.value);
    });

  const persistBuild: SettingsConfigStore['persistBuild'] = (patch) =>
    saveMachine.enqueue(async () => {
      const base = toSaveRequest(await freshConfigForSave());
      const req = {
        config: {
          ...base.config,
          build: {
            default_orchestrator: patch.default_orchestrator,
            default_subagents: [...patch.default_subagents],
            fast_subagent_model: patch.fast_subagent_model,
            subagent_models: { ...patch.subagent_models },
            subagent_pool: [...patch.subagent_pool],
            prefer_cross_provider: patch.prefer_cross_provider,
            max_retries: patch.max_retries,
          },
        },
        api_key_updates: {},
        clear_api_keys: {},
      };
      const res = await api.canvasSaveConfig(req);
      if (res.isErr()) {
        throw new Error(res.error.message);
      }
      setConfig(res.value);
      invalidateCanvasACPQueries();
      dispatchCanvasACPConfigChanged();
    });

  const persistCompression: SettingsConfigStore['persistCompression'] = (patch) =>
    saveMachine.enqueue(async () => {
      const base = toSaveRequest(await freshConfigForSave());
      const req = {
        config: {
          ...base.config,
          compression: {
            in_enabled: patch.in_enabled,
            in_mode: patch.in_mode,
            out_enabled: patch.out_enabled,
            out_mode: patch.out_mode,
          },
        },
        api_key_updates: {},
        clear_api_keys: {},
      };
      const res = await api.canvasSaveConfig(req);
      if (res.isErr()) {
        throw new Error(res.error.message);
      }
      setConfig(res.value);
    });

  const persistRtk: SettingsConfigStore['persistRtk'] = (patch) =>
    saveMachine.enqueue(async () => {
      const base = toSaveRequest(await freshConfigForSave());
      const req = {
        config: {
          ...base.config,
          rtk: {
            enabled: patch.enabled,
            auto_rewrite_workflows: patch.auto_rewrite_workflows,
            ultra_compact: patch.ultra_compact,
            binary_path: patch.binary_path,
          },
        },
        api_key_updates: {},
        clear_api_keys: {},
      };
      const res = await api.canvasSaveConfig(req);
      if (res.isErr()) {
        throw new Error(res.error.message);
      }
      setConfig(res.value);
      invalidateCanvasACPQueries();
      dispatchCanvasACPConfigChanged();
    });

  const resetDefaults = (): Promise<boolean> =>
    saveMachine.enqueue(async () => {
      const res = await api.canvasResetConfig();
      if (res.isErr()) {
        throw new Error(res.error.message);
      }
      setConfig(res.value);
      const disc = await api.canvasACPDiscovery();
      if (disc.isOk()) {
        setDiscovery(disc.value);
        invalidateCanvasACPQueries();
        dispatchCanvasACPConfigChanged(disc.value);
      } else {
        invalidateCanvasACPQueries();
        dispatchCanvasACPConfigChanged();
      }
      toast.success('Defaults restored');
    });

  try {
    Events.On(HOME_EVENT_CHANGED, () => {
      if (loadedOnce) {
        void refreshConfig();
      }
    });
  } catch {
    /* vite dev */
  }

  return {
    config,
    discovery,
    discovering: () =>
      discoveryMachine.status() === 'loading' || discoveryMachine.status() === 'revalidating',
    loadError: () => configLoadMachine.context().error,
    saveError: () => saveMachine.error(),
    saving: () => saveMachine.saving(),
    setSaveError: (error) => saveMachine.setError(error),
    ensureLoaded,
    refreshConfig,
    refreshDiscovery,
    persistAcp,
    persistBuild,
    persistDecision,
    persistCompression,
    persistRtk,
    resetDefaults,
  };
}

let cachedStore: SettingsConfigStore | null = null;

export function useSettingsConfigStore(): SettingsConfigStore {
  if (cachedStore === null) {
    cachedStore = createRoot(() => createSettingsConfigStore());
  }
  return cachedStore;
}

export function resetSettingsConfigStoreForTest(): void {
  cachedStore = null;
}
