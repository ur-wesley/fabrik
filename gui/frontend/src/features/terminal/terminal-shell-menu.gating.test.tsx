import { afterEach, beforeEach, describe, expect, it, spyOn } from 'bun:test';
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
import { TerminalShellMenu } from './terminal-shell-menu';

const NEW_TAB = 'button[aria-label="New terminal tab"]';

function viewWith(caps: Capability[], terminal: boolean): string {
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

let container: HTMLDivElement;
let dispose: (() => void) | undefined;

function mount(): void {
  container = document.createElement('div');
  document.body.appendChild(container);
  dispose = render(() => <TerminalShellMenu onNewTab={() => undefined} />, container);
}

beforeEach(async () => {
  resetRemotePermissionsForTest();
  await resetEnvRuntimeForTest();
});

afterEach(async () => {
  dispose?.();
  container?.remove();
  resetRemotePermissionsForTest();
  await resetEnvRuntimeForTest();
});

describe('terminal dock new-tab control', () => {
  it('shows the new terminal control on This machine', () => {
    mount();
    expect(container.querySelector(NEW_TAB)).not.toBeNull();
  });

  it('hides the new terminal control on a remote machine without the terminal capability', async () => {
    await makeRemoteActive('office');
    const invoke = spyOn(BindingEnvironmentService, 'Invoke').mockImplementation(
      () => resolvedCall(viewWith([Capability.CapChat], false)) as never,
    );
    await refreshRemotePermissions();
    mount();
    expect(container.querySelector(NEW_TAB)).toBeNull();
    invoke.mockRestore();
  });

  it('shows the new terminal control on a remote machine that grants the terminal', async () => {
    await makeRemoteActive('office');
    const invoke = spyOn(BindingEnvironmentService, 'Invoke').mockImplementation(
      () => resolvedCall(viewWith([Capability.CapTerminal], true)) as never,
    );
    await refreshRemotePermissions();
    mount();
    expect(container.querySelector(NEW_TAB)).not.toBeNull();
    invoke.mockRestore();
  });
});
