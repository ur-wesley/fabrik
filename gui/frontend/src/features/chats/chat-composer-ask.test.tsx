/* oxlint-disable solid/reactivity -- the test drives a real signal and reads probe values outside JSX. */
import { afterEach, describe, expect, it } from 'bun:test';
import { createSignal, untrack } from 'solid-js';
import { render } from 'solid-js/web';
import { AppProvider } from '../../context/app-context';
import { ChatComposer, type ChatComposerProps } from './chat-composer';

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

function chip(): HTMLButtonElement | null {
  return container.querySelector<HTMLButtonElement>('[data-testid="composer-ask-chip"]');
}

afterEach(() => {
  dispose?.();
  container?.remove();
});

describe('composer Answer only chip', () => {
  it('adds /ask without losing the typed question and removes it again', () => {
    const [draft, setDraft] = createSignal('would a web build be possible?');
    mount(draft, setDraft);

    expect(chip()?.getAttribute('aria-pressed')).toBe('false');
    chip()?.click();
    expect(untrack(draft)).toBe('/ask would a web build be possible?');
    expect(chip()?.getAttribute('aria-pressed')).toBe('true');
    chip()?.click();
    expect(untrack(draft)).toBe('would a web build be possible?');
    expect(chip()?.getAttribute('aria-pressed')).toBe('false');
  });

  it('starts answer-only from an empty draft', () => {
    const [draft, setDraft] = createSignal('');
    mount(draft, setDraft);

    chip()?.click();
    expect(untrack(draft)).toBe('/ask ');
    expect(chip()?.getAttribute('aria-pressed')).toBe('true');
  });
});
