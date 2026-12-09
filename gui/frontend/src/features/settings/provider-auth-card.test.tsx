import { afterEach, beforeEach, describe, expect, it, spyOn } from 'bun:test';
import { render } from 'solid-js/web';
import { EnvironmentService as BindingEnvironmentService } from '../../../bindings/github.com/ur-wesley/fabrik/gui/index.js';
import { Capability } from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';
import type { CanvasProviderAuthStatus } from '../../types/canvas';
import {
  makeRemoteActive,
  resetEnvRuntimeForTest,
  resolvedCall,
} from '../environments/env-test-support';
import {
  refreshRemotePermissions,
  resetRemotePermissionsForTest,
} from '../environments/use-remote-permissions';
import { ProviderAuthCard } from './provider-auth-card';

function authStatus(): CanvasProviderAuthStatus {
  return {
    provider: 'claude',
    binary: 'claude',
    installed: true,
    enabled: true,
    authenticated: false,
    can_login: true,
    can_logout: true,
    login_interactive: true,
    logout_interactive: false,
    checked_at: '2026-01-01T00:00:00Z',
  };
}

/** A remote guest holding exactly these capabilities (view is implicit). */
async function remoteWith(caps: Capability[], terminal = false): Promise<void> {
  await makeRemoteActive('office');
  const view = JSON.stringify({
    preset: 'custom',
    all_projects: true,
    projects: [],
    caps: [Capability.CapView, ...caps],
    roots: [],
    terminal,
    device_id: 'dev-1',
    device_name: 'Laptop',
  });
  spyOn(BindingEnvironmentService, 'Invoke').mockImplementation(
    (_env: string, method: string) =>
      resolvedCall(method === '$server.Permissions' ? view : 'null') as never,
  );
  await refreshRemotePermissions();
}

function mountCard(): { host: HTMLDivElement; dispose: () => void } {
  const host = document.createElement('div');
  document.body.appendChild(host);
  const dispose = render(
    () => (
      <ProviderAuthCard
        provider="claude"
        title="Claude Code"
        authInfo={authStatus()}
        checking={false}
        busy={false}
        actionOutput={null}
        onCheck={() => undefined}
        onStartLogin={() => undefined}
        onLogout={() => undefined}
      />
    ),
    host,
  );
  return { host, dispose };
}

function loginButton(host: HTMLElement): HTMLButtonElement | null {
  return host.querySelector<HTMLButtonElement>('[data-testid="provider-auth-login-btn"]');
}

/** The disabled-with-title wrapper `Button` puts around a disabled control's tooltip. */
function loginHint(host: HTMLElement): string | null {
  return loginButton(host)?.parentElement?.getAttribute('title') ?? null;
}

beforeEach(() => {
  resetRemotePermissionsForTest();
});

afterEach(async () => {
  resetRemotePermissionsForTest();
  await resetEnvRuntimeForTest();
});

describe('ProviderAuthCard interactive login gating', () => {
  it('stays enabled on This machine', () => {
    const { host, dispose } = mountCard();
    try {
      expect(loginButton(host)?.hasAttribute('disabled')).toBe(false);
      expect(loginHint(host)).toBeNull();
    } finally {
      dispose();
      host.remove();
    }
  });

  it('needs terminal access in addition to machine setup on a remote machine', async () => {
    await remoteWith([Capability.CapMachineSetup]);
    const { host, dispose } = mountCard();
    try {
      expect(loginButton(host)?.hasAttribute('disabled')).toBe(true);
      expect(loginHint(host)).toContain('terminal access');
      expect(loginButton(host)?.className).toContain('disabled:cursor-not-allowed');
    } finally {
      dispose();
      host.remove();
    }
  });

  it('needs terminal access when the remote grants the capability but disabled its terminal', async () => {
    await remoteWith([Capability.CapMachineSetup, Capability.CapTerminal]);
    const { host, dispose } = mountCard();
    try {
      expect(loginButton(host)?.hasAttribute('disabled')).toBe(true);
      expect(loginHint(host)).toContain('terminal access');
    } finally {
      dispose();
      host.remove();
    }
  });

  it('is enabled with machine setup and terminal access', async () => {
    await remoteWith([Capability.CapMachineSetup, Capability.CapTerminal], true);
    const { host, dispose } = mountCard();
    try {
      expect(loginButton(host)?.hasAttribute('disabled')).toBe(false);
      expect(loginHint(host)).toBeNull();
    } finally {
      dispose();
      host.remove();
    }
  });

  it('names machine setup when the remote withholds it', async () => {
    await remoteWith([Capability.CapTerminal], true);
    const { host, dispose } = mountCard();
    try {
      expect(loginButton(host)?.hasAttribute('disabled')).toBe(true);
      expect(loginHint(host)).toContain('machine setup');
    } finally {
      dispose();
      host.remove();
    }
  });
});
