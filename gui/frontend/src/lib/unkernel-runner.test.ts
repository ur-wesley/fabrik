import { describe, expect, it } from 'bun:test';
import {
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
});
