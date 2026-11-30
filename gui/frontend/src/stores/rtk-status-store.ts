import { Events } from '@wailsio/runtime';
import { createSignal } from 'solid-js';
import { api } from '../lib/api';
import { createAsyncDecisionPreset } from '../lib/decision-machine';
import type { RTKGainSummary, RTKStatus } from '../types/workspace';

const [statusOverride, setStatusOverride] = createSignal<RTKStatus | null>(null);
const [gainScopeRepo, setGainScopeRepo] = createSignal<string>('');

const checkMachine = createAsyncDecisionPreset<void, RTKStatus>({
  id: 'rtk-status-check',
  run: async () => {
    const res = await api.checkRTK();
    if (res.isErr()) {
      throw res.error;
    }
    return res.value;
  },
});

const installMachine = createAsyncDecisionPreset<void, RTKStatus>({
  id: 'rtk-status-install',
  run: async () => {
    const res = await api.installOrUpdateRTK();
    if (res.isErr()) {
      throw res.error;
    }
    return res.value;
  },
});

const gainMachine = createAsyncDecisionPreset<string, RTKGainSummary>({
  id: 'rtk-gain-summary',
  run: async (repoPath) => {
    const res = await api.getRTKGain(repoPath);
    if (res.isErr()) {
      throw res.error;
    }
    return res.value;
  },
});

function isBusy(status: string): boolean {
  return status === 'loading' || status === 'revalidating';
}

function isRTKStatus(value: unknown): value is RTKStatus {
  return (
    typeof value === 'object' && value !== null && 'installed' in value && 'resolved_path' in value
  );
}

try {
  Events.On('rtk-status-changed', (ev: { data?: unknown }) => {
    if (isRTKStatus(ev?.data)) {
      setStatusOverride(ev.data);
    }
  });
} catch {
  /* browser / unit test runtime */
}

export interface RtkStatusStore {
  readonly status: () => RTKStatus | null;
  readonly gain: () => RTKGainSummary | null;
  readonly checking: () => boolean;
  readonly updating: () => boolean;
  readonly loadingGain: () => boolean;
  readonly error: () => string | null;
  readonly check: () => Promise<RTKStatus | null>;
  readonly installOrUpdate: () => Promise<RTKStatus | null>;
  readonly refreshGain: (repoPath?: string) => Promise<RTKGainSummary | null>;
}

export function useRtkStatusStore(): RtkStatusStore {
  return {
    status: () => statusOverride() ?? installMachine.context().data ?? checkMachine.context().data,
    gain: () => gainMachine.context().data,
    checking: () => isBusy(checkMachine.status()),
    updating: () => isBusy(installMachine.status()),
    loadingGain: () => isBusy(gainMachine.status()),
    error: () => installMachine.context().error ?? checkMachine.context().error,
    check: async (): Promise<RTKStatus | null> => {
      setStatusOverride(null);
      checkMachine.send({ type: 'LOAD', input: undefined });
      await checkMachine.tryWaitFor((snap) => !isBusy(snap.status));
      return checkMachine.context().data;
    },
    installOrUpdate: async (): Promise<RTKStatus | null> => {
      setStatusOverride(null);
      installMachine.send({ type: 'LOAD', input: undefined });
      await installMachine.tryWaitFor((snap) => !isBusy(snap.status));
      const next = installMachine.context().data;
      if (next !== null && next.installed) {
        gainMachine.send({ type: 'LOAD', input: gainScopeRepo() });
      }
      return next;
    },
    refreshGain: async (repoPath = ''): Promise<RTKGainSummary | null> => {
      setGainScopeRepo(repoPath);
      gainMachine.send({ type: 'LOAD', input: repoPath });
      await gainMachine.tryWaitFor((snap) => !isBusy(snap.status));
      return gainMachine.context().data;
    },
  };
}

export function resetRtkStatusStoreForTest(): void {
  checkMachine.send({ type: 'RESET' });
  installMachine.send({ type: 'RESET' });
  gainMachine.send({ type: 'RESET' });
  setStatusOverride(null);
  setGainScopeRepo('');
}
