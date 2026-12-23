import { okAsync } from '@ur-wesley/ts-prelude/result';
import { afterEach, beforeEach, describe, expect, spyOn, test } from 'bun:test';
import { createSignal } from 'solid-js';
import { render } from 'solid-js/web';
import { toast } from 'solid-sonner';
import { EnvironmentService as BindingEnvironmentService } from '../../../bindings/github.com/ur-wesley/fabrik/gui/index.js';
import { Capability } from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';
import { api } from '../../lib/api';
import { resetEnvRuntimeForTest, setActiveEnvForTest } from '../../lib/api/env-runtime';
import { EnvironmentService } from '../../lib/api/services.gen';
import type { T3EngineStatusInfo, T3MCPReport } from '../../types/canvas';
import { makeRemoteActive, resolvedCall } from '../environments/env-test-support';
import {
  refreshRemotePermissions,
  resetRemotePermissionsForTest,
} from '../environments/use-remote-permissions';
import { ChatT3SetupBanner } from './chat-t3-setup-banner';

function sampleStatus(overrides: Partial<T3EngineStatusInfo> = {}): T3EngineStatusInfo {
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

function sampleReport(overrides: Partial<T3MCPReport> = {}): T3MCPReport {
  return {
    repo_path: 'C:\\repo',
    binary_found: true,
    binary_path: 'C:\\bin\\fabrik.exe',
    binary_command: 'fabrik',
    binary_source: 'path',
    project_wired: true,
    user_wired: false,
    wired: true,
    ready: true,
    configs: [
      {
        kind: 'project_mcp_json',
        scope: 'project',
        path: 'C:\\repo\\.mcp.json',
        exists: true,
        wired: true,
      },
    ],
    warnings: [],
    engine_reachable: true,
    fabrik_detected_by_t3: true,
    agent_servers: [],
    gateway_enabled: false,
    gateway_servers: [],
    startup_failures: [],
    ...overrides,
  };
}

async function flush(ms = 20): Promise<void> {
  await Promise.resolve();
  await Promise.resolve();
  await new Promise((resolve) => setTimeout(resolve, ms));
}

describe('ChatT3SetupBanner', () => {
  let host: HTMLElement;
  const spies: { mockRestore: () => void }[] = [];

  beforeEach(() => {
    window.sessionStorage.clear();
    resetRemotePermissionsForTest();
    resetEnvRuntimeForTest();
    setActiveEnvForTest('local');
    document.body.innerHTML = '';
    host = document.createElement('div');
    document.body.appendChild(host);
  });

  afterEach(() => {
    for (const spy of spies.splice(0)) {
      spy.mockRestore();
    }
    window.sessionStorage.clear();
    resetRemotePermissionsForTest();
    resetEnvRuntimeForTest();
    setActiveEnvForTest('local');
  });

  test('not_installed locally offers 1-click Install T3 Code and Engine Settings', async () => {
    let installedCalled = false;
    let openedSettings = 0;
    spies.push(
      spyOn(api, 'canvasT3EngineStatus').mockImplementation(() =>
        okAsync(sampleStatus({ state: installedCalled ? 'running' : 'not_installed' })),
      ),
      spyOn(api, 'canvasInstallOrUpdateT3Engine').mockImplementation(() => {
        installedCalled = true;
        return okAsync({
          installed: true,
          updated: false,
          binaryPath: 'C:\\bin\\t3.exe',
          version: '0.1.16',
          output: 'ok',
        });
      }),
      spyOn(api, 'canvasInspectT3MCPWiring').mockReturnValue(okAsync(sampleReport())),
      spyOn(toast, 'success').mockImplementation(() => ''),
    );

    const dispose = render(
      () => (
        <ChatT3SetupBanner
          repoPath="C:\\repo"
          onOpenSettings={() => {
            openedSettings += 1;
          }}
        />
      ),
      host,
    );
    await flush();

    expect(host.querySelector('[data-testid="chat-t3-setup-banner"]')).not.toBeNull();
    expect(host.textContent).toContain('T3 Code is not installed');

    const settingsBtn = host.querySelector<HTMLButtonElement>(
      '[data-testid="chat-t3-settings-btn"]',
    );
    settingsBtn?.click();
    expect(openedSettings).toBe(1);

    const installBtn = host.querySelector<HTMLButtonElement>('[data-testid="chat-t3-install-btn"]');
    expect(installBtn).not.toBeNull();
    installBtn?.click();
    await flush();

    expect(installedCalled).toBe(true);
    expect(host.querySelector('[data-testid="chat-t3-setup-banner"]')).toBeNull();
    dispose();
  });

  test('not_installed on restricted remote shows fabrik-server t3 install, Copy, and Retry without Install', async () => {
    await makeRemoteActive('office');
    spies.push(
      spyOn(BindingEnvironmentService, 'Invoke').mockImplementation(
        () =>
          resolvedCall(
            JSON.stringify({
              preset: 'view',
              all_projects: true,
              projects: [],
              caps: [Capability.CapView],
              roots: [],
              terminal: false,
              device_id: 'dev-1',
              device_name: 'Office',
            }),
          ) as never,
      ),
      spyOn(EnvironmentService, 'Active').mockImplementation(() => resolvedCall('office')),
    );
    await refreshRemotePermissions();

    const statusSpy = spyOn(api, 'canvasT3EngineStatus').mockReturnValue(
      okAsync(sampleStatus({ state: 'not_installed' })),
    );
    spies.push(
      statusSpy,
      spyOn(toast, 'success').mockImplementation(() => ''),
    );

    const copied: string[] = [];
    const originalClipboard = navigator.clipboard;
    Object.defineProperty(navigator, 'clipboard', {
      configurable: true,
      value: {
        writeText: (text: string) => {
          copied.push(text);
          return Promise.resolve();
        },
      },
    });

    const dispose = render(() => <ChatT3SetupBanner repoPath="C:\\repo" />, host);
    try {
      await flush();
      expect(host.querySelector('[data-testid="chat-t3-install-btn"]')).toBeNull();
      expect(host.querySelector('[data-testid="chat-t3-remote-command"]')?.textContent).toBe(
        'fabrik-server t3 install',
      );
      expect(host.textContent).toContain('remote host');

      host.querySelector<HTMLButtonElement>('[data-testid="chat-t3-copy-cmd-btn"]')?.click();
      await flush();
      expect(copied).toEqual(['fabrik-server t3 install']);

      const callsBeforeRetry = statusSpy.mock.calls.length;
      host.querySelector<HTMLButtonElement>('[data-testid="chat-t3-retry-btn"]')?.click();
      await flush();
      expect(statusSpy.mock.calls.length).toBeGreaterThan(callsBeforeRetry);
    } finally {
      Object.defineProperty(navigator, 'clipboard', {
        configurable: true,
        value: originalClipboard,
      });
      dispose();
    }
  });

  test('stopped and error states show Restart / Reconnect and call restart API', async () => {
    let currentState: 'error' | 'stopped' | 'running' = 'error';
    const restartSpy = spyOn(api, 'canvasRestartT3Engine').mockImplementation(() => {
      currentState = 'running';
      return okAsync(sampleStatus({ state: 'running' }));
    });
    spies.push(
      spyOn(api, 'canvasT3EngineStatus').mockImplementation(() =>
        okAsync(
          sampleStatus({
            state: currentState,
            last_error: currentState === 'error' ? 'handshake timed out' : '',
          }),
        ),
      ),
      spyOn(api, 'canvasInspectT3MCPWiring').mockReturnValue(okAsync(sampleReport())),
      restartSpy,
      spyOn(toast, 'success').mockImplementation(() => ''),
    );

    const dispose = render(() => <ChatT3SetupBanner repoPath="C:\\repo" />, host);
    await flush();

    const banner = host.querySelector('[data-testid="chat-t3-setup-banner"]');
    expect(banner?.getAttribute('role')).toBe('alert');
    expect(banner?.textContent).toContain('handshake timed out');

    const restartBtn = host.querySelector<HTMLButtonElement>('[data-testid="chat-t3-restart-btn"]');
    expect(restartBtn?.textContent).toContain('Restart / Reconnect');
    restartBtn?.click();
    await flush();

    expect(restartSpy).toHaveBeenCalledTimes(1);
    expect(host.querySelector('[data-testid="chat-t3-setup-banner"]')).toBeNull();
    dispose();

    currentState = 'stopped';
    const disposeStopped = render(() => <ChatT3SetupBanner repoPath="C:\\repo" />, host);
    await flush();
    expect(host.querySelector('[data-testid="chat-t3-setup-banner"]')?.textContent).toContain(
      'T3 Code engine is stopped',
    );
    expect(host.querySelector('[data-testid="chat-t3-restart-btn"]')).not.toBeNull();
    disposeStopped();
  });

  test('running with unwired MCP shows 1-line bar, wires MCP, and persists dismissal per repo in sessionStorage', async () => {
    const unwiredReport = sampleReport({
      project_wired: false,
      wired: false,
      ready: false,
      fabrik_detected_by_t3: false,
      configs: [
        {
          kind: 'project_mcp_json',
          scope: 'project',
          path: 'C:\\repo-a\\.mcp.json',
          exists: false,
          wired: false,
        },
      ],
    });
    const ensureSpy = spyOn(api, 'canvasEnsureT3MCPWiring').mockImplementation((repoPath) =>
      okAsync({
        repo_path: repoPath,
        binary_found: true,
        project_wired: true,
        user_wired: false,
        wired: true,
        ready: true,
        configs: [],
      }),
    );
    spies.push(
      spyOn(api, 'canvasT3EngineStatus').mockReturnValue(
        okAsync(sampleStatus({ mcp_wired: false })),
      ),
      spyOn(api, 'canvasInspectT3MCPWiring').mockReturnValue(okAsync(unwiredReport)),
      ensureSpy,
      spyOn(toast, 'success').mockImplementation(() => ''),
    );

    const [repoPath, setRepoPath] = createSignal('C:\\repo-a');
    const dispose = render(() => <ChatT3SetupBanner repoPath={repoPath()} />, host);
    await flush();

    expect(host.querySelector('[data-testid="chat-t3-mcp-banner"]')).not.toBeNull();
    const dismissBtn = host.querySelector<HTMLButtonElement>(
      '[data-testid="chat-t3-mcp-dismiss-btn"]',
    );
    expect(dismissBtn?.getAttribute('aria-label')).toBe('Dismiss MCP setup hint');
    dismissBtn?.click();
    await flush();

    expect(host.querySelector('[data-testid="chat-t3-mcp-banner"]')).toBeNull();

    setRepoPath('C:\\repo-b');
    await flush();
    expect(host.querySelector('[data-testid="chat-t3-mcp-banner"]')).not.toBeNull();

    setRepoPath('C:\\repo-a');
    await flush();
    expect(host.querySelector('[data-testid="chat-t3-mcp-banner"]')).toBeNull();

    setRepoPath('C:\\repo-b');
    await flush();
    const wireBtn = host.querySelector<HTMLButtonElement>('[data-testid="chat-t3-wire-mcp-btn"]');
    wireBtn?.click();
    await flush();

    expect(ensureSpy).toHaveBeenCalledWith('C:\\repo-b');
    expect(host.querySelector('[data-testid="chat-t3-mcp-banner"]')).toBeNull();
    dispose();
  });

  test('running with wired MCP renders nothing', async () => {
    spies.push(
      spyOn(api, 'canvasT3EngineStatus').mockReturnValue(okAsync(sampleStatus())),
      spyOn(api, 'canvasInspectT3MCPWiring').mockReturnValue(okAsync(sampleReport())),
    );

    const dispose = render(() => <ChatT3SetupBanner repoPath="C:\\repo" />, host);
    await flush();

    expect(host.querySelector('[data-testid="chat-t3-setup-banner"]')).toBeNull();
    expect(host.querySelector('[data-testid="chat-t3-mcp-banner"]')).toBeNull();
    expect((host.textContent ?? '').trim()).toBe('');
    dispose();
  });
});
