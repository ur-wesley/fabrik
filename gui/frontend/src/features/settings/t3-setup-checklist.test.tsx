import { afterEach, describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import type { T3EngineStatusView } from './t3-engine-card-helpers';
import { T3SetupChecklist, type T3SetupChecklistProps } from './t3-setup-checklist';

function sampleStatus(overrides: Partial<T3EngineStatusView> = {}): T3EngineStatusView {
  return {
    state: 'running',
    binaryPath: 'C:\\bin\\t3.exe',
    version: '0.4.2',
    pinnedVersion: '0.4.2',
    protocolVersion: '2',
    baseDir: 'C:\\t3',
    port: 43110,
    attached: false,
    configBaseDir: '',
    configBinaryPath: '',
    lastError: '',
    mcpWired: true,
    ...overrides,
  };
}

describe('T3SetupChecklist', () => {
  const disposers: (() => void)[] = [];

  afterEach(() => {
    for (const dispose of disposers.splice(0)) {
      dispose();
    }
    document.body.innerHTML = '';
  });

  function mount(props: T3SetupChecklistProps): HTMLElement {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <T3SetupChecklist {...props} />, host);
    disposers.push(() => {
      dispose();
      host.remove();
    });
    return host;
  }

  test('renders 3 incomplete/unknown rows with expected status icons and quick actions', () => {
    let runtimeClicked = 0;
    let mcpClicked = 0;
    const host = mount({
      status: sampleStatus({ state: 'not_installed', mcpWired: false }),
      providerReadyCount: undefined,
      repoPath: 'C:\\repo',
      runtimeAction: {
        label: 'Install T3',
        testId: 'checklist-install',
        onClick: () => {
          runtimeClicked += 1;
        },
      },
      mcpAction: {
        label: 'Wire MCP',
        testId: 'checklist-wire',
        onClick: () => {
          mcpClicked += 1;
        },
      },
    });

    expect(host.querySelector('[data-testid="t3-setup-checklist-ready"]')).toBeNull();
    expect(host.querySelector('[data-testid="t3-setup-checklist"]')).not.toBeNull();

    const runtimeRow = host.querySelector('[data-testid="t3-setup-step-runtime"]');
    const providerRow = host.querySelector('[data-testid="t3-setup-step-provider"]');
    const mcpRow = host.querySelector('[data-testid="t3-setup-step-mcp"]');

    expect(runtimeRow?.querySelector('.i-mdi-alert-circle')).not.toBeNull();
    expect(providerRow?.querySelector('.i-mdi-circle-outline')).not.toBeNull();
    expect(mcpRow?.querySelector('.i-mdi-alert-circle')).not.toBeNull();

    host.querySelector<HTMLButtonElement>('[data-testid="checklist-install"]')?.click();
    host.querySelector<HTMLButtonElement>('[data-testid="checklist-wire"]')?.click();
    expect(runtimeClicked).toBe(1);
    expect(mcpClicked).toBe(1);
  });

  test('renders partial completion with check-circle on ready steps and alert-circle on missing steps', () => {
    const host = mount({
      status: sampleStatus({ state: 'running', mcpWired: false }),
      providerReadyCount: 2,
      repoPath: 'C:\\repo',
    });

    const runtimeRow = host.querySelector('[data-testid="t3-setup-step-runtime"]');
    const providerRow = host.querySelector('[data-testid="t3-setup-step-provider"]');
    const mcpRow = host.querySelector('[data-testid="t3-setup-step-mcp"]');

    expect(runtimeRow?.querySelector('.i-mdi-check-circle')).not.toBeNull();
    expect(providerRow?.querySelector('.i-mdi-check-circle')).not.toBeNull();
    expect(providerRow?.textContent).toContain('2 providers ready');
    expect(mcpRow?.querySelector('.i-mdi-alert-circle')).not.toBeNull();
  });

  test('collapses into a single compact green Ready for T3 Code strip when all 3 checks pass', () => {
    const host = mount({
      status: sampleStatus({ state: 'running', mcpWired: true }),
      hasReadyProvider: true,
    });

    expect(host.querySelector('[data-testid="t3-setup-checklist"]')).toBeNull();
    const readyStrip = host.querySelector('[data-testid="t3-setup-checklist-ready"]');
    expect(readyStrip).not.toBeNull();
    expect(readyStrip?.textContent).toContain('Ready for T3 Code');
    expect(readyStrip?.querySelector('.i-mdi-check-circle')).not.toBeNull();
  });
});
