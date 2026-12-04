import { afterEach, beforeEach, describe, expect, spyOn, test } from 'bun:test';
import { render } from 'solid-js/web';
import { fromPromise } from '@ur-wesley/ts-prelude/result';
import { api } from '../../lib/api';
import type {
  CanvasACPDiscovery,
  CanvasConfigPublic,
  CanvasProviderActionResult,
  CanvasProviderVersion,
} from '../../types/canvas';
import { DecisionPane } from './decision-pane';
import { OrchestrationPane } from './orchestration-pane';
import { resetProviderVersionsStoreForTest } from './provider-versions-store';
import { ProvidersPane } from './providers-pane';
import { resetSettingsConfigStoreForTest } from './settings-config-store';

function okResult<T>(value: T) {
  return fromPromise(Promise.resolve(value), (err) =>
    err instanceof Error ? err : new Error(String(err)),
  );
}

function makeConfig(): CanvasConfigPublic {
  return {
    acp: {
      default_provider: 'opencode',
      default_agent: 'general',
      default_access_mode: 'full',
      timeout_seconds: 120,
      providers: {},
    },
    build: {
      default_orchestrator: 'orchestrator',
      default_subagents: ['explore', 'builder', 'tester', 'reviewer'],
      fast_subagent_model: '',
      subagent_models: {},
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
    },
  ];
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
  });

  afterEach(() => {
    resetSettingsConfigStoreForTest();
    resetProviderVersionsStoreForTest();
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
      sAct.mockRestore();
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
});
