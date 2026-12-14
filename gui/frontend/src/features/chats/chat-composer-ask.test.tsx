/* oxlint-disable solid/reactivity -- the test drives a real signal and reads probe values outside JSX. */
import { afterEach, beforeEach, describe, expect, it, spyOn } from 'bun:test';
import { fromPromise } from '@ur-wesley/ts-prelude/result';
import { createSignal, untrack } from 'solid-js';
import { render } from 'solid-js/web';
import { api } from '../../lib/api';
import type { CanvasConfigPublic } from '../../types/canvas';
import { AppProvider } from '../../context/app-context';
import {
  createDefaultCanvasConfig,
  resetSettingsConfigStoreForTest,
} from '../settings/settings-config-store';
import { ChatComposer, type ChatComposerProps } from './chat-composer';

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
      throw new Error('Timed out waiting for the composer element');
    }
    await new Promise((resolve) => setTimeout(resolve, 10));
  }
}

function baseProps(draft: () => string, setDraft: (value: string) => void): ChatComposerProps {
  return {
    draft: draft(),
    onDraftChange: setDraft,
    agent: 'general',
    onAgentChange: () => undefined,
    accessMode: 'read-only',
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
}

let container: HTMLDivElement;
let dispose: (() => void) | undefined;

function mount(draft: () => string, setDraft: (value: string) => void): void {
  container = document.createElement('div');
  document.body.appendChild(container);
  const props = baseProps(draft, setDraft);
  dispose = render(
    () => (
      <AppProvider>
        <ChatComposer {...props} draft={draft()} />
      </AppProvider>
    ),
    container,
  );
}

/** Opens the single Options popover and returns its portalled panel. */
async function openOptions(): Promise<HTMLElement> {
  const trigger = await waitFor(() =>
    container.querySelector<HTMLButtonElement>('[data-testid="composer-options-trigger"]'),
  );
  trigger.click();
  return waitFor(() =>
    document.body.querySelector<HTMLElement>('[data-testid="composer-options-content"]'),
  );
}

async function toggleAnswerOnly(): Promise<void> {
  await openOptions();
  const ask = await waitFor(() =>
    document.body.querySelector<HTMLInputElement>('[data-testid="composer-option-ask"]'),
  );
  ask.click();
}

function activeAsk(): HTMLElement | null {
  return container.querySelector<HTMLElement>('[data-testid="composer-active-ask"]');
}

function removeAsk(): HTMLButtonElement | null {
  return container.querySelector<HTMLButtonElement>('button[aria-label="Turn off Answer only"]');
}

beforeEach(() => {
  resetSettingsConfigStoreForTest();
  const saved: CanvasConfigPublic = createDefaultCanvasConfig();
  spyOn(api, 'canvasGetConfig').mockImplementation(() => okResult(saved));
  spyOn(api, 'canvasACPDiscovery').mockImplementation(() => okResult([]));
});

afterEach(() => {
  dispose?.();
  dispose = undefined;
  container?.remove();
  resetSettingsConfigStoreForTest();
});

describe('composer Answer only through the options popover', () => {
  it('adds /ask without losing the typed question and removes it again', async () => {
    const [draft, setDraft] = createSignal('would a web build be possible?');
    mount(draft, setDraft);

    await toggleAnswerOnly();
    expect(untrack(draft)).toBe('/ask would a web build be possible?');
    await waitFor(() => activeAsk());

    removeAsk()?.click();
    expect(untrack(draft)).toBe('would a web build be possible?');
    await waitFor(() =>
      container.querySelector('[data-testid="composer-active-ask"]') === null ? true : null,
    );
    expect(activeAsk()).toBeNull();
  });

  it('starts answer-only from an empty draft', async () => {
    const [draft, setDraft] = createSignal('');
    mount(draft, setDraft);

    await toggleAnswerOnly();
    expect(untrack(draft)).toBe('/ask ');
    await waitFor(() => activeAsk());
  });
});
