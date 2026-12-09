import { afterEach, beforeEach, describe, expect, it, mock, spyOn } from 'bun:test';
import { render } from 'solid-js/web';
import { EnvironmentService as BindingEnvironmentService } from '../../../bindings/github.com/ur-wesley/fabrik/gui/index.js';
import { Capability } from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';
import {
  makeRemoteActive,
  resetEnvRuntimeForTest,
  resolvedCall,
} from '../environments/env-test-support';
import {
  refreshRemotePermissions,
  resetRemotePermissionsForTest,
} from '../environments/use-remote-permissions';
import { useTerminalStore } from '../../stores/terminal-store';
import { TerminalSurfaceArea } from './terminal-surface-area';

const REPO = '/srv/repo-gated';
const PERMISSIONS_METHOD = '$server.Permissions';

function permissionsView(caps: readonly Capability[], terminal: boolean): string {
  return JSON.stringify({
    preset: 'custom',
    all_projects: true,
    projects: [],
    caps: [Capability.CapView, ...caps],
    roots: [],
    terminal,
    device_id: 'dev-1',
    device_name: 'Laptop',
  });
}

/**
 * Answers every remote call of the active environment: the permission probe plus the terminal
 * methods, which are recorded so a test can prove they were never issued.
 */
function answerRemote(
  caps: readonly Capability[],
  terminal: boolean,
): {
  readonly terminalCalls: string[];
  restore: () => void;
} {
  const terminalCalls: string[] = [];
  const invoke = spyOn(BindingEnvironmentService, 'Invoke').mockImplementation(((
    _env: string,
    method: string,
  ) => {
    if (method === PERMISSIONS_METHOD) {
      return resolvedCall(permissionsView(caps, terminal));
    }
    if (method.startsWith('TerminalService.')) {
      terminalCalls.push(method);
      return resolvedCall('null');
    }
    return resolvedCall('null');
  }) as never);
  return { terminalCalls, restore: () => invoke.mockRestore() };
}

let host: HTMLDivElement;
let dispose: (() => void) | undefined;
let restoreRemote: (() => void) | undefined;
// Counts store initializations, the call that asks the engine for its shells.
let initSpy: { readonly mock: { readonly calls: readonly unknown[][] } } | undefined;

function countInitializations(): void {
  initSpy = spyOn(useTerminalStore(), 'ensureInitialized');
}

async function activateRemote(caps: readonly Capability[], terminal: boolean): Promise<string[]> {
  await makeRemoteActive('office');
  const remote = answerRemote(caps, terminal);
  restoreRemote = remote.restore;
  await refreshRemotePermissions();
  countInitializations();
  return remote.terminalCalls;
}

function mountSurface(): void {
  host = document.createElement('div');
  document.body.appendChild(host);
  dispose = render(() => <TerminalSurfaceArea repoPath={REPO} />, host);
}

function openTerminalButton(): HTMLButtonElement | undefined {
  return Array.from(host.querySelectorAll('button')).find((button) =>
    button.textContent?.includes('Open Terminal'),
  );
}

beforeEach(async () => {
  resetRemotePermissionsForTest();
  await resetEnvRuntimeForTest();
});

afterEach(async () => {
  mock.restore();
  dispose?.();
  dispose = undefined;
  host?.remove();
  initSpy = undefined;
  restoreRemote?.();
  restoreRemote = undefined;
  resetRemotePermissionsForTest();
  await resetEnvRuntimeForTest();
});

describe('terminal surface without CapTerminal', () => {
  it('never issues a terminal call and disables Open Terminal', async () => {
    const terminalCalls = await activateRemote([Capability.CapChat], false);

    mountSurface();
    await new Promise((resolve) => setTimeout(resolve, 20));

    expect(initSpy?.mock.calls.length).toBe(0);
    expect(terminalCalls).toEqual([]);
    const openButton = openTerminalButton();
    expect(openButton).toBeDefined();
    expect(openButton?.disabled).toBe(true);
    expect(openButton?.closest('[title]')?.getAttribute('title')).toStartWith('Not permitted on');
  });

  it('initializes the terminal once a remote grants CapTerminal', async () => {
    await activateRemote([Capability.CapTerminal], true);

    mountSurface();
    await new Promise((resolve) => setTimeout(resolve, 20));

    expect(initSpy?.mock.calls.length).toBeGreaterThan(0);
    expect(openTerminalButton()?.disabled).toBe(false);
  });
});
