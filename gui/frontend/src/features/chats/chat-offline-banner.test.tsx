import { describe, expect, test } from 'bun:test';
import { createSignal } from 'solid-js';
import { render } from 'solid-js/web';
import type { CanvasACPDiscovery, CanvasACPProvider } from '../../types/canvas';
import { ChatOfflineBanner, type ChatOfflineBannerProps } from './chat-offline-banner';

type CardOverrides = Partial<Pick<CanvasACPDiscovery, 'enabled' | 'fallback' | 'installed'>>;

function card(provider: CanvasACPProvider, overrides: CardOverrides = {}): CanvasACPDiscovery {
  return {
    provider,
    enabled: true,
    fallback: false,
    installed: true,
    ...overrides,
  } as CanvasACPDiscovery;
}

/** Discovery payload the backend emits: five cards, the generic `acp` one disabled by default. */
function discoveryWith(overrides: readonly CanvasACPDiscovery[]): readonly CanvasACPDiscovery[] {
  const base: readonly CanvasACPDiscovery[] = [
    card('opencode'),
    card('cursor'),
    card('antigravity'),
    card('claude'),
    card('acp', { enabled: false, fallback: true, installed: false }),
  ];
  const replaced = new Map(overrides.map((entry) => [entry.provider, entry]));
  return base.map((entry) => replaced.get(entry.provider) ?? entry);
}

function mount(props: ChatOfflineBannerProps): { host: HTMLElement; dispose: () => void } {
  const host = document.createElement('div');
  document.body.appendChild(host);
  const dispose = render(() => <ChatOfflineBanner {...props} />, host);
  return { host, dispose };
}

function text(host: HTMLElement): string {
  return (host.textContent ?? '').replace(/\s+/g, ' ').trim();
}

describe('ChatOfflineBanner', () => {
  test('stays hidden for a disabled fallback provider while the active one is online', () => {
    const { host, dispose } = mount({
      discovery: discoveryWith([]),
      provider: 'opencode',
      onOpenProviderSettings: () => {},
    });
    try {
      expect(text(host)).toBe('');
      expect(host.querySelector('button')).toBeNull();
    } finally {
      dispose();
      host.remove();
    }
  });

  test('stays hidden for a disabled fallback provider without an active provider', () => {
    const { host, dispose } = mount({
      discovery: discoveryWith([]),
      onOpenProviderSettings: () => {},
    });
    try {
      expect(text(host)).toBe('');
      expect(host.querySelector('button')).toBeNull();
    } finally {
      dispose();
      host.remove();
    }
  });

  test('stays hidden when only an inactive provider runs on fallback models', () => {
    const { host, dispose } = mount({
      discovery: discoveryWith([
        card('opencode', { enabled: true, fallback: false }),
        card('cursor', { enabled: true, fallback: true, installed: false }),
      ]),
      provider: 'opencode',
      onOpenProviderSettings: () => {},
    });
    try {
      expect(text(host)).toBe('');
      expect(host.querySelector('button')).toBeNull();
    } finally {
      dispose();
      host.remove();
    }
  });

  test('shows the warning for the active provider on fallback models and opens settings', () => {
    let opened = 0;
    const { host, dispose } = mount({
      discovery: discoveryWith([
        card('opencode', { enabled: true, fallback: true, installed: false }),
      ]),
      provider: 'opencode',
      onOpenProviderSettings: () => {
        opened += 1;
      },
    });
    try {
      expect(text(host)).toContain('OpenCode provider offline — fallback models only.');
      const button = host.querySelector('button');
      expect(button?.textContent?.trim()).toBe('Install in Settings');
      button?.click();
      expect(opened).toBe(1);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('asks for configuration instead of installation for the generic acp provider', () => {
    let opened = 0;
    const { host, dispose } = mount({
      discovery: discoveryWith([card('acp', { enabled: true, fallback: true, installed: false })]),
      provider: 'acp',
      onOpenProviderSettings: () => {
        opened += 1;
      },
    });
    try {
      expect(text(host)).toContain('ACP (Generic) provider offline — fallback models only.');
      const button = host.querySelector('button');
      expect(button?.textContent?.trim()).toBe('Configure in Settings');
      button?.click();
      expect(opened).toBe(1);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('follows the active provider when the chat switches away from a fallback card', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const [provider, setProvider] = createSignal<string>('opencode');
    const discovery = discoveryWith([
      card('opencode', { enabled: true, fallback: false }),
      card('cursor', { enabled: true, fallback: true, installed: false }),
    ]);
    const dispose = render(
      () => (
        <ChatOfflineBanner
          discovery={discovery}
          provider={provider()}
          onOpenProviderSettings={() => {}}
        />
      ),
      host,
    );
    try {
      expect(text(host)).toBe('');
      setProvider('cursor');
      expect(text(host)).toContain('Cursor provider offline — fallback models only.');
      setProvider('opencode');
      expect(text(host)).toBe('');
    } finally {
      dispose();
      host.remove();
    }
  });
});
