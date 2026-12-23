import { afterEach, describe, expect, spyOn, test } from 'bun:test';
import { resolvedCall } from '../../features/environments/env-test-support';
import type { T3EngineStatusInfo, T3MCPReport, T3ServerSettings } from '../../types/canvas';
import { api } from './index';
import { ChatService } from './services.gen';

const spies: { mockRestore: () => void }[] = [];

afterEach(() => {
  for (const spy of spies.splice(0)) {
    spy.mockRestore();
  }
});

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

function mcpReport(overrides: Partial<T3MCPReport> = {}): T3MCPReport {
  return {
    repo_path: 'C:\\repo',
    binary_found: true,
    project_wired: true,
    user_wired: false,
    wired: true,
    ready: true,
    configs: [],
    engine_reachable: true,
    fabrik_detected_by_t3: true,
    agent_servers: [],
    gateway_enabled: false,
    gateway_servers: [],
    startup_failures: [],
    ...overrides,
  };
}

describe('canvas chat T3 engine api', () => {
  test('routes status, config, restart, install/update, MCP wiring, providers, server settings, pin and visit through ChatService', async () => {
    let seenStatusPath = '';
    spies.push(
      spyOn(ChatService, 'T3EngineStatus').mockImplementation((repoPath: string) => {
        seenStatusPath = repoPath;
        return resolvedCall(t3Status());
      }),
    );

    let seenConfig: [string, string] = ['', ''];
    spies.push(
      spyOn(ChatService, 'UpdateT3EngineConfig').mockImplementation(
        (baseDir: string, binaryPath: string) => {
          seenConfig = [baseDir, binaryPath];
          return resolvedCall(
            t3Status({
              attached: true,
              config_base_dir: baseDir,
              config_binary_path: binaryPath,
            }),
          );
        },
      ),
    );

    spies.push(
      spyOn(ChatService, 'RestartT3Engine').mockImplementation(() =>
        resolvedCall(t3Status({ state: 'running' })),
      ),
    );

    spies.push(
      spyOn(ChatService, 'InstallOrUpdateT3Engine').mockImplementation(() =>
        resolvedCall({
          installed: true,
          updated: false,
          binaryPath: 'C:\\Users\\dev\\.fabrik\\bin\\t3code.exe',
          version: '0.1.16',
          output: 'up to date',
        }),
      ),
    );

    let seenWiringPath = '';
    spies.push(
      spyOn(ChatService, 'EnsureT3MCPWiring').mockImplementation((repoPath: string) => {
        seenWiringPath = repoPath;
        return resolvedCall({
          repo_path: repoPath,
          binary_found: true,
          project_wired: true,
          user_wired: true,
          wired: true,
          ready: true,
          configs: [],
        });
      }),
    );

    spies.push(
      spyOn(ChatService, 'InspectT3MCPWiring').mockImplementation((repoPath: string) =>
        resolvedCall(mcpReport({ repo_path: repoPath })),
      ),
    );

    const seenTargets: (string[] | null)[] = [];
    spies.push(
      spyOn(ChatService, 'EnsureT3MCPWiringTargets').mockImplementation(
        (repoPath: string, targets: string[] | null) => {
          seenTargets.push(targets);
          return resolvedCall(mcpReport({ repo_path: repoPath }));
        },
      ),
    );

    spies.push(spyOn(ChatService, 'RefreshT3Providers').mockImplementation(() => resolvedCall([])));

    const serverSettings: T3ServerSettings = {
      idleCompaction: 'before_cache_expires',
      autoResumeLimitedThreads: true,
    };
    spies.push(
      spyOn(ChatService, 'GetT3ServerSettings').mockImplementation(() =>
        resolvedCall(serverSettings),
      ),
    );
    spies.push(
      spyOn(ChatService, 'UpdateT3ServerSettings').mockImplementation((patch) =>
        resolvedCall({ ...serverSettings, ...patch }),
      ),
    );

    let seenPinned: [string, boolean] = ['', false];
    spies.push(
      spyOn(ChatService, 'SetPinned').mockImplementation((sessionID: string, pinned: boolean) => {
        seenPinned = [sessionID, pinned];
        return resolvedCall(null);
      }),
    );

    let seenVisited = '';
    spies.push(
      spyOn(ChatService, 'MarkVisited').mockImplementation((sessionID: string) => {
        seenVisited = sessionID;
        return resolvedCall(undefined as never);
      }),
    );

    const status = await api.canvasT3EngineStatus('C:\\repo');
    expect(status.isOk()).toBe(true);
    expect(seenStatusPath).toBe('C:\\repo');

    const updated = await api.canvasUpdateT3EngineConfig('D:\\t3', 'D:\\bin\\t3.exe');
    expect(updated.isOk()).toBe(true);
    if (updated.isOk()) {
      expect(updated.value.attached).toBe(true);
      expect(updated.value.config_base_dir).toBe('D:\\t3');
      expect(updated.value.config_binary_path).toBe('D:\\bin\\t3.exe');
    }
    expect(seenConfig).toEqual(['D:\\t3', 'D:\\bin\\t3.exe']);

    expect((await api.canvasRestartT3Engine()).isOk()).toBe(true);

    const installed = await api.canvasInstallOrUpdateT3Engine();
    expect(installed.isOk()).toBe(true);
    if (installed.isOk()) {
      expect(installed.value.version).toBe('0.1.16');
    }

    const wiring = await api.canvasEnsureT3MCPWiring('C:\\repo');
    expect(wiring.isOk()).toBe(true);
    if (wiring.isOk()) {
      expect(wiring.value.wired).toBe(true);
    }
    expect(seenWiringPath).toBe('C:\\repo');

    const inspected = await api.canvasInspectT3MCPWiring('C:\\repo');
    expect(inspected.isOk()).toBe(true);
    if (inspected.isOk()) {
      expect(inspected.value.engine_reachable).toBe(true);
    }

    const targeted = await api.canvasEnsureT3MCPWiringTargets('C:\\repo', ['project_mcp_json']);
    expect(targeted.isOk()).toBe(true);
    expect(seenTargets).toEqual([['project_mcp_json']]);

    expect((await api.canvasRefreshT3Providers()).isOk()).toBe(true);

    const gotSettings = await api.canvasGetT3ServerSettings();
    expect(gotSettings.isOk()).toBe(true);
    if (gotSettings.isOk()) {
      expect(gotSettings.value.idleCompaction).toBe('before_cache_expires');
    }

    const patchedSettings = await api.canvasUpdateT3ServerSettings({ idleCompaction: 'off' });
    expect(patchedSettings.isOk()).toBe(true);
    if (patchedSettings.isOk()) {
      expect(patchedSettings.value.idleCompaction).toBe('off');
    }

    await api.canvasSetPinned('cas-1', true);
    expect(seenPinned).toEqual(['cas-1', true]);

    const visited = await api.canvasMarkVisited('cas-1');
    expect(visited.isOk()).toBe(true);
    expect(seenVisited).toBe('cas-1');
  });
});
