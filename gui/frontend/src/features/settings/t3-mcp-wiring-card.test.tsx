import { errAsync, okAsync } from '@ur-wesley/ts-prelude/result';
import { afterEach, beforeEach, describe, expect, spyOn, test } from 'bun:test';
import { createSignal } from 'solid-js';
import { render } from 'solid-js/web';
import { toast } from 'solid-sonner';
import { EnvironmentService as BindingEnvironmentService } from '../../../bindings/github.com/ur-wesley/fabrik/gui/index.js';
import { Capability } from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';
import { api } from '../../lib/api';
import { resetEnvRuntimeForTest, setActiveEnvForTest } from '../../lib/api/env-runtime';
import { EnvironmentService } from '../../lib/api/services.gen';
import type { T3MCPReport } from '../../types/canvas';
import { makeRemoteActive, resolvedCall } from '../environments/env-test-support';
import {
  refreshRemotePermissions,
  resetRemotePermissionsForTest,
} from '../environments/use-remote-permissions';
import { T3McpWiringCard } from './t3-mcp-wiring-card';

async function flushTicks(ms = 10): Promise<void> {
  await Promise.resolve();
  await Promise.resolve();
  await new Promise((r) => setTimeout(r, ms));
}

function sampleReport(overrides: Partial<T3MCPReport> = {}): T3MCPReport {
  return {
    repo_path: 'C:\\repo',
    binary_found: true,
    binary_path: 'C:\\bin\\fabrik.exe',
    binary_command: 'fabrik',
    binary_source: 'path',
    project_wired: false,
    user_wired: false,
    wired: false,
    ready: false,
    configs: [
      {
        kind: 'project_mcp_json',
        scope: 'project',
        path: 'C:\\repo\\.mcp.json',
        exists: false,
        wired: false,
      },
      {
        kind: 'project_opencode_json',
        scope: 'project',
        path: 'C:\\repo\\opencode.json',
        exists: false,
        wired: false,
      },
      {
        kind: 'project_cursor_mcp_json',
        scope: 'project',
        path: 'C:\\repo\\.cursor\\mcp.json',
        exists: false,
        wired: false,
      },
      {
        kind: 'claude_user',
        scope: 'user',
        path: 'C:\\Users\\dev\\.claude.json',
        exists: true,
        wired: false,
      },
      {
        kind: 'cursor_user',
        scope: 'user',
        path: 'C:\\Users\\dev\\.cursor\\mcp.json',
        exists: false,
        wired: false,
      },
      {
        kind: 'opencode_user',
        scope: 'user',
        path: 'C:\\Users\\dev\\.config\\opencode\\opencode.json',
        exists: false,
        wired: false,
      },
    ],
    warnings: [],
    engine_reachable: true,
    fabrik_detected_by_t3: false,
    agent_servers: [],
    gateway_enabled: false,
    gateway_servers: [],
    startup_failures: [],
    ...overrides,
  };
}

describe('T3McpWiringCard', () => {
  let container: HTMLElement;
  const spies: { mockRestore: () => void }[] = [];

  beforeEach(() => {
    resetRemotePermissionsForTest();
    resetEnvRuntimeForTest();
    setActiveEnvForTest('local');
    document.body.innerHTML = '';
    container = document.createElement('div');
    document.body.appendChild(container);
  });

  afterEach(() => {
    for (const s of spies.splice(0)) {
      s.mockRestore();
    }
    resetRemotePermissionsForTest();
    resetEnvRuntimeForTest();
    setActiveEnvForTest('local');
  });

  test('renders config targets, warnings, live T3 servers, gateway servers and startup failures', async () => {
    spies.push(
      spyOn(api, 'canvasInspectT3MCPWiring').mockReturnValue(
        okAsync(
          sampleReport({
            project_wired: true,
            wired: true,
            ready: true,
            fabrik_detected_by_t3: true,
            warnings: ['Legacy warning in .cursor/mcp.json'],
            agent_servers: [
              {
                name: 'fabrik',
                transport: { type: 'stdio', command: 'fabrik', args: ['mcp'] },
                sources: [{ agent: 'claude', file: 'C:\\repo\\.mcp.json' }],
              },
            ],
            gateway_enabled: true,
            gateway_servers: [
              {
                name: 'github',
                summary: 'GitHub API tools',
                signIn: 'signed_in',
              },
              {
                name: 'slack',
                summary: 'Slack tools',
                signIn: '',
                unavailable: 'missing token',
              },
            ],
            startup_failures: [
              {
                name: 'broken-mcp',
                canDisable: true,
                definedBy: 'project',
                message: 'Failed to spawn process',
              },
            ],
          }),
        ),
      ),
    );

    const dispose = render(() => <T3McpWiringCard repoPath={'C:\\repo'} />, container);
    await flushTicks();

    expect(container.querySelector('[data-testid="t3-mcp-binary-badge"]')?.textContent).toBe(
      'Found',
    );
    expect(container.querySelector('[data-testid="t3-mcp-project-badge"]')?.textContent).toBe(
      'Project wired',
    );
    expect(container.querySelector('[data-testid="t3-mcp-live-badge"]')?.textContent).toBe(
      'Live in T3',
    );
    expect(container.textContent).toContain('.mcp.json (T3 Code & Claude)');
    expect(container.textContent).toContain('opencode.json');
    expect(container.textContent).toContain('.cursor/mcp.json');
    expect(container.textContent).toContain('Claude Code (user)');
    expect(container.textContent).toContain('Cursor (user)');
    expect(container.textContent).toContain('OpenCode (user)');
    expect(container.querySelector('[data-testid="t3-mcp-warnings"]')?.textContent).toContain(
      'Legacy warning in .cursor/mcp.json',
    );
    expect(
      container.querySelector('[data-testid="t3-mcp-agent-server-fabrik"]')?.textContent,
    ).toContain('Fabrik');
    expect(
      container.querySelector('[data-testid="t3-mcp-gateway-server-github"]')?.textContent,
    ).toContain('GitHub API tools');
    expect(
      container.querySelector('[data-testid="t3-mcp-gateway-server-slack"]')?.textContent,
    ).toContain('missing token');
    const failures = container.querySelector('[data-testid="t3-mcp-startup-failures"]');
    expect(failures?.getAttribute('role')).toBe('alert');
    expect(failures?.textContent).toContain('broken-mcp');
    expect(failures?.textContent).toContain('Failed to spawn process');

    dispose();
  });

  test('shows calm offline hint when T3 engine is not reachable', async () => {
    spies.push(
      spyOn(api, 'canvasInspectT3MCPWiring').mockReturnValue(
        okAsync(
          sampleReport({
            binary_found: false,
            engine_reachable: false,
          }),
        ),
      ),
    );

    const dispose = render(() => <T3McpWiringCard repoPath={'C:\\repo'} />, container);
    await flushTicks();

    expect(container.querySelector('[data-testid="t3-mcp-binary-badge"]')?.textContent).toBe(
      'Missing',
    );
    expect(container.querySelector('[data-testid="t3-mcp-live-badge"]')).toBeNull();
    expect(container.querySelector('[data-testid="t3-mcp-engine-offline"]')?.textContent).toContain(
      'Live T3 server inspection is available once T3 Code is running.',
    );

    dispose();
  });

  test('wires repo MCP and selected targets via canvasEnsureT3MCPWiringTargets', async () => {
    const inspectSpy = spyOn(api, 'canvasInspectT3MCPWiring').mockReturnValue(
      okAsync(sampleReport()),
    );
    spies.push(inspectSpy);

    const ensureSpy = spyOn(api, 'canvasEnsureT3MCPWiringTargets').mockImplementation(
      (repoPath, targets) =>
        okAsync(
          sampleReport({
            repo_path: repoPath,
            project_wired: true,
            user_wired: targets.includes('claude_user'),
            wired: true,
            ready: true,
            fabrik_detected_by_t3: true,
          }),
        ),
    );
    spies.push(ensureSpy);
    spies.push(spyOn(toast, 'success').mockImplementation(() => ''));

    const dispose = render(() => <T3McpWiringCard repoPath={'C:\\repo'} />, container);
    await flushTicks();

    const wireRepoBtn = container.querySelector<HTMLButtonElement>(
      '[data-testid="t3-mcp-wire-repo-btn"]',
    );
    expect(wireRepoBtn?.disabled).toBe(false);
    wireRepoBtn?.click();
    await flushTicks();

    expect(ensureSpy).toHaveBeenCalledWith('C:\\repo', []);
    expect(container.querySelector('[data-testid="t3-mcp-live-badge"]')?.textContent).toBe(
      'Live in T3',
    );

    const claudeRow = container.querySelector('[data-testid="t3-mcp-target-claude_user"]');
    const checkbox = claudeRow?.querySelector<HTMLInputElement>('input[type="checkbox"]');
    expect(checkbox).not.toBeNull();
    if (checkbox !== null && checkbox !== undefined) {
      checkbox.checked = true;
      checkbox.dispatchEvent(new Event('change', { bubbles: true }));
    }
    await flushTicks();

    const wireSelectedBtn = container.querySelector<HTMLButtonElement>(
      '[data-testid="t3-mcp-wire-selected-btn"]',
    );
    expect(wireSelectedBtn).not.toBeNull();
    expect(wireSelectedBtn?.textContent).toContain('Wire selected (1)');
    wireSelectedBtn?.click();
    await flushTicks();

    expect(ensureSpy).toHaveBeenCalledWith('C:\\repo', ['claude_user']);

    const recheckBtn = container.querySelector<HTMLButtonElement>(
      '[data-testid="t3-mcp-recheck-btn"]',
    );
    recheckBtn?.click();
    await flushTicks();
    expect(inspectSpy.mock.calls.length).toBeGreaterThan(1);

    dispose();
  });

  test('re-inspects when repoPath changes and surfaces errors', async () => {
    const inspectSpy = spyOn(api, 'canvasInspectT3MCPWiring').mockImplementation((repo) =>
      repo === 'C:\\bad'
        ? errAsync(new Error('inspect failed'))
        : okAsync(sampleReport({ repo_path: repo })),
    );
    spies.push(inspectSpy);

    const [repoPath, setRepoPath] = createSignal('C:\\repo-a');
    const dispose = render(() => <T3McpWiringCard repoPath={repoPath()} />, container);
    await flushTicks();
    expect(inspectSpy).toHaveBeenCalledWith('C:\\repo-a');

    setRepoPath('C:\\bad');
    await flushTicks();
    expect(container.querySelector('[data-testid="t3-mcp-error"]')?.textContent).toContain(
      'inspect failed',
    );

    dispose();
  });

  test('disables Wire Repo MCP when repoPath is empty or CapMachineSetup is denied', async () => {
    spies.push(spyOn(api, 'canvasInspectT3MCPWiring').mockReturnValue(okAsync(sampleReport())));

    const disposeNoRepo = render(() => <T3McpWiringCard repoPath="" />, container);
    await flushTicks();
    expect(
      container.querySelector<HTMLButtonElement>('[data-testid="t3-mcp-wire-repo-btn"]')?.disabled,
    ).toBe(true);
    disposeNoRepo();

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
              device_name: 'Laptop',
            }),
          ) as never,
      ),
    );
    spies.push(
      spyOn(EnvironmentService, 'Active').mockImplementation(() => resolvedCall('office')),
    );
    await refreshRemotePermissions();

    const disposeDenied = render(() => <T3McpWiringCard repoPath={'C:\\repo'} />, container);
    await flushTicks();
    expect(
      container.querySelector<HTMLButtonElement>('[data-testid="t3-mcp-wire-repo-btn"]')?.disabled,
    ).toBe(true);
    disposeDenied();
  });
});
