import { afterEach, describe, expect, test } from 'bun:test';
import { createSignal } from 'solid-js';
import { render } from 'solid-js/web';
import { SettingsSearchProvider } from './settings-highlight';
import { T3EngineCard, type T3EngineCardProps, type T3EngineStatusView } from './t3-engine-card';

function sampleStatus(overrides: Partial<T3EngineStatusView> = {}): T3EngineStatusView {
  return {
    state: 'running',
    binaryPath: 'C:\\Users\\dev\\.fabrik\\bin\\t3code.exe',
    version: '0.4.2',
    pinnedVersion: 'v0.4.2',
    protocolVersion: '2025-06-18',
    baseDir: 'C:\\Users\\dev\\.fabrik\\t3',
    port: 43110,
    attached: false,
    configBaseDir: '',
    configBinaryPath: '',
    lastError: '',
    mcpWired: true,
    ...overrides,
  };
}

function byTestId(host: ParentNode, id: string): HTMLElement | null {
  return host.querySelector<HTMLElement>(`[data-testid="${id}"]`);
}

function buttonByTestId(host: ParentNode, id: string): HTMLButtonElement | null {
  return host.querySelector<HTMLButtonElement>(`[data-testid="${id}"]`);
}

function inputByTestId(host: ParentNode, id: string): HTMLInputElement | null {
  return host.querySelector<HTMLInputElement>(`[data-testid="${id}"]`);
}

function createHarness(initial: Partial<T3EngineCardProps> = {}) {
  const calls = {
    restart: 0,
    install: 0,
    refresh: 0,
    configUpdates: [] as { baseDir: string; binaryPath: string }[],
    wireMCP: 0,
    openMcpSettings: 0,
  };
  let current: T3EngineCardProps = {
    status: sampleStatus(),
    loading: false,
    busyAction: null,
    canManage: true,
    repoPath: 'C:\\repo',
    onRestart: () => {
      calls.restart += 1;
    },
    onInstallOrUpdate: () => {
      calls.install += 1;
    },
    onRefresh: () => {
      calls.refresh += 1;
    },
    onUpdateConfig: (baseDir, binaryPath) => {
      calls.configUpdates.push({ baseDir, binaryPath });
    },
    onWireMCP: () => {
      calls.wireMCP += 1;
    },
    onOpenMcpSettings: () => {
      calls.openMcpSettings += 1;
    },
    ...initial,
  };
  const [props, setProps] = createSignal<T3EngineCardProps>(current);
  const host = document.createElement('div');
  document.body.appendChild(host);
  const dispose = render(
    () => (
      <SettingsSearchProvider>
        <T3EngineCard {...props()} />
      </SettingsSearchProvider>
    ),
    host,
  );
  return {
    host,
    calls,
    update(patch: Partial<T3EngineCardProps>) {
      current = { ...current, ...patch };
      setProps(current);
    },
    dispose() {
      dispose();
      host.remove();
    },
  };
}

const harnesses: ReturnType<typeof createHarness>[] = [];

function mount(initial: Partial<T3EngineCardProps> = {}) {
  const harness = createHarness(initial);
  harnesses.push(harness);
  return harness;
}

const flush = (): Promise<void> => new Promise((resolve) => setTimeout(resolve, 0));

afterEach(() => {
  for (const harness of harnesses.splice(0)) {
    harness.dispose();
  }
});

describe('T3EngineCard', () => {
  test('renders running status, Managed badge, version badge and engine details', () => {
    const h = mount();
    const text = h.host.textContent ?? '';

    expect(text).toContain('T3 Engine');
    expect(byTestId(h.host, 't3-engine-state-badge')?.textContent?.trim()).toBe('Running');
    expect(byTestId(h.host, 't3-engine-ownership-badge')?.textContent?.trim()).toBe('Managed');
    expect(byTestId(h.host, 't3-engine-version-badge')?.textContent).toContain('v0.4.2');
    expect(text).not.toContain('Legacy Archive');
    expect(text).toContain('C:\\Users\\dev\\.fabrik\\bin\\t3code.exe');
    expect(text).toContain('2025-06-18');
    expect(text).toContain('C:\\Users\\dev\\.fabrik\\t3');
    expect(text).toContain('43110');
    expect(byTestId(h.host, 't3-engine-mcp')?.textContent?.trim()).toBe('Wired');
    expect(byTestId(h.host, 't3-engine-wire-mcp')).toBeNull();
    expect(buttonByTestId(h.host, 't3-engine-configure-mcp')?.disabled).toBe(false);
    expect(buttonByTestId(h.host, 't3-engine-restart')?.textContent).toContain('Restart');
    expect(buttonByTestId(h.host, 't3-engine-restart')?.disabled).toBe(false);
    expect(buttonByTestId(h.host, 't3-engine-install')?.disabled).toBe(false);
  });

  test('renders Attached (external) badge and Reconnect label when attached', () => {
    const h = mount({
      status: sampleStatus({ attached: true }),
    });

    expect(byTestId(h.host, 't3-engine-ownership-badge')?.textContent?.trim()).toBe(
      'Attached (external)',
    );
    expect(buttonByTestId(h.host, 't3-engine-restart')?.textContent).toContain('Reconnect');
  });

  test('emits refresh, restart and install/update intents with an update label', () => {
    const h = mount({ status: sampleStatus({ version: '0.4.1', pinnedVersion: '0.4.2' }) });
    expect(byTestId(h.host, 't3-engine-install')?.textContent).toContain('Update to v0.4.2');

    buttonByTestId(h.host, 't3-engine-restart')?.click();
    buttonByTestId(h.host, 't3-engine-install')?.click();
    buttonByTestId(h.host, 't3-engine-refresh')?.click();

    expect(h.calls.restart).toBe(1);
    expect(h.calls.install).toBe(1);
    expect(h.calls.refresh).toBe(1);
  });

  test('saves and resets T3 Home and custom t3 binary inputs', async () => {
    const h = mount({
      status: sampleStatus({
        configBaseDir: '',
        configBinaryPath: '',
      }),
    });

    expect(buttonByTestId(h.host, 't3-engine-config-save')?.disabled).toBe(true);
    expect(buttonByTestId(h.host, 't3-engine-config-reset')).toBeNull();

    const baseInput = inputByTestId(h.host, 't3-engine-config-base-dir');
    const binInput = inputByTestId(h.host, 't3-engine-config-binary-path');
    if (baseInput !== null) {
      baseInput.value = 'D:\\t3-home';
      baseInput.dispatchEvent(new Event('input', { bubbles: true }));
    }
    if (binInput !== null) {
      binInput.value = 'D:\\bin\\t3.exe';
      binInput.dispatchEvent(new Event('input', { bubbles: true }));
    }
    await flush();

    const saveBtn = buttonByTestId(h.host, 't3-engine-config-save');
    expect(saveBtn?.disabled).toBe(false);
    saveBtn?.click();
    expect(h.calls.configUpdates).toEqual([
      { baseDir: 'D:\\t3-home', binaryPath: 'D:\\bin\\t3.exe' },
    ]);

    h.update({
      status: sampleStatus({
        configBaseDir: 'D:\\t3-home',
        configBinaryPath: 'D:\\bin\\t3.exe',
      }),
    });
    await flush();

    const resetBtn = buttonByTestId(h.host, 't3-engine-config-reset');
    expect(resetBtn).not.toBeNull();
    resetBtn?.click();
    expect(h.calls.configUpdates).toEqual([
      { baseDir: 'D:\\t3-home', binaryPath: 'D:\\bin\\t3.exe' },
      { baseDir: '', binaryPath: '' },
    ]);
  });

  test('shows Wire Fabrik MCP button when unwired with repoPath and Configure MCP triggers navigation', () => {
    const h = mount({
      status: sampleStatus({ mcpWired: false }),
      repoPath: 'C:\\repo',
    });

    expect(byTestId(h.host, 't3-engine-mcp')?.textContent?.trim()).toBe('Not wired');
    const wireBtn = buttonByTestId(h.host, 't3-engine-wire-mcp');
    expect(wireBtn).not.toBeNull();
    wireBtn?.click();
    expect(h.calls.wireMCP).toBe(1);

    buttonByTestId(h.host, 't3-engine-configure-mcp')?.click();
    expect(h.calls.openMcpSettings).toBe(1);

    h.update({ repoPath: '' });
    expect(buttonByTestId(h.host, 't3-engine-wire-mcp')).toBeNull();
  });

  test('shows not-installed guidance and keeps restart disabled', () => {
    const h = mount({
      status: sampleStatus({ state: 'not_installed', version: '', pinnedVersion: '' }),
    });

    expect(byTestId(h.host, 't3-engine-state-badge')?.textContent?.trim()).toBe('Not installed');
    expect(byTestId(h.host, 't3-engine-not-installed')?.textContent).toContain(
      'T3 Code is not installed on this machine.',
    );
    expect(byTestId(h.host, 't3-engine-version-badge')?.textContent).toContain('Version unknown');

    const restart = buttonByTestId(h.host, 't3-engine-restart');
    const install = buttonByTestId(h.host, 't3-engine-install');
    expect(restart?.disabled).toBe(true);
    expect(install?.disabled).toBe(false);
    expect(install?.textContent).toContain('Install');

    restart?.click();
    install?.click();
    expect(h.calls.restart).toBe(0);
    expect(h.calls.install).toBe(1);
  });

  test('surfaces lastError as an alert with the error state badge', () => {
    const h = mount({
      status: sampleStatus({ state: 'error', lastError: 'engine handshake timed out' }),
    });

    expect(byTestId(h.host, 't3-engine-state-badge')?.textContent?.trim()).toBe('Error');
    const errorBox = byTestId(h.host, 't3-engine-error');
    expect(errorBox?.getAttribute('role')).toBe('alert');
    expect(errorBox?.textContent).toContain('engine handshake timed out');
  });

  test('loading without a status shows an honest checking state and no fake details', () => {
    const h = mount({ status: null, loading: true });

    expect(byTestId(h.host, 't3-engine-state-badge')?.textContent?.trim()).toBe('Checking…');
    expect(byTestId(h.host, 't3-engine-loading')?.textContent).toContain(
      'Checking T3 engine status…',
    );
    expect(byTestId(h.host, 't3-engine-version-badge')).toBeNull();
    expect(byTestId(h.host, 't3-engine-port')).toBeNull();
    expect(byTestId(h.host, 't3-engine-restart')).toBeNull();
    expect(buttonByTestId(h.host, 't3-engine-refresh')?.disabled).toBe(true);
    expect(h.host.textContent).not.toContain('Not listening');
  });

  test('missing status without loading offers refresh instead of fake values', () => {
    const h = mount({ status: null, loading: false });

    expect(byTestId(h.host, 't3-engine-state-badge')?.textContent?.trim()).toBe('Unavailable');
    expect(byTestId(h.host, 't3-engine-unavailable')?.textContent).toContain(
      'T3 engine status unavailable.',
    );
    expect(byTestId(h.host, 't3-engine-restart')).toBeNull();
    const refresh = buttonByTestId(h.host, 't3-engine-refresh');
    expect(refresh?.disabled).toBe(false);
    refresh?.click();
    expect(h.calls.refresh).toBe(1);
  });

  test('refreshing keeps the previous status visible', () => {
    const h = mount({ loading: true });

    expect(byTestId(h.host, 't3-engine-state-badge')?.textContent?.trim()).toBe('Running');
    expect(byTestId(h.host, 't3-engine-refreshing')?.textContent).toContain(
      'Refreshing T3 engine status…',
    );
    expect(byTestId(h.host, 't3-engine-binary')).not.toBeNull();
    expect(buttonByTestId(h.host, 't3-engine-refresh')?.disabled).toBe(true);
  });

  test('busy actions disable controls and show progress labels', () => {
    const restarting = mount({ busyAction: 'restart' });
    const restartButton = buttonByTestId(restarting.host, 't3-engine-restart');
    expect(restartButton?.textContent).toContain('Restarting…');
    expect(restartButton?.disabled).toBe(true);
    expect(buttonByTestId(restarting.host, 't3-engine-install')?.disabled).toBe(true);
    restartButton?.click();
    expect(restarting.calls.restart).toBe(0);

    const reconnecting = mount({
      busyAction: 'restart',
      status: sampleStatus({ attached: true }),
    });
    expect(buttonByTestId(reconnecting.host, 't3-engine-restart')?.textContent).toContain(
      'Reconnecting…',
    );

    const updating = mount({ busyAction: 'install' });
    expect(buttonByTestId(updating.host, 't3-engine-install')?.textContent).toContain('Updating…');

    const installing = mount({
      busyAction: 'install',
      status: sampleStatus({ state: 'not_installed' }),
    });
    expect(buttonByTestId(installing.host, 't3-engine-install')?.textContent).toContain(
      'Installing…',
    );

    const savingConfig = mount({ busyAction: 'config' });
    expect(buttonByTestId(savingConfig.host, 't3-engine-config-save')?.textContent).toContain(
      'Saving…',
    );

    const wiringMcp = mount({
      busyAction: 'mcp',
      status: sampleStatus({ mcpWired: false }),
    });
    expect(buttonByTestId(wiringMcp.host, 't3-engine-wire-mcp')?.textContent).toContain('Wiring…');
  });

  test('read-only mode disables mutations but keeps refresh available', () => {
    const h = mount({
      canManage: false,
      status: sampleStatus({ mcpWired: false, configBaseDir: '/tmp/t3' }),
    });

    expect(byTestId(h.host, 't3-engine-readonly')?.textContent).toContain(
      'managed on the host machine',
    );
    const restart = buttonByTestId(h.host, 't3-engine-restart');
    const install = buttonByTestId(h.host, 't3-engine-install');
    const wire = buttonByTestId(h.host, 't3-engine-wire-mcp');
    const saveCfg = buttonByTestId(h.host, 't3-engine-config-save');
    const resetCfg = buttonByTestId(h.host, 't3-engine-config-reset');
    expect(restart?.disabled).toBe(true);
    expect(install?.disabled).toBe(true);
    expect(wire?.disabled).toBe(true);
    expect(saveCfg?.disabled).toBe(true);
    expect(resetCfg?.disabled).toBe(true);
    expect(inputByTestId(h.host, 't3-engine-config-base-dir')?.disabled).toBe(true);
    expect(inputByTestId(h.host, 't3-engine-config-binary-path')?.disabled).toBe(true);
    restart?.click();
    install?.click();
    wire?.click();
    expect(h.calls.restart).toBe(0);
    expect(h.calls.install).toBe(0);
    expect(h.calls.wireMCP).toBe(0);

    const refresh = buttonByTestId(h.host, 't3-engine-refresh');
    expect(refresh?.disabled).toBe(false);
    refresh?.click();
    expect(h.calls.refresh).toBe(1);
  });

  test('maps transitional states to clear status labels', () => {
    const cases: readonly (readonly [T3EngineStatusView['state'], string])[] = [
      ['starting', 'Starting…'],
      ['stopped', 'Stopped'],
    ];
    for (const [state, label] of cases) {
      const h = mount({ status: sampleStatus({ state }) });
      expect(byTestId(h.host, 't3-engine-state-badge')?.textContent?.trim()).toBe(label);
    }
  });

  test('shows MCP wiring and empty field fallbacks honestly', () => {
    const h = mount({
      status: sampleStatus({
        mcpWired: false,
        binaryPath: '',
        protocolVersion: '',
        baseDir: '',
        port: 0,
      }),
    });

    expect(byTestId(h.host, 't3-engine-mcp')?.textContent?.trim()).toBe('Not wired');
    expect(byTestId(h.host, 't3-engine-binary')?.textContent?.trim()).toBe('Not reported');
    expect(byTestId(h.host, 't3-engine-protocol')?.textContent?.trim()).toBe('Not reported');
    expect(byTestId(h.host, 't3-engine-base-dir')?.textContent?.trim()).toBe('Not reported');
    expect(byTestId(h.host, 't3-engine-port')?.textContent?.trim()).toBe('Not listening');
  });
});
