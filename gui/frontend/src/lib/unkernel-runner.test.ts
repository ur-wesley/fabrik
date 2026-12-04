import { describe, expect, it } from 'bun:test';
import {
  clampUnkernelMemoryMiB,
  runUnkernelStep,
  unwrapSandboxExecPayload,
  type SandboxExecPayload,
  type UnkernelRunnerAdapter,
} from './unkernel-runner';

const BASE_PAYLOAD: SandboxExecPayload = {
  run_id: 'run-1',
  step_id: 'step-1',
  node_id: 'node-1',
  repo_path: '/tmp/repo',
  config: { command: 'echo hello', memory_mib: 256 },
};

describe('unwrapSandboxExecPayload', () => {
  it('unwraps direct objects and single-element Wails v3 arrays', () => {
    expect(unwrapSandboxExecPayload(BASE_PAYLOAD)).toEqual(BASE_PAYLOAD);
    expect(unwrapSandboxExecPayload([BASE_PAYLOAD])).toEqual(BASE_PAYLOAD);
  });

  it('returns null for empty arrays, primitives, and malformed payloads', () => {
    expect(unwrapSandboxExecPayload([])).toBeNull();
    expect(unwrapSandboxExecPayload(null)).toBeNull();
    expect(unwrapSandboxExecPayload('bad')).toBeNull();
    expect(unwrapSandboxExecPayload({ run_id: 'run-1' })).toBeNull();
  });
});

describe('runUnkernelStep', () => {
  it('returns an explicit error when JSPI support check fails', async () => {
    const adapter: UnkernelRunnerAdapter = {
      checkSupport: async () => ({ ok: false, problems: ['JSPI disabled'] }),
      bootKernel: async () => {
        throw new Error('should not boot kernel');
      },
    };
    const res = await runUnkernelStep(BASE_PAYLOAD, async () => adapter);
    expect(res).toEqual({
      run_id: 'run-1',
      step_id: 'step-1',
      exit_code: 1,
      stdout: '',
      stderr: '',
      error: 'JSPI disabled',
    });
  });

  it('forwards payload files, runs in /workspace, captures stdout/stderr, and stops VM in finally', async () => {
    let stopped = false;
    let receivedFiles: Readonly<Record<string, string>> | undefined;
    let receivedMemory = 0;
    let receivedCwd: string | undefined;

    const adapter: UnkernelRunnerAdapter = {
      checkSupport: async () => ({ ok: true }),
      bootKernel: async (opts) => {
        receivedMemory = opts.memoryMiB;
        receivedFiles = opts.files;
        return {
          exec: async (_file, _args, execOpts) => {
            receivedCwd = execOpts?.cwd;
            return { stdout: 'hello\n', stderr: 'warn\n', exitCode: 0 };
          },
          stop: async () => {
            stopped = true;
          },
        };
      },
    };

    const res = await runUnkernelStep(
      { ...BASE_PAYLOAD, files: { '/src/app.ts': 'export const ok = true;' } },
      async () => adapter,
    );
    expect(res).toEqual({
      run_id: 'run-1',
      step_id: 'step-1',
      exit_code: 0,
      stdout: 'hello\n',
      stderr: 'warn\n',
    });
    expect(receivedMemory).toBe(256);
    expect(receivedFiles).toEqual({ '/src/app.ts': 'export const ok = true;' });
    expect(receivedCwd).toBe('/workspace');
    expect(stopped).toBe(true);
  });

  it('stops VM in finally even when exec throws an error', async () => {
    let stopped = false;
    const adapter: UnkernelRunnerAdapter = {
      checkSupport: async () => ({ ok: true }),
      bootKernel: async () => ({
        exec: async () => {
          throw new Error('kernel trap');
        },
        stop: async () => {
          stopped = true;
        },
      }),
    };

    const res = await runUnkernelStep(BASE_PAYLOAD, async () => adapter);
    expect(res).toEqual({
      run_id: 'run-1',
      step_id: 'step-1',
      exit_code: 1,
      stdout: '',
      stderr: 'kernel trap',
      error: 'kernel trap',
    });
    expect(stopped).toBe(true);
  });
});

describe('runUnkernelStep run_id echo', () => {
  it('echoes the request run_id so the backend completes the waiter of that run only', async () => {
    const adapter: UnkernelRunnerAdapter = {
      checkSupport: async () => ({ ok: true }),
      bootKernel: async () => ({
        exec: async () => ({ stdout: 'a', stderr: '', exitCode: 0 }),
      }),
    };
    const res = await runUnkernelStep({ ...BASE_PAYLOAD, run_id: 'run-B' }, async () => adapter);
    expect(res.run_id).toBe('run-B');
    expect(res.step_id).toBe('step-1');
  });

  it('clamps requested memory to [64, 1024] MiB and falls back to 512 for invalid values', () => {
    expect(clampUnkernelMemoryMiB(16)).toBe(64);
    expect(clampUnkernelMemoryMiB(4096)).toBe(1024);
    expect(clampUnkernelMemoryMiB(384.6)).toBe(385);
    expect(clampUnkernelMemoryMiB(undefined)).toBe(512);
    expect(clampUnkernelMemoryMiB(0)).toBe(512);
    expect(clampUnkernelMemoryMiB(-50)).toBe(512);
    expect(clampUnkernelMemoryMiB(Number.NaN)).toBe(512);
  });

  it('serializes concurrent runUnkernelStep calls so at most one VM runs at once', async () => {
    let activeVMs = 0;
    let maxConcurrentVMs = 0;

    const adapter: UnkernelRunnerAdapter = {
      checkSupport: async () => ({ ok: true }),
      bootKernel: async () => {
        activeVMs += 1;
        maxConcurrentVMs = Math.max(maxConcurrentVMs, activeVMs);
        return {
          exec: async (_file, args) => {
            await new Promise((resolve) => setTimeout(resolve, 15));
            return { stdout: args?.join(' ') ?? '', stderr: '', exitCode: 0 };
          },
          stop: async () => {
            activeVMs -= 1;
          },
        };
      },
    };

    const [a, b, c] = await Promise.all([
      runUnkernelStep({ ...BASE_PAYLOAD, run_id: 'r1', step_id: 's1' }, async () => adapter),
      runUnkernelStep({ ...BASE_PAYLOAD, run_id: 'r2', step_id: 's2' }, async () => adapter),
      runUnkernelStep({ ...BASE_PAYLOAD, run_id: 'r3', step_id: 's3' }, async () => adapter),
    ]);

    expect(a.exit_code).toBe(0);
    expect(b.exit_code).toBe(0);
    expect(c.exit_code).toBe(0);
    expect(maxConcurrentVMs).toBe(1);
    expect(activeVMs).toBe(0);
  });
});
