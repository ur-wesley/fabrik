import { Events } from '@wailsio/runtime';
import { api } from './api';
import { FLOW_EVENT_SANDBOX_EXEC } from '../types/flow';

export interface SandboxExecPayload {
  run_id: string;
  step_id: string;
  node_id: string;
  repo_path: string;
  config?: Record<string, unknown>;
  mount_paths?: string[];
  files?: Record<string, string>;
}

export interface SandboxExecResult {
  step_id: string;
  exit_code: number;
  stdout: string;
  stderr: string;
  error?: string;
  files?: Record<string, string>;
}

let listenerInstalled = false;

export async function checkJspiSupport(): Promise<{ ok: boolean; detail: string }> {
  try {
    const mod = await import('unkernel');
    if (typeof mod.checkSupport === 'function') {
      const support = await mod.checkSupport();
      return { ok: support.ok, detail: (support.problems ?? []).join('; ') };
    }
  } catch {
    return { ok: false, detail: 'unkernel package not installed' };
  }
  return { ok: false, detail: 'checkSupport unavailable' };
}

function isSandboxExecPayload(raw: unknown): raw is SandboxExecPayload {
  return typeof raw === 'object' && raw !== null && 'step_id' in raw;
}

async function runUnkernelStep(payload: SandboxExecPayload): Promise<SandboxExecResult> {
  const rawCmd = payload.config?.command;
  const command = typeof rawCmd === 'string' && rawCmd !== '' ? rawCmd : 'uname -a';
  try {
    const mod = await import('unkernel');
    const support = await mod.checkSupport();
    if (!support.ok) {
      return {
        step_id: payload.step_id,
        exit_code: 1,
        stdout: '',
        stderr: '',
        error: support.problems?.join('; '),
      };
    }
    const vm = await mod.createKernel({
      memoryMiB: Number(payload.config?.memory_mib ?? 512),
    });
    const { stdout, exitCode } = await vm.exec('sh', ['-c', command]);
    return { step_id: payload.step_id, exit_code: exitCode ?? 1, stdout, stderr: '' };
  } catch (err) {
    const message = err instanceof Error ? err.message : String(err);
    return { step_id: payload.step_id, exit_code: 1, stdout: '', stderr: message, error: message };
  }
}

export function installUnkernelSandboxListener(): void {
  if (listenerInstalled) {
    return;
  }
  try {
    void Events.On(FLOW_EVENT_SANDBOX_EXEC, (event) => {
      const raw: unknown = event.data;
      if (!isSandboxExecPayload(raw)) {
        return;
      }
      void (async () => {
        const result = await runUnkernelStep(raw);
        const res = await api.canvasCompleteSandboxStep(result);
        if (res.isErr()) {
          // backend may be unavailable in dev without Wails
        }
      })();
    });
    listenerInstalled = true;
  } catch {
    /* vite dev / test: no Wails event bus */
  }
}
