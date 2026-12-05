import { For, Show, type JSX } from 'solid-js';
import { toast } from 'solid-sonner';
import { Capability } from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';
import { FastTip } from '../../components/ui/action-tooltip';
import { Badge, type BadgeVariant } from '../../components/ui/badge';
import { Button } from '../../components/ui/button';
import { useAppContext } from '../../context/app-context';
import { api } from '../../lib/api';
import { isLocalEnv } from '../../lib/api/env-runtime';
import {
  acpProviderLabel,
  isCanvasACPProvider,
  type CanvasProviderVersion,
} from '../../types/canvas';
import type { UpdatesSummary } from '../../stores/app-updates-store';
import { useCliStatusStore } from '../../stores/cli-status-store';
import { useRemotePermissions } from '../environments/use-remote-permissions';
import type { ProviderId } from '../settings/provider-config-helpers';
import { useProviderVersionsStore } from '../settings/provider-versions-store';
import { Spinner } from '../../components/ui/spinner';

interface ProviderUpdateRow {
  readonly pid: ProviderId;
  readonly version: CanvasProviderVersion;
}

function openExternal(url: string): void {
  void api.openExternalURL(url).then((res) => {
    if (res.isErr()) {
      toast.error(res.error.message);
    }
  });
}

function appBadgeOf(summary: UpdatesSummary): { variant: BadgeVariant; text: string } {
  const app = summary.app;
  if (app.updateAvailable) {
    return {
      variant: 'warning',
      text: app.latestVersion !== null ? `Update v${app.latestVersion}` : 'Update',
    };
  }
  if (app.status?.status === 'dev') {
    return { variant: 'neutral', text: 'Dev' };
  }
  return { variant: 'success', text: 'Up to date' };
}

function cliBadgeVariantOf(summary: UpdatesSummary): BadgeVariant {
  if (summary.cli.isCritical) {
    return 'danger';
  }
  if (summary.cli.needsLocalAction || summary.cli.upstreamUpdateAvailable) {
    return 'warning';
  }
  return 'success';
}

function cliBadgeTextOf(summary: UpdatesSummary): string {
  const status = summary.cli.status;
  if (status === null) {
    return 'unknown';
  }
  if (status.status === 'ok') {
    return summary.cli.upstreamUpdateAvailable ? 'update available' : 'up to date';
  }
  return status.status;
}

/** Suffix appended after the installed CLI version, or null when there is no target. */
function cliTargetOf(summary: UpdatesSummary): string | null {
  if (summary.cli.needsLocalAction && summary.cli.cliVersion !== null) {
    return `→ v${summary.cli.guiVersion}`;
  }
  if (summary.cli.upstreamUpdateAvailable && summary.cli.latestVersion !== null) {
    return `v${summary.cli.latestVersion} with App`;
  }
  return null;
}

function providerRowsOf(summary: UpdatesSummary): readonly ProviderUpdateRow[] {
  const rows: ProviderUpdateRow[] = [];
  for (const item of summary.providers.outdatedEnabled) {
    if (isCanvasACPProvider(item.provider)) {
      rows.push({ pid: item.provider, version: item });
    }
  }
  return rows;
}

export function AppUpdateSection(props: { readonly summary: UpdatesSummary }): JSX.Element {
  const summary = (): UpdatesSummary => props.summary;

  const handleDownload = (): void => {
    const app = summary().app;
    const url = app.downloadUrl ?? app.releaseUrl;
    if (url === null || url === '') {
      toast.error('No download available');
      return;
    }
    openExternal(url);
  };

  return (
    <section
      data-testid="footer-updates-app"
      aria-label="Fabrik App"
      class="flex flex-col overflow-hidden rounded-card border border-line-subtle bg-card"
    >
      <div class="flex items-center justify-between gap-2 border-b border-line-subtle bg-sunken px-3 py-1.5">
        <p class="text-body-strong text-fg">Fabrik App</p>
        <Badge variant={appBadgeOf(summary()).variant}>{appBadgeOf(summary()).text}</Badge>
      </div>
      <div class="flex flex-col gap-1.5 px-3 py-2">
        <Show
          when={summary().app.currentVersion !== ''}
          fallback={<p class="text-meta text-muted">Version unknown</p>}
        >
          <p class="text-meta text-muted">
            <span class="text-code text-fg">v{summary().app.currentVersion}</span>
            <Show when={summary().app.updateAvailable && summary().app.latestVersion !== null}>
              <span> → </span>
              <span class="text-code text-fg">v{summary().app.latestVersion}</span>
            </Show>
          </p>
        </Show>
        <Show when={summary().app.updateAvailable}>
          <div class="flex flex-wrap items-center gap-2">
            <Button
              type="button"
              size="sm"
              variant="primary"
              data-testid="footer-updates-app-download"
              onClick={handleDownload}
            >
              <span class="i-mdi-download-outline size-4" aria-hidden="true" />
              <span>Download</span>
            </Button>
            <Show when={summary().app.releaseUrl !== null && summary().app.releaseUrl !== ''}>
              <FastTip label="Open release notes">
                <Button
                  type="button"
                  size="icon"
                  variant="ghost"
                  aria-label="Open release notes"
                  data-testid="footer-updates-app-release-notes"
                  onClick={() => {
                    const url = summary().app.releaseUrl;
                    if (url !== null && url !== '') {
                      openExternal(url);
                    }
                  }}
                  class="size-control-md"
                >
                  <span class="i-mdi-open-in-new size-4" aria-hidden="true" />
                </Button>
              </FastTip>
            </Show>
          </div>
        </Show>
      </div>
    </section>
  );
}

export function CliUpdateSection(props: { readonly summary: UpdatesSummary }): JSX.Element {
  const summary = (): UpdatesSummary => props.summary;
  const cliStore = useCliStatusStore();

  const handleInstall = (): void => {
    void cliStore.installOrUpdate().then((next) => {
      const err = cliStore.error();
      if (err !== null && err !== '') {
        toast.error(`CLI install failed: ${err}`);
        return;
      }
      if (next?.status === 'ok') {
        toast.success(`Fabrik CLI v${next.cli_version} ready`);
      }
    });
  };

  return (
    <section
      data-testid="footer-updates-cli"
      aria-label="Fabrik CLI"
      class="flex flex-col overflow-hidden rounded-card border border-line-subtle bg-card"
    >
      <div class="flex items-center justify-between gap-2 border-b border-line-subtle bg-sunken px-3 py-1.5">
        <p class="text-body-strong text-fg">Fabrik CLI</p>
        <Badge variant={cliBadgeVariantOf(summary())}>{cliBadgeTextOf(summary())}</Badge>
      </div>
      <div class="flex flex-col gap-1.5 px-3 py-2">
        <p class="text-meta text-muted">
          <span class="text-code text-fg">
            {summary().cli.cliVersion !== null ? `v${summary().cli.cliVersion}` : 'Not detected'}
          </span>
          <Show when={cliTargetOf(summary()) !== null}>
            <span> {cliTargetOf(summary())}</span>
          </Show>
        </p>
        <Show when={summary().cli.needsLocalAction && isLocalEnv()}>
          <div class="flex flex-wrap items-center gap-2">
            <Button
              type="button"
              size="sm"
              variant={summary().cli.isCritical ? 'primary' : 'secondary'}
              disabled={cliStore.updating()}
              data-testid="footer-updates-cli-action"
              onClick={handleInstall}
            >
              <Show
                when={cliStore.updating()}
                fallback={<span class="i-mdi-download-outline size-4" aria-hidden="true" />}
              >
                <Spinner size="sm" />
              </Show>
              <span>{summary().cli.isCritical ? 'Install CLI' : 'Update CLI'}</span>
            </Button>
          </div>
        </Show>
      </div>
    </section>
  );
}

export function ProvidersUpdateSection(props: { readonly summary: UpdatesSummary }): JSX.Element {
  const summary = (): UpdatesSummary => props.summary;
  const [, actions] = useAppContext();
  const providerVersionsStore = useProviderVersionsStore();
  const perms = useRemotePermissions();

  const rows = (): readonly ProviderUpdateRow[] => providerRowsOf(summary());

  return (
    <section
      data-testid="footer-updates-providers"
      aria-label="Providers"
      class="flex flex-col overflow-hidden rounded-card border border-line-subtle bg-card"
    >
      <div class="flex items-center justify-between gap-2 border-b border-line-subtle bg-sunken px-3 py-1.5">
        <p class="text-body-strong text-fg">Providers</p>
        <div class="flex shrink-0 items-center gap-2">
          <Show when={rows().length > 0} fallback={<Badge variant="success">Up to date</Badge>}>
            <Badge variant="warning">{rows().length}</Badge>
          </Show>
          <Show when={rows().length > 0}>
            <Button
              type="button"
              size="sm"
              variant="primary"
              data-testid="footer-updates-all"
              title={perms.deniedTitle(Capability.CapMachineSetup)}
              disabled={
                providerVersionsStore.updatingAll() || !perms.can(Capability.CapMachineSetup)
              }
              onClick={() => void providerVersionsStore.updateAll()}
            >
              <Show
                when={providerVersionsStore.updatingAll()}
                fallback={<span class="i-mdi-download-outline size-4" aria-hidden="true" />}
              >
                <Spinner size="sm" />
              </Show>
              <span>Update all ({rows().length})</span>
            </Button>
          </Show>
        </div>
      </div>
      <Show when={rows().length > 0}>
        <div class="flex flex-col gap-1.5 px-3 py-2">
          <For each={rows()}>
            {(row) => (
              <div
                data-testid={`footer-updates-provider-${row.pid}`}
                class="flex items-center justify-between gap-2"
              >
                <div class="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-0.5">
                  <span class="text-body-strong text-fg">{acpProviderLabel(row.pid)}</span>
                  <span class="text-code text-muted">
                    v{row.version.installed_version} → v{row.version.latest_version}
                  </span>
                  <Show
                    when={
                      row.version.install_source !== undefined && row.version.install_source !== ''
                    }
                  >
                    <Badge variant="neutral">{row.version.install_source}</Badge>
                  </Show>
                </div>
                <Button
                  type="button"
                  size="sm"
                  variant="secondary"
                  data-testid={`footer-updates-provider-update-${row.pid}`}
                  title={perms.deniedTitle(Capability.CapMachineSetup)}
                  disabled={
                    providerVersionsStore.busyProvider(row.pid) ||
                    providerVersionsStore.updatingAll() ||
                    !perms.can(Capability.CapMachineSetup)
                  }
                  onClick={() => void providerVersionsStore.installOrUpdate(row.pid)}
                >
                  <Show
                    when={providerVersionsStore.busyProvider(row.pid)}
                    fallback={<span>Update</span>}
                  >
                    <Spinner size="sm" />
                  </Show>
                </Button>
              </div>
            )}
          </For>
          <Show when={summary().providers.outdatedDisabled.length > 0}>
            <div class="flex flex-wrap items-center gap-1 text-meta text-muted">
              <span>
                {summary().providers.outdatedDisabled.length} disabled provider
                {summary().providers.outdatedDisabled.length === 1 ? '' : 's'} also outdated
              </span>
              <Button
                type="button"
                variant="ghost"
                size="sm"
                data-testid="footer-updates-open-providers-muted"
                onClick={() => actions.openSettings('provider')}
                class="h-auto px-1 py-0 text-accent-text hover:underline"
              >
                Settings → Providers
              </Button>
            </div>
          </Show>
        </div>
      </Show>
    </section>
  );
}
