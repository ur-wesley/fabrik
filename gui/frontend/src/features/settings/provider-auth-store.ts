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
  type CanvasProviderAuthActionResult,
  type CanvasProviderAuthStatus,
} from '../../types/canvas';
import type { ProviderActionOutput } from './provider-versions-store';
import type { ProviderId } from './provider-config-helpers';
import { useSettingsConfigStore } from './settings-config-store';

type AuthMap = Readonly<Partial<Record<ProviderId, CanvasProviderAuthStatus>>>;
type BusyMap = Readonly<Partial<Record<ProviderId, boolean>>>;
type OutputMap = Readonly<Partial<Record<ProviderId, ProviderActionOutput>>>;

function toAuthMap(items: readonly CanvasProviderAuthStatus[]): AuthMap {
  const next: Partial<Record<ProviderId, CanvasProviderAuthStatus>> = {};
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

export interface ProviderAuthStore {
  readonly authStates: () => AuthMap;
  readonly authFor: (provider: ProviderId) => CanvasProviderAuthStatus | null;
  readonly checking: () => boolean;
  readonly error: () => string | null;
  readonly busyProvider: (provider: ProviderId) => boolean;
  readonly lastOutputFor: (provider: ProviderId) => ProviderActionOutput | null;
  readonly checkAuth: (force?: boolean) => Promise<void>;
  readonly logout: (
    provider: ProviderId,
    target?: string,
  ) => Promise<CanvasProviderAuthActionResult | null>;
  readonly refreshAfterSession: () => Promise<void>;
  readonly clearOutput: (provider: ProviderId) => void;
}

type ProviderAuthStoreInternal = ProviderAuthStore & {
  readonly resetForTest: () => void;
};

function createProviderAuthStore(): ProviderAuthStoreInternal {
  const [authStates, setAuthStates] = createSignal<AuthMap>({});
  const [busyMap, setBusyMap] = createSignal<BusyMap>({});
  const [outputMap, setOutputMap] = createSignal<OutputMap>({});

  const checkMachine = createAsyncDecisionPreset<boolean, readonly CanvasProviderAuthStatus[]>({
    id: 'provider-auth:check',
    run: async (force) => {
      const res = await api.canvasCheckProviderAuth(force);
      if (res.isErr()) {
        throw new Error(res.error.message);
      }
      return res.value;
    },
    onTransition: (entry, snap) => {
      if (entry.eventType === '$OK' && snap.context.data !== null) {
        setAuthStates(toAuthMap(snap.context.data));
      }
    },
  });

  const clearOutput = (provider: ProviderId): void => {
    setOutputMap((prev) => {
      const next = { ...prev };
      delete next[provider];
      return next;
    });
  };

  const checkAuth = async (force = false): Promise<void> => {
    checkMachine.send({ type: 'LOAD', input: force });
    await checkMachine.tryWaitFor((snap) => !isLoadingStatus(snap.status));
  };

  const logout = async (
    provider: ProviderId,
    target = '',
  ): Promise<CanvasProviderAuthActionResult | null> => {
    setBusyMap((prev) => ({ ...prev, [provider]: true }));
    try {
      const res = await api.canvasLogoutProvider(provider, target);
      if (res.isErr()) {
        const msg = res.error.message;
        setOutputMap((prev) => ({
          ...prev,
          [provider]: { success: false, error: msg, text: msg },
        }));
        toast.error(`${acpProviderLabel(provider)} logout failed: ${msg}`);
        return null;
      }
      const result = res.value;
      if (isCanvasACPProvider(result.provider)) {
        setAuthStates((prev) => ({ ...prev, [result.provider]: result.status }));
      }
      const rawText = result.output || result.error || '';
      if (rawText !== '' || !result.success) {
        setOutputMap((prev) => ({
          ...prev,
          [provider]: {
            success: result.success,
            error: result.error !== '' ? result.error : undefined,
            text: rawText,
          },
        }));
      } else {
        clearOutput(provider);
      }
      if (result.success) {
        const label = acpProviderLabel(provider);
        toast.success(target !== '' ? `${label} logged out ${target}` : `${label} logged out`);
      } else {
        toast.error(
          `${acpProviderLabel(provider)} logout failed: ${result.error || 'unknown error'}`,
        );
      }
      await refreshLinkedStores();
      await checkAuth(true);
      return result;
    } finally {
      setBusyMap((prev) => ({ ...prev, [provider]: false }));
    }
  };

  const refreshAfterSession = async (): Promise<void> => {
    await checkAuth(true);
    await refreshLinkedStores();
  };

  const resetForTest = (): void => {
    checkMachine.send({ type: 'RESET' });
    setAuthStates({});
    setBusyMap({});
    setOutputMap({});
  };

  return {
    authStates,
    authFor: (provider) => authStates()[provider] ?? null,
    checking: () => isLoadingStatus(checkMachine.status()),
    error: () => checkMachine.context().error,
    busyProvider: (provider) => busyMap()[provider] === true,
    lastOutputFor: (provider) => outputMap()[provider] ?? null,
    checkAuth,
    logout,
    refreshAfterSession,
    clearOutput,
    resetForTest,
  };
}

let singleton: ProviderAuthStoreInternal | null = null;

function ensureStore(): ProviderAuthStoreInternal {
  if (singleton === null) {
    singleton = createRoot(() => createProviderAuthStore());
  }
  return singleton;
}

export function useProviderAuthStore(): ProviderAuthStore {
  return ensureStore();
}

export function resetProviderAuthStoreForTest(): void {
  if (singleton !== null) {
    singleton.resetForTest();
  }
}
