import { createSignal } from 'solid-js';
import pkg from '../../package.json';
import { api } from '../lib/api';
import { createAsyncDecisionPreset } from '../lib/decision-machine';
import type { CLIStatus } from '../types/workspace';

type CliActionKind = 'install' | 'select' | 'clear';

const [appVersion, setAppVersion] = createSignal<string>(pkg.version || 'dev');
const [dismissed, setDismissed] = createSignal<boolean>(false);
const [statusOverride, setStatusOverride] = createSignal<CLIStatus | null>(null);

const checkMachine = createAsyncDecisionPreset<void, CLIStatus>({
  id: 'cli-status-check',
  run: async () => {
    const res = await api.checkCLI();
    if (res.isErr()) {
      throw res.error;
    }
    return res.value;
  },
});

function executeCliAction(kind: CliActionKind) {
  if (kind === 'install') {
    return api.installOrUpdateCLI();
  }
  if (kind === 'select') {
    return api.selectCLIBinary();
  }
  return api.clearCustomCLIPath();
}

const actionMachine = createAsyncDecisionPreset<CliActionKind, CLIStatus>({
  id: 'cli-status-action',
  run: async (kind) => {
    const res = await executeCliAction(kind);
    if (res.isErr()) {
      throw res.error;
    }
    return res.value;
  },
});

function currentStatus(): CLIStatus | null {
  return statusOverride() ?? actionMachine.context().data ?? checkMachine.context().data;
}

function isBusy(status: string): boolean {
  return status === 'loading' || status === 'revalidating';
}

async function runAction(kind: CliActionKind): Promise<CLIStatus | null> {
  setStatusOverride(null);
  actionMachine.send({ type: 'LOAD', input: kind });
  await actionMachine.tryWaitFor((snap) => !isBusy(snap.status));
  const next = actionMachine.context().data;
  if (next !== null) {
    setDismissed(false);
    if (next.gui_version !== '') {
      setAppVersion(next.gui_version);
    }
  }
  return next;
}

export interface CliStatusStore {
  readonly status: () => CLIStatus | null;
  readonly appVersion: () => string;
  readonly checking: () => boolean;
  readonly updating: () => boolean;
  readonly error: () => string | null;
  readonly dismissed: () => boolean;
  readonly needsAttention: () => boolean;
  readonly loadAppVersion: () => Promise<string>;
  readonly check: () => Promise<CLIStatus | null>;
  readonly installOrUpdate: () => Promise<CLIStatus | null>;
  readonly selectBinary: () => Promise<CLIStatus | null>;
  readonly clearCustomPath: () => Promise<CLIStatus | null>;
  readonly dismiss: () => void;
  readonly resetDismissed: () => void;
}

export function useCliStatusStore(): CliStatusStore {
  return {
    status: currentStatus,
    appVersion,
    checking: () => isBusy(checkMachine.status()),
    updating: () => isBusy(actionMachine.status()),
    error: () => actionMachine.context().error ?? checkMachine.context().error,
    dismissed,
    needsAttention: () => {
      const st = currentStatus();
      return st !== null && st.status !== 'ok';
    },
    loadAppVersion: async (): Promise<string> => {
      const res = await api.getAppVersion();
      if (res.isOk() && res.value !== '') {
        setAppVersion(res.value);
        return res.value;
      }
      return appVersion();
    },
    check: async (): Promise<CLIStatus | null> => {
      setStatusOverride(null);
      checkMachine.send({ type: 'LOAD', input: undefined });
      await checkMachine.tryWaitFor((snap) => !isBusy(snap.status));
      const next = checkMachine.context().data;
      if (next !== null && next.gui_version !== '') {
        setAppVersion(next.gui_version);
      }
      return next;
    },
    installOrUpdate: (): Promise<CLIStatus | null> => runAction('install'),
    selectBinary: (): Promise<CLIStatus | null> => runAction('select'),
    clearCustomPath: (): Promise<CLIStatus | null> => runAction('clear'),
    dismiss: (): void => {
      setDismissed(true);
    },
    resetDismissed: (): void => {
      setDismissed(false);
    },
  };
}

export function resetCliStatusStoreForTest(): void {
  checkMachine.send({ type: 'RESET' });
  actionMachine.send({ type: 'RESET' });
  setStatusOverride(null);
  setDismissed(false);
  setAppVersion(pkg.version || 'dev');
}

export function setCliStatusForTest(status: CLIStatus | null): void {
  setStatusOverride(status);
  setDismissed(false);
}
