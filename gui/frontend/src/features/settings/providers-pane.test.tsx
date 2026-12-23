import { afterEach, beforeEach, describe, expect, spyOn, test } from 'bun:test';
import { render } from 'solid-js/web';
import { toast } from 'solid-sonner';
import { fromPromise } from '@ur-wesley/ts-prelude/result';
import { EnvironmentService as BindingEnvironmentService } from '../../../bindings/github.com/ur-wesley/fabrik/gui/index.js';
import { Capability } from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';
import { api } from '../../lib/api';
import { resetEnvRuntimeForTest, setActiveEnvForTest } from '../../lib/api/env-runtime';
import { EnvironmentService } from '../../lib/api/services.gen';
import type {
  CanvasACPDiscovery,
  CanvasConfigPublic,
  CanvasProviderActionResult,
  CanvasProviderAuthStatus,
  CanvasProviderVersion,
  T3EngineStatusInfo,
} from '../../types/canvas';
import {
  resetRemotePermissionsForTest,
  refreshRemotePermissions,
} from '../environments/use-remote-permissions';
import { makeRemoteActive, resolvedCall } from '../environments/env-test-support';
import { DecisionPane } from './decision-pane';
import { OrchestrationPane } from './orchestration-pane';
import { resetProviderAuthStoreForTest } from './provider-auth-store';
import { resetProviderVersionsStoreForTest } from './provider-versions-store';
import { ProvidersPane } from './providers-pane';
import { buildSettingsSearchCatalog } from './settings-search';
import { createDefaultCanvasConfig } from './settings-config-schema';
import { resetSettingsConfigStoreForTest } from './settings-config-store';

function okResult<T>(value: T) {
  return fromPromise(Promise.resolve(value), (err) =>
    err instanceof Error ? err : new Error(String(err)),
  );
}

function makeAuthStatuses(): CanvasProviderAuthStatus[] {
  const now = new Date().toISOString();
  return [
    {
      provider: 'opencode',
      binary: 'opencode',
      installed: true,
      enabled: true,
      authenticated: true,
      account_label: 'OpenCode, GitHub Copilot',
      auth_method: 'oauth',
      auth_providers: ['OpenCode', 'GitHub Copilot'],
      can_login: true,
      can_logout: true,
      login_interactive: true,
      logout_interactive: true,
      checked_at: now,
    },
    {
      provider: 'cursor',
      binary: 'cursor-agent',
      installed: true,
      enabled: true,
      authenticated: true,
      account_label: 'dev@example.com',
      display_name: 'Dev',
      auth_method: 'token',
      plan_tier: 'Pro',
      can_login: true,
      can_logout: true,
      login_interactive: true,
      logout_interactive: false,
      checked_at: now,
    },
    {
      provider: 'claude',
      binary: 'claude',
      installed: true,
      enabled: true,
      authenticated: false,
      can_login: true,
      can_logout: true,
      login_interactive: true,
      logout_interactive: false,
      checked_at: now,
    },
    {
      provider: 'antigravity',
      binary: 'agy',
      installed: false,
      enabled: true,
      authenticated: false,
      can_login: false,
      can_logout: false,
      login_interactive: false,
      logout_interactive: false,
      note: 'Not installed',
      checked_at: now,
    },
    {
      provider: 'acp',
      binary: '',
      installed: false,
      enabled: false,
      authenticated: false,
      can_login: false,
      can_logout: false,
      login_interactive: false,
      logout_interactive: false,
      note: 'Generic ACP agents manage their own credentials via environment variables.',
      checked_at: now,
    },
  ];
}

function makeConfig(): CanvasConfigPublic {
  return {
    acp: {
      default_provider: 'opencode',
      default_agent: 'general',
      default_access_mode: 'full',
      timeout_seconds: 120,
      failover_chain: [],
      auto_failover: true,
      max_auto_continue: 3,
      background_compaction: true,
      providers: {},
    },
    build: {
      default_orchestrator: 'orchestrator',
      default_subagents: ['explore', 'builder', 'tester', 'reviewer'],
      fast_subagent_model: '',
      subagent_models: {},
      subagent_pool: [],
      prefer_cross_provider: true,
      max_retries: 2,
    },
    decision: {
      default_model: 'local',
      auto_fallback_to_local: true,
      models: {},
    },
    classifier: {
      fast_path_confidence_threshold: 70,
      require_working_backwards_for_type1: true,
      graph_communities_threshold: 3,
      graph_impacted_threshold: 25,
      type1_keywords: [],
      type2_keywords: [],
      migration_path_patterns: [],
    },
    rubric: {
      default_criteria: [],
      score_scale_min: 1,
      score_scale_max: 5,
      auto_score_options_with_model: true,
    },
    compression: {
      in_enabled: false,
      in_mode: 'smart_max',
      out_enabled: false,
      out_mode: 'full',
    },
    rtk: {
      enabled: true,
      auto_rewrite_workflows: true,
      ultra_compact: false,
      binary_path: '',
    },
  };
}

function makeDiscovery(): CanvasACPDiscovery[] {
  return [
    {
      provider: 'opencode',
      binary: 'opencode',
      enabled: true,
      is_default: true,
      default_model: 'm1',
      thinking_enabled: true,
      thinking_level: 'auto',
      model_access: 'all',
      total_models_count: 1,
      available_models: [{ id: 'm1', label: 'M1' }],
      installed: true,
      version: '1.0',
      models_count: 1,
      fallback: false,
      capabilities: {
        queued_messages: true,
        active_steering: true,
        interrupt_turn: true,
        interactive_ask: true,
        interactive_questions: true,
        native_fork: false,
        compact: true,
        non_code_tool_boundary: true,
        strong_terminal_status: false,
        resume_session: true,
      },
    },
  ];
}

function makeT3Status(overrides: Partial<T3EngineStatusInfo> = {}): T3EngineStatusInfo {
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

function makeVersions(): CanvasProviderVersion[] {
  return [
    {
      provider: 'opencode',
      binary: 'opencode',
      resolved_path: 'opencode',
      installed: true,
      installed_version: '2.4.1',
      installed_raw: 'opencode v2.4.1',
      latest_version: '2.4.2',
      update_available: true,
      status: 'update_available',
      install_method: 'opencode upgrade',
      manual_command: 'opencode upgrade',
      can_install: false,
      can_update: true,
      checked_at: '2026-11-26T18:00:00Z',
    },
    {
      provider: 'antigravity',
      binary: 'agy',
      installed: false,
      update_available: false,
      status: 'not_installed',
      install_method: 'Official install script',
      manual_command: 'curl -fsSL https://antigravity.google/cli/install.sh | bash',
      can_install: true,
      can_update: false,
      latest_version: '1.5.18',
      checked_at: '2026-11-26T18:00:00Z',
    },
  ];
}

describe('Providers, Orchestration, and Decision panes', () => {
  beforeEach(() => {
    resetSettingsConfigStoreForTest();
    resetProviderVersionsStoreForTest();
    resetProviderAuthStoreForTest();
    resetRemotePermissionsForTest();
    setActiveEnvForTest('local');
  });

  afterEach(() => {
    resetSettingsConfigStoreForTest();
    resetProviderVersionsStoreForTest();
    resetProviderAuthStoreForTest();
    resetRemotePermissionsForTest();
  });

  test('ProvidersPane mounts cleanly without auto-save or duplicate controls', async () => {
    const cfg = makeConfig();
    const disc = makeDiscovery();
    const sGet = spyOn(api, 'canvasGetConfig').mockImplementation(() => okResult(cfg));
    const sDisc = spyOn(api, 'canvasACPDiscovery').mockImplementation(() => okResult(disc));
    const sSave = spyOn(api, 'canvasSaveConfig').mockImplementation(() => okResult(cfg));
    const sUsage = spyOn(api, 'canvasACPUsage').mockImplementation(() =>
      okResult({ checked_at: '', providers: [] }),
    );
    const sVer = spyOn(api, 'canvasCheckProviderVersions').mockImplementation(() => okResult([]));
    const sAuth = spyOn(api, 'canvasCheckProviderAuth').mockImplementation(() => okResult([]));

    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <ProvidersPane />, host);
    try {
      await new Promise((r) => setTimeout(r, 60));
      expect(sGet.mock.calls.length).toBe(1);
      expect(sDisc.mock.calls.length).toBe(1);
      expect(sVer.mock.calls.length).toBe(1);
      expect(sSave.mock.calls.length).toBe(0);
      expect(host.textContent?.includes('Checking CLI')).toBe(false);
      expect(host.textContent?.includes('Saving')).toBe(false);
      expect(host.querySelector('[role="tab"][aria-label="Antigravity"]')).not.toBeNull();
      expect(host.querySelector('[role="tab"][aria-label="Claude Code"]')).not.toBeNull();

      // Unified thinking control: single Thinking level select, no duplicate Thinking toggle.
      expect(host.querySelector('[aria-label="OpenCode default thinking level"]')).not.toBeNull();
      expect(host.querySelector('[aria-label="OpenCode thinking enabled"]')).toBeNull();

      // No duplicate default provider / default model buttons inside ProviderCard.
      expect(host.textContent?.includes('Set as default')).toBe(false);
      expect(host.textContent?.includes('Make default')).toBe(false);

      // Orchestration and Decision belong on their own subroute panes.
      expect(host.querySelector('[aria-label="Default decision model"]')).toBeNull();
      expect(host.querySelector('[aria-label="Default build orchestrator"]')).toBeNull();
    } finally {
      dispose();
      host.remove();
      sGet.mockRestore();
      sDisc.mockRestore();
      sSave.mockRestore();
      sUsage.mockRestore();
      sVer.mockRestore();
      sAuth.mockRestore();
    }
  });

  test('ProvidersPane mounts T3EngineCard and runs config, restart and install actions', async () => {
    const cfg = makeConfig();
    const disc = makeDiscovery();
    const sGet = spyOn(api, 'canvasGetConfig').mockImplementation(() => okResult(cfg));
    const sDisc = spyOn(api, 'canvasACPDiscovery').mockImplementation(() => okResult(disc));
    const sUsage = spyOn(api, 'canvasACPUsage').mockImplementation(() =>
      okResult({ checked_at: '', providers: [] }),
    );
    const sVer = spyOn(api, 'canvasCheckProviderVersions').mockImplementation(() => okResult([]));
    const sAuth = spyOn(api, 'canvasCheckProviderAuth').mockImplementation(() => okResult([]));
    let currentStatus = makeT3Status();
    const sT3 = spyOn(api, 'canvasT3EngineStatus').mockImplementation(() =>
      okResult(currentStatus),
    );
    const sCfg = spyOn(api, 'canvasUpdateT3EngineConfig').mockImplementation(
      (baseDir, binaryPath) => {
        currentStatus = makeT3Status({
          attached: true,
          config_base_dir: baseDir,
          config_binary_path: binaryPath,
        });
        return okResult(currentStatus);
      },
    );
    const sRestart = spyOn(api, 'canvasRestartT3Engine').mockImplementation(() =>
      okResult(currentStatus),
    );
    const sInstall = spyOn(api, 'canvasInstallOrUpdateT3Engine').mockImplementation(() =>
      okResult({
        installed: true,
        updated: true,
        binaryPath: currentStatus.binary_path,
        version: currentStatus.version,
        output: 'mock install',
      }),
    );
    const toastSuccess = spyOn(toast, 'success').mockImplementation(() => '');

    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <ProvidersPane />, host);
    try {
      await new Promise((r) => setTimeout(r, 60));

      expect(host.querySelector('[data-testid="t3-engine-card"]')).not.toBeNull();
      expect(host.querySelector('[data-testid="t3-engine-state-badge"]')?.textContent?.trim()).toBe(
        'Running',
      );
      expect(
        host.querySelector('[data-testid="t3-engine-ownership-badge"]')?.textContent?.trim(),
      ).toBe('Managed');
      expect(host.querySelector('[data-testid="t3-engine-version-badge"]')?.textContent).toContain(
        'v0.1.16',
      );
      expect(host.querySelector('[data-testid="t3-engine-mcp"]')?.textContent?.trim()).toBe(
        'Wired',
      );

      const discBeforeCfg = sDisc.mock.calls.length;
      const baseInput = host.querySelector(
        '[data-testid="t3-engine-config-base-dir"]',
      ) as HTMLInputElement | null;
      if (baseInput !== null) {
        baseInput.value = 'D:\\custom-t3';
        baseInput.dispatchEvent(new Event('input', { bubbles: true }));
      }
      await new Promise((r) => setTimeout(r, 20));
      const saveCfg = host.querySelector(
        '[data-testid="t3-engine-config-save"]',
      ) as HTMLButtonElement | null;
      expect(saveCfg?.disabled).toBe(false);
      saveCfg?.click();
      await new Promise((r) => setTimeout(r, 80));
      expect(sCfg.mock.calls.length).toBe(1);
      expect(sCfg.mock.calls[0]).toEqual(['D:\\custom-t3', '']);
      expect(sDisc.mock.calls.length).toBeGreaterThan(discBeforeCfg);
      expect(
        host.querySelector('[data-testid="t3-engine-ownership-badge"]')?.textContent?.trim(),
      ).toBe('Attached (external)');

      const discBeforeRestart = sDisc.mock.calls.length;
      const restart = host.querySelector(
        '[data-testid="t3-engine-restart"]',
      ) as HTMLButtonElement | null;
      expect(restart?.disabled).toBe(false);
      expect(restart?.textContent).toContain('Reconnect');
      restart?.click();
      await new Promise((r) => setTimeout(r, 80));
      expect(sRestart.mock.calls.length).toBe(1);
      expect(sDisc.mock.calls.length).toBeGreaterThan(discBeforeRestart);

      const discBeforeInstall = sDisc.mock.calls.length;
      const install = host.querySelector(
        '[data-testid="t3-engine-install"]',
      ) as HTMLButtonElement | null;
      expect(install?.disabled).toBe(false);
      install?.click();
      await new Promise((r) => setTimeout(r, 100));
      expect(sInstall.mock.calls.length).toBe(1);
      expect(sDisc.mock.calls.length).toBeGreaterThan(discBeforeInstall);
      expect(sT3.mock.calls.length).toBeGreaterThan(1);
      expect(toastSuccess.mock.calls.length).toBe(3);
    } finally {
      dispose();
      host.remove();
      sGet.mockRestore();
      sDisc.mockRestore();
      sUsage.mockRestore();
      sVer.mockRestore();
      sAuth.mockRestore();
      sT3.mockRestore();
      sCfg.mockRestore();
      sRestart.mockRestore();
      sInstall.mockRestore();
      toastSuccess.mockRestore();
    }
  });

  test('ProvidersPane unions dynamic T3 discovery providers into tabs and refreshes T3 providers', async () => {
    const cfg = makeConfig();
    const base = makeDiscovery()[0];
    if (base === undefined) {
      throw new Error('expected mock discovery entry');
    }
    const disc: CanvasACPDiscovery[] = [
      base,
      { ...base, provider: 'codex', binary: 'codex', is_default: false },
      { ...base, provider: 'kiro', binary: 'kiro', is_default: false },
    ];
    const sGet = spyOn(api, 'canvasGetConfig').mockImplementation(() => okResult(cfg));
    const sDisc = spyOn(api, 'canvasACPDiscovery').mockImplementation(() => okResult(disc));
    const sRefreshT3 = spyOn(api, 'canvasRefreshT3Providers').mockImplementation(() =>
      okResult(disc),
    );
    const sT3 = spyOn(api, 'canvasT3EngineStatus').mockImplementation(() =>
      okResult(makeT3Status()),
    );
    const sUsage = spyOn(api, 'canvasACPUsage').mockImplementation(() =>
      okResult({ checked_at: '', providers: [] }),
    );
    const sVer = spyOn(api, 'canvasCheckProviderVersions').mockImplementation(() => okResult([]));
    const sAuth = spyOn(api, 'canvasCheckProviderAuth').mockImplementation(() => okResult([]));

    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <ProvidersPane />, host);
    try {
      await new Promise((r) => setTimeout(r, 60));
      expect(host.querySelector('[role="tab"][aria-label="Codex"]')).not.toBeNull();
      expect(host.querySelector('[role="tab"][aria-label="Kiro"]')).not.toBeNull();

      const refreshBtn = Array.from(host.querySelectorAll('button')).find(
        (b) => b.textContent?.trim() === 'Refresh',
      );
      expect(refreshBtn).toBeDefined();
      refreshBtn?.click();
      await new Promise((r) => setTimeout(r, 60));
      expect(sRefreshT3.mock.calls.length).toBe(1);
      expect(sT3.mock.calls.length).toBeGreaterThan(1);
    } finally {
      dispose();
      host.remove();
      sGet.mockRestore();
      sDisc.mockRestore();
      sRefreshT3.mockRestore();
      sT3.mockRestore();
      sUsage.mockRestore();
      sVer.mockRestore();
      sAuth.mockRestore();
    }
  });

  test('ProvidersPane surfaces update available, Update all, and Install for missing CLI', async () => {
    const cfg = makeConfig();
    const disc = makeDiscovery();
    const versions = makeVersions();
    const firstVersion = versions[0];
    if (firstVersion === undefined) {
      throw new Error('expected mock opencode version entry');
    }
    const updatedOpencode: CanvasProviderVersion = {
      ...firstVersion,
      installed_version: '2.4.2',
      installed_raw: 'opencode v2.4.2',
      update_available: false,
      status: 'up_to_date',
    };
    const actionOut: CanvasProviderActionResult = {
      provider: 'opencode',
      action: 'update',
      success: true,
      previous_version: '2.4.1',
      current_version: '2.4.2',
      output: 'upgraded to 2.4.2',
      status: updatedOpencode,
    };

    const sGet = spyOn(api, 'canvasGetConfig').mockImplementation(() => okResult(cfg));
    const sDisc = spyOn(api, 'canvasACPDiscovery').mockImplementation(() => okResult(disc));
    const sUsage = spyOn(api, 'canvasACPUsage').mockImplementation(() =>
      okResult({ checked_at: '', providers: [] }),
    );
    let versionList: CanvasProviderVersion[] = [...versions];
    const sVer = spyOn(api, 'canvasCheckProviderVersions').mockImplementation(() =>
      okResult(versionList),
    );
    const sAuth = spyOn(api, 'canvasCheckProviderAuth').mockImplementation(() => okResult([]));
    const sAct = spyOn(api, 'canvasInstallOrUpdateProvider').mockImplementation(() => {
      versionList = [updatedOpencode, ...versions.slice(1)];
      return okResult(actionOut);
    });

    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <ProvidersPane />, host);
    try {
      await new Promise((r) => setTimeout(r, 60));

      // Outdated provider shows warning on tab, Update all button, and exactly one Update button.
      expect(
        host.querySelector('[data-testid="provider-tab-update-warning-opencode"]'),
      ).not.toBeNull();
      expect(host.querySelector('[data-testid="providers-update-all-btn"]')?.textContent).toContain(
        'Update all (1)',
      );
      expect(host.querySelector('[data-testid="provider-header-install-update"]')).toBeNull();
      expect(host.querySelectorAll('[data-testid="provider-install-update-btn"]').length).toBe(1);
      expect(host.querySelector('[data-testid="provider-installed-version"]')?.textContent).toBe(
        'v2.4.1',
      );
      expect(host.querySelector('[data-testid="provider-latest-version"]')?.textContent).toBe(
        'v2.4.2',
      );

      const updateBtn = host.querySelector(
        '[data-testid="provider-install-update-btn"]',
      ) as HTMLButtonElement | null;
      expect(updateBtn).not.toBeNull();
      expect(updateBtn?.textContent).toContain('Update to v2.4.2');
      updateBtn?.click();

      await new Promise((r) => setTimeout(r, 60));
      expect(sAct.mock.calls.length).toBe(1);
      expect(sAct.mock.calls[0]?.[0]).toBe('opencode');
      expect(sVer.mock.calls.length).toBe(2);
      expect(sVer.mock.calls[1]?.[0]).toBe(true);
      expect(host.querySelector('[data-testid="provider-installed-version"]')?.textContent).toBe(
        'v2.4.2',
      );
      expect(host.querySelector('[data-testid="providers-update-all-btn"]')).toBeNull();
      expect(host.querySelector('[data-testid="provider-install-update-btn"]')).toBeNull();

      // Dismiss output log works.
      const dismissBtn = host.querySelector(
        '[data-testid="provider-output-dismiss"]',
      ) as HTMLButtonElement | null;
      expect(dismissBtn).not.toBeNull();
      dismissBtn?.click();
      await new Promise((r) => setTimeout(r, 20));
      expect(host.querySelector('[data-testid="provider-action-output"]')).toBeNull();

      // Switching to missing Antigravity tab renders Install button.
      const agyTab = host.querySelector(
        '[role="tab"][aria-label="Antigravity"]',
      ) as HTMLButtonElement | null;
      agyTab?.click();
      await new Promise((r) => setTimeout(r, 20));
      expect(host.querySelector('[data-testid="provider-installed-version"]')?.textContent).toBe(
        'Not installed',
      );
      expect(
        host.querySelector('[data-testid="provider-install-update-btn"]')?.textContent,
      ).toContain('Install Antigravity');
    } finally {
      dispose();
      host.remove();
      sGet.mockRestore();
      sDisc.mockRestore();
      sUsage.mockRestore();
      sVer.mockRestore();
      sAuth.mockRestore();
      sAct.mockRestore();
    }
  });

  test('ProvidersPane surfaces failed/unchanged update output in red with error alert', async () => {
    const cfg = makeConfig();
    const disc = makeDiscovery();
    const claudeVer: CanvasProviderVersion = {
      provider: 'claude',
      binary: 'claude',
      resolved_path: 'C:\\WinGet\\Links\\claude.exe',
      installed: true,
      installed_version: '2.1.63',
      installed_raw: '2.1.63 (Claude Code)',
      latest_version: '2.1.332',
      update_available: true,
      status: 'update_available',
      install_source: 'WinGet',
      install_method: 'WinGet (Anthropic.ClaudeCode)',
      manual_command: 'winget upgrade --id Anthropic.ClaudeCode',
      can_install: false,
      can_update: true,
      checked_at: '2026-11-26T18:00:00Z',
    };
    const failedAction: CanvasProviderActionResult = {
      provider: 'claude',
      action: 'update',
      success: false,
      previous_version: '2.1.63',
      current_version: '2.1.63',
      output: 'No applicable update found.',
      error: 'claude is still at v2.1.63 (latest: v2.1.332)',
      status: claudeVer,
    };

    const sGet = spyOn(api, 'canvasGetConfig').mockImplementation(() => okResult(cfg));
    const sDisc = spyOn(api, 'canvasACPDiscovery').mockImplementation(() => okResult(disc));
    const sUsage = spyOn(api, 'canvasACPUsage').mockImplementation(() =>
      okResult({ checked_at: '', providers: [] }),
    );
    const sVer = spyOn(api, 'canvasCheckProviderVersions').mockImplementation(() =>
      okResult([claudeVer]),
    );
    const sAuth = spyOn(api, 'canvasCheckProviderAuth').mockImplementation(() => okResult([]));
    const sAct = spyOn(api, 'canvasInstallOrUpdateProvider').mockImplementation(() =>
      okResult(failedAction),
    );

    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <ProvidersPane />, host);
    try {
      await new Promise((r) => setTimeout(r, 60));
      const claudeTab = host.querySelector(
        '[role="tab"][aria-label="Claude Code"]',
      ) as HTMLButtonElement | null;
      claudeTab?.click();
      await new Promise((r) => setTimeout(r, 20));

      expect(host.querySelector('[data-testid="provider-install-source-badge"]')?.textContent).toBe(
        'WinGet',
      );
      const updateBtn = host.querySelector(
        '[data-testid="provider-install-update-btn"]',
      ) as HTMLButtonElement | null;
      updateBtn?.click();
      await new Promise((r) => setTimeout(r, 60));

      expect(host.querySelector('[data-testid="provider-action-error"]')?.textContent).toContain(
        'still at v2.1.63',
      );
      expect(host.querySelector('[data-testid="provider-action-output"]')?.textContent).toContain(
        'Install / update failed',
      );
      expect(host.querySelector('[data-testid="provider-action-output"] pre')?.textContent).toBe(
        'No applicable update found.',
      );
    } finally {
      dispose();
      host.remove();
      sGet.mockRestore();
      sDisc.mockRestore();
      sUsage.mockRestore();
      sVer.mockRestore();
      sAuth.mockRestore();
      sAct.mockRestore();
    }
  });

  test('ProvidersPane renders logged-in and logged-out auth states', async () => {
    const cfg = makeConfig();
    const disc = makeDiscovery();
    const auth = makeAuthStatuses();
    const sGet = spyOn(api, 'canvasGetConfig').mockImplementation(() => okResult(cfg));
    const sDisc = spyOn(api, 'canvasACPDiscovery').mockImplementation(() => okResult(disc));
    const sUsage = spyOn(api, 'canvasACPUsage').mockImplementation(() =>
      okResult({ checked_at: '', providers: [] }),
    );
    const sVer = spyOn(api, 'canvasCheckProviderVersions').mockImplementation(() => okResult([]));
    const sAuth = spyOn(api, 'canvasCheckProviderAuth').mockImplementation(() => okResult(auth));

    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <ProvidersPane />, host);
    try {
      await new Promise((r) => setTimeout(r, 60));
      expect(sAuth.mock.calls.length).toBeGreaterThan(0);
      // OpenCode signed in with integrations and manage-logout affordance.
      expect(host.querySelector('[data-testid="provider-auth-badge"]')?.textContent).toContain(
        'Signed in',
      );
      expect(host.querySelector('[data-testid="provider-auth-account"]')?.textContent).toContain(
        'OpenCode, GitHub Copilot',
      );
      expect(host.textContent).toContain('OpenCode');
      expect(host.textContent).toContain('GitHub Copilot');
      expect(host.querySelector('[data-testid="provider-auth-login-btn"]')?.textContent).toContain(
        'Add account',
      );
      expect(host.querySelector('[data-testid="provider-auth-logout-btn"]')?.textContent).toContain(
        'Manage logout',
      );

      // Cursor tab shows email and plan tier.
      const cursorTab = host.querySelector(
        '[role="tab"][aria-label="Grok Build"]',
      ) as HTMLButtonElement | null;
      cursorTab?.click();
      await new Promise((r) => setTimeout(r, 30));
      expect(host.querySelector('[data-testid="provider-auth-account"]')?.textContent).toContain(
        'dev@example.com',
      );
      expect(host.querySelector('[data-testid="provider-auth-plan-badge"]')?.textContent).toBe(
        'Pro',
      );
      expect(host.querySelector('[data-testid="provider-auth-login-btn"]')?.textContent).toContain(
        'Re-authenticate',
      );

      // Claude tab is signed out.
      const claudeTab = host.querySelector(
        '[role="tab"][aria-label="Claude Code"]',
      ) as HTMLButtonElement | null;
      claudeTab?.click();
      await new Promise((r) => setTimeout(r, 30));
      expect(host.querySelector('[data-testid="provider-auth-badge"]')?.textContent).toContain(
        'Not signed in',
      );
      expect(host.querySelector('[data-testid="provider-auth-account"]')?.textContent).toContain(
        'Not signed in',
      );
      expect(host.querySelector('[data-testid="provider-auth-login-btn"]')?.textContent).toContain(
        'Start login',
      );
    } finally {
      dispose();
      host.remove();
      sGet.mockRestore();
      sDisc.mockRestore();
      sUsage.mockRestore();
      sVer.mockRestore();
      sAuth.mockRestore();
    }
  });

  test('ProvidersPane two-click logout confirmation calls canvasLogoutProvider', async () => {
    const cfg = makeConfig();
    const disc = makeDiscovery();
    const auth = makeAuthStatuses();
    const cursor = auth.find((a) => a.provider === 'cursor');
    if (cursor === undefined) {
      throw new Error('expected cursor auth entry');
    }
    const loggedOutCursor: CanvasProviderAuthStatus = {
      ...cursor,
      authenticated: false,
      account_label: undefined,
      checked_at: new Date().toISOString(),
    };
    const sGet = spyOn(api, 'canvasGetConfig').mockImplementation(() => okResult(cfg));
    const sDisc = spyOn(api, 'canvasACPDiscovery').mockImplementation(() => okResult(disc));
    const sUsage = spyOn(api, 'canvasACPUsage').mockImplementation(() =>
      okResult({ checked_at: '', providers: [] }),
    );
    const sVer = spyOn(api, 'canvasCheckProviderVersions').mockImplementation(() => okResult([]));
    const sAuth = spyOn(api, 'canvasCheckProviderAuth').mockImplementation(() => okResult(auth));
    const sLogout = spyOn(api, 'canvasLogoutProvider').mockImplementation(() =>
      okResult({
        provider: 'cursor',
        action: 'logout',
        success: true,
        output: 'Logged out cursor',
        status: loggedOutCursor,
      }),
    );

    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <ProvidersPane />, host);
    try {
      await new Promise((r) => setTimeout(r, 60));
      const cursorTab = host.querySelector(
        '[role="tab"][aria-label="Grok Build"]',
      ) as HTMLButtonElement | null;
      cursorTab?.click();
      await new Promise((r) => setTimeout(r, 30));

      const logoutBtn = host.querySelector(
        '[data-testid="provider-auth-logout-btn"]',
      ) as HTMLButtonElement | null;
      expect(logoutBtn).not.toBeNull();
      expect(logoutBtn?.textContent).toContain('Log out');
      logoutBtn?.click();
      await new Promise((r) => setTimeout(r, 20));
      expect(sLogout.mock.calls.length).toBe(0);
      expect(logoutBtn?.textContent).toContain('Confirm log out');

      logoutBtn?.click();
      await new Promise((r) => setTimeout(r, 60));
      expect(sLogout.mock.calls.length).toBe(1);
      expect(sLogout.mock.calls[0]?.[0]).toBe('cursor');
      expect(sLogout.mock.calls[0]?.[1]).toBe('');
    } finally {
      dispose();
      host.remove();
      sGet.mockRestore();
      sDisc.mockRestore();
      sUsage.mockRestore();
      sVer.mockRestore();
      sAuth.mockRestore();
      sLogout.mockRestore();
    }
  });

  test('ProvidersPane Start login opens the auth dialog and starts a session', async () => {
    const cfg = makeConfig();
    const disc = makeDiscovery();
    const auth = makeAuthStatuses();
    const sGet = spyOn(api, 'canvasGetConfig').mockImplementation(() => okResult(cfg));
    const sDisc = spyOn(api, 'canvasACPDiscovery').mockImplementation(() => okResult(disc));
    const sUsage = spyOn(api, 'canvasACPUsage').mockImplementation(() =>
      okResult({ checked_at: '', providers: [] }),
    );
    const sVer = spyOn(api, 'canvasCheckProviderVersions').mockImplementation(() => okResult([]));
    const sAuth = spyOn(api, 'canvasCheckProviderAuth').mockImplementation(() => okResult(auth));
    const sStart = spyOn(api, 'canvasStartProviderAuthSession').mockImplementation(() =>
      okResult({
        id: 'pauth-test-1',
        provider: 'claude',
        mode: 'login',
        status: 'running',
        cols: 80,
        rows: 24,
        created_at: new Date().toISOString(),
      }),
    );
    const sWrite = spyOn(api, 'canvasWriteProviderAuthSession').mockImplementation(() =>
      okResult(true),
    );
    const sResize = spyOn(api, 'canvasResizeProviderAuthSession').mockImplementation(() =>
      okResult(true),
    );
    const sClose = spyOn(api, 'canvasCloseProviderAuthSession').mockImplementation(() =>
      okResult(true),
    );

    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <ProvidersPane />, host);
    try {
      await new Promise((r) => setTimeout(r, 60));
      const claudeTab = host.querySelector(
        '[role="tab"][aria-label="Claude Code"]',
      ) as HTMLButtonElement | null;
      claudeTab?.click();
      await new Promise((r) => setTimeout(r, 30));

      const loginBtn = host.querySelector(
        '[data-testid="provider-auth-login-btn"]',
      ) as HTMLButtonElement | null;
      expect(loginBtn).not.toBeNull();
      loginBtn?.click();
      await new Promise((r) => setTimeout(r, 80));
      expect(sStart.mock.calls.length).toBe(1);
      expect(sStart.mock.calls[0]?.[0]).toBe('claude');
      expect(sStart.mock.calls[0]?.[1]).toBe('login');
      expect(document.body.querySelector('[data-testid="provider-auth-terminal"]')).not.toBeNull();
      expect(sWrite).not.toBeUndefined();
      expect(sResize).not.toBeUndefined();
      expect(sClose).not.toBeUndefined();
    } finally {
      dispose();
      host.remove();
      sGet.mockRestore();
      sDisc.mockRestore();
      sUsage.mockRestore();
      sVer.mockRestore();
      sAuth.mockRestore();
      sStart.mockRestore();
      sWrite.mockRestore();
      sResize.mockRestore();
      sClose.mockRestore();
    }
  });

  test('ProvidersPane disables login/logout without CapMachineSetup', async () => {
    const cfg = makeConfig();
    const disc = makeDiscovery();
    await makeRemoteActive('office');
    const invoke = spyOn(BindingEnvironmentService, 'Invoke').mockImplementation(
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
    );
    await refreshRemotePermissions();
    const sGet = spyOn(api, 'canvasGetConfig').mockImplementation(() => okResult(cfg));
    const sDisc = spyOn(api, 'canvasACPDiscovery').mockImplementation(() => okResult(disc));
    const sUsage = spyOn(api, 'canvasACPUsage').mockImplementation(() =>
      okResult({ checked_at: '', providers: [] }),
    );
    const sVer = spyOn(api, 'canvasCheckProviderVersions').mockImplementation(() => okResult([]));
    const sAuth = spyOn(api, 'canvasCheckProviderAuth').mockImplementation(() =>
      okResult(makeAuthStatuses()),
    );
    const sT3 = spyOn(api, 'canvasT3EngineStatus').mockImplementation(() =>
      okResult(makeT3Status()),
    );
    const sActive = spyOn(EnvironmentService, 'Active').mockImplementation(() =>
      resolvedCall('office'),
    );

    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <ProvidersPane />, host);
    try {
      await new Promise((r) => setTimeout(r, 60));
      const loginBtn = host.querySelector(
        '[data-testid="provider-auth-login-btn"]',
      ) as HTMLButtonElement | null;
      const logoutBtn = host.querySelector(
        '[data-testid="provider-auth-logout-btn"]',
      ) as HTMLButtonElement | null;
      expect(loginBtn).not.toBeNull();
      expect(logoutBtn).not.toBeNull();
      expect(loginBtn?.hasAttribute('disabled')).toBe(true);
      expect(logoutBtn?.hasAttribute('disabled')).toBe(true);
      expect(host.querySelector('[data-testid="t3-engine-readonly"]')).not.toBeNull();
      const t3Restart = host.querySelector(
        '[data-testid="t3-engine-restart"]',
      ) as HTMLButtonElement | null;
      const t3Install = host.querySelector(
        '[data-testid="t3-engine-install"]',
      ) as HTMLButtonElement | null;
      expect(t3Restart?.disabled).toBe(true);
      expect(t3Install?.disabled).toBe(true);
    } finally {
      dispose();
      host.remove();
      sGet.mockRestore();
      sDisc.mockRestore();
      sUsage.mockRestore();
      sVer.mockRestore();
      sAuth.mockRestore();
      sT3.mockRestore();
      sActive.mockRestore();
      invoke.mockRestore();
      resetRemotePermissionsForTest();
      resetEnvRuntimeForTest();
      setActiveEnvForTest('local');
    }
  });

  test('Saving CLI settings re-probes discovery, auth, and usage', async () => {
    const cfg = makeConfig();
    const disc = makeDiscovery();
    const sGet = spyOn(api, 'canvasGetConfig').mockImplementation(() => okResult(cfg));
    const sDisc = spyOn(api, 'canvasACPDiscovery').mockImplementation(() => okResult(disc));
    const sSave = spyOn(api, 'canvasSaveConfig').mockImplementation(() => okResult(cfg));
    const sUsage = spyOn(api, 'canvasACPUsage').mockImplementation(() =>
      okResult({ checked_at: '', providers: [] }),
    );
    const sVer = spyOn(api, 'canvasCheckProviderVersions').mockImplementation(() => okResult([]));
    const sAuth = spyOn(api, 'canvasCheckProviderAuth').mockImplementation(() => okResult([]));

    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <ProvidersPane />, host);
    try {
      await new Promise((r) => setTimeout(r, 60));
      const discBefore = sDisc.mock.calls.length;
      const authBefore = sAuth.mock.calls.length;

      const toggle = host.querySelector(
        '[aria-label="Toggle CLI settings"]',
      ) as HTMLButtonElement | null;
      expect(toggle).not.toBeNull();
      toggle?.click();
      await new Promise((r) => setTimeout(r, 20));

      const saveBtn = Array.from(host.querySelectorAll('button')).find((b) =>
        b.textContent?.includes('Save CLI settings'),
      ) as HTMLButtonElement | undefined;
      expect(saveBtn).not.toBeUndefined();
      saveBtn?.click();
      await new Promise((r) => setTimeout(r, 100));

      expect(sSave.mock.calls.length).toBe(1);
      expect(sDisc.mock.calls.length).toBeGreaterThan(discBefore);
      expect(sAuth.mock.calls.length).toBeGreaterThan(authBefore);
      expect(sAuth.mock.calls[sAuth.mock.calls.length - 1]?.[0]).toBe(true);
      expect(sUsage.mock.calls.length).toBeGreaterThan(0);
    } finally {
      dispose();
      host.remove();
      sGet.mockRestore();
      sDisc.mockRestore();
      sSave.mockRestore();
      sUsage.mockRestore();
      sVer.mockRestore();
      sAuth.mockRestore();
    }
  });

  test('ProviderAuthCard surfaces session-expired error with Start login', async () => {
    const cfg = makeConfig();
    const disc = makeDiscovery();
    const now = new Date().toISOString();
    const cursorAuth: CanvasProviderAuthStatus = {
      provider: 'cursor',
      binary: 'cursor-agent',
      installed: true,
      enabled: true,
      authenticated: false,
      error: 'Session expired, please sign in again',
      can_login: true,
      can_logout: false,
      login_interactive: true,
      logout_interactive: false,
      checked_at: now,
    };
    const sGet = spyOn(api, 'canvasGetConfig').mockImplementation(() => okResult(cfg));
    const sDisc = spyOn(api, 'canvasACPDiscovery').mockImplementation(() => okResult(disc));
    const sUsage = spyOn(api, 'canvasACPUsage').mockImplementation(() =>
      okResult({ checked_at: '', providers: [] }),
    );
    const sVer = spyOn(api, 'canvasCheckProviderVersions').mockImplementation(() => okResult([]));
    const sAuth = spyOn(api, 'canvasCheckProviderAuth').mockImplementation(() =>
      okResult([cursorAuth]),
    );

    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <ProvidersPane />, host);
    try {
      await new Promise((r) => setTimeout(r, 60));
      const cursorTab = host.querySelector(
        '[role="tab"][aria-label="Grok Build"]',
      ) as HTMLButtonElement | null;
      cursorTab?.click();
      await new Promise((r) => setTimeout(r, 30));

      const statusError = host.querySelector('[data-testid="provider-auth-status-error"]');
      expect(statusError).not.toBeNull();
      expect(statusError?.textContent).toContain('Session expired');
      expect(host.textContent).toContain('Authentication required or session expired');
      expect(host.querySelector('[data-testid="provider-auth-login-btn"]')?.textContent).toContain(
        'Start login',
      );
    } finally {
      dispose();
      host.remove();
      sGet.mockRestore();
      sDisc.mockRestore();
      sUsage.mockRestore();
      sVer.mockRestore();
      sAuth.mockRestore();
    }
  });

  test('ProviderCard auth discovery error shows Sign in and opens login dialog', async () => {
    const cfg = makeConfig();
    const base = makeDiscovery()[0];
    if (base === undefined) {
      throw new Error('expected mock discovery entry');
    }
    const cursorDiscovery: CanvasACPDiscovery = {
      ...base,
      provider: 'cursor',
      binary: 'cursor-agent',
      installed: true,
      enabled: true,
      is_default: false,
      fallback: false,
      available_models: [],
      total_models_count: 0,
      models_count: 0,
      error: 'Authentication required: sign in via cursor-agent login',
    };
    const disc = [base, cursorDiscovery];
    const sGet = spyOn(api, 'canvasGetConfig').mockImplementation(() => okResult(cfg));
    const sDisc = spyOn(api, 'canvasACPDiscovery').mockImplementation(() => okResult(disc));
    const sUsage = spyOn(api, 'canvasACPUsage').mockImplementation(() =>
      okResult({ checked_at: '', providers: [] }),
    );
    const sVer = spyOn(api, 'canvasCheckProviderVersions').mockImplementation(() => okResult([]));
    const sAuth = spyOn(api, 'canvasCheckProviderAuth').mockImplementation(() => okResult([]));
    const sStart = spyOn(api, 'canvasStartProviderAuthSession').mockImplementation(() =>
      okResult({
        id: 'pauth-cursor-1',
        provider: 'cursor',
        mode: 'login',
        status: 'running',
        cols: 80,
        rows: 24,
        created_at: new Date().toISOString(),
      }),
    );
    const sWrite = spyOn(api, 'canvasWriteProviderAuthSession').mockImplementation(() =>
      okResult(true),
    );
    const sResize = spyOn(api, 'canvasResizeProviderAuthSession').mockImplementation(() =>
      okResult(true),
    );
    const sClose = spyOn(api, 'canvasCloseProviderAuthSession').mockImplementation(() =>
      okResult(true),
    );

    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <ProvidersPane />, host);
    try {
      await new Promise((r) => setTimeout(r, 60));
      const cursorTab = host.querySelector(
        '[role="tab"][aria-label="Grok Build"]',
      ) as HTMLButtonElement | null;
      cursorTab?.click();
      await new Promise((r) => setTimeout(r, 30));

      const loginBtn = host.querySelector(
        '[data-testid="provider-discovery-login-btn"]',
      ) as HTMLButtonElement | null;
      expect(loginBtn).not.toBeNull();
      expect(loginBtn?.textContent).toContain('Sign in');
      loginBtn?.click();
      await new Promise((r) => setTimeout(r, 80));
      expect(sStart.mock.calls.length).toBe(1);
      expect(sStart.mock.calls[0]?.[0]).toBe('cursor');
      expect(sStart.mock.calls[0]?.[1]).toBe('login');
      expect(document.body.querySelector('[data-testid="provider-auth-terminal"]')).not.toBeNull();
      expect(sWrite).not.toBeUndefined();
      expect(sResize).not.toBeUndefined();
      expect(sClose).not.toBeUndefined();
    } finally {
      dispose();
      host.remove();
      sGet.mockRestore();
      sDisc.mockRestore();
      sUsage.mockRestore();
      sVer.mockRestore();
      sAuth.mockRestore();
      sStart.mockRestore();
      sWrite.mockRestore();
      sResize.mockRestore();
      sClose.mockRestore();
    }
  });

  test('OrchestrationPane and DecisionPane render their dedicated settings', async () => {
    const cfg = makeConfig();
    const disc = makeDiscovery();
    const sGet = spyOn(api, 'canvasGetConfig').mockImplementation(() => okResult(cfg));
    const sDisc = spyOn(api, 'canvasACPDiscovery').mockImplementation(() => okResult(disc));

    const host = document.createElement('div');
    document.body.appendChild(host);
    const disposeOrch = render(() => <OrchestrationPane />, host);
    try {
      await new Promise((r) => setTimeout(r, 30));
      expect(host.querySelector('[aria-label="Default build orchestrator"]')).not.toBeNull();
    } finally {
      disposeOrch();
    }

    const disposeDec = render(() => <DecisionPane />, host);
    try {
      await new Promise((r) => setTimeout(r, 30));
      const decisionSelect = host.querySelector('[aria-label="Default decision model"]');
      expect(decisionSelect).not.toBeNull();
      expect(decisionSelect?.hasAttribute('disabled')).toBe(false);
    } finally {
      disposeDec();
      host.remove();
      sGet.mockRestore();
      sDisc.mockRestore();
    }
  });

  test('ProvidersPane renders global and Claude compaction settings without legacy background compaction', async () => {
    const cfg = makeConfig();
    cfg.acp.idle_compaction = 'before_cache_expires';
    const disc = makeDiscovery();
    const sGet = spyOn(api, 'canvasGetConfig').mockImplementation(() => okResult(cfg));
    const sDisc = spyOn(api, 'canvasACPDiscovery').mockImplementation(() => okResult(disc));
    const sSave = spyOn(api, 'canvasSaveConfig').mockImplementation(() => okResult(cfg));
    const sT3Settings = spyOn(api, 'canvasGetT3ServerSettings').mockImplementation(() =>
      okResult({ idleCompaction: 'before_cache_expires' }),
    );
    const sUsage = spyOn(api, 'canvasACPUsage').mockImplementation(() =>
      okResult({ checked_at: '', providers: [] }),
    );
    const sVer = spyOn(api, 'canvasCheckProviderVersions').mockImplementation(() => okResult([]));
    const sAuth = spyOn(api, 'canvasCheckProviderAuth').mockImplementation(() => okResult([]));

    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <ProvidersPane />, host);
    try {
      await new Promise((r) => setTimeout(r, 60));
      expect(sT3Settings.mock.calls.length).toBe(1);
      const idleSelect = host.querySelector('[aria-label="Idle thread compaction"]');
      expect(idleSelect).not.toBeNull();
      expect(host.querySelector('[aria-label="Background compaction"]')).toBeNull();
      expect(host.querySelector('[aria-label="OpenCode idle compaction"]')).toBeNull();
      expect(host.querySelector('[aria-label="OpenCode auto-compact window"]')).toBeNull();

      const claudeTab = host.querySelector(
        '[role="tab"][aria-label="Claude Code"]',
      ) as HTMLButtonElement | null;
      claudeTab?.click();
      await new Promise((r) => setTimeout(r, 30));
      expect(host.querySelector('[aria-label="Claude Code idle compaction"]')).not.toBeNull();
      const autoWindow = host.querySelector(
        '[aria-label="Claude Code auto-compact window"]',
      ) as HTMLInputElement | null;
      expect(autoWindow).not.toBeNull();
      expect(autoWindow?.value).toBe('0');
    } finally {
      dispose();
      host.remove();
      sGet.mockRestore();
      sDisc.mockRestore();
      sSave.mockRestore();
      sT3Settings.mockRestore();
      sUsage.mockRestore();
      sVer.mockRestore();
      sAuth.mockRestore();
    }
  });

  test('Saving Claude auto-compact window preserves provider overrides in the request', async () => {
    const cfg = makeConfig();
    const defaults = createDefaultCanvasConfig();
    const claudeBase = defaults.acp.providers?.claude;
    if (claudeBase === undefined) {
      throw new Error('fixture: claude provider missing from default config');
    }
    cfg.acp.providers = {
      ...defaults.acp.providers,
      claude: {
        ...claudeBase,
        idle_compaction: 'before_cache_expires',
        auto_compact_window: 120_000,
      },
    };
    const disc = makeDiscovery();
    const sGet = spyOn(api, 'canvasGetConfig').mockImplementation(() => okResult(cfg));
    const sDisc = spyOn(api, 'canvasACPDiscovery').mockImplementation(() => okResult(disc));
    const sSave = spyOn(api, 'canvasSaveConfig').mockImplementation(() => okResult(cfg));
    const sUsage = spyOn(api, 'canvasACPUsage').mockImplementation(() =>
      okResult({ checked_at: '', providers: [] }),
    );
    const sVer = spyOn(api, 'canvasCheckProviderVersions').mockImplementation(() => okResult([]));
    const sAuth = spyOn(api, 'canvasCheckProviderAuth').mockImplementation(() => okResult([]));

    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <ProvidersPane />, host);
    try {
      await new Promise((r) => setTimeout(r, 60));
      const claudeTab = host.querySelector(
        '[role="tab"][aria-label="Claude Code"]',
      ) as HTMLButtonElement | null;
      claudeTab?.click();
      await new Promise((r) => setTimeout(r, 30));

      const input = host.querySelector(
        '[aria-label="Claude Code auto-compact window"]',
      ) as HTMLInputElement | null;
      expect(input?.value).toBe('120000');
      if (input !== null) {
        input.value = '180000';
        input.dispatchEvent(new Event('input', { bubbles: true }));
      }
      const saveBtn = host.querySelector(
        '[data-testid="auto-compact-window-save"]',
      ) as HTMLButtonElement | null;
      expect(saveBtn).not.toBeNull();
      saveBtn?.click();
      await new Promise((r) => setTimeout(r, 100));

      expect(sSave.mock.calls.length).toBe(1);
      const sent = sSave.mock.calls[0]?.[0];
      expect(sent?.config.acp.idle_compaction).toBe('on_return');
      expect(sent?.config.acp.background_compaction).toBe(true);
      expect(sent?.config.acp.providers?.claude?.auto_compact_window).toBe(180000);
      expect(sent?.config.acp.providers?.claude?.idle_compaction).toBe('before_cache_expires');
    } finally {
      dispose();
      host.remove();
      sGet.mockRestore();
      sDisc.mockRestore();
      sSave.mockRestore();
      sUsage.mockRestore();
      sVer.mockRestore();
      sAuth.mockRestore();
    }
  });

  test('Settings search catalog indexes compaction and T3 MCP wiring settings', () => {
    const catalog = buildSettingsSearchCatalog({
      config: createDefaultCanvasConfig(),
      discovery: null,
      cliStatus: null,
      openTabs: [],
      recentRepos: [],
    });
    const labels = catalog.map((entry) => entry.label);
    expect(labels).toContain('Idle thread compaction');
    expect(labels).not.toContain('Background compaction');
    expect(labels).toContain('Auto-compact window');
    expect(labels).toContain('Engine status');
    expect(labels).toContain('T3 MCP wiring');
    const autoWindow = catalog.find((entry) => entry.label === 'Auto-compact window');
    expect(autoWindow?.providerTab).toBe('claude');
    const t3Entry = catalog.find((entry) => entry.id === 'provider:t3-engine');
    expect(t3Entry?.section).toBe('provider');
    const t3McpEntry = catalog.find((entry) => entry.id === 'cli:t3-mcp-wiring');
    expect(t3McpEntry?.section).toBe('cli');
  });
});
