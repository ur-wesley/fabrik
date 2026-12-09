import { createRoot, createSignal } from 'solid-js';
import { toast } from 'solid-sonner';
import { api } from '../../lib/api';
import { invalidateCanvasACPQueries } from '../../lib/queries';
import { createAsyncDecisionPreset } from '../../lib/decision-machine';
import { useProviderUsageStore } from '../../stores/provider-usage-store';
import {
  acpProviderLabel,
  dispatchCanvasACPConfigChanged,
  isCanvasACPProvider,
  type CanvasProviderActionResult,
  type CanvasProviderVersion,
} from '../../types/canvas';
import type { ProviderId } from './provider-config-helpers';
import { PROVIDERS, useSettingsConfigStore } from './settings-config-store';

export interface ProviderActionOutput {
  readonly success: boolean;
  readonly error?: string;
  readonly text: string;
}

type VersionsMap = Readonly<Partial<Record<ProviderId, CanvasProviderVersion>>>;
type BusyMap = Readonly<Partial<Record<ProviderId, boolean>>>;
type OutputMap = Readonly<Partial<Record<ProviderId, ProviderActionOutput>>>;

function toVersionMap(items: readonly CanvasProviderVersion[]): VersionsMap {
  const next: Partial<Record<ProviderId, CanvasProviderVersion>> = {};
  for (const item of items) {
    if (isCanvasACPProvider(item.provider)) {
      next[item.provider] = item;
    }
  }
  return next;
}

function isLoadingStatus(status: string): boolean {
  return status === 'loading' || status === 'revalidating';
}

async function refreshLinkedStores(): Promise<void> {
  const configStore = useSettingsConfigStore();
  const usageStore = useProviderUsageStore();
  await configStore.refreshDiscovery();
  void usageStore.refresh(true, false);
  invalidateCanvasACPQueries();
  dispatchCanvasACPConfigChanged(configStore.discovery());
}

export interface ProviderVersionsStore {
  readonly versions: () => VersionsMap;
  readonly versionFor: (provider: ProviderId) => CanvasProviderVersion | null;
  readonly checking: () => boolean;
  readonly error: () => string | null;
  readonly busyProvider: (provider: ProviderId) => boolean;
  readonly updatingAll: () => boolean;
  readonly outdatedProviders: () => readonly ProviderId[];
  readonly lastOutputFor: (provider: ProviderId) => ProviderActionOutput | null;
  readonly checkVersions: (force?: boolean) => Promise<void>;
  readonly installOrUpdate: (provider: ProviderId) => Promise<CanvasProviderActionResult | null>;
  readonly updateAll: () => Promise<readonly CanvasProviderActionResult[]>;
  readonly clearOutput: (provider: ProviderId) => void;
}

type ProviderVersionsStoreInternal = ProviderVersionsStore & {
  readonly resetForTest: () => void;
};

function createProviderVersionsStore(): ProviderVersionsStoreInternal {
  const [versions, setVersions] = createSignal<VersionsMap>({});
  const [busyMap, setBusyMap] = createSignal<BusyMap>({});
  const [outputMap, setOutputMap] = createSignal<OutputMap>({});

  const checkMachine = createAsyncDecisionPreset<boolean, readonly CanvasProviderVersion[]>({
    id: 'provider-versions:check',
    run: async (force) => {
      const res = await api.canvasCheckProviderVersions(force);
      if (res.isErr()) {
        throw new Error(res.error.message);
      }
      return res.value;
    },
    onTransition: (entry, snap) => {
      if (entry.eventType === '$OK' && snap.context.data !== null) {
        setVersions(toVersionMap(snap.context.data));
      }
    },
  });

  const actionMachine = createAsyncDecisionPreset<ProviderId, CanvasProviderActionResult>({
    id: 'provider-versions:action',
    run: async (provider) => {
      const res = await api.canvasInstallOrUpdateProvider(provider);
      if (res.isErr()) {
        throw new Error(res.error.message);
      }
      return res.value;
    },
  });

  const updateAllMachine = createAsyncDecisionPreset<void, readonly CanvasProviderActionResult[]>({
    id: 'provider-versions:update-all',
    run: async () => {
      const res = await api.canvasUpdateAllProviders();
      if (res.isErr()) {
        throw new Error(res.error.message);
      }
      return res.value;
    },
  });

  const applyActionResult = (res: CanvasProviderActionResult): void => {
    if (isCanvasACPProvider(res.provider)) {
      const pid = res.provider;
      setVersions((prev) => ({ ...prev, [pid]: res.status }));
      const errMsg = res.error ?? '';
      const rawText = res.output || errMsg;
      if (rawText !== '' || errMsg !== '') {
        setOutputMap((prev) => ({
          ...prev,
          [pid]: {
            success: res.success,
            error: errMsg !== '' ? errMsg : undefined,
            text: rawText,
          },
        }));
      }
    }
  };

  const clearOutput = (provider: ProviderId): void => {
    setOutputMap((prev) => {
      const next = { ...prev };
      delete next[provider];
      return next;
    });
  };

  const checkVersions = async (force = false): Promise<void> => {
    checkMachine.send({ type: 'LOAD', input: force });
    await checkMachine.tryWaitFor((snap) => !isLoadingStatus(snap.status));
  };

  const installOrUpdate = async (
    provider: ProviderId,
  ): Promise<CanvasProviderActionResult | null> => {
    setBusyMap((prev) => ({ ...prev, [provider]: true }));
    try {
      actionMachine.send({ type: 'LOAD', input: provider });
      await actionMachine.tryWaitFor((snap) => !isLoadingStatus(snap.status));
      const snap = actionMachine.snapshot();
      if (snap.context.error !== null) {
        const msg = snap.context.error;
        setOutputMap((prev) => ({ ...prev, [provider]: { success: false, text: msg } }));
        toast.error(`${acpProviderLabel(provider)} failed: ${msg}`);
        return null;
      }
      const res = snap.context.data;
      if (res === null) {
        return null;
      }
      applyActionResult(res);
      if (res.success) {
        const label = acpProviderLabel(provider);
        if (res.action === 'install') {
          const verSuffix = res.current_version ? ` (v${res.current_version})` : '';
          toast.success(`${label} installed${verSuffix}`);
        } else if (
          res.previous_version &&
          res.current_version &&
          res.previous_version !== res.current_version
        ) {
          toast.success(`${label} updated: v${res.previous_version} → v${res.current_version}`);
        } else {
          const verSuffix = res.current_version ? ` (v${res.current_version})` : '';
          toast.success(`${label} is up to date${verSuffix}`);
        }
      } else {
        toast.error(
          `${acpProviderLabel(provider)} ${res.action} failed: ${res.error || 'unknown error'}`,
        );
      }
      await Promise.all([checkVersions(true), refreshLinkedStores()]);
      return res;
    } finally {
      setBusyMap((prev) => ({ ...prev, [provider]: false }));
    }
  };

  const outdatedProviders = (): readonly ProviderId[] => {
    const map = versions();
    return PROVIDERS.map((p) => p.id).filter((id) => map[id]?.update_available === true);
  };

  const updateAll = async (): Promise<readonly CanvasProviderActionResult[]> => {
    const targets = outdatedProviders();
    if (targets.length === 0) {
      toast.info('All installed providers are already up to date');
      return [];
    }
    const pendingBusy: Partial<Record<ProviderId, boolean>> = {};
    for (const pid of targets) {
      pendingBusy[pid] = true;
    }
    setBusyMap((prev) => ({ ...prev, ...pendingBusy }));
    try {
      updateAllMachine.send({ type: 'LOAD', input: undefined });
      await updateAllMachine.tryWaitFor((snap) => !isLoadingStatus(snap.status));
      const snap = updateAllMachine.snapshot();
      if (snap.context.error !== null) {
        toast.error(`Update all failed: ${snap.context.error}`);
        return [];
      }
      const results = snap.context.data ?? [];
      let succeeded = 0;
      let failed = 0;
      for (const item of results) {
        applyActionResult(item);
        if (item.success) succeeded += 1;
        else failed += 1;
      }
      if (failed === 0 && succeeded > 0) {
        toast.success(`Updated ${succeeded} provider${succeeded === 1 ? '' : 's'}`);
      } else if (failed > 0) {
        toast.warning(`Updated ${succeeded}, failed ${failed} provider${failed === 1 ? '' : 's'}`);
      }
      await Promise.all([checkVersions(true), refreshLinkedStores()]);
      return results;
    } finally {
      const cleared: Partial<Record<ProviderId, boolean>> = {};
      for (const pid of targets) {
        cleared[pid] = false;
      }
      setBusyMap((prev) => ({ ...prev, ...cleared }));
    }
  };

  const resetForTest = (): void => {
    checkMachine.send({ type: 'RESET' });
    actionMachine.send({ type: 'RESET' });
    updateAllMachine.send({ type: 'RESET' });
    setVersions({});
    setBusyMap({});
    setOutputMap({});
  };

  return {
    versions,
    versionFor: (provider) => versions()[provider] ?? null,
    checking: () => isLoadingStatus(checkMachine.status()),
    error: () => checkMachine.context().error,
    busyProvider: (provider) => busyMap()[provider] === true,
    updatingAll: () => isLoadingStatus(updateAllMachine.status()),
    outdatedProviders,
    lastOutputFor: (provider) => outputMap()[provider] ?? null,
    checkVersions,
    installOrUpdate,
    updateAll,
    clearOutput,
    resetForTest,
  };
}

let singleton: ProviderVersionsStoreInternal | null = null;

function ensureStore(): ProviderVersionsStoreInternal {
  if (singleton === null) {
    singleton = createRoot(() => createProviderVersionsStore());
  }
  return singleton;
}

export function useProviderVersionsStore(): ProviderVersionsStore {
  return ensureStore();
}

export function resetProviderVersionsStoreForTest(): void {
  if (singleton !== null) {
    singleton.resetForTest();
  }
}
