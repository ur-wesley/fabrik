import { afterEach, beforeEach, describe, expect, it, spyOn } from 'bun:test';
import { fromPromise, okAsync } from '@ur-wesley/ts-prelude/result';
import type { JSX } from 'solid-js';
import { render } from 'solid-js/web';
import { EnvironmentService as BindingEnvironmentService } from '../../../bindings/github.com/ur-wesley/fabrik/gui/index.js';
import { Capability } from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';
import { AppProvider } from '../../context/app-context';
import { api } from '../../lib/api';
import { DetailModalHeader } from '../../components/issues/detail-header';
import { FlowRunControls } from '../flows/flow-run-controls';
import { OverviewGitSyncBar } from '../overview/git/overview-git-sync-bar';
import { RtkSettingsCard } from '../settings/rtk-settings-card';
import { OutcomePreview } from '../next/next-preview-outcome';
import { ProviderVersionCard } from '../settings/provider-version-card';
import { McpServersCard } from '../settings/mcp-servers-card';
import {
  createDefaultCanvasConfig,
  resetSettingsConfigStoreForTest,
} from '../settings/settings-config-store';
import { SettingsSearchProvider } from '../settings/settings-highlight';
import { resetRtkStatusStoreForTest } from '../../stores/rtk-status-store';
import { makeRemoteActive, resetEnvRuntimeForTest, resolvedCall } from './env-test-support';
import { refreshRemotePermissions, resetRemotePermissionsForTest } from './use-remote-permissions';

// A remote guest holding exactly these capabilities (view is implicit).
async function remoteWith(caps: Capability[]): Promise<void> {
  await makeRemoteActive('office');
  const view = JSON.stringify({
    preset: 'custom',
    all_projects: true,
    projects: [],
    caps: [Capability.CapView, ...caps],
    roots: [],
    terminal: false,
    device_id: 'dev-1',
    device_name: 'Laptop',
  });
  spyOn(BindingEnvironmentService, 'Invoke').mockImplementation(
    (_env: string, method: string) =>
      resolvedCall(method === '$server.Permissions' ? view : 'null') as never,
  );
  await refreshRemotePermissions();
}

function okResult<T>(value: T) {
  return fromPromise(Promise.resolve(value), (err) =>
    err instanceof Error ? err : new Error(String(err)),
  );
}

// The RTK card checks the binary on mount; its busy state clears after a few ticks.
async function settle(): Promise<void> {
  await new Promise((resolve) => setTimeout(resolve, 50));
}

function buttonByText(root: ParentNode, text: string): HTMLButtonElement | undefined {
  return Array.from(root.querySelectorAll('button')).find((b) => b.textContent?.trim() === text);
}

const NOT_PERMITTED = 'Not permitted on the remote machine';

// Test fixtures: plain data for the components under test.

const runProps = () => ({
  repoPath: '/repo',
  activeSlug: 'build',
  runStatus: null,
  usesIssue: false,
  issueId: '',
  onIssueIdChange: () => undefined,
  onRun: () => undefined,
});

const editProps = () => ({
  detail: { id: 'i-1', kind: 'task', status: 'open', title: 'Ship it', ready: false },
  parentId: '',
  isClosed: false,
  copied: false,
  editing: false,
  draftTitle: '',
  navBusy: false,
  navError: null,
  onNavigate: () => undefined,
  onCopyId: () => undefined,
  onBeginEdit: () => undefined,
  onCancelEdit: () => undefined,
  onDraftTitleChange: () => undefined,
  onClose: () => undefined,
});

// The sync bar reads only these accessors for the branch picker; everything else is inert.
function workbench() {
  const status = {
    branch: 'main',
    upstream: 'origin/main',
    ahead: 0,
    behind: 0,
    detached: false,
    has_remote: true,
    branches: [],
    remote_branches: [],
  };
  return new Proxy(
    {
      status: () => status,
      busy: () => null,
      branches: () => [],
      remoteBranches: () => [],
      remotes: () => [],
    } as Record<string, unknown>,
    {
      get: (target, key: string) => (key in target ? target[key] : () => undefined),
    },
  );
}

let host: HTMLDivElement;
let dispose: (() => void) | undefined;

function mount(view: () => JSX.Element): void {
  host = document.createElement('div');
  document.body.appendChild(host);
  dispose = render(view, host);
}

beforeEach(async () => {
  resetRemotePermissionsForTest();
  resetRtkStatusStoreForTest();
  resetSettingsConfigStoreForTest();
  await resetEnvRuntimeForTest();
});

afterEach(async () => {
  dispose?.();
  dispose = undefined;
  host?.remove();
  resetRemotePermissionsForTest();
  await resetEnvRuntimeForTest();
});

// Fixtures and stubs shared by the describes below. Each one is plain data or a spy setup.

function stubRtk(): void {
  spyOn(api, 'canvasGetConfig').mockImplementation(() => okResult(createDefaultCanvasConfig()));
  spyOn(api, 'canvasACPDiscovery').mockImplementation(() => okResult([]));
  spyOn(api, 'checkRTK').mockImplementation(() =>
    okResult({
      installed: true,
      version: '0.48.0',
      resolved_path: '/bin/rtk',
      source: 'managed',
      managed_install_path: '/bin/rtk',
      enabled: true,
      auto_rewrite_workflows: true,
      ultra_compact: false,
    }),
  );
  spyOn(api, 'getRTKGain').mockImplementation(() =>
    okResult({
      available: false,
      total_commands: 0,
      total_input: 0,
      total_output: 0,
      total_saved: 0,
      avg_savings_pct: 0,
      total_time_ms: 0,
      avg_time_ms: 0,
      project_only: false,
    }),
  );
}

const rtkCard = () => (
  <AppProvider>
    <SettingsSearchProvider>
      <RtkSettingsCard />
    </SettingsSearchProvider>
  </AppProvider>
);

// The header's props are plain data; the cast only narrows the issue detail shape.
const issueHeader = () => (
  <DetailModalHeader {...(editProps() as never as Parameters<typeof DetailModalHeader>[0])} />
);

const gitBar = () => <OverviewGitSyncBar wb={workbench() as never} />;

const outcomeSelection = () => ({
  kind: 'outcome',
  outcome: {
    id: 'o-1',
    summary: 'Shipped the thing',
    target_thought_id: '',
    status: 'done',
    kind: 'outcome',
    title: 'Outcome',
    body: '',
  },
});

// One unregistered IDE host, selected, so the register button is otherwise enabled.
function stubMcp(): void {
  spyOn(api, 'canvasChatGetSessionTools').mockReturnValue(
    okAsync({
      session_id: '',
      tools_config_json: '{}',
      has_overrides: false,
      skills: [],
      mcp: [],
    }) as never,
  );
  spyOn(api, 'getMCPHostStatus').mockReturnValue(
    okAsync([
      {
        app: 'cursor',
        label: 'Cursor',
        config_path: '/cfg/cursor.json',
        registered: false,
        scope: 'user',
      },
    ]) as never,
  );
}

const mcpCard = () => <McpServersCard repoPath="/repo" />;

// The register button stays disabled until a host is ticked, so tick it first.
async function registerButton(): Promise<HTMLButtonElement | undefined> {
  await settle();
  const row = Array.from(host.querySelectorAll('li')).find((li) =>
    (li.textContent ?? '').includes('Cursor'),
  );
  const box = row?.querySelector<HTMLInputElement>('input[type="checkbox"]');
  if (box !== null && box !== undefined) {
    box.checked = true;
    box.dispatchEvent(new Event('change', { bubbles: true }));
  }
  await settle();
  return (
    buttonByText(host, 'Register fabrik MCP') ??
    Array.from(host.querySelectorAll('button')).find((b) =>
      (b.textContent ?? '').includes('Register fabrik MCP'),
    )
  );
}

describe('run capability: flow Run button', () => {
  it('is disabled with a hint on a remote machine without run', async () => {
    await remoteWith([Capability.CapChat]);
    mount(() => <FlowRunControls {...runProps()} />);
    const run = buttonByText(host, 'Run');
    expect(run?.disabled).toBe(true);
    expect(run?.title).toBe(NOT_PERMITTED);
  });

  it('is enabled on a remote machine that grants run', async () => {
    await remoteWith([Capability.CapRun]);
    mount(() => <FlowRunControls {...runProps()} />);
    expect(buttonByText(host, 'Run')?.disabled).toBe(false);
  });
});

describe('machine_setup capability: RTK install', () => {
  it('is disabled with a hint without machine_setup on a remote machine', async () => {
    stubRtk();
    await remoteWith([Capability.CapChat]);
    mount(rtkCard);
    await settle();
    const install = host.querySelector<HTMLButtonElement>('[data-testid="rtk-install"]');
    expect(install?.disabled).toBe(true);
    expect(install?.title).toBe(NOT_PERMITTED);
  });

  it('is enabled with machine_setup on a remote machine', async () => {
    stubRtk();
    await remoteWith([Capability.CapMachineSetup]);
    mount(rtkCard);
    await settle();
    const install = host.querySelector<HTMLButtonElement>('[data-testid="rtk-install"]');
    expect(install?.disabled).toBe(false);
  });
});

describe('edit capability: issue Edit toggle', () => {
  it('is disabled with a hint without edit on a remote machine', async () => {
    await remoteWith([Capability.CapView]);
    mount(issueHeader);
    const edit = buttonByText(host, 'Edit');
    expect(edit?.disabled).toBe(true);
    expect(edit?.title).toBe(NOT_PERMITTED);
  });

  it('is enabled with edit on a remote machine', async () => {
    await remoteWith([Capability.CapEdit]);
    mount(issueHeader);
    expect(buttonByText(host, 'Edit')?.disabled).toBe(false);
  });
});

describe('git_write capability: branch picker', () => {
  it('disables the branch picker without git_write on a remote machine', async () => {
    await remoteWith([Capability.CapChat]);
    mount(gitBar);
    const trigger = host.querySelector<HTMLButtonElement>('[data-testid="git-branch-trigger"]');
    expect(trigger?.disabled).toBe(true);
    expect(trigger?.title).toBe(NOT_PERMITTED);
  });

  it('enables the branch picker with git_write on a remote machine', async () => {
    await remoteWith([Capability.CapGitWrite]);
    mount(gitBar);
    const trigger = host.querySelector<HTMLButtonElement>('[data-testid="git-branch-trigger"]');
    expect(trigger?.disabled).toBe(false);
  });
});

// Clicking the roll-up action reports whether the decision should be saved to memory.
async function rollupFlag(caps: Capability[]): Promise<unknown> {
  await remoteWith(caps);
  const calls: unknown[][] = [];
  mount(() => (
    <OutcomePreview
      selection={outcomeSelection() as never}
      busy={false}
      onRollupOutcome={(...args: unknown[]) => calls.push(args)}
      onDismiss={() => undefined}
    />
  ));
  buttonByText(host, 'Roll up & Continue')?.click();
  return calls[0]?.[1];
}

describe('edit capability: outcome save flag', () => {
  it('sends false when the device lacks edit, even though the save box defaults to checked', async () => {
    expect(await rollupFlag([Capability.CapChat])).toBe(false);
  });

  it('sends true when the device has edit and the save box is checked', async () => {
    expect(await rollupFlag([Capability.CapEdit])).toBe(true);
  });
});

const providerVersionInfo = () =>
  ({
    installed: false,
    can_install: true,
    can_update: false,
    update_available: false,
    status: 'missing',
    version: '',
    latest: '',
  }) as never;

const providerCard = () => (
  <ProviderVersionCard
    provider={'claude' as never}
    title="Claude Code"
    versionInfo={providerVersionInfo()}
    checking={false}
    busy={false}
    actionOutput={null}
    onCheck={() => undefined}
    onInstallOrUpdate={() => undefined}
  />
);

describe('machine_setup capability: provider install / update', () => {
  it('is disabled with a hint without machine_setup on a remote machine', async () => {
    await remoteWith([Capability.CapChat]);
    mount(providerCard);
    const install = host.querySelector<HTMLButtonElement>(
      '[data-testid="provider-install-update-btn"]',
    );
    expect(install?.disabled).toBe(true);
    expect(install?.title).toBe(NOT_PERMITTED);
  });

  it('is enabled with machine_setup on a remote machine', async () => {
    await remoteWith([Capability.CapMachineSetup]);
    mount(providerCard);
    const install = host.querySelector<HTMLButtonElement>(
      '[data-testid="provider-install-update-btn"]',
    );
    expect(install?.disabled).toBe(false);
  });
});

describe('machine_setup capability: MCP registration', () => {
  it('is disabled with a hint without machine_setup on a remote machine', async () => {
    stubMcp();
    await remoteWith([Capability.CapChat]);
    mount(mcpCard);
    const register = await registerButton();
    expect(register?.disabled).toBe(true);
    expect(register?.title).toBe(NOT_PERMITTED);
  });

  it('is enabled with a ticked host and machine_setup on a remote machine', async () => {
    stubMcp();
    await remoteWith([Capability.CapMachineSetup]);
    mount(mcpCard);
    const register = await registerButton();
    expect(register?.disabled).toBe(false);
  });
});
