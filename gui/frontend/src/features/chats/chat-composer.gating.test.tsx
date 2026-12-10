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
import { AppProvider } from '../../context/app-context';
import { ChatComposer, type ChatComposerProps } from './chat-composer';

const SEND = 'button[aria-label="Send message"]';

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
  resetRemotePermissionsForTest();
  await resetEnvRuntimeForTest();
});

afterEach(async () => {
  dispose?.();
  container?.remove();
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
});
