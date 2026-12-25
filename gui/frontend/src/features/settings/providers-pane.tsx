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
import { Capability } from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';
import { Badge } from '../../components/ui/badge';
import { Button } from '../../components/ui/button';
import { useOptionalAppContext } from '../../context/app-context';
import { api } from '../../lib/api';
import { isLocalEnv } from '../../lib/api/env-runtime';
import { createConfirmGatePreset } from '../../lib/decision-machine';
import { useProviderUsageStore } from '../../stores/provider-usage-store';
import {
  acpProviderLabel,
  normalizeCanvasACPProvider,
  type CanvasACPProviderConfig,
} from '../../types/canvas';
import { useRemotePermissions } from '../environments/use-remote-permissions';
import { ProviderCard, isModelEnabled, providerConfigOf, type ProviderId } from './provider-card';
import { ProviderFailoverCard } from './provider-failover-card';
import { ProvidersGlobalDefaults } from './providers-global-defaults';
import { useProviderAuthStore } from './provider-auth-store';
import { useProviderVersionsStore } from './provider-versions-store';
import { ProvidersSegmentedTabs, parseArgsText, parseEnvText } from './providers-pane-tabs';
import { buildProviderList, discoveryFor, useSettingsConfigStore } from './settings-config-store';
import { useSettingsSearch } from './settings-highlight';
import { matchesSearchQuery } from './settings-search';
import { GroupLabel, PaneTitle, sectionById } from './settings-ui';
import { Spinner } from '../../components/ui/spinner';
import { T3EngineCard } from './t3-engine-card';
import { IdeasSettingsCard } from './ideas-settings-card';
import { useT3EngineStatus } from './use-t3-engine-status';

// The auth dialog pulls `ghostty-web`; only fetch it once a login or logout is actually requested.
const LazyProviderAuthDialog = lazy(() =>
  import('./provider-auth-dialog').then((m) => ({ default: m.ProviderAuthDialog })),
);

export function ProvidersPane(): JSX.Element {
  const appCtx = useOptionalAppContext();
  const store = useSettingsConfigStore();
  const usageStore = useProviderUsageStore();
  const versionStore = useProviderVersionsStore();
  const authStore = useProviderAuthStore();
  const search = useSettingsSearch();
  const perms = useRemotePermissions();
  const currentRepo = (): string => appCtx?.[0].currentRepo ?? '';
  const t3Engine = useT3EngineStatus(currentRepo);
  const providers = createMemo(() => buildProviderList(store.discovery()));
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
    for (const p of providers()) {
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
      const first = providers().find((p) => matches.has(p.id));
      if (first !== undefined) {
        setActiveProvider(first.id);
      }
    }
  });

  createEffect(() => {
    const tab = search.selected()?.providerTab;
    if (tab) setActiveProvider(tab);
  });
  const refreshAll = (): void => {
    void store.refreshConfig();
    void api.canvasRefreshT3Providers().then(() => {
      void store.refreshDiscovery();
    });
    void t3Engine.refresh();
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

  const activeEntry = (): { readonly id: ProviderId; readonly title: string } => {
    const match = providers().find((p) => p.id === activeProvider());
    return match ?? { id: activeProvider(), title: acpProviderLabel(activeProvider()) };
  };

  const outdatedCount = (): number => versionStore.outdatedProviders().length;
  const readyProviderCount = createMemo<number | undefined>(() => {
    const disc = store.discovery();
    if (disc === null) {
      return undefined;
    }
    return disc.filter((entry) => entry.enabled && entry.installed && !entry.fallback).length;
  });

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
      <div class="mb-6">
        <T3EngineCard
          status={t3Engine.status()}
          loading={t3Engine.loading()}
          busyAction={t3Engine.busyAction()}
          canManage={perms.can(Capability.CapMachineSetup)}
          repoPath={currentRepo()}
          providerReadyCount={readyProviderCount()}
          onRestart={() => {
            void t3Engine.restart();
          }}
          onInstallOrUpdate={() => {
            void t3Engine.installOrUpdate();
          }}
          onRefresh={() => {
            void t3Engine.refresh();
          }}
          onUpdateConfig={(baseDir, binaryPath) => {
            void t3Engine.updateConfig(baseDir, binaryPath);
          }}
          onWireMCP={() => {
            void t3Engine.wireMCP();
          }}
          onOpenMcpSettings={() => appCtx?.[1].openSettings('cli')}
        />
      </div>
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
        <ProvidersGlobalDefaults onSelectProvider={setActiveProvider} />

        <div>
          <GroupLabel>Provider failover</GroupLabel>
          <ProviderFailoverCard
            chain={store.config().acp?.failover_chain ?? []}
            autoFailover={store.config().acp?.auto_failover ?? true}
            saving={store.saving()}
            onSave={(patch) => {
              void store.persistAcp((acp) => ({ ...acp, ...patch }));
            }}
          />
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
      <Show when={isLocalEnv()}>
        <IdeasSettingsCard />
      </Show>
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
