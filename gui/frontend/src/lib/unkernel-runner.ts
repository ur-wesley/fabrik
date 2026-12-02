import { Events } from '@wailsio/runtime';
import type { MountsOption } from 'unkernel';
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
  run_id: string;
  step_id: string;
  exit_code: number;
  stdout: string;
  stderr: string;
  error?: string;
  files?: Record<string, string>;
}

export interface UnkernelVmLike {
  exec(
    file: string,
    args?: readonly string[],
    opts?: { readonly cwd?: string },
  ): Promise<{
    readonly stdout?: string;
    readonly stderr?: string;
    readonly exitCode?: number | null;
  }>;
  stop?: () => Promise<unknown>;
}

export interface UnkernelRunnerAdapter {
  readonly checkSupport?: () => Promise<{
    readonly ok: boolean;
    readonly problems?: readonly string[];
  }>;
  readonly bootKernel: (opts: {
    readonly memoryMiB: number;
    readonly files?: Readonly<Record<string, string>>;
  }) => Promise<UnkernelVmLike>;
}

let listenerInstalled = false;

async function loadDefaultUnkernelAdapter(): Promise<UnkernelRunnerAdapter> {
  const mod = await import('unkernel');
  return {
    checkSupport: mod.checkSupport,
    bootKernel: async ({ memoryMiB, files }) => {
      let mounts: MountsOption | undefined;
      if (files !== undefined) {
        const entries = Object.entries(files);
        if (entries.length > 0) {
          const workspaceFs = new mod.MemoryFs();
          for (const [filePath, content] of entries) {
            const normalized = filePath.replace(/^\/+/u, '');
            if (normalized !== '') {
              workspaceFs.writeFile(normalized, content);
            }
          }
          mounts = { '/workspace': workspaceFs };
        }
      }
      return mod.createKernel({
        memoryMiB,
        ...(mounts !== undefined ? { mounts } : {}),
      });
    },
  };
}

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
  return (
    typeof raw === 'object' &&
    raw !== null &&
    !Array.isArray(raw) &&
    'step_id' in raw &&
    typeof raw.step_id === 'string'
  );
}

/**
 * Normalizes Wails v3 `Events.On` payloads (`event.data` may arrive directly or wrapped
 * in a single-element array) into a `SandboxExecPayload`, returning `null` if invalid.
 */
export function unwrapSandboxExecPayload(raw: unknown): SandboxExecPayload | null {
  const candidate: unknown = Array.isArray(raw) ? raw[0] : raw;
  return isSandboxExecPayload(candidate) ? candidate : null;
}

export async function runUnkernelStep(
  payload: SandboxExecPayload,
  loadAdapter: () => Promise<UnkernelRunnerAdapter> = loadDefaultUnkernelAdapter,
): Promise<SandboxExecResult> {
  const rawCmd = payload.config?.command;
  const command = typeof rawCmd === 'string' && rawCmd !== '' ? rawCmd : 'uname -a';
  let vm: UnkernelVmLike | null = null;
  try {
    const adapter = await loadAdapter();
    if (typeof adapter.checkSupport === 'function') {
      const support = await adapter.checkSupport();
      if (!support.ok) {
        return {
          run_id: payload.run_id,
          step_id: payload.step_id,
          exit_code: 1,
          stdout: '',
          stderr: '',
          error: support.problems?.join('; '),
        };
      }
    }
    const rawMem = Number(payload.config?.memory_mib ?? 512);
    const memoryMiB = Number.isFinite(rawMem) && rawMem > 0 ? rawMem : 512;
    const hasFiles = payload.files !== undefined && Object.keys(payload.files).length > 0;
    vm = await adapter.bootKernel({ memoryMiB, files: payload.files });
    const execRes = await vm.exec(
      'sh',
      ['-c', command],
      hasFiles ? { cwd: '/workspace' } : undefined,
    );
    return {
      run_id: payload.run_id,
      step_id: payload.step_id,
      exit_code: execRes.exitCode ?? 1,
      stdout: execRes.stdout ?? '',
      stderr: execRes.stderr ?? '',
    };
  } catch (err) {
    const message = err instanceof Error ? err.message : String(err);
    return {
      run_id: payload.run_id,
      step_id: payload.step_id,
      exit_code: 1,
      stdout: '',
      stderr: message,
      error: message,
    };
  } finally {
    if (vm?.stop !== undefined) {
      try {
        await vm.stop();
      } catch {
        /* ignore stop errors so step result is preserved */
      }
    }
  }
}

export function installUnkernelSandboxListener(): void {
  if (listenerInstalled) {
    return;
  }
  try {
    void Events.On(FLOW_EVENT_SANDBOX_EXEC, (event) => {
      const payload = unwrapSandboxExecPayload(event.data);
      if (payload === null) {
        return;
      }
      void (async () => {
        const result = await runUnkernelStep(payload);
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
