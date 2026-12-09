import {
  Show,
  Suspense,
  createEffect,
  createMemo,
  createSignal,
  lazy,
  onMount,
  type JSX,
} from 'solid-js';
import { toast } from 'solid-sonner';
import { Badge } from '../../components/ui/badge';
import { Button } from '../../components/ui/button';
import { Input } from '../../components/ui/input';
import { SelectField } from '../../components/ui/select';
import { createConfirmGatePreset } from '../../lib/decision-machine';
import { useProviderUsageStore } from '../../stores/provider-usage-store';
import {
  CANVAS_ACCESS_MODES,
  CANVAS_CHAT_AGENTS,
  acpProviderLabel,
  normalizeCanvasACPProvider,
  normalizeCanvasAccessMode,
  normalizeCanvasChatAgent,
  type CanvasACPProviderConfig,
} from '../../types/canvas';
import { ProviderCard, isModelEnabled, providerConfigOf, type ProviderId } from './provider-card';
import { useProviderAuthStore } from './provider-auth-store';
import { useProviderVersionsStore } from './provider-versions-store';
import { ProvidersSegmentedTabs, parseArgsText, parseEnvText } from './providers-pane-tabs';
import { PROVIDERS, discoveryFor, useSettingsConfigStore } from './settings-config-store';
import { useSettingsSearch } from './settings-highlight';
import { matchesSearchQuery } from './settings-search';
import { GroupLabel, PaneTitle, SettingCard, SettingRow, sectionById } from './settings-ui';
import { Spinner } from '../../components/ui/spinner';

// The auth dialog pulls `ghostty-web`; only fetch it once a login or logout is actually requested.
const LazyProviderAuthDialog = lazy(() =>
  import('./provider-auth-dialog').then((m) => ({ default: m.ProviderAuthDialog })),
);

export function ProvidersPane(): JSX.Element {
  const store = useSettingsConfigStore();
  const usageStore = useProviderUsageStore();
  const versionStore = useProviderVersionsStore();
  const authStore = useProviderAuthStore();
  const search = useSettingsSearch();
  const [timeoutDraft, setTimeoutDraft] = createSignal(
    String(store.config().acp?.timeout_seconds ?? 600),
  );
  const [activeProvider, setActiveProvider] = createSignal<ProviderId>(
    normalizeCanvasACPProvider(store.config().acp?.default_provider),
  );
  const [authDialog, setAuthDialog] = createSignal<{
    readonly provider: ProviderId;
    readonly mode: 'login' | 'logout';
  } | null>(null);

  const matchingProviders = createMemo(() => {
    const q = search.query().trim();
    const out = new Set<ProviderId>();
    if (q === '') {
      return out;
    }
    for (const p of PROVIDERS) {
      const disc = discoveryFor(store.discovery(), p.id);
      const cfg = providerConfigOf(store.config(), p.id);
      const auth = authStore.authFor(p.id);
      const modelTerms = [
        ...(disc?.available_models ?? []).flatMap((m) => [m.id, m.label]),
        ...(cfg.enabled_models ?? []),
        ...(cfg.disabled_models ?? []),
        cfg.default_model ?? '',
      ].join(' ');
      if (
        matchesSearchQuery(
          q,
          p.title,
          p.id,
          'Version & Installation Installed version Latest release Update CLI Install CLI Check version',
          'Account & Authentication Signed-in account Start login Log out Add account Re-authenticate',
          auth?.account_label ?? '',
          (auth?.auth_providers ?? []).join(' '),
          auth?.plan_tier ?? '',
          'Provider enabled Default model Auto-titles Thinking level',
          'CLI & Environment Binary path Extra CLI args Environment variables KEY=VALUE',
          'Filter models Enabled only Enable all Disable all',
          modelTerms,
          cfg.binary_path,
        )
      ) {
        out.add(p.id);
      }
    }
    return out;
  });

  createEffect(() => {
    const matches = matchingProviders();
    if (matches.size > 0 && !matches.has(activeProvider())) {
      const first = PROVIDERS.find((p) => matches.has(p.id));
      if (first !== undefined) {
        setActiveProvider(first.id);
      }
    }
  });

  createEffect(() => {
    setTimeoutDraft(String(store.config().acp?.timeout_seconds ?? 600));
  });

  const refreshAll = (): void => {
    void store.refreshConfig();
    void store.refreshDiscovery();
    void versionStore.checkVersions(true);
    void authStore.checkAuth(true);
    void usageStore.refresh(true, true);
  };

  onMount(() => {
    store.ensureLoaded();
    void versionStore.checkVersions(false);
    void authStore.checkAuth(false);
  });

  const resetGate = createConfirmGatePreset<'reset'>({
    id: 'settings-providers:reset',
    timeoutMs: 4000,
    onConfirm: () => void store.resetDefaults(),
  });

  const requestReset = (): void => {
    if (!resetGate.isArmed('reset')) {
      resetGate.trigger('reset');
      toast.warning('Click Reset defaults again to confirm', { duration: 4000 });
      return;
    }
    resetGate.trigger('reset');
  };

  const saveTimeout = (): void => {
    const parsed = Number.parseInt(timeoutDraft().trim(), 10);
    if (!Number.isFinite(parsed) || parsed < 0) {
      store.setSaveError(
        'Timeout must be 0 or a positive number of seconds (0 = per-agent defaults).',
      );
      return;
    }
    void store
      .persistAcp((acp) => ({ ...acp, timeout_seconds: parsed }))
      .then((ok) => {
        if (ok) {
          toast.success('Timeout saved');
        } else {
          toast.error(store.saveError() ?? 'Failed to save timeout');
        }
      });
  };

  const defaultProvider = (): string => store.config().acp?.default_provider ?? 'opencode';
  const defaultAgent = (): string => normalizeCanvasChatAgent(store.config().acp?.default_agent);
  const defaultAccessMode = (): string =>
    normalizeCanvasAccessMode(store.config().acp?.default_access_mode);
  const defaultProviderEnabled = (): boolean =>
    providerConfigOf(store.config(), normalizeCanvasACPProvider(defaultProvider())).enabled;
  const activeEntry = (): { readonly id: ProviderId; readonly title: string } => ({
    id: activeProvider(),
    title: acpProviderLabel(activeProvider()),
  });

  const outdatedCount = (): number => versionStore.outdatedProviders().length;

  return (
    <section data-testid="settings-providers">
      <PaneTitle
        section={sectionById('provider')}
        actions={
          <>
            <Show when={store.discovering() || versionStore.checking()}>
              <Badge variant="neutral">
                <Spinner size="xs" class="mr-1" />
                {versionStore.checking() ? 'Checking versions…' : 'Checking CLI…'}
              </Badge>
            </Show>
            <Show when={outdatedCount() > 0}>
              <Button
                type="button"
                variant="primary"
                size="sm"
                disabled={versionStore.updatingAll() || versionStore.checking()}
                onClick={() => {
                  void versionStore.updateAll();
                }}
                data-testid="providers-update-all-btn"
              >
                <Show
                  when={versionStore.updatingAll()}
                  fallback={<span class="size-4 i-mdi-update" aria-hidden="true" />}
                >
                  <Spinner size="md" />
                </Show>
                {versionStore.updatingAll() ? 'Updating all…' : `Update all (${outdatedCount()})`}
              </Button>
            </Show>
            <Button
              type="button"
              variant="secondary"
              size="sm"
              disabled={store.saving() || versionStore.checking()}
              onClick={refreshAll}
            >
              <Show
                when={store.discovering() || store.saving() || versionStore.checking()}
                fallback={<span class="i-mdi-refresh size-4" aria-hidden="true" />}
              >
                <Spinner size="md" />
              </Show>
              Refresh
            </Button>
            <Button
              type="button"
              variant={resetGate.isArmed('reset') ? 'primary' : 'ghost'}
              size="sm"
              disabled={store.saving()}
              onClick={requestReset}
            >
              <span class="i-mdi-restore size-4" aria-hidden="true" />
              {resetGate.isArmed('reset') ? 'Confirm reset' : 'Reset defaults'}
            </Button>
          </>
        }
      />
      <Show when={store.loadError() !== null}>
        <p
          class="surface-banner mb-4 rounded-floating px-4 py-3 text-body text-danger"
          role="alert"
        >
          {store.loadError()}
        </p>
      </Show>
      <Show when={store.saveError() !== null}>
        <p
          class="surface-banner mb-4 rounded-floating px-4 py-3 text-body text-danger"
          role="alert"
        >
          {store.saveError()}
        </p>
      </Show>
      <Show when={store.saving()}>
        <p class="mb-4 px-1 text-meta text-muted">Saving…</p>
      </Show>

      <div class="flex flex-col gap-6">
        <div>
          <GroupLabel>Global defaults</GroupLabel>
          <SettingCard>
            <SettingRow
              label="Default provider"
              hint="Provider used for new sessions"
              searchKeywords={PROVIDERS.map((p) => p.title).join(' ')}
            >
              <SelectField
                value={defaultProvider()}
                onChange={(value) => {
                  const next = normalizeCanvasACPProvider(value);
                  setActiveProvider(next);
                  void store.persistAcp((acp) => ({ ...acp, default_provider: next }));
                }}
                options={PROVIDERS.map((p) => ({ value: p.id, label: p.title }))}
                disabled={store.saving()}
                aria-label="Default provider"
                class="w-64"
              />
            </SettingRow>
            <Show when={!defaultProviderEnabled()}>
              <p class="border-b border-line px-4 py-2 text-meta text-warning" role="alert">
                The default provider is currently disabled. Enable it below or pick another default.
              </p>
            </Show>
            <SettingRow
              label="Default agent"
              hint="Initial agent selected when starting a new thread"
              searchKeywords={CANVAS_CHAT_AGENTS.map((a) => `${a.label} ${a.desc}`).join(' ')}
            >
              <SelectField
                value={defaultAgent()}
                onChange={(value) => {
                  const next = normalizeCanvasChatAgent(value);
                  void store.persistAcp((acp) => ({ ...acp, default_agent: next }));
                }}
                options={CANVAS_CHAT_AGENTS.map((entry) => ({
                  value: entry.id,
                  label: entry.label,
                }))}
                disabled={store.saving()}
                aria-label="Default agent"
                class="w-64"
              />
            </SettingRow>
            <SettingRow
              label="Default directory access"
              hint="Filesystem and shell permission preset for new chat threads"
              searchKeywords={CANVAS_ACCESS_MODES.map((m) => m.label).join(' ')}
            >
              <SelectField
                value={defaultAccessMode()}
                onChange={(value) => {
                  const next = normalizeCanvasAccessMode(value);
                  void store.persistAcp((acp) => ({ ...acp, default_access_mode: next }));
                }}
                options={CANVAS_ACCESS_MODES.map((entry) => ({
                  value: entry.id,
                  label: entry.label,
                }))}
                disabled={store.saving()}
                aria-label="Default directory access"
                class="w-64"
              />
            </SettingRow>
            <SettingRow
              label="Agent inactivity timeout"
              hint="Idle timeout per agent run in seconds (0 = per-agent defaults)"
            >
              <span class="flex items-center gap-2">
                <Input
                  value={timeoutDraft()}
                  onInput={(event) => {
                    setTimeoutDraft(event.currentTarget.value);
                  }}
                  onKeyDown={(event) => {
                    if (event.key === 'Enter') {
                      event.preventDefault();
                      saveTimeout();
                    }
                  }}
                  inputMode="numeric"
                  spellcheck={false}
                  aria-label="Agent inactivity timeout seconds"
                  class="h-9 w-28 text-right tabular-nums"
                />
                <Button
                  type="button"
                  variant="secondary"
                  size="sm"
                  disabled={store.saving()}
                  onClick={saveTimeout}
                >
                  Save
                </Button>
              </span>
            </SettingRow>
          </SettingCard>
        </div>

        <div data-tab-scope="settings-providers" tabIndex={-1} class="outline-none">
          <GroupLabel>Provider configuration</GroupLabel>
          <div class="mb-4">
            <ProvidersSegmentedTabs
              active={activeProvider()}
              onSelect={setActiveProvider}
              config={store.config()}
              discovery={store.discovery()}
              discovering={store.discovering()}
              versions={versionStore.versions()}
              matchingProviders={matchingProviders()}
            />
          </div>

          <ProviderCard
            provider={activeEntry().id}
            title={activeEntry().title}
            config={store.config()}
            discovery={discoveryFor(store.discovery(), activeEntry().id)}
            versionInfo={versionStore.versionFor(activeEntry().id)}
            versionChecking={versionStore.checking()}
            versionActionBusy={versionStore.busyProvider(activeEntry().id)}
            versionActionOutput={versionStore.lastOutputFor(activeEntry().id)}
            onCheckVersion={() => {
              void versionStore.checkVersions(true);
            }}
            onInstallOrUpdate={(provider) => {
              void versionStore.installOrUpdate(provider);
            }}
            onDismissVersionOutput={() => {
              versionStore.clearOutput(activeEntry().id);
            }}
            authInfo={authStore.authFor(activeEntry().id)}
            authChecking={authStore.checking()}
            authActionBusy={authStore.busyProvider(activeEntry().id)}
            authActionOutput={authStore.lastOutputFor(activeEntry().id)}
            onCheckAuth={() => {
              void authStore.checkAuth(true);
            }}
            onStartLogin={(mode) => {
              setAuthDialog({ provider: activeEntry().id, mode });
            }}
            onLogout={(target) => {
              const info = authStore.authFor(activeEntry().id);
              if (
                target === '' &&
                activeEntry().id === 'opencode' &&
                info?.logout_interactive === true
              ) {
                setAuthDialog({ provider: activeEntry().id, mode: 'logout' });
                return;
              }
              void authStore.logout(activeEntry().id, target);
            }}
            onDismissAuthOutput={() => {
              authStore.clearOutput(activeEntry().id);
            }}
            saving={store.saving()}
            onSaveProvider={(provider, next) => {
              const prevEnabled = providerConfigOf(store.config(), provider).enabled;
              void store
                .persistAcp((acp) => ({
                  ...acp,
                  providers: { ...acp.providers, [provider]: next },
                }))
                .then(() => {
                  if (next.enabled !== prevEnabled) {
                    void usageStore.refresh(true, true);
                  }
                });
            }}
            onSaveCli={(provider, binaryPath, argsT, envT) => {
              const prev = providerConfigOf(store.config(), provider);
              void store
                .persistAcp((acp) => ({
                  ...acp,
                  providers: {
                    ...acp.providers,
                    [provider]: {
                      ...prev,
                      binary_path: binaryPath.trim(),
                      extra_args: parseArgsText(argsT),
                      env: parseEnvText(envT),
                    },
                  },
                }))
                .then((ok) => {
                  if (ok) {
                    void store.refreshDiscovery();
                    void authStore.checkAuth(true);
                    void usageStore.refresh(true, false);
                  }
                });
            }}
            onToggleModel={(provider, modelId) => {
              const prev = providerConfigOf(store.config(), provider);
              const enabled = isModelEnabled(prev, modelId);
              if (prev.model_access === 'allowlist') {
                const set = new Set(prev.enabled_models ?? []);
                if (enabled) set.delete(modelId);
                else set.add(modelId);
                const next: CanvasACPProviderConfig = { ...prev, enabled_models: [...set] };
                void store.persistAcp((acp) => ({
                  ...acp,
                  providers: { ...acp.providers, [provider]: next },
                }));
              } else {
                const set = new Set(prev.disabled_models ?? []);
                if (enabled) set.add(modelId);
                else set.delete(modelId);
                const next: CanvasACPProviderConfig = { ...prev, disabled_models: [...set] };
                void store.persistAcp((acp) => ({
                  ...acp,
                  providers: { ...acp.providers, [provider]: next },
                }));
              }
            }}
            onEnableAll={(provider) => {
              const prev = providerConfigOf(store.config(), provider);
              const next: CanvasACPProviderConfig = {
                ...prev,
                model_access: 'all',
                disabled_models: [],
                enabled_models: [],
              };
              void store.persistAcp((acp) => ({
                ...acp,
                providers: { ...acp.providers, [provider]: next },
              }));
            }}
            onDisableAll={(provider) => {
              const prev = providerConfigOf(store.config(), provider);
              const next: CanvasACPProviderConfig = {
                ...prev,
                model_access: 'allowlist',
                enabled_models: [],
                disabled_models: [],
              };
              void store.persistAcp((acp) => ({
                ...acp,
                providers: { ...acp.providers, [provider]: next },
              }));
            }}
          />
        </div>
      </div>
      <Show when={authDialog() !== null}>
        <Suspense fallback={null}>
          <LazyProviderAuthDialog
            open={authDialog() !== null}
            provider={authDialog()?.provider ?? 'opencode'}
            title={acpProviderLabel(authDialog()?.provider ?? 'opencode')}
            mode={authDialog()?.mode ?? 'login'}
            onClose={() => setAuthDialog(null)}
            onCompleted={() => {
              void authStore.refreshAfterSession();
            }}
          />
        </Suspense>
      </Show>
    </section>
  );
}
