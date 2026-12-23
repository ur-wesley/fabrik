import { afterEach, beforeEach, describe, expect, spyOn, test } from 'bun:test';
import { Events } from '@wailsio/runtime';
import { createSignal, onMount, splitProps } from 'solid-js';
import { render } from 'solid-js/web';
import { fromPromise } from '@ur-wesley/ts-prelude/result';
import { toast } from 'solid-sonner';
import { api } from '../../lib/api';
import type { T3EngineStatusInfo } from '../../types/canvas';
import { resetSettingsConfigStoreForTest } from './settings-config-store';
import {
  mapT3EngineStatus,
  parseT3EngineStatusEvent,
  useT3EngineStatus,
  type T3EngineStatusController,
} from './use-t3-engine-status';

function okResult<T>(value: T) {
  return fromPromise(Promise.resolve(value), (err) =>
    err instanceof Error ? err : new Error(String(err)),
  );
}

function t3Status(overrides: Partial<T3EngineStatusInfo> = {}): T3EngineStatusInfo {
  return {
    state: 'running',
    binary_path: 'C:\\Users\\dev\\.fabrik\\bin\\t3code.exe',
    version: '0.1.16',
    pinned_version: '0.1.16',
    protocol_version: 2,
    base_dir: 'C:\\Users\\dev\\.fabrik\\t3',
    port: 43110,
    origin: 'http://127.0.0.1:43110',
    attached: false,
    config_base_dir: '',
    config_binary_path: '',
    last_error: '',
    crash_count: 0,
    mcp_wired: true,
    ...overrides,
  };
}

type EventHandler = (payload: { data?: unknown }) => void;

function Probe(props: {
  readonly repoPath?: () => string;
  readonly onReady: (controller: T3EngineStatusController) => void;
}) {
  const [local] = splitProps(props, ['repoPath', 'onReady']);
  const controller = useT3EngineStatus(() => local.repoPath?.() ?? '');
  onMount(() => local.onReady(controller));
  return <div data-testid="probe" />;
}

async function flush(ms = 30): Promise<void> {
  await new Promise((resolve) => setTimeout(resolve, ms));
}

describe('useT3EngineStatus mapping', () => {
  test('maps T3EngineStatusInfo to the card view and rejects unrelated payloads', () => {
    const info = t3Status({
      state: 'error',
      protocol_version: 3,
      port: 5555,
      attached: true,
      config_base_dir: 'D:\\t3',
      config_binary_path: 'D:\\bin\\t3.exe',
      last_error: 'handshake timed out',
      mcp_wired: false,
    });
    expect(mapT3EngineStatus(info)).toEqual({
      state: 'error',
      binaryPath: info.binary_path,
      version: '0.1.16',
      pinnedVersion: '0.1.16',
      protocolVersion: '3',
      baseDir: info.base_dir,
      port: 5555,
      attached: true,
      configBaseDir: 'D:\\t3',
      configBinaryPath: 'D:\\bin\\t3.exe',
      lastError: 'handshake timed out',
      mcpWired: false,
    });
    expect(mapT3EngineStatus({ preset: 'view', caps: [] })).toBeNull();
    expect(mapT3EngineStatus(null)).toBeNull();

    expect(parseT3EngineStatusEvent({ data: info })?.attached).toBe(true);
    expect(
      parseT3EngineStatusEvent({ data: JSON.stringify(t3Status({ state: 'stopped' })) })?.state,
    ).toBe('stopped');
    expect(parseT3EngineStatusEvent({ data: {} })).toBeNull();
    expect(parseT3EngineStatusEvent(null)).toBeNull();
  });
});

describe('useT3EngineStatus hook', () => {
  beforeEach(() => {
    resetSettingsConfigStoreForTest();
  });

  afterEach(() => {
    resetSettingsConfigStoreForTest();
  });

  test('loads status, reacts to repoPath changes, follows events, and unsubscribes on cleanup', async () => {
    const sT3 = spyOn(api, 'canvasT3EngineStatus').mockImplementation((repo) =>
      okResult(t3Status({ mcp_wired: repo === 'C:\\repo-b' })),
    );
    const handlers = new Map<string, EventHandler>();
    let unsubscribed = false;
    const onSpy = spyOn(Events, 'On').mockImplementation(
      (name: string, cb: (...args: never[]) => unknown) => {
        handlers.set(name, cb as EventHandler);
        return () => {
          unsubscribed = true;
        };
      },
    );
    const [repoPath, setRepoPath] = createSignal('C:\\repo-a');
    const holder: { controller: T3EngineStatusController | null } = { controller: null };
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <Probe
          repoPath={repoPath}
          onReady={(next) => {
            holder.controller = next;
          }}
        />
      ),
      host,
    );
    try {
      await flush();
      expect(holder.controller).not.toBeNull();
      expect(holder.controller?.status()?.version).toBe('0.1.16');
      expect(holder.controller?.status()?.mcpWired).toBe(false);
      expect(holder.controller?.loading()).toBe(false);
      expect(sT3.mock.calls[0]?.[0]).toBe('C:\\repo-a');

      setRepoPath('C:\\repo-b');
      await flush();
      expect(sT3.mock.calls[sT3.mock.calls.length - 1]?.[0]).toBe('C:\\repo-b');
      expect(holder.controller?.status()?.mcpWired).toBe(true);

      const handler = handlers.get('t3-engine-status');
      expect(handler).toBeDefined();
      handler?.({
        data: t3Status({ state: 'stopped', attached: true, mcp_wired: false }),
      });
      expect(holder.controller?.status()?.state).toBe('stopped');
      expect(holder.controller?.status()?.attached).toBe(true);
      expect(holder.controller?.status()?.mcpWired).toBe(false);
    } finally {
      dispose();
      host.remove();
      expect(unsubscribed).toBe(true);
      sT3.mockRestore();
      onSpy.mockRestore();
    }
  });

  test('updates config, wires MCP, toasts and refreshes discovery', async () => {
    const sT3 = spyOn(api, 'canvasT3EngineStatus').mockImplementation(() =>
      okResult(t3Status({ mcp_wired: false })),
    );
    const sDisc = spyOn(api, 'canvasACPDiscovery').mockImplementation(() => okResult([]));
    const sCfg = spyOn(api, 'canvasUpdateT3EngineConfig').mockImplementation(
      (baseDir, binaryPath) =>
        okResult(
          t3Status({
            attached: true,
            config_base_dir: baseDir,
            config_binary_path: binaryPath,
          }),
        ),
    );
    const sWire = spyOn(api, 'canvasEnsureT3MCPWiring').mockImplementation((repo) =>
      okResult({
        repo_path: repo,
        binary_found: true,
        project_wired: true,
        user_wired: false,
        wired: true,
        ready: true,
        configs: [],
      }),
    );
    const toastSuccess = spyOn(toast, 'success').mockImplementation(() => '');
    const holder: { controller: T3EngineStatusController | null } = { controller: null };
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <Probe
          repoPath={() => 'C:\\repo'}
          onReady={(next) => {
            holder.controller = next;
          }}
        />
      ),
      host,
    );
    try {
      await flush();
      const discBefore = sDisc.mock.calls.length;
      await holder.controller?.updateConfig('D:\\t3', 'D:\\bin\\t3.exe');
      await flush();
      expect(sCfg.mock.calls.length).toBe(1);
      expect(sCfg.mock.calls[0]).toEqual(['D:\\t3', 'D:\\bin\\t3.exe']);
      expect(holder.controller?.status()?.attached).toBe(true);
      expect(holder.controller?.status()?.configBaseDir).toBe('D:\\t3');
      expect(sDisc.mock.calls.length).toBeGreaterThan(discBefore);

      await holder.controller?.wireMCP();
      await flush();
      expect(sWire.mock.calls.length).toBe(1);
      expect(sWire.mock.calls[0]?.[0]).toBe('C:\\repo');
      expect(toastSuccess.mock.calls.length).toBe(2);
    } finally {
      dispose();
      host.remove();
      sT3.mockRestore();
      sDisc.mockRestore();
      sCfg.mockRestore();
      sWire.mockRestore();
      toastSuccess.mockRestore();
    }
  });
});
