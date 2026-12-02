import { Show, createSignal, splitProps, type JSX } from 'solid-js';
import { toast } from 'solid-sonner';
import { TruncateTooltip } from '../../components/ui/action-tooltip';
import { Badge, type BadgeVariant } from '../../components/ui/badge';
import { Button } from '../../components/ui/button';
import { cn } from '../../lib/utils';
import type { CanvasProviderVersion } from '../../types/canvas';
import type { ProviderId } from './provider-config-helpers';
import type { ProviderActionOutput } from './provider-versions-store';
import { HighlightText, searchRowClass, useSettingsSearch } from './settings-highlight';
import { matchesSearchQuery } from './settings-search';
import { SettingCard, SettingRow } from './settings-ui';
import { Spinner } from '../../components/ui/spinner';
import { useRemotePermissions } from '../environments/use-remote-permissions';
import { Capability } from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';

export function versionStatusBadge(
  info: CanvasProviderVersion | null,
  checking: boolean,
): { readonly label: string; readonly variant: BadgeVariant } {
  if (checking && info === null) {
    return { label: 'Checking…', variant: 'neutral' };
  }
  if (info === null) {
    return { label: 'Version unchecked', variant: 'neutral' };
  }
  if (!info.installed) {
    return { label: 'Not installed', variant: 'danger' };
  }
  if (info.update_available) {
    const target = info.latest_version ? `v${info.latest_version}` : 'available';
    return { label: `Update ${target}`, variant: 'warning' };
  }
  if (info.status === 'up_to_date') {
    return { label: 'Up to date', variant: 'success' };
  }
  return { label: 'Check unavailable', variant: 'neutral' };
}

function copyCommand(cmd: string): void {
  void navigator.clipboard
    .writeText(cmd)
    .then(() => {
      toast.success('Copied install/update command');
    })
    .catch(() => {
      toast.error('Copy failed');
    });
}

export function ProviderVersionCard(props: {
  readonly provider: ProviderId;
  readonly title: string;
  readonly versionInfo: CanvasProviderVersion | null;
  readonly checking: boolean;
  readonly busy: boolean;
  readonly actionOutput: ProviderActionOutput | null;
  readonly onCheck: () => void;
  readonly onInstallOrUpdate: (provider: ProviderId) => void;
  readonly onDismissOutput?: () => void;
}): JSX.Element {
  const perms = useRemotePermissions();
  const [local] = splitProps(props, [
    'provider',
    'title',
    'versionInfo',
    'checking',
    'busy',
    'actionOutput',
    'onCheck',
    'onInstallOrUpdate',
    'onDismissOutput',
  ]);
  const search = useSettingsSearch();
  const [showOutput, setShowOutput] = createSignal(false);

  const headerMatches = (): boolean =>
    search.query().trim() !== '' &&
    matchesSearchQuery(
      search.query(),
      local.title,
      'Version & Installation',
      'Installed version',
      'Latest release',
      'Install Update',
    );

  const badge = () => versionStatusBadge(local.versionInfo, local.checking);
  const installed = (): boolean => local.versionInfo?.installed === true;
  const showActionButton = (): boolean => {
    const info = local.versionInfo;
    if (info === null) return false;
    if (!info.installed) return info.can_install;
    return info.can_update && (info.update_available || info.status === 'unknown');
  };

  const actionButtonLabel = (): string => {
    const info = local.versionInfo;
    if (local.busy) {
      return info?.installed ? 'Updating…' : 'Installing…';
    }
    if (info === null || !info.installed) {
      return `Install ${local.title}`;
    }
    if (info.update_available && info.latest_version) {
      return `Update to v${info.latest_version}`;
    }
    return 'Update now';
  };

  const installedHint = (): string => {
    const info = local.versionInfo;
    if (info === null) return 'Waiting for CLI version probe';
    if (!info.installed) return `Binary "${info.binary}" not found`;
    return info.resolved_path || info.binary;
  };

  const latestHint = (): string => {
    const info = local.versionInfo;
    if (info === null) return 'Checks official upstream release channel';
    if (info.error) return info.error;
    return 'Latest official upstream release';
  };

  const installedVersionLabel = (): string => {
    const info = local.versionInfo;
    if (!installed() || info === null) {
      return 'Not installed';
    }
    if (info.installed_version) {
      return `v${info.installed_version}`;
    }
    return info.installed_raw || 'Installed';
  };

  const latestVersionLabel = (): string => {
    const latest = local.versionInfo?.latest_version ?? '';
    if (local.checking && latest === '') {
      return 'Checking…';
    }
    return latest !== '' ? `v${latest}` : 'Unavailable';
  };

  return (
    <SettingCard>
      <div
        data-search-match={headerMatches() ? 'true' : undefined}
        class={cn(
          'flex flex-wrap items-center gap-2 border-b border-line px-4 py-3',
          searchRowClass(search.query(), headerMatches()),
        )}
      >
        <span class="i-mdi-package-variant-closed size-4 shrink-0 text-muted" aria-hidden="true" />
        <span class="text-body-strong text-fg">
          <HighlightText text="Version & Installation" />
        </span>
        <Badge variant={badge().variant} data-testid="provider-version-badge">
          {badge().label}
        </Badge>
        <Show when={(local.versionInfo?.install_source ?? '') !== ''}>
          <Badge variant="neutral" data-testid="provider-install-source-badge">
            {local.versionInfo?.install_source}
          </Badge>
        </Show>
        <span class="flex-1" />
        <Button
          type="button"
          variant="ghost"
          size="sm"
          disabled={local.checking || local.busy}
          onClick={() => local.onCheck()}
          data-testid="provider-version-check"
        >
          <Show
            when={local.checking}
            fallback={<span class="i-mdi-refresh size-3.5" aria-hidden="true" />}
          >
            <Spinner size="sm" />
          </Show>
          Check version
        </Button>
      </div>

      <SettingRow
        label="Installed version"
        hint={installedHint()}
        searchKeywords={`${local.title} version ${local.versionInfo?.installed_version ?? ''}`}
      >
        <span class="text-code text-fg" data-testid="provider-installed-version">
          {installedVersionLabel()}
        </span>
      </SettingRow>

      <SettingRow
        label="Latest release"
        hint={latestHint()}
        searchKeywords={`${local.title} latest ${local.versionInfo?.latest_version ?? ''}`}
      >
        <span class="text-code text-fg" data-testid="provider-latest-version">
          {latestVersionLabel()}
        </span>
      </SettingRow>

      <SettingRow
        label={installed() ? 'Update CLI' : 'Install CLI'}
        hint={
          local.versionInfo?.install_method
            ? `Method: ${local.versionInfo.install_method}`
            : 'Uses official provider installer or CLI updater'
        }
        searchKeywords={`${local.title} install update upgrade ${local.versionInfo?.manual_command ?? ''}`}
      >
        <div class="flex flex-wrap items-center justify-end gap-2">
          <Show when={(local.versionInfo?.manual_command ?? '') !== ''}>
            <TruncateTooltip
              title={local.versionInfo?.manual_command ?? ''}
              triggerClass="hidden max-w-52 truncate rounded-control bg-panel px-2 py-1 text-code text-muted sm:inline-block"
            >
              {local.versionInfo?.manual_command}
            </TruncateTooltip>
            <Button
              type="button"
              size="icon"
              variant="ghost"
              aria-label={`Copy ${local.title} command`}
              onClick={() => copyCommand(local.versionInfo?.manual_command ?? '')}
              class="size-7 shrink-0"
            >
              <span class="i-mdi-content-copy size-3.5" aria-hidden="true" />
            </Button>
          </Show>
          <Show when={showActionButton()}>
            <Button
              type="button"
              size="sm"
              variant="primary"
              disabled={local.busy || local.checking || !perms.can(Capability.CapMachineSetup)}
              title={perms.deniedTitle(Capability.CapMachineSetup)}
              onClick={() => local.onInstallOrUpdate(local.provider)}
              data-testid="provider-install-update-btn"
            >
              <Show
                when={local.busy}
                fallback={
                  <span
                    class={cn('size-4', !installed() ? 'i-mdi-download-outline' : 'i-mdi-update')}
                    aria-hidden="true"
                  />
                }
              >
                <Spinner size="md" />
              </Show>
              <span>{actionButtonLabel()}</span>
            </Button>
          </Show>
        </div>
      </SettingRow>

      <Show when={local.actionOutput}>
        {(out) => (
          <div class="border-t border-line px-4 py-2.5" data-testid="provider-action-output">
            <div class="flex items-center justify-between gap-2">
              <span
                class={cn('text-meta font-medium', out().success ? 'text-success' : 'text-danger')}
              >
                {out().success ? 'Last install/update output' : 'Install / update failed'}
              </span>
              <div class="flex items-center gap-1">
                <Button
                  type="button"
                  variant="ghost"
                  size="sm"
                  onClick={() => setShowOutput(!showOutput())}
                  class="h-6 px-2"
                >
                  {showOutput() || !out().success ? 'Hide log' : 'Show log'}
                </Button>
                <Show when={local.onDismissOutput !== undefined}>
                  <Button
                    type="button"
                    size="icon"
                    variant="ghost"
                    aria-label="Dismiss install/update output"
                    onClick={() => local.onDismissOutput?.()}
                    data-testid="provider-output-dismiss"
                    class="size-6"
                  >
                    <span class="i-mdi-close size-3.5" aria-hidden="true" />
                  </Button>
                </Show>
              </div>
            </div>
            <Show when={!out().success && (out().error ?? '') !== ''}>
              <p
                class="mt-1.5 text-meta text-danger"
                role="alert"
                data-testid="provider-action-error"
              >
                {out().error}
              </p>
            </Show>
            <Show when={(showOutput() || !out().success) && out().text !== ''}>
              <pre class="mt-2 max-h-40 overflow-auto rounded-control border border-line bg-panel p-2.5 text-code whitespace-pre-wrap text-fg">
                {out().text}
              </pre>
            </Show>
          </div>
        )}
      </Show>
    </SettingCard>
  );
}
