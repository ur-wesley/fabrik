/* oxlint-disable solid/reactivity -- the tests drive real signals and read probe values outside JSX. */
import { afterEach, beforeEach, describe, expect, test, spyOn } from 'bun:test';
import { fromPromise } from '@ur-wesley/ts-prelude/result';
import { createSignal } from 'solid-js';
import { render } from 'solid-js/web';
import { EnvironmentService as BindingEnvironmentService } from '../../../bindings/github.com/ur-wesley/fabrik/gui/index.js';
import { Capability } from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';
import { api } from '../../lib/api';
import type {
  CanvasAccessMode,
  CanvasConfigPublic,
  ProviderCapabilities,
} from '../../types/canvas';
import {
  makeRemoteActive,
  resetEnvRuntimeForTest,
  resolvedCall,
} from '../environments/env-test-support';
import {
  refreshRemotePermissions,
  resetRemotePermissionsForTest,
} from '../environments/use-remote-permissions';
import {
  createDefaultCanvasConfig,
  resetSettingsConfigStoreForTest,
} from '../settings/settings-config-store';
import {
  ComposerOptionsPopover,
  type ComposerOptionsPopoverProps,
} from './composer-options-popover';

const FULL_CAPS: ProviderCapabilities = {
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
};

const NO_ASK_CAPS: ProviderCapabilities = {
  ...FULL_CAPS,
  interactive_ask: false,
  interactive_questions: false,
};

function okResult<T>(value: T) {
  return fromPromise(Promise.resolve(value), (err) =>
    err instanceof Error ? err : new Error(String(err)),
  );
}

async function waitFor<T>(find: () => T | null, timeoutMs = 3000): Promise<T> {
  const started = Date.now();
  for (;;) {
    const found = find();
    if (found !== null) {
      return found;
    }
    if (Date.now() - started > timeoutMs) {
      throw new Error('Timed out waiting for the composer options element');
    }
    await new Promise((resolve) => setTimeout(resolve, 10));
  }
}

function withDefaults(
  overrides: Partial<ComposerOptionsPopoverProps>,
): ComposerOptionsPopoverProps {
  return {
    accessMode: 'full',
    defaultAccessMode: 'full',
    onAccessModeChange: () => undefined,
    draft: '',
    onDraftChange: () => undefined,
    ...overrides,
  };
}

function radioName(input: HTMLInputElement): string {
  const labelId = input.getAttribute('aria-labelledby') ?? '';
  return document.getElementById(labelId)?.textContent?.trim() ?? '';
}

function segmentFor(input: HTMLInputElement): HTMLElement {
  const control = input.closest('[role="group"]')?.querySelector<HTMLElement>('[id$="-control"]');
  if (control === null || control === undefined) throw new Error('segment control missing');
  return control;
}

function panel(): HTMLElement {
  const found = document.body.querySelector<HTMLElement>(
    '[data-testid="composer-options-content"]',
  );
  if (found === null) throw new Error('composer options panel missing');
  return found;
}

async function openPanel(el: HTMLDivElement): Promise<HTMLElement> {
  const trigger = await waitFor(() =>
    el.querySelector<HTMLButtonElement>('[data-testid="composer-options-trigger"]'),
  );
  trigger.click();
  return waitFor(() =>
    document.body.querySelector<HTMLElement>('[data-testid="composer-options-content"]'),
  );
}

function testId(id: string): HTMLInputElement | null {
  return document.body.querySelector<HTMLInputElement>(`[data-testid="${id}"]`);
}

/**
 * A remote guest holding exactly these capabilities. `$server.Permissions` answers the
 * view; every other remote call answers `null`.
 */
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

describe('ComposerOptionsPopover', () => {
  let host: HTMLDivElement | undefined;
  let dispose: (() => void) | undefined;
  // The config the stubbed backend keeps returning, so a compression save sticks.
  let saved: CanvasConfigPublic;

  beforeEach(() => {
    resetSettingsConfigStoreForTest();
    saved = createDefaultCanvasConfig();
    spyOn(api, 'canvasGetConfig').mockImplementation(() => okResult(saved));
    spyOn(api, 'canvasACPDiscovery').mockImplementation(() => okResult([]));
    spyOn(api, 'canvasSaveConfig').mockImplementation((req) => {
      saved = { ...saved, compression: req.config.compression };
      return okResult(saved);
    });
  });

  afterEach(async () => {
    dispose?.();
    dispose = undefined;
    host?.remove();
    host = undefined;
    resetSettingsConfigStoreForTest();
    resetRemotePermissionsForTest();
    await resetEnvRuntimeForTest();
  });

  function mount(getProps: () => ComposerOptionsPopoverProps): HTMLDivElement {
    const el = document.createElement('div');
    document.body.appendChild(el);
    host = el;
    dispose = render(() => <ComposerOptionsPopover {...getProps()} />, el);
    return el;
  }

  test('opens one flat panel with the four permission segments in order', async () => {
    const el = mount(() => withDefaults({ accessMode: 'ask' }));
    const content = await openPanel(el);
    expect(content.textContent).toContain('Permissions');
    expect(content.textContent).toContain('This turn');
    expect(content.textContent).toContain('Token compression');
    expect(content.textContent).toContain('Agents ask before editing files or running commands.');
    const radios = Array.from(content.querySelectorAll<HTMLInputElement>('input[type="radio"]'));
    expect(radios.map(radioName)).toEqual(['Read-only', 'Ask', 'Auto', 'Full access']);
  });

  test('reports a newly picked mode and ignores the current one', async () => {
    const picked: CanvasAccessMode[] = [];
    const el = mount(() =>
      withDefaults({
        accessMode: 'full',
        onAccessModeChange: (value) => {
          picked.push(value);
        },
      }),
    );
    await openPanel(el);
    const auto = await waitFor(() =>
      document.body.querySelector<HTMLInputElement>('input[type="radio"][value="auto"]'),
    );
    segmentFor(auto).click();
    expect(picked).toEqual(['auto']);
    const current = await waitFor(() =>
      document.body.querySelector<HTMLInputElement>('input[type="radio"][value="full"]'),
    );
    segmentFor(current).click();
    expect(picked).toEqual(['auto']);
  });

  test('disables Ask when the provider lacks interactive_ask', async () => {
    const el = mount(() => withDefaults({ capabilities: NO_ASK_CAPS, provider: 'cursor' }));
    await openPanel(el);
    const ask = await waitFor(() =>
      document.body.querySelector<HTMLInputElement>('input[type="radio"][value="ask"]'),
    );
    expect(ask.disabled).toBe(true);
    const auto = await waitFor(() =>
      document.body.querySelector<HTMLInputElement>('input[type="radio"][value="auto"]'),
    );
    expect(auto.disabled).toBe(false);
  });

  test('explains the Ask gate inline when the current mode is unavailable', async () => {
    const el = mount(() =>
      withDefaults({ accessMode: 'ask', capabilities: NO_ASK_CAPS, provider: 'cursor' }),
    );
    const content = await openPanel(el);
    expect(content.querySelector('p.text-warning')?.textContent).toContain(
      'Cursor does not support interactive Ask mode',
    );
  });

  test('adds and removes the /ask prefix without losing the draft', async () => {
    const [draft, setDraft] = createSignal('fix the parser bug');
    const el = mount(() => withDefaults({ draft: draft(), onDraftChange: setDraft }));
    await openPanel(el);
    const ask = await waitFor(() => testId('composer-option-ask'));
    expect(ask.checked).toBe(false);
    ask.click();
    await waitFor(() => (draft() === '/ask fix the parser bug' ? true : null));
    expect(draft()).toBe('/ask fix the parser bug');
    testId('composer-option-ask')?.click();
    await waitFor(() => (draft() === 'fix the parser bug' ? true : null));
    expect(draft()).toBe('fix the parser bug');
  });

  test('shows the worktree switch only for a worktree-capable session and reports toggles', async () => {
    const toggles: boolean[] = [];
    const el = mount(() => withDefaults({ accessMode: 'full' }));
    const content = await openPanel(el);
    expect(content.querySelector('[data-testid="composer-option-worktree"]')).toBeNull();
    dispose?.();
    host?.remove();

    const withToggle = mount(() =>
      withDefaults({
        showWorktreeToggle: true,
        worktreeNewThread: false,
        onWorktreeNewThreadChange: (value) => {
          toggles.push(value);
        },
      }),
    );
    await openPanel(withToggle);
    const worktree = await waitFor(() => testId('composer-option-worktree'));
    expect(worktree.disabled).toBe(false);
    worktree.click();
    // Kobalte's switch input reports the change once per pointer dispatch; all of
    // them carry the new value.
    expect(toggles.length).toBeGreaterThan(0);
    expect(toggles.filter((value) => !value)).toEqual([]);
  });

  test('disables the worktree switch on a remote machine without edit permission', async () => {
    await remoteWith([Capability.CapView]);
    const el = mount(() => withDefaults({ showWorktreeToggle: true }));
    await openPanel(el);
    const worktree = await waitFor(() => testId('composer-option-worktree'));
    expect(worktree.disabled).toBe(true);
    expect(worktree.closest('span[title]')?.getAttribute('title')).toBe(
      'Not permitted on the remote machine',
    );
  });

  test('enables the worktree switch on a remote machine that may edit', async () => {
    await remoteWith([Capability.CapEdit]);
    const el = mount(() => withDefaults({ showWorktreeToggle: true }));
    await openPanel(el);
    const worktree = await waitFor(() => testId('composer-option-worktree'));
    expect(worktree.disabled).toBe(false);
  });

  test('reveals the compression presets only while the switches are on', async () => {
    const el = mount(() => withDefaults({}));
    await openPanel(el);
    expect(testId('composer-option-trim-in')).not.toBeNull();
    expect(testId('composer-option-trim-out')).not.toBeNull();
    expect(document.body.querySelector('[data-testid="compression-in-mode"]')).toBeNull();
    expect(document.body.querySelector('[data-testid="compression-out-mode"]')).toBeNull();

    testId('composer-option-trim-in')?.click();
    await waitFor(() => document.body.querySelector('[data-testid="compression-in-mode"]'));
    expect(document.body.querySelector('[data-testid="compression-out-mode"]')).toBeNull();
    expect(panel().textContent).toContain('In: Trim-2 inputs');
    expect(panel().textContent).toContain('Preset');

    testId('composer-option-trim-out')?.click();
    await waitFor(() => document.body.querySelector('[data-testid="compression-out-mode"]'));
    expect(panel().textContent).toContain('Style');
  });

  test('explains how compression works from the help tooltip', async () => {
    const el = mount(() => withDefaults({}));
    await openPanel(el);
    const help = await waitFor(() =>
      document.body.querySelector<HTMLButtonElement>('[data-testid="compression-help-trigger"]'),
    );
    help.dispatchEvent(new Event('pointerenter', { bubbles: true }));
    help.dispatchEvent(new FocusEvent('focus', { bubbles: true }));
    const helpPanel = await waitFor(() =>
      document.body.querySelector<HTMLElement>('[data-testid="compression-help-content"]'),
    );
    expect(helpPanel.textContent).toContain('How Compression Works');
    expect(helpPanel.textContent).toContain('In — Trim-2 (Input)');
    expect(helpPanel.textContent).toContain('Out — Caveman (Output)');
  });

  test('shows the accent dot only while a non-default option is active', async () => {
    const [mode, setMode] = createSignal<CanvasAccessMode>('full');
    const el = mount(() => withDefaults({ accessMode: mode(), defaultAccessMode: 'full' }));
    await waitFor(() => el.querySelector('[data-testid="composer-options-trigger"]'));
    expect(el.querySelector('[data-testid="composer-options-dot"]')).toBeNull();
    setMode('auto');
    await waitFor(() => el.querySelector('[data-testid="composer-options-dot"]'));
    expect(el.querySelector('[data-testid="composer-options-dot"]')).not.toBeNull();
    setMode('full');
    await waitFor(() =>
      el.querySelector('[data-testid="composer-options-dot"]') === null ? true : null,
    );
    expect(el.querySelector('[data-testid="composer-options-dot"]')).toBeNull();
  });
});
