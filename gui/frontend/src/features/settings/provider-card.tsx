/* oxlint-disable eslint/max-lines -- ProviderCard owns provider settings, CLI, model and compaction controls in one cohesive card. */
import { Show, createEffect, createMemo, createSignal, splitProps, type JSX } from 'solid-js';
import { TruncateTooltip } from '../../components/ui/action-tooltip';
import { Badge } from '../../components/ui/badge';
import { Button } from '../../components/ui/button';
import { ComboboxField } from '../../components/ui/combobox';
import { FormField } from '../../components/ui/form-field';
import { Input } from '../../components/ui/input';
import { RowButton } from '../../components/ui/row-button';
import { SelectField } from '../../components/ui/select';
import { Switch } from '../../components/ui/switch';
import { Textarea } from '../../components/ui/textarea';
import { cn } from '../../lib/utils';
import {
  ACP_THINKING_OPTIONS,
  type CanvasACPDiscovery,
  type CanvasACPProviderConfig,
  type CanvasConfigPublic,
  type CanvasModel,
  type CanvasProviderAuthStatus,
  type CanvasProviderVersion,
  type ProviderIdleCompactionOverride,
  type ThinkingLevel,
} from '../../types/canvas';
import {
  argsToText,
  defaultBinaryPlaceholder,
  emptyProviderConfig,
  envToText,
  isAuthDiscoveryError,
  normalizeThinkingLevel,
  providerConfigOf,
  providerStatusBadge,
  resolveDefaultModelHint,
  resolveThinkingValue,
  resolveTitleHint,
  resolveTitleValue,
  type ProviderId,
} from './provider-config-helpers';
import {
  ProviderModelsCard,
  catalogIds,
  enabledCount,
  isModelEnabled,
} from './provider-models-card';
import { ProviderVersionCard, versionStatusBadge } from './provider-version-card';
import { ProviderAuthCard } from './provider-auth-card';
import { ProviderQuotaGuardRow } from './provider-quota-guard-row';
import type { ProviderActionOutput } from './provider-versions-store';
import { HighlightText, searchRowClass, useSettingsSearch } from './settings-highlight';
import { matchesSearchQuery } from './settings-search';
import { SettingCard, SettingRow } from './settings-ui';

export {
  argsToText,
  catalogIds,
  emptyProviderConfig,
  enabledCount,
  envToText,
  isModelEnabled,
  normalizeThinkingLevel,
  providerConfigOf,
  type ProviderId,
};

const IDLE_COMPACTION_OVERRIDE_OPTIONS: readonly {
  readonly value: ProviderIdleCompactionOverride;
  readonly label: string;
}[] = [
  { value: 'default', label: 'Use global default' },
  { value: 'on_return', label: 'When you return' },
  { value: 'before_cache_expires', label: 'Before prompt cache expires' },
  { value: 'off', label: 'Off' },
];

export function ProviderCard(props: {
  readonly provider: ProviderId;
  readonly title: string;
  readonly config: CanvasConfigPublic | null;
  readonly discovery: CanvasACPDiscovery | null;
  readonly versionInfo?: CanvasProviderVersion | null;
  readonly versionChecking?: boolean;
  readonly versionActionBusy?: boolean;
  readonly versionActionOutput?: ProviderActionOutput | null;
  readonly onCheckVersion?: () => void;
  readonly onInstallOrUpdate?: (provider: ProviderId) => void;
  readonly onDismissVersionOutput?: () => void;
  readonly authInfo?: CanvasProviderAuthStatus | null;
  readonly authChecking?: boolean;
  readonly authActionBusy?: boolean;
  readonly authActionOutput?: ProviderActionOutput | null;
  readonly onCheckAuth?: () => void;
  readonly onStartLogin?: (mode: 'login' | 'logout') => void;
  readonly onLogout?: (target: string) => void;
  readonly onDismissAuthOutput?: () => void;
  readonly saving: boolean;
  readonly onSaveProvider: (provider: ProviderId, next: CanvasACPProviderConfig) => void;
  readonly onToggleModel: (provider: ProviderId, modelId: string) => void;
  readonly onEnableAll: (provider: ProviderId) => void;
  readonly onDisableAll: (provider: ProviderId) => void;
  readonly onSaveCli: (
    provider: ProviderId,
    binary: string,
    argsText: string,
    envText: string,
  ) => void;
}): JSX.Element {
  const [local] = splitProps(props, [
    'provider',
    'title',
    'config',
    'discovery',
    'versionInfo',
    'versionChecking',
    'versionActionBusy',
    'versionActionOutput',
    'onCheckVersion',
    'onInstallOrUpdate',
    'onDismissVersionOutput',
    'authInfo',
    'authChecking',
    'authActionBusy',
    'authActionOutput',
    'onCheckAuth',
    'onStartLogin',
    'onLogout',
    'onDismissAuthOutput',
    'saving',
    'onSaveProvider',
    'onToggleModel',
    'onEnableAll',
    'onDisableAll',
    'onSaveCli',
  ]);
  const search = useSettingsSearch();
  const hasQuery = (): boolean => search.query().trim() !== '';
  const cfg = (): CanvasACPProviderConfig => {
    const raw = local.config?.acp?.providers?.[local.provider];
    const base = providerConfigOf(local.config, local.provider);
    return raw === undefined ? base : { ...raw, ...base };
  };
  const available = (): readonly CanvasModel[] => local.discovery?.available_models ?? [];
  const totalModels = (): number => local.discovery?.total_models_count ?? available().length;
  const enabledN = (): number => enabledCount(cfg(), available());
  const [cliOpen, setCliOpen] = createSignal(false);
  const [binary, setBinary] = createSignal(cfg().binary_path);
  const [argsText, setArgsText] = createSignal(argsToText(cfg().extra_args ?? []));
  const [envText, setEnvText] = createSignal(envToText(cfg().env ?? undefined));
  const [autoCompactDraft, setAutoCompactDraft] = createSignal(
    String(cfg().auto_compact_window ?? 0),
  );

  const cliSectionMatches = createMemo(() => {
    const q = search.query().trim();
    if (q === '') return false;
    return matchesSearchQuery(
      q,
      'CLI & Environment',
      'Binary path',
      'Extra CLI args',
      'Environment variables (KEY=VALUE)',
      cfg().binary_path,
    );
  });

  createEffect(() => {
    if (cliSectionMatches()) {
      setCliOpen(true);
    }
  });

  createEffect(() => {
    const parsed = cfg();
    setBinary(parsed.binary_path);
    setArgsText(argsToText(parsed.extra_args ?? []));
    setEnvText(envToText(parsed.env ?? undefined));
    setAutoCompactDraft(String(parsed.auto_compact_window ?? 0));
  });

  const isDefault = (): boolean =>
    (local.config?.acp?.default_provider ?? '') === local.provider ||
    (local.discovery?.is_default ?? false);
  const discoveryError = (): string => local.discovery?.error ?? '';
  const statusBadge = () => providerStatusBadge(local.discovery);
  const verBadge = () =>
    versionStatusBadge(local.versionInfo ?? null, local.versionChecking === true);

  const modelOptions = createMemo(() => {
    const list = catalogIds(available(), cfg()).filter((m) => isModelEnabled(cfg(), m.id));
    const opts = list.map((m) => ({ value: m.id, label: m.label }));
    const current = cfg().default_model;
    if (current !== '' && !opts.some((o) => o.value === current)) {
      opts.push({ value: current, label: current });
    }
    return opts;
  });

  const defaultModelHint = (): string | null =>
    resolveDefaultModelHint(
      available().length,
      enabledN(),
      cfg().default_model,
      cfg().default_model === '' || isModelEnabled(cfg(), cfg().default_model),
    );

  const thinkingValue = (): ThinkingLevel =>
    resolveThinkingValue(cfg().thinking_enabled, cfg().thinking_level);

  const titleValue = (): string => resolveTitleValue(cfg().title_enabled, cfg().title_model);

  const titleOptions = createMemo(() => {
    const base = [
      { value: 'off', label: 'Off' },
      { value: 'auto', label: 'Current session model (default)' },
    ];
    for (const opt of modelOptions()) {
      base.push({ value: opt.value, label: opt.label });
    }
    const current = titleValue();
    if (current !== 'off' && current !== 'auto' && !base.some((o) => o.value === current)) {
      base.push({ value: current, label: current });
    }
    return base;
  });

  const titleHint = (): string =>
    resolveTitleHint(cfg().title_enabled, cfg().title_model, cfg().default_model);

  const idleCompactionOverride = (): ProviderIdleCompactionOverride => {
    const raw = cfg().idle_compaction;
    const clean = typeof raw === 'string' ? raw.trim().toLowerCase() : '';
    if (clean === 'off' || clean === 'on_return' || clean === 'before_cache_expires') {
      return clean;
    }
    return 'default';
  };

  const saveAutoCompactWindow = (): void => {
    const trimmed = autoCompactDraft().trim();
    if (trimmed !== '' && !/^\d+$/u.test(trimmed)) {
      setAutoCompactDraft(String(cfg().auto_compact_window ?? 0));
      return;
    }
    const parsed = trimmed === '' ? 0 : Number.parseInt(trimmed, 10);
    if (!Number.isFinite(parsed) || parsed < 0) {
      setAutoCompactDraft(String(cfg().auto_compact_window ?? 0));
      return;
    }
    local.onSaveProvider(local.provider, { ...cfg(), auto_compact_window: parsed });
  };

  return (
    <div class="flex flex-col gap-4">
      <div class="flex flex-wrap items-center gap-2">
        <h3 class="text-title text-fg">
          <HighlightText text={local.title} />
        </h3>
        <Badge variant={statusBadge().variant}>{statusBadge().label}</Badge>
        <Show when={local.versionInfo !== undefined && local.versionInfo !== null}>
          <Badge variant={verBadge().variant}>{verBadge().label}</Badge>
        </Show>
        <Show when={isDefault()}>
          <Badge variant="info">Default</Badge>
        </Show>
        <Show when={discoveryError() !== ''}>
          <div class="flex w-full flex-wrap items-center gap-2">
            <TruncateTooltip
              title={discoveryError()}
              triggerClass="block min-w-0 flex-1 text-meta break-words text-danger"
            >
              {discoveryError()}
            </TruncateTooltip>
            <Show
              when={
                isAuthDiscoveryError(discoveryError()) &&
                local.onStartLogin !== undefined &&
                local.discovery?.installed === true
              }
            >
              <Button
                type="button"
                size="sm"
                variant="secondary"
                onClick={() => local.onStartLogin?.('login')}
                data-testid="provider-discovery-login-btn"
              >
                <span class="i-mdi-login size-4" aria-hidden="true" />
                <span>Sign in</span>
              </Button>
            </Show>
          </div>
        </Show>
      </div>
      <ProviderVersionCard
        provider={local.provider}
        title={local.title}
        versionInfo={local.versionInfo ?? null}
        checking={local.versionChecking === true}
        busy={local.versionActionBusy === true}
        actionOutput={local.versionActionOutput ?? null}
        onCheck={() => local.onCheckVersion?.()}
        onInstallOrUpdate={(p) => local.onInstallOrUpdate?.(p)}
        onDismissOutput={() => local.onDismissVersionOutput?.()}
      />
      <ProviderAuthCard
        provider={local.provider}
        title={local.title}
        authInfo={local.authInfo ?? null}
        checking={local.authChecking === true}
        busy={local.authActionBusy === true}
        actionOutput={local.authActionOutput ?? null}
        onCheck={() => local.onCheckAuth?.()}
        onStartLogin={(mode) => local.onStartLogin?.(mode)}
        onLogout={(target) => local.onLogout?.(target)}
        onDismissOutput={() => local.onDismissAuthOutput?.()}
      />
      <SettingCard>
        <SettingRow label="Provider enabled" hint="Turn this ACP backend on or off">
          <Switch
            checked={cfg().enabled}
            disabled={local.saving}
            aria-label={`${local.title} provider enabled`}
            onChange={(next) => {
              local.onSaveProvider(local.provider, { ...cfg(), enabled: next });
            }}
          />
        </SettingRow>
        <SettingRow
          label="Default model"
          hint={defaultModelHint() ?? 'Model used when none is picked'}
        >
          <ComboboxField
            value={cfg().default_model}
            onChange={(value) => {
              local.onSaveProvider(local.provider, { ...cfg(), default_model: value });
            }}
            options={modelOptions()}
            disabled={local.saving}
            aria-label={`${local.title} default model`}
            placeholder="Select model…"
            class="w-64"
          />
        </SettingRow>
        <SettingRow label="Auto-titles" hint={titleHint()}>
          <SelectField
            value={titleValue()}
            onChange={(value) => {
              if (value === 'off') {
                local.onSaveProvider(local.provider, { ...cfg(), title_enabled: false });
                return;
              }
              if (value === 'auto') {
                local.onSaveProvider(local.provider, {
                  ...cfg(),
                  title_enabled: true,
                  title_model: '',
                });
                return;
              }
              local.onSaveProvider(local.provider, {
                ...cfg(),
                title_enabled: true,
                title_model: value,
              });
            }}
            options={titleOptions()}
            disabled={local.saving}
            aria-label={`${local.title} auto title model`}
            data-testid="auto-title-select"
            class="w-64"
          />
        </SettingRow>
        <SettingRow
          label="Thinking level"
          hint="Reasoning depth for new sessions"
          searchKeywords={ACP_THINKING_OPTIONS.map((o) => o.label).join(' ')}
        >
          <SelectField
            value={thinkingValue()}
            onChange={(value) => {
              const level = normalizeThinkingLevel(value);
              local.onSaveProvider(local.provider, {
                ...cfg(),
                thinking_level: level,
                thinking_enabled: level !== 'off',
              });
            }}
            options={ACP_THINKING_OPTIONS}
            disabled={local.saving}
            aria-label={`${local.title} default thinking level`}
            class="w-64"
          />
        </SettingRow>
        <Show when={local.provider === 'claude'}>
          <SettingRow
            label="Idle compaction"
            hint="Override the global idle compaction policy for this provider"
            searchKeywords={IDLE_COMPACTION_OVERRIDE_OPTIONS.map((option) => option.label).join(
              ' ',
            )}
          >
            <SelectField
              value={idleCompactionOverride()}
              onChange={(value) => {
                const next: ProviderIdleCompactionOverride =
                  value === 'off' || value === 'on_return' || value === 'before_cache_expires'
                    ? value
                    : 'default';
                local.onSaveProvider(local.provider, { ...cfg(), idle_compaction: next });
              }}
              options={IDLE_COMPACTION_OVERRIDE_OPTIONS}
              disabled={local.saving}
              aria-label={`${local.title} idle compaction`}
              data-testid="provider-idle-compaction-select"
              class="w-64"
            />
          </SettingRow>
          <SettingRow
            label="Auto-compact window"
            hint="Context-window budget in tokens for auto compaction (0 = provider default)"
            searchKeywords="auto compact window tokens CLAUDE_CODE_AUTO_COMPACT_WINDOW"
          >
            <span class="flex items-center gap-2">
              <Input
                value={autoCompactDraft()}
                onInput={(event) => {
                  setAutoCompactDraft(event.currentTarget.value);
                }}
                onKeyDown={(event) => {
                  if (event.key === 'Enter') {
                    event.preventDefault();
                    saveAutoCompactWindow();
                  }
                }}
                inputMode="numeric"
                spellcheck={false}
                aria-label={`${local.title} auto-compact window`}
                data-testid="auto-compact-window-input"
                class="h-9 w-28 text-right tabular-nums"
              />
              <Button
                type="button"
                variant="secondary"
                size="sm"
                disabled={local.saving}
                onClick={saveAutoCompactWindow}
                data-testid="auto-compact-window-save"
              >
                Save
              </Button>
            </span>
          </SettingRow>
        </Show>
        <ProviderQuotaGuardRow
          title={local.title}
          cfg={cfg()}
          saving={local.saving}
          onChange={(percent) => {
            local.onSaveProvider(local.provider, { ...cfg(), quota_guard_min_percent: percent });
          }}
        />
      </SettingCard>
      <SettingCard>
        <RowButton
          aria-expanded={cliOpen()}
          aria-label="Toggle CLI settings"
          data-search-match={cliSectionMatches() ? 'true' : undefined}
          onClick={() => {
            setCliOpen(!cliOpen());
          }}
          class={cn(
            'justify-between gap-2 rounded-card px-4 py-3 hover:bg-transparent',
            searchRowClass(search.query(), cliSectionMatches()),
          )}
        >
          <span class="flex items-center gap-2 text-body-strong text-fg">
            <span class="i-mdi-console size-4 text-muted" aria-hidden="true" />
            <HighlightText text="CLI & Environment" />
          </span>
          <span
            class={cn(
              'i-mdi-chevron-down size-4 text-muted transition-transform',
              cliOpen() && 'rotate-180',
            )}
            aria-hidden="true"
          />
        </RowButton>
        <Show when={cliOpen()}>
          <div class="flex flex-col gap-3 border-t border-line px-4 py-3">
            <Show when={local.provider === 'acp'}>
              <p class="text-meta text-muted">
                Configure any JSON-RPC 2.0 ACP agent here — e.g. binary{' '}
                <span class="text-code">opencode</span> with extra args{' '}
                <span class="text-code">acp</span>, <span class="text-code">gemini</span> with{' '}
                <span class="text-code">--experimental-acp</span>, or{' '}
                <span class="text-code">claude-code-acp</span>. Permission prompts work in Ask mode.
              </p>
            </Show>
            <div
              data-search-match={
                hasQuery() && matchesSearchQuery(search.query(), 'Binary path', binary())
                  ? 'true'
                  : undefined
              }
            >
              <FormField label="Binary path">
                {(field) => (
                  <Input
                    id={field.id}
                    aria-describedby={field.describedBy}
                    value={binary()}
                    onInput={(event) => {
                      setBinary(event.currentTarget.value);
                    }}
                    placeholder={defaultBinaryPlaceholder(local.provider)}
                    spellcheck={false}
                    class="text-code"
                    aria-label={`${local.title} binary path`}
                  />
                )}
              </FormField>
            </div>
            <div
              data-search-match={
                hasQuery() && matchesSearchQuery(search.query(), 'Extra CLI args')
                  ? 'true'
                  : undefined
              }
            >
              <FormField label="Extra CLI args">
                {(field) => (
                  <Textarea
                    id={field.id}
                    aria-describedby={field.describedBy}
                    value={argsText()}
                    onInput={(event) => {
                      setArgsText(event.currentTarget.value);
                    }}
                    placeholder="--model gpt-5"
                    spellcheck={false}
                    class="text-code"
                    aria-label={`${local.title} extra args`}
                  />
                )}
              </FormField>
            </div>
            <div
              data-search-match={
                hasQuery() &&
                matchesSearchQuery(search.query(), 'Environment variables (KEY=VALUE)')
                  ? 'true'
                  : undefined
              }
            >
              <FormField label="Environment variables (KEY=VALUE)">
                {(field) => (
                  <Textarea
                    id={field.id}
                    aria-describedby={field.describedBy}
                    value={envText()}
                    onInput={(event) => {
                      setEnvText(event.currentTarget.value);
                    }}
                    placeholder="FOO=bar"
                    spellcheck={false}
                    class="text-code"
                    aria-label={`${local.title} environment variables`}
                  />
                )}
              </FormField>
            </div>
            <div class="flex items-center gap-2">
              <Button
                type="button"
                variant="secondary"
                size="sm"
                disabled={local.saving}
                onClick={() => {
                  local.onSaveCli(local.provider, binary(), argsText(), envText());
                }}
              >
                Save CLI settings
              </Button>
              <Button
                type="button"
                variant="ghost"
                size="sm"
                disabled={local.saving}
                onClick={() => {
                  setBinary(cfg().binary_path);
                  setArgsText(argsToText(cfg().extra_args ?? []));
                  setEnvText(envToText(cfg().env ?? undefined));
                }}
              >
                Reset edits
              </Button>
            </div>
          </div>
        </Show>
      </SettingCard>
      <ProviderModelsCard
        provider={local.provider}
        title={local.title}
        cfg={cfg()}
        available={available()}
        totalModels={totalModels()}
        enabledN={enabledN()}
        saving={local.saving}
        onToggleModel={local.onToggleModel}
        onEnableAll={local.onEnableAll}
        onDisableAll={local.onDisableAll}
      />
    </div>
  );
}
