import { afterEach, beforeEach, describe, expect, it, spyOn } from 'bun:test';
import { fromPromise } from '@ur-wesley/ts-prelude/result';
import { render } from 'solid-js/web';
import { EnvironmentService as BindingEnvironmentService } from '../../../bindings/github.com/ur-wesley/fabrik/gui/index.js';
import { Capability } from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';
import { api } from '../../lib/api';
import type { CanvasConfigPublic } from '../../types/canvas';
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
import { AppProvider } from '../../context/app-context';
import { ChatComposer, type ChatComposerProps } from './chat-composer';

const SEND = 'button[aria-label="Send message"]';

function okResult<T>(value: T) {
  return fromPromise(Promise.resolve(value), (err) =>
    err instanceof Error ? err : new Error(String(err)),
  );
}

function viewWith(caps: Capability[]): string {
  return JSON.stringify({
    preset: 'custom',
    all_projects: true,
    projects: [],
    caps: [Capability.CapView, ...caps],
    roots: [],
    terminal: false,
    device_id: 'dev-1',
    device_name: 'Laptop',
  });
}

function composerProps(overrides: Partial<ChatComposerProps> = {}): ChatComposerProps {
  // Only the props the send button reads are meaningful here; the rest are inert stubs.
  const props = {
    draft: 'hello there',
    onDraftChange: () => undefined,
    agent: 'claude',
    onAgentChange: () => undefined,
    accessMode: 'read',
    onAccessModeChange: () => undefined,
    provider: 'anthropic',
    onProviderChange: () => undefined,
    providerOptions: [],
    providerLocked: true,
    model: 'model-a',
    onModelChange: () => undefined,
    modelOptions: [],
    thinkingLevel: '',
    onThinkingChange: () => undefined,
    thinkingOptions: [],
    sending: false,
    canSend: true,
    allProvidersDisabled: false,
    noModels: false,
    turnCount: 0,
    threadTokensEst: 0,
    discussDisabled: true,
    onSend: () => undefined,
    onCancel: () => undefined,
    onSpinDiscuss: () => undefined,
    onCopyTranscript: () => undefined,
    onCommitRename: () => undefined,
    attachments: [],
    onAddAttachments: () => undefined,
    onRemoveAttachment: () => undefined,
  };
  return { ...props, ...overrides } as ChatComposerProps;
}

let container: HTMLDivElement;
let dispose: (() => void) | undefined;

function mount(props: ChatComposerProps): HTMLButtonElement | null {
  container = document.createElement('div');
  document.body.appendChild(container);
  dispose = render(
    () => (
      <AppProvider>
        <ChatComposer {...props} />
      </AppProvider>
    ),
    container,
  );
  return container.querySelector<HTMLButtonElement>(SEND);
}

beforeEach(async () => {
  resetSettingsConfigStoreForTest();
  const saved: CanvasConfigPublic = createDefaultCanvasConfig();
  spyOn(api, 'canvasGetConfig').mockImplementation(() => okResult(saved));
  spyOn(api, 'canvasACPDiscovery').mockImplementation(() => okResult([]));
  resetRemotePermissionsForTest();
  await resetEnvRuntimeForTest();
});

afterEach(async () => {
  dispose?.();
  dispose = undefined;
  container?.remove();
  resetSettingsConfigStoreForTest();
  resetRemotePermissionsForTest();
  await resetEnvRuntimeForTest();
});

describe('chat composer send on a remote machine', () => {
  it('enables send on This machine', () => {
    const send = mount(composerProps());
    expect(send?.disabled).toBe(false);
    expect(send?.title).toBe('');
  });

  it('disables send with a hint when the device lacks the chat capability', async () => {
    await makeRemoteActive('office');
    const invoke = spyOn(BindingEnvironmentService, 'Invoke').mockImplementation(
      () => resolvedCall(viewWith([])) as never,
    );
    await refreshRemotePermissions();
    const send = mount(composerProps());
    expect(send?.disabled).toBe(true);
    expect(send?.title).toBe('Not permitted on the remote machine');
    invoke.mockRestore();
  });

  it('enables send on a remote machine that grants chat', async () => {
    await makeRemoteActive('office');
    const invoke = spyOn(BindingEnvironmentService, 'Invoke').mockImplementation(
      () => resolvedCall(viewWith([Capability.CapChat])) as never,
    );
    await refreshRemotePermissions();
    const send = mount(composerProps());
    expect(send?.disabled).toBe(false);
    invoke.mockRestore();
  });
});

describe('chat composer toolbar layout', () => {
  it('renders no standalone quota chip in the toolbar', () => {
    mount(composerProps());
    const toolbar = container.querySelector('[data-testid="composer-toolbar"]');
    expect(toolbar).not.toBeNull();
    expect(toolbar?.querySelector('[data-testid="composer-quota-chip"]')).toBeNull();
    expect(container.querySelector('[data-testid="composer-quota-chip"]')).toBeNull();
  });

  it('wraps toolbar groups instead of forcing a single row', () => {
    mount(composerProps());
    const toolbar = container.querySelector('[data-testid="composer-toolbar"]');
    expect(toolbar?.classList.contains('flex-wrap')).toBe(true);
    expect(toolbar?.classList.contains('flex-nowrap')).toBe(false);
  });

  it('rests on the five controls with one Options trigger', () => {
    mount(composerProps());
    const toolbar = container.querySelector('[data-testid="composer-toolbar"]');
    expect(toolbar?.querySelector('[data-testid="composer-options-trigger"]')).not.toBeNull();
    expect(container.querySelector('[data-testid="composer-ask-chip"]')).toBeNull();
    expect(container.querySelector('[data-testid="compression-popover-trigger"]')).toBeNull();
    expect(container.querySelector('[data-testid="composer-worktree-toggle"]')).toBeNull();
  });

  it('hides the active options strip while every option matches its default', () => {
    mount(composerProps({ accessMode: 'full', defaultAccessMode: 'full' }));
    expect(container.querySelector('[data-testid="composer-active-options"]')).toBeNull();
  });

  it('shows the permissions chip once the access mode leaves the default', () => {
    mount(composerProps({ accessMode: 'auto', defaultAccessMode: 'full' }));
    expect(container.querySelector('[data-testid="composer-active-options"]')).not.toBeNull();
    expect(container.querySelector('[data-testid="composer-active-permissions"]')).not.toBeNull();
  });

  it('shows the worktree chip only for an active new-worktree thread', () => {
    mount(
      composerProps({ accessMode: 'full', defaultAccessMode: 'full', showWorktreeToggle: true }),
    );
    expect(container.querySelector('[data-testid="composer-active-worktree"]')).toBeNull();
    dispose?.();
    container?.remove();

    mount(
      composerProps({
        accessMode: 'full',
        defaultAccessMode: 'full',
        showWorktreeToggle: true,
        worktreeNewThread: true,
      }),
    );
    expect(container.querySelector('[data-testid="composer-active-worktree"]')).not.toBeNull();
  });

  it('keeps the input and its highlight mirror on the composer text token', () => {
    mount(composerProps());
    const input = container.querySelector<HTMLTextAreaElement>(
      'textarea[data-composer-input="true"]',
    );
    const highlight = container.querySelector<HTMLElement>('.composer-highlight');
    expect(input?.classList.contains('text-composer')).toBe(true);
    expect(input?.classList.contains('text-sm')).toBe(false);
    expect(highlight?.classList.contains('text-composer')).toBe(true);
    expect(highlight?.classList.contains('text-sm')).toBe(false);
  });
});
