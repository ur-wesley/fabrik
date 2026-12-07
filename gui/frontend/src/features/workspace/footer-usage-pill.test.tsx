import { describe, expect, mock, test } from 'bun:test';
import type { JSX } from 'solid-js';
import { render } from 'solid-js/web';
import { AppContext, type AppActions, type AppState } from '../../context/app-context';
import { emptyNavTarget } from '../../lib/nav-history';
import {
  createIsolatedProviderUsageStore,
  summarizeQuotaLeftByProvider,
} from '../../stores/provider-usage-store';
import { createIsolatedProviderQuotaHistoryStore } from '../../stores/provider-quota-history-store';
import { emptyCanvasLink } from '../../types/canvas';
import type { CanvasProviderUsage, CanvasProviderUsageReport } from '../../types/canvas';
import { FooterUsagePill } from './footer-usage-pill';

const noop = (): void => undefined;
const noopAsync = async (): Promise<void> => undefined;

function createMockAppState(overrides: Partial<AppState> = {}): AppState {
  return {
    currentRepo: null,
    recentRepos: [],
    openTabs: [],
    pickerOpen: false,
    pickerQuery: '',
    pickerSelected: 0,
    repoInitialized: true,
    repoIsGit: true,
    initInProgress: false,
    memFilterProject: false,
    screen: 'next',
    settingsSection: 'workspace',
    canvas: emptyCanvasLink(),
    searchQuery: '',
    activeLaneFilter: 'all',
    isLoading: false,
    error: null,
    dropDrawerOpen: false,
    commandPaletteOpen: false,
    fileViewerRef: null,
    artifactViewerTarget: null,
    newRootTrigger: 0,
    navTarget: emptyNavTarget(),
    canGoBack: false,
    canGoForward: false,
    backLabel: '',
    forwardLabel: '',
    ...overrides,
  };
}

function createMockAppActions(overrides: Partial<AppActions> = {}): AppActions {
  return {
    setScreen: noop,
    setScreenState: noop,
    setSettingsSectionState: noop,
    openSettings: noop,
    navigateCanvas: noop,
    setCanvasState: noop,
    resetCanvas: noop,
    setCurrentRepo: noop,
    closeTab: noop,
    stepTab: noop,
    selectTabSlot: noop,
    reopenTab: noop,
    setPicker: noop,
    setPickerQuery: noop,
    movePicker: noop,
    setSearchQuery: noop,
    setActiveLaneFilter: noop,
    setMemFilterProject: noop,
    toggleMemFilterProject: noop,
    removeRecentRepo: noop,
    clearRecentRepos: noop,
    refreshRepos: noopAsync,
    initProject: noopAsync,
    toggleDropDrawer: noop,
    setDropDrawerOpen: noop,
    setDropDrawerOpenState: noop,
    setCommandPaletteOpen: noop,
    toggleCommandPalette: noop,
    requestNewRoot: noop,
    consumeNewRoot: () => false,
    openEntity: noopAsync,
    openFileViewer: noop,
    closeFileViewer: noop,
    openArtifactViewer: noop,
    closeArtifactViewer: noop,
    openFileInExternalEditor: noopAsync,
    revealFileInExplorer: noopAsync,
    goBack: noop,
    goForward: noop,
    ...overrides,
  };
}

function FooterPillTestRoot(props: { readonly children: JSX.Element }): JSX.Element {
  return (
    <AppContext.Provider value={[createMockAppState(), createMockAppActions()]}>
      {props.children}
    </AppContext.Provider>
  );
}

function makeCursorUsage(overrides: Partial<CanvasProviderUsage> = {}): CanvasProviderUsage {
  return {
    provider: 'cursor',
    enabled: true,
    is_default: false,
    installed: true,
    authenticated: true,
    today_tokens_in: 0,
    today_tokens_out: 0,
    today_cost_usd: 0,
    week_tokens_in: 0,
    week_tokens_out: 0,
    week_cost_usd: 0,
    sessions_today: 0,
    sessions_week: 0,
    fabrik_chat_sessions: 0,
    fabrik_chat_tokens_in: 0,
    fabrik_chat_tokens_out: 0,
    fabrik_queue_jobs: 0,
    fabrik_queue_tokens_in: 0,
    fabrik_queue_tokens_out: 0,
    ...overrides,
  };
}

describe('summarizeQuotaLeftByProvider', () => {
  test('summarizes live, no-data, and unsupported providers cleanly', () => {
    const out = summarizeQuotaLeftByProvider([
      {
        id: 'anthropic',
        name: 'Anthropic',
        supported: true,
        windows: [
          { label: '5h', percent_left: 65 },
          { label: 'Weekly', percent_left: 20 },
        ],
      },
      {
        id: 'copilot',
        name: 'GitHub Copilot',
        supported: true,
        windows: [{ label: 'Premium requests', percent_left: 72 }],
      },
      {
        id: 'openai',
        name: 'OpenAI',
        supported: true,
        windows: [{ label: 'Session', percent_left: 8 }],
      },
      {
        id: 'minimax-coding-plan',
        name: 'MiniMax Coding Plan',
        supported: true,
        windows: null,
        note: 'no active token plan subscription',
      },
      {
        id: 'mistral',
        name: 'Mistral',
        supported: false,
        windows: null,
        note: 'not supported',
      },
    ]);

    expect(out.find((x) => x.id === 'anthropic')?.percentLeft).toBe(20);
    expect(out.find((x) => x.id === 'anthropic')?.level).toBe('warn');
    expect(out.find((x) => x.id === 'copilot')?.percentLeft).toBe(72);
    expect(out.find((x) => x.id === 'openai')?.level).toBe('over');
    expect(out.find((x) => x.id === 'minimax-coding-plan')?.percentLeft).toBeNull();
    expect(out.find((x) => x.id === 'mistral')?.supported).toBe(false);
  });

  test('appends Cursor plan fallback when not present in quota_providers and avoids duplicates', () => {
    const withFallback = summarizeQuotaLeftByProvider(
      [
        {
          id: 'copilot',
          name: 'GitHub Copilot',
          supported: true,
          windows: [{ label: 'Premium requests', percent_left: 72 }],
        },
      ],
      makeCursorUsage({ plan_total_percent_used: 15.45 }),
    );
    expect(withFallback.map((item) => [item.name, item.percentLeft])).toEqual([
      ['GitHub Copilot', 72],
      ['Grok Build', 85],
    ]);

    const withoutDuplicate = summarizeQuotaLeftByProvider(
      [
        {
          id: 'cursor',
          name: 'Grok Build',
          supported: true,
          windows: [{ label: 'Included usage', percent_left: 88 }],
        },
      ],
      makeCursorUsage({ plan_total_percent_used: 15.45 }),
    );
    expect(withoutDuplicate.map((item) => [item.name, item.percentLeft])).toEqual([
      ['Grok Build', 88],
    ]);

    const disabledCursor = summarizeQuotaLeftByProvider(
      [],
      makeCursorUsage({ enabled: false, plan_total_percent_used: 15.45 }),
    );
    expect(disabledCursor).toEqual([]);

    const unauthCursor = summarizeQuotaLeftByProvider(
      [],
      makeCursorUsage({ authenticated: false, plan_total_percent_used: 15.45 }),
    );
    expect(unauthCursor).toEqual([]);

    const freeCursor = summarizeQuotaLeftByProvider(
      [],
      makeCursorUsage({ plan_tier: 'Free', plan_included_limit_cents: 0 }),
    );
    expect(freeCursor).toEqual([]);
  });

  test('marks an expired session without windows as warn with no percentage', () => {
    const out = summarizeQuotaLeftByProvider([
      {
        id: 'anthropic',
        name: 'Anthropic',
        supported: true,
        windows: null,
        note: 'Session expired — open Claude Code to refresh',
        auth_expired: true,
      },
    ]);

    expect(out).toHaveLength(1);
    expect(out[0]?.supported).toBe(true);
    expect(out[0]?.authExpired).toBe(true);
    expect(out[0]?.stale).toBe(false);
    expect(out[0]?.level).toBe('warn');
    expect(out[0]?.percentLeft).toBeNull();
  });

  test('keeps percentLeft from stale windows when the session expired', () => {
    const out = summarizeQuotaLeftByProvider([
      {
        id: 'anthropic',
        name: 'Anthropic',
        supported: true,
        windows: [
          { label: '5h', percent_left: 40 },
          { label: 'Weekly', percent_left: 65 },
        ],
        note: 'Session expired — open Claude Code to refresh',
        auth_expired: true,
        stale: true,
      },
    ]);

    expect(out[0]?.percentLeft).toBe(40);
    expect(out[0]?.windowLabel).toBe('5h');
    expect(out[0]?.authExpired).toBe(true);
    expect(out[0]?.stale).toBe(true);
    expect(out[0]?.level).toBe('warn');
  });

  test('hides cursor quota when providers marks cursor as disabled', async () => {
    const report: CanvasProviderUsageReport = {
      checked_at: '2026-11-26T18:00:00Z',
      providers: [makeCursorUsage({ enabled: false })],
      quota_providers: [
        {
          id: 'cursor',
          name: 'Grok Build',
          supported: true,
          windows: [{ label: 'Included usage', percent_left: 88 }],
        },
        {
          id: 'opencode-go',
          name: 'OpenCode Go',
          supported: true,
          windows: [{ label: '5h', percent_left: 90 }],
        },
      ],
    };
    const store = createIsolatedProviderUsageStore({ fetchUsage: async () => report });
    await store.refresh(true, true);

    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <FooterPillTestRoot>
          <FooterUsagePill usageStore={store} onOpenSettings={() => undefined} />
        </FooterPillTestRoot>
      ),
      host,
    );
    try {
      const triggerText = host.querySelector('[data-testid="footer-quota-trigger-text"]');
      expect(triggerText?.textContent).toBe('Quota');
      host
        .querySelector<HTMLButtonElement>('button[aria-label="Live quota per provider"]')
        ?.click();
      expect(
        document.body.querySelector('[data-testid="quota-popover-provider-cursor"]'),
      ).toBeNull();
      expect(
        document.body.querySelector('[data-testid="quota-popover-provider-opencode-go"]'),
      ).not.toBeNull();
    } finally {
      dispose();
      host.remove();
    }
  });

  test('shows claude, opencode-go, mistral, and antigravity quotas together and hides disabled ACP subs', async () => {
    const report: CanvasProviderUsageReport = {
      checked_at: '2026-11-26T18:55:00Z',
      providers: [
        makeCursorUsage({ provider: 'opencode', enabled: true }),
        makeCursorUsage({ provider: 'claude', enabled: true }),
        makeCursorUsage({ provider: 'antigravity', enabled: true }),
      ],
      quota_providers: [
        {
          id: 'anthropic',
          name: 'Anthropic',
          supported: true,
          windows: [{ label: '5h', percent_left: 99 }],
        },
        {
          id: 'antigravity',
          name: 'Antigravity',
          supported: true,
          windows: [
            { label: 'Gemini Flash', percent_left: 96 },
            { label: 'Claude / GPT-OSS', percent_left: 50 },
          ],
        },
        {
          id: 'mistral',
          name: 'Mistral',
          supported: true,
          windows: [
            { label: 'API', percent_left: 100 },
            { label: 'Vibe', percent_left: 100 },
          ],
        },
        {
          id: 'opencode-go',
          name: 'OpenCode Go',
          supported: true,
          windows: [{ label: '5h', percent_left: 88 }],
        },
      ],
    };
    const store = createIsolatedProviderUsageStore({ fetchUsage: async () => report });
    await store.refresh(true, true);

    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <FooterPillTestRoot>
          <FooterUsagePill usageStore={store} onOpenSettings={() => undefined} />
        </FooterPillTestRoot>
      ),
      host,
    );
    try {
      const triggerText = host.querySelector('[data-testid="footer-quota-trigger-text"]');
      expect(triggerText?.textContent).toBe('Quota');
      host
        .querySelector<HTMLButtonElement>('button[aria-label="Live quota per provider"]')
        ?.click();
      expect(
        document.body.querySelector('[data-testid="quota-popover-provider-anthropic"]')
          ?.textContent,
      ).toContain('99% left');
      expect(
        document.body.querySelector('[data-testid="quota-popover-provider-antigravity"]')
          ?.textContent,
      ).toContain('50% left');
      expect(
        document.body.querySelector('[data-testid="quota-popover-provider-mistral"]')?.textContent,
      ).toContain('100% left');
      expect(
        document.body.querySelector('[data-testid="quota-popover-provider-opencode-go"]')
          ?.textContent,
      ).toContain('88% left');
    } finally {
      dispose();
      host.remove();
    }
  });
});

describe('FooterUsagePill', () => {
  test('shows providers with windows and picks tightest on the footer', async () => {
    const report: CanvasProviderUsageReport = {
      checked_at: '2026-11-24T21:00:00Z',
      providers: [],
      quota_providers: [
        {
          id: 'copilot',
          name: 'GitHub Copilot',
          supported: true,
          windows: [{ label: 'Chat', percent_left: 100 }],
        },
        {
          id: 'opencode-go',
          name: 'OpenCode Go',
          supported: true,
          windows: [
            { label: '5h', percent_left: 76 },
            { label: 'Weekly', percent_left: 22 },
          ],
        },
        {
          id: 'cursor',
          name: 'Grok Build',
          supported: true,
          windows: [{ label: 'Included usage', percent_left: 88 }],
        },
        {
          id: 'minimax-coding-plan',
          name: 'MiniMax Coding Plan',
          supported: true,
          windows: null,
          note: 'no active token plan subscription',
        },
      ],
    };

    const store = createIsolatedProviderUsageStore({
      fetchUsage: async () => report,
    });
    await store.refresh(true, true);

    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <FooterPillTestRoot>
          <FooterUsagePill usageStore={store} onOpenSettings={() => undefined} />
        </FooterPillTestRoot>
      ),
      host,
    );
    try {
      const triggerText = host.querySelector('[data-testid="footer-quota-trigger-text"]');
      expect(triggerText?.textContent).toBe('Quota');

      const triggerBtn = host.querySelector<HTMLButtonElement>(
        'button[aria-label="Live quota per provider"]',
      );
      triggerBtn?.click();

      expect(
        document.body.querySelector('[data-testid="quota-popover-provider-copilot"]')?.textContent,
      ).toContain('100% left');
      expect(
        document.body.querySelector('[data-testid="quota-popover-provider-opencode-go"]')
          ?.textContent,
      ).toContain('22% left');
      expect(
        document.body.querySelector('[data-testid="quota-popover-provider-cursor"]')?.textContent,
      ).toContain('88% left');
      expect(
        document.body.querySelector('[data-testid="quota-popover-provider-minimax-coding-plan"]')
          ?.textContent,
      ).toContain('no active token plan subscription');
    } finally {
      dispose();
      host.remove();
    }
  });

  test('shows an expired anthropic session as a warning, not as not supported', async () => {
    const report: CanvasProviderUsageReport = {
      checked_at: '2026-11-24T21:00:00Z',
      providers: [],
      quota_providers: [
        {
          id: 'anthropic',
          name: 'Anthropic',
          supported: true,
          windows: null,
          note: 'Session expired — open Claude Code to refresh',
          auth_expired: true,
        },
      ],
    };

    const store = createIsolatedProviderUsageStore({
      fetchUsage: async () => report,
    });
    await store.refresh(true, true);

    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <FooterPillTestRoot>
          <FooterUsagePill usageStore={store} onOpenSettings={() => undefined} />
        </FooterPillTestRoot>
      ),
      host,
    );
    try {
      const triggerBtn = host.querySelector<HTMLButtonElement>(
        'button[aria-label="Live quota per provider"]',
      );
      triggerBtn?.click();

      const card = document.body.querySelector(
        '[data-testid="quota-popover-provider-anthropic"]',
      )?.textContent;
      expect(card).toContain('session expired');
      expect(card).toContain('Session expired — open Claude Code to refresh');
      expect(card).not.toContain('not supported');
      expect(card).not.toContain('no data');
    } finally {
      dispose();
      host.remove();
    }
  });

  test('Settings in quota popover calls onOpenSettings when clicked', async () => {
    const report: CanvasProviderUsageReport = {
      checked_at: '2026-11-24T21:00:00Z',
      providers: [],
      quota_providers: [
        {
          id: 'opencode-go',
          name: 'OpenCode Go',
          supported: true,
          windows: [{ label: '5h', percent_left: 80 }],
        },
      ],
    };

    const store = createIsolatedProviderUsageStore({
      fetchUsage: async () => report,
    });
    await store.refresh(true, true);

    const onOpenSettings = mock(() => undefined);

    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <FooterPillTestRoot>
          <FooterUsagePill usageStore={store} onOpenSettings={onOpenSettings} />
        </FooterPillTestRoot>
      ),
      host,
    );
    try {
      const triggerBtn = host.querySelector<HTMLButtonElement>(
        'button[aria-label="Live quota per provider"]',
      );
      triggerBtn?.click();

      const settingsBtn = document.body.querySelector<HTMLButtonElement>(
        '[data-testid="footer-quota-open-settings"]',
      );
      settingsBtn?.click();

      expect(onOpenSettings).toHaveBeenCalledTimes(1);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('refetches quota on mount when report was populated without quota', async () => {
    const noQuotaReport: CanvasProviderUsageReport = {
      checked_at: '2026-11-24T21:00:00Z',
      providers: [],
      quota_providers: [],
    };
    const quotaReport: CanvasProviderUsageReport = {
      checked_at: '2026-11-24T21:01:00Z',
      providers: [],
      quota_providers: [
        {
          id: 'opencode-go',
          name: 'OpenCode Go',
          supported: true,
          windows: [{ label: '5h', percent_left: 88 }],
        },
      ],
    };
    const calls: Array<{ readonly force: boolean; readonly includeQuota: boolean }> = [];
    const store = createIsolatedProviderUsageStore({
      fetchUsage: async (force: boolean, includeQuota: boolean) => {
        calls.push({ force, includeQuota });
        return includeQuota ? quotaReport : noQuotaReport;
      },
    });
    await store.refresh(true, false);
    expect(store.report()).not.toBeNull();
    expect(store.report()?.quota_providers ?? []).toEqual([]);
    expect(store.quotaLoaded()).toBe(false);

    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <FooterPillTestRoot>
          <FooterUsagePill usageStore={store} onOpenSettings={() => undefined} />
        </FooterPillTestRoot>
      ),
      host,
    );
    try {
      const start = Date.now();
      while (!store.quotaLoaded() && Date.now() - start < 3000) {
        await new Promise((resolve) => setTimeout(resolve, 10));
      }
      expect(store.quotaLoaded()).toBe(true);
      expect(calls.some((call) => call.includeQuota)).toBe(true);
      expect(store.report()?.quota_providers?.length).toBe(1);

      host
        .querySelector<HTMLButtonElement>('button[aria-label="Live quota per provider"]')
        ?.click();
      await new Promise((resolve) => setTimeout(resolve, 10));
      expect(
        document.body.querySelector('[data-testid="quota-popover-provider-opencode-go"]')
          ?.textContent,
      ).toContain('88% left');
    } finally {
      dispose();
      host.remove();
    }
  });
});

describe('FooterUsagePill alert and quota history', () => {
  test('an expired session with no windows turns the trigger dot to warning', async () => {
    const report: CanvasProviderUsageReport = {
      checked_at: '2026-11-24T21:00:00Z',
      providers: [],
      quota_providers: [
        {
          id: 'anthropic',
          name: 'Anthropic',
          supported: true,
          windows: null,
          note: 'Session expired',
          auth_expired: true,
        },
      ],
    };
    const store = createIsolatedProviderUsageStore({ fetchUsage: async () => report });
    await store.refresh(true, true);

    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <FooterPillTestRoot>
          <FooterUsagePill usageStore={store} onOpenSettings={() => undefined} />
        </FooterPillTestRoot>
      ),
      host,
    );
    try {
      const dot = host.querySelector<HTMLButtonElement>(
        'button[aria-label="Live quota per provider"] span.rounded-pill',
      );
      expect(dot?.className).toContain('bg-warning');
    } finally {
      dispose();
      host.remove();
    }
  });

  test('opening the popover loads quota history for the provider and renders last cycle usage', async () => {
    const resetsAt = new Date(Date.now() + 60 * 60_000).toISOString();
    const report: CanvasProviderUsageReport = {
      checked_at: '2026-11-24T21:00:00Z',
      providers: [],
      quota_providers: [
        {
          id: 'opencode-go',
          name: 'OpenCode Go',
          supported: true,
          windows: [{ label: '5h', percent_left: 60, resets_at: resetsAt, window_seconds: 18000 }],
        },
      ],
    };
    const store = createIsolatedProviderUsageStore({ fetchUsage: async () => report });
    await store.refresh(true, true);

    const fetched: string[] = [];
    const historyStore = createIsolatedProviderQuotaHistoryStore({
      fetchHistory: async (providerId) => {
        fetched.push(providerId);
        return [
          {
            id: 1,
            provider_id: providerId,
            window_label: '5h',
            percent_left: 13,
            resets_at: new Date(Date.now() - 4 * 60 * 60_000).toISOString(),
            window_seconds: 18000,
            captured_at: new Date(Date.now() - 3 * 60 * 60_000).toISOString(),
          },
          {
            id: 2,
            provider_id: providerId,
            window_label: '5h',
            percent_left: 60,
            resets_at: resetsAt,
            window_seconds: 18000,
            captured_at: new Date(Date.now() - 60_000).toISOString(),
          },
        ];
      },
    });

    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <FooterPillTestRoot>
          <FooterUsagePill
            usageStore={store}
            quotaHistoryStore={historyStore}
            onOpenSettings={() => undefined}
          />
        </FooterPillTestRoot>
      ),
      host,
    );
    try {
      expect(fetched).toEqual([]);
      host
        .querySelector<HTMLButtonElement>('button[aria-label="Live quota per provider"]')
        ?.click();
      await new Promise((resolve) => setTimeout(resolve, 0));
      expect(fetched).toEqual(['opencode-go']);
      await new Promise((resolve) => setTimeout(resolve, 0));
      // Last cycle usage moved from visible text into the row tooltip.
      const rowTitle = document.body
        .querySelector('[data-testid="quota-popover-provider-opencode-go"] [title*="Last cycle"]')
        ?.getAttribute('title');
      expect(rowTitle).toContain('Last cycle: 87% used');
    } finally {
      dispose();
      host.remove();
    }
  });
});
