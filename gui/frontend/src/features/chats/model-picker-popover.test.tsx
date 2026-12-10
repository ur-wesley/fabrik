import { afterEach, beforeEach, describe, expect, spyOn, test } from 'bun:test';
import { createEffect, createSignal, type JSX } from 'solid-js';
import { render } from 'solid-js/web';
import { fromPromise } from '@ur-wesley/ts-prelude/result';
import { AppProvider, useAppContext } from '../../context/app-context';
import { api } from '../../lib/api';
import { useProviderUsageStore } from '../../stores/provider-usage-store';
import type {
  CanvasProviderUsageReport,
  CanvasQuotaProvider,
  CanvasQuotaWindow,
} from '../../types/canvas';
import { selectComposerQuota } from './composer-quota-model';
import {
  formatQuotaShortLine,
  formatQuotaSummary,
  formatQuotaTooltip,
  quotaTriggerSuffix,
} from './model-picker-quota';
import type { ModelPickerOption } from './model-picker-data';
import { ModelThinkingPicker } from './model-thinking-picker';
import { ModelPickerPopover, type ModelPickerPopoverProps } from './model-picker-popover';

const MODEL_ID = 'anthropic/claude-sonnet-4-5';
const WEEK_SECONDS = 604_800;

async function waitFor<T>(find: () => T | null, timeoutMs = 3000): Promise<T> {
  const started = Date.now();
  for (;;) {
    const found = find();
    if (found !== null) {
      return found;
    }
    if (Date.now() - started > timeoutMs) {
      throw new Error('Timed out waiting for the model picker');
    }
    await new Promise((resolve) => setTimeout(resolve, 10));
  }
}

function okResult<T>(value: T) {
  return fromPromise(Promise.resolve(value), (err) =>
    err instanceof Error ? err : new Error(String(err)),
  );
}

function timedWindow(label: string, percentLeft: number): CanvasQuotaWindow {
  return {
    label,
    percent_left: percentLeft,
    resets_at: new Date(Date.now() + 3_600_000).toISOString(),
    value_label: '',
    window_seconds: WEEK_SECONDS,
  };
}

/** Fixed clock so the tooltip's relative reset countdown is deterministic. */
const NOW_MS = 1_700_000_000_000;

function windowResettingIn(
  label: string,
  percentLeft: number,
  offsetMs: number,
): CanvasQuotaWindow {
  return {
    label,
    percent_left: percentLeft,
    resets_at: new Date(NOW_MS + offsetMs).toISOString(),
    value_label: '',
    window_seconds: WEEK_SECONDS,
  };
}

/** One Anthropic quota provider; the picker's `claude` route always maps to `anthropic`. */
function quotaProvider(
  windows: CanvasQuotaWindow[],
  extra: Partial<CanvasQuotaProvider> = {},
): CanvasQuotaProvider {
  return { id: 'anthropic', name: 'Anthropic', supported: true, windows, ...extra };
}

function pickerProps(overrides: Partial<ModelPickerPopoverProps> = {}): ModelPickerPopoverProps {
  return {
    provider: 'claude',
    onProviderChange: () => undefined,
    providerOptions: [{ value: 'claude', label: 'Claude Code' }],
    providerLocked: false,
    model: MODEL_ID,
    onModelChange: () => undefined,
    modelOptions: [{ value: MODEL_ID, label: 'Claude Sonnet 4.5', reasoningMode: 'none' }],
    bare: true,
    ...overrides,
  };
}

/** Quota the next api.canvasACPUsage call reports; read at call time, not at spy time. */
let quotaProviders: CanvasQuotaProvider[] = [];
let mounted: { dispose: () => void; host: HTMLDivElement } | null = null;

const spies: { mockRestore: () => void }[] = [];

async function loadQuota(providers: CanvasQuotaProvider[]): Promise<void> {
  quotaProviders = providers;
  await useProviderUsageStore().refresh(true, true);
}

function mount(children: () => JSX.Element): HTMLDivElement {
  const host = document.createElement('div');
  document.body.appendChild(host);
  mounted = { dispose: render(children, host), host };
  return host;
}

function modelTrigger(host: HTMLElement): HTMLButtonElement {
  const trigger = host.querySelector<HTMLButtonElement>('button[aria-label="Select model"]');
  if (trigger === null) {
    throw new Error('The model picker trigger is missing');
  }
  return trigger;
}

function quotaPanel(): HTMLElement | null {
  return document.body.querySelector<HTMLElement>('[data-testid="model-picker-quota"]');
}

/** Class list of the open picker panel, for height assertions. */
function pickerDialogClasses(): string[] {
  const dialog = document.body.querySelector<HTMLElement>('[role="dialog"]');
  if (dialog === null) {
    throw new Error('The model picker panel is missing');
  }
  return dialog.className.split(/\s+/);
}

function progressBars(panel: HTMLElement): HTMLElement[] {
  return Array.from(panel.querySelectorAll<HTMLElement>('[role="progressbar"]'));
}

function triggerDot(host: HTMLElement): HTMLElement | null {
  return host.querySelector<HTMLElement>('[data-testid="model-picker-quota-dot"]');
}

beforeEach(() => {
  quotaProviders = [];
  spies.push(
    spyOn(api, 'canvasACPUsage').mockImplementation(() => {
      const report: CanvasProviderUsageReport = {
        checked_at: '',
        providers: [],
        quota_providers: quotaProviders,
      };
      return okResult(report);
    }),
  );
});

afterEach(async () => {
  for (const spy of spies.splice(0)) {
    spy.mockRestore();
  }
  if (mounted !== null) {
    mounted.dispose();
    mounted.host.remove();
    mounted = null;
  }
  // Kobalte portals the picker into <body>; let its presence cycle settle, then clear it.
  await new Promise((resolve) => setTimeout(resolve, 20));
  document.body.replaceChildren();
  quotaProviders = [];
});

describe('quota summary helpers', () => {
  test('name the tightest window and flag an expired session', () => {
    const healthy = selectComposerQuota(
      [quotaProvider([timedWindow('Monthly', 51)])],
      ['anthropic'],
    );
    expect(healthy).not.toBeNull();
    expect(healthy === null ? '' : formatQuotaSummary(healthy)).toBe('Monthly 51%');
    expect(quotaTriggerSuffix(healthy)).toBe(' · Monthly 51% left');

    const expired = selectComposerQuota([quotaProvider([], { auth_expired: true })], ['anthropic']);
    expect(expired).not.toBeNull();
    expect(expired === null ? '' : formatQuotaSummary(expired)).toBe('expired');
    expect(quotaTriggerSuffix(expired)).toBe(' · Quota expired');

    expect(quotaTriggerSuffix(null)).toBe('');
  });

  test('short line names every timed window inline and skips untimed ones', () => {
    const single = selectComposerQuota(
      [quotaProvider([timedWindow('Monthly', 51)])],
      ['anthropic'],
    );
    expect(single === null ? '' : formatQuotaShortLine(single)).toBe('Monthly 51%');

    const multi = selectComposerQuota(
      [
        quotaProvider([
          timedWindow('5h', 82),
          timedWindow('Weekly', 51),
          // Untimed: no reset cycle, so it is a value meter, not a bar.
          { label: 'Plan', percent_left: 80 },
        ]),
      ],
      ['anthropic'],
    );
    expect(multi === null ? '' : formatQuotaShortLine(multi)).toBe('5h 82% · Weekly 51%');
  });

  test('short line prefixes the provider only when several providers bill the model', () => {
    const windows = [timedWindow('5h', 82), timedWindow('Weekly', 51)];

    const single = selectComposerQuota([quotaProvider(windows)], ['anthropic']);
    expect(single === null ? '' : formatQuotaShortLine(single)).toBe('5h 82% · Weekly 51%');

    const both = selectComposerQuota(
      [
        quotaProvider([timedWindow('5h', 82)]),
        quotaProvider([timedWindow('Weekly', 51)], { id: 'openai', name: 'OpenAI' }),
      ],
      ['anthropic', 'openai'],
    );
    expect(both === null ? '' : formatQuotaShortLine(both)).toBe(
      'Anthropic 5h 82% · OpenAI Weekly 51%',
    );
  });

  test('short line says the session expired when no timed window is left', () => {
    const expired = selectComposerQuota([quotaProvider([], { auth_expired: true })], ['anthropic']);
    expect(expired === null ? '' : formatQuotaShortLine(expired)).toBe('Session expired');
    expect(expired === null ? '' : formatQuotaTooltip(expired, NOW_MS)).toBe('Session expired');
  });

  test('tooltip carries the percent left and the reset countdown', () => {
    const model = selectComposerQuota(
      [quotaProvider([windowResettingIn('Monthly', 51, 7_200_000)])],
      ['anthropic'],
    );
    const tooltip = model === null ? '' : formatQuotaTooltip(model, NOW_MS);
    expect(tooltip).toBe('Monthly: 51% left (resets in 2h)');
    expect(tooltip).toContain('% left');
    expect(tooltip).toContain('resets in');
  });
});

describe('ModelPickerPopover trigger', () => {
  test('bare trigger clips its label and the tooltip wrapper can shrink', async () => {
    await loadQuota([]);
    const host = mount(() => <ModelPickerPopover {...pickerProps()} />);
    const trigger = await waitFor(() =>
      host.querySelector<HTMLButtonElement>('button[aria-label="Select model"]'),
    );

    const triggerClasses = trigger.className.split(/\s+/);
    expect(triggerClasses).toContain('max-w-full');
    expect(triggerClasses).toContain('overflow-hidden');

    const wrapper = trigger.parentElement as HTMLElement;
    expect(wrapper).not.toBeNull();
    const wrapperClasses = wrapper.className.split(/\s+/);
    expect(wrapperClasses).toContain('shrink');
    expect(wrapperClasses).not.toContain('shrink-0');
  });

  const dotCases: readonly {
    readonly name: string;
    readonly providers: () => CanvasQuotaProvider[];
    readonly level: string | null;
  }[] = [
    {
      name: 'warn at 30% left',
      providers: () => [quotaProvider([timedWindow('Weekly', 30)])],
      level: 'warn',
    },
    {
      name: 'over at 5% left',
      providers: () => [quotaProvider([timedWindow('Weekly', 5)])],
      level: 'over',
    },
    {
      name: 'expired on a rejected session',
      providers: () => [quotaProvider([timedWindow('Weekly', 90)], { auth_expired: true })],
      level: 'expired',
    },
    {
      name: 'quiet when the window is healthy',
      providers: () => [quotaProvider([timedWindow('Weekly', 60)])],
      level: null,
    },
    { name: 'quiet without quota data', providers: () => [], level: null },
  ];

  for (const testCase of dotCases) {
    test(`shows the quota dot for ${testCase.name}`, async () => {
      await loadQuota(testCase.providers());
      const host = mount(() => <ModelPickerPopover {...pickerProps()} />);
      await waitFor(() =>
        host.querySelector<HTMLButtonElement>('button[aria-label="Select model"]'),
      );

      const dot = triggerDot(host);
      if (testCase.level === null) {
        expect(dot).toBeNull();
        return;
      }
      expect(dot).not.toBeNull();
      expect(dot?.getAttribute('data-level')).toBe(testCase.level);
      expect(dot?.className.split(/\s+/)).toContain('rounded-pill');
    });
  }
});

describe('ModelPickerQuota panel', () => {
  test('renders a one-line footer with a single slim bar and the Usage action', async () => {
    await loadQuota([quotaProvider([timedWindow('Monthly', 51)])]);
    const host = mount(() => (
      <AppProvider>
        <ModelPickerPopover {...pickerProps()} />
      </AppProvider>
    ));

    modelTrigger(host).click();
    const panel = await waitFor(quotaPanel);

    expect(panel.textContent).toContain('Monthly 51%');
    // The tall stack is gone: no section label, no per-window rows or reset countdowns.
    expect(panel.textContent).not.toContain('Quota');
    expect(panel.textContent).not.toContain('% left');
    expect(panel.textContent).not.toContain('resets in');

    const bars = progressBars(panel);
    expect(bars).toHaveLength(1);
    expect(bars[0]?.getAttribute('aria-valuenow')).toBe('51');
    // Slim on purpose: the compact track, narrow enough to sit inside one line.
    expect(bars[0]?.className).toContain('h-1.5');
    expect(bars[0]?.className).toContain('w-10');

    const usage = panel.querySelector('button[aria-label="Usage insights"]');
    expect(usage).not.toBeNull();
    expect(usage?.textContent).toBe('Usage');
  });

  test('lists every timed window inline and keeps one bar on the tightest', async () => {
    await loadQuota([
      quotaProvider([
        timedWindow('5h', 82),
        timedWindow('Weekly', 51),
        { label: 'Plan', percent_left: 80 },
      ]),
      quotaProvider([timedWindow('Daily', 20)], { id: 'openai', name: 'OpenAI' }),
    ]);
    const host = mount(() => <ModelPickerPopover {...pickerProps()} />);

    modelTrigger(host).click();
    const panel = await waitFor(quotaPanel);

    // All timed windows share the one short line; the claude route bills anthropic only.
    expect(panel.textContent).toContain('5h 82% · Weekly 51%');
    expect(panel.textContent).not.toContain('Plan');
    expect(panel.textContent).not.toContain('Daily');
    expect(panel.textContent).not.toContain('OpenAI');
    expect(panel.textContent).not.toContain('Anthropic');

    const bars = progressBars(panel);
    expect(bars).toHaveLength(1);
    expect(bars[0]?.getAttribute('aria-valuenow')).toBe('51');
  });

  test('keeps the panel height steady when quota is present', async () => {
    await loadQuota([quotaProvider([timedWindow('Monthly', 51)])]);
    const host = mount(() => <ModelPickerPopover {...pickerProps()} />);

    modelTrigger(host).click();
    await waitFor(quotaPanel);

    const classes = pickerDialogClasses();
    expect(classes).toContain('h-96');
    expect(classes).not.toContain('h-[28rem]');
  });

  test('keeps the same panel height without quota', async () => {
    await loadQuota([]);
    const host = mount(() => <ModelPickerPopover {...pickerProps()} />);

    modelTrigger(host).click();
    await waitFor(() => document.body.querySelector('[cmdk-root]'));
    await new Promise((resolve) => setTimeout(resolve, 30));

    expect(quotaPanel()).toBeNull();
    const classes = pickerDialogClasses();
    expect(classes).toContain('h-96');
    expect(classes).not.toContain('h-[28rem]');
  });

  test('hides the panel and the dot when showQuota is off', async () => {
    await loadQuota([quotaProvider([timedWindow('Weekly', 5)])]);
    const host = mount(() => <ModelPickerPopover {...pickerProps({ showQuota: false })} />);

    const trigger = await waitFor(() =>
      host.querySelector<HTMLButtonElement>('button[aria-label="Select model"]'),
    );
    expect(triggerDot(host)).toBeNull();
    trigger.click();
    await waitFor(() => document.body.querySelector('[cmdk-root]'));
    await new Promise((resolve) => setTimeout(resolve, 30));
    expect(quotaPanel()).toBeNull();
    expect(document.body.querySelector('button[aria-label="Usage insights"]')).toBeNull();
  });

  test('Usage insights closes the picker and opens Settings on the usage section', async () => {
    await loadQuota([quotaProvider([timedWindow('Monthly', 51)])]);
    const seen: { screen: string; section: string } = { screen: '', section: '' };

    function NavigationProbe() {
      const [state] = useAppContext();
      createEffect(() => {
        seen.screen = state.screen;
        seen.section = state.settingsSection;
      });
      return null;
    }

    const host = mount(() => (
      <AppProvider>
        <NavigationProbe />
        <ModelPickerPopover {...pickerProps()} />
      </AppProvider>
    ));

    modelTrigger(host).click();
    const panel = await waitFor(quotaPanel);
    const insights = panel.querySelector<HTMLButtonElement>('button[aria-label="Usage insights"]');
    expect(insights).not.toBeNull();
    insights?.click();

    await waitFor(() => (seen.section === 'usage' ? true : null));
    expect(seen.screen).toBe('settings');
    // The picker is closed: Kobalte keeps the panel mounted through its close animation,
    // so the closed state shows on the content and the trigger, not by unmounting.
    expect(modelTrigger(host).getAttribute('aria-expanded')).toBe('false');
    expect(document.body.querySelector('[role="dialog"]')?.hasAttribute('data-closed')).toBe(true);
  });
});

function manyModels(count: number): readonly ModelPickerOption[] {
  return Array.from({ length: count }, (_, index) => ({
    value: `model-${index + 1}`,
    label: `Model ${index + 1}`,
    reasoningMode: 'none',
  }));
}

const CODEX_VARIANTS: readonly ModelPickerOption[] = [
  {
    value: 'gpt-5.3-codex-low',
    label: 'Codex 5.3 Low',
    reasoningMode: 'variant',
    family: 'gpt-5.3-codex',
    familyLabel: 'Codex 5.3',
    reasoning: 'low',
  },
  {
    value: 'gpt-5.3-codex',
    label: 'Codex 5.3',
    reasoningMode: 'variant',
    family: 'gpt-5.3-codex',
    familyLabel: 'Codex 5.3',
    reasoning: 'default',
  },
  {
    value: 'gpt-5.3-codex-xhigh',
    label: 'Codex 5.3 Xhigh',
    reasoningMode: 'variant',
    family: 'gpt-5.3-codex',
    familyLabel: 'Codex 5.3',
    reasoning: 'xhigh',
  },
];

const REASONING_PROPS = {
  thinkingLevel: 'auto',
  onThinkingChange: () => undefined,
  thinkingOptions: [{ value: 'auto', label: 'Default' }],
} as const;

function pickerBody(): HTMLElement {
  const body = document.body.querySelector<HTMLElement>('[cmdk-root]');
  if (body === null) {
    throw new Error('The model picker body is missing');
  }
  return body;
}

function rowValues(): string[] {
  return Array.from(document.body.querySelectorAll<HTMLElement>('[cmdk-item]')).map(
    (el) => el.getAttribute('data-value') ?? '',
  );
}

function selectedRowValue(): string | null {
  const el = document.body.querySelector('[cmdk-item][aria-selected="true"]');
  return el?.getAttribute('data-value') ?? null;
}

function countLabel(): string {
  return document.body.querySelector('[data-testid="model-picker-count"]')?.textContent ?? '';
}

function searchInput(): HTMLInputElement {
  const el = document.body.querySelector<HTMLInputElement>('input[aria-label="Search models"]');
  if (el === null) {
    throw new Error('The model search input is missing');
  }
  return el;
}

async function typeQuery(query: string): Promise<void> {
  const el = searchInput();
  el.value = query;
  el.dispatchEvent(new Event('input', { bubbles: true }));
  await new Promise((resolve) => setTimeout(resolve, 20));
}

describe('ModelPickerPopover model list', () => {
  test('lists every enabled model at once with a visible total count', async () => {
    const models = manyModels(24);
    const host = mount(() => (
      <ModelPickerPopover {...pickerProps({ model: 'model-1', modelOptions: models })} />
    ));

    modelTrigger(host).click();
    await waitFor(() => (rowValues().length > 0 ? true : null));

    expect(rowValues()).toHaveLength(24);
    expect(countLabel()).toContain('24 models');
    // No "Show more" wall may hide enabled models.
    const expanders = Array.from(document.body.querySelectorAll('button')).filter((button) =>
      ['Show more', 'Show less'].includes(button.textContent?.trim() ?? ''),
    );
    expect(expanders).toHaveLength(0);
    expect(pickerBody().querySelector('[cmdk-list]')?.className).toContain('overflow-y-auto');
  });

  test('reports filtered over total while searching', async () => {
    const host = mount(() => (
      <ModelPickerPopover {...pickerProps({ model: 'model-1', modelOptions: manyModels(24) })} />
    ));

    modelTrigger(host).click();
    await waitFor(() => (rowValues().length > 0 ? true : null));

    await typeQuery('model-2');
    const shown = rowValues().length;
    expect(shown).toBeGreaterThan(0);
    expect(shown).toBeLessThan(24);
    expect(countLabel()).toContain(`${shown} / 24`);
  });

  test('labels the reasoning column and reveals collapsed members by search', async () => {
    const host = mount(() => (
      <ModelPickerPopover
        {...pickerProps({
          model: 'gpt-5.3-codex',
          modelOptions: CODEX_VARIANTS,
          ...REASONING_PROPS,
        })}
      />
    ));

    modelTrigger(host).click();
    await waitFor(() => (rowValues().length > 0 ? true : null));

    expect(countLabel()).toContain('1 model');
    expect(countLabel()).toContain('Reasoning');

    await typeQuery('xhigh');
    expect(rowValues()).toEqual(['gpt-5.3-codex']);

    await typeQuery('gpt-5.3-codex-low');
    expect(rowValues()).toEqual(['gpt-5.3-codex']);

    await typeQuery('nothing-matches-this');
    expect(pickerBody().textContent).toContain('No models matching');
  });
});

function ProviderHarness(): JSX.Element {
  const [provider, setProvider] = createSignal('claude');
  const [model, setModel] = createSignal('claude-a');
  const options = (): readonly ModelPickerOption[] =>
    provider() === 'claude'
      ? [{ value: 'claude-a', label: 'Claude A', reasoningMode: 'none' }]
      : [
          { value: 'cursor-a', label: 'Cursor A', reasoningMode: 'none' },
          { value: 'cursor-b', label: 'Cursor B', reasoningMode: 'none' },
        ];
  return (
    <ModelPickerPopover
      provider={provider()}
      onProviderChange={(value) => setProvider(value)}
      providerOptions={[
        { value: 'claude', label: 'Claude Code' },
        { value: 'cursor', label: 'Cursor' },
      ]}
      providerLocked={false}
      model={model()}
      onModelChange={(value) => setModel(value)}
      modelOptions={options()}
      bare
    />
  );
}

describe('ModelPickerPopover provider switching', () => {
  test('keeps a valid cmdk highlight after switching providers', async () => {
    const host = mount(() => <ProviderHarness />);

    modelTrigger(host).click();
    await waitFor(() => (rowValues().length > 0 ? true : null));
    expect(rowValues()).toEqual(['claude-a']);
    expect(selectedRowValue()).toBe('claude-a');

    const cursorTab = Array.from(document.body.querySelectorAll<HTMLElement>('[role="tab"]')).find(
      (tab) => tab.textContent?.includes('Cursor'),
    );
    expect(cursorTab).toBeDefined();
    cursorTab?.click();
    await waitFor(() => (rowValues().length === 2 ? true : null));

    // The stale "claude-a" key must not survive: the highlight lands on the first new row.
    expect(selectedRowValue()).toBe('cursor-a');

    searchInput().dispatchEvent(
      new KeyboardEvent('keydown', { key: 'ArrowDown', bubbles: true, cancelable: true }),
    );
    await new Promise((resolve) => setTimeout(resolve, 20));
    expect(selectedRowValue()).toBe('cursor-b');
  });
});

describe('ModelThinkingPicker empty catalog', () => {
  test('stays openable with zero models and explains the empty state', async () => {
    const host = mount(() => (
      <ModelThinkingPicker
        provider="claude"
        onProviderChange={() => undefined}
        providerOptions={[{ value: 'claude', label: 'Claude Code' }]}
        providerLocked
        model="claude-x"
        onModelChange={() => undefined}
        modelOptions={[]}
        modelsLoading={false}
        thinkingLevel="auto"
        onThinkingChange={() => undefined}
        thinkingOptions={[{ value: 'auto', label: 'Default' }]}
        noModels
      />
    ));

    const trigger = await waitFor(() =>
      host.querySelector<HTMLButtonElement>('button[aria-label="Select model"]'),
    );
    expect(trigger.disabled).toBe(false);

    trigger.click();
    await waitFor(() => (document.body.textContent?.includes('No enabled models') ? true : null));
    expect(document.body.textContent).toContain('No enabled models for claude');
  });

  test('is disabled only for a disabled composer', async () => {
    const host = mount(() => (
      <ModelThinkingPicker
        provider="claude"
        onProviderChange={() => undefined}
        providerOptions={[{ value: 'claude', label: 'Claude Code' }]}
        providerLocked
        model="claude-x"
        onModelChange={() => undefined}
        modelOptions={[]}
        thinkingLevel="auto"
        onThinkingChange={() => undefined}
        thinkingOptions={[{ value: 'auto', label: 'Default' }]}
        disabled
        noModels
      />
    ));

    const trigger = await waitFor(() =>
      host.querySelector<HTMLButtonElement>('button[aria-label="Select model"]'),
    );
    expect(trigger.disabled).toBe(true);
  });
});
