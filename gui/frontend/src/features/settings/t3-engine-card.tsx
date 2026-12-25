import { Show, createEffect, createSignal, splitProps, type JSX } from 'solid-js';
import { Badge } from '../../components/ui/badge';
import { Button } from '../../components/ui/button';
import { Spinner } from '../../components/ui/spinner';
import { cn } from '../../lib/utils';
import { HighlightText, searchRowClass, useSettingsSearch } from './settings-highlight';
import { matchesSearchQuery } from './settings-search';
import { GroupLabel, SettingCard, SettingRow } from './settings-ui';
import { T3ChatSettingsRows } from './t3-chat-settings-rows';
import { T3EngineConfigRows } from './t3-engine-config-rows';
import { T3SetupChecklist } from './t3-setup-checklist';
import {
  T3_ENGINE_SEARCH_TERMS,
  formatT3Version,
  t3ActionBlockReason,
  t3ChecklistMcpAction,
  t3ChecklistRuntimeAction,
  t3InstallLabel,
  t3RestartLabel,
  t3StatePresentation,
  t3TextOr,
  type StatePresentation,
  type T3EngineBusyAction,
  type T3EngineCardProps,
  type T3EngineRuntimeState,
  type T3EngineStatusView,
} from './t3-engine-card-helpers';

export type {
  T3EngineBusyAction,
  T3EngineCardProps,
  T3EngineRuntimeState,
  T3EngineStatusView,
} from './t3-engine-card-helpers';

/**
 * Settings card for the local T3 Code engine. Fully props-driven: the providers
 * pane owns async status/actions and passes them in; this card renders honest
 * loading/error/attached/managed states and emits user intents.
 */
export function T3EngineCard(props: T3EngineCardProps): JSX.Element {
  const [local] = splitProps(props, [
    'status',
    'loading',
    'busyAction',
    'canManage',
    'repoPath',
    'providerReadyCount',
    'hasReadyProvider',
    'onRestart',
    'onInstallOrUpdate',
    'onRefresh',
    'onUpdateConfig',
    'onWireMCP',
    'onOpenMcpSettings',
  ]);
  const search = useSettingsSearch();

  const status = (): T3EngineStatusView | null => local.status;
  const loading = (): boolean => local.loading === true;
  const busyAction = (): T3EngineBusyAction | null => local.busyAction ?? null;
  const manageable = (): boolean => local.canManage !== false;
  const repo = (): string => (local.repoPath ?? '').trim();
  const hasStatus = (): boolean => status() !== null;
  const state = (): T3EngineRuntimeState | null => status()?.state ?? null;
  const installed = (): boolean => hasStatus() && state() !== 'not_installed';
  const attached = (): boolean => status()?.attached === true;

  const [baseDirDraft, setBaseDirDraft] = createSignal('');
  const [binaryPathDraft, setBinaryPathDraft] = createSignal('');

  createEffect(() => {
    const current = status();
    setBaseDirDraft(current?.configBaseDir ?? '');
    setBinaryPathDraft(current?.configBinaryPath ?? '');
  });

  const versionText = (): string => formatT3Version(status()?.version ?? '');
  const pinnedText = (): string => formatT3Version(status()?.pinnedVersion ?? '');
  const errorText = (): string => (status()?.lastError ?? '').trim();

  const stateBadge = (): StatePresentation =>
    t3StatePresentation(state(), loading() && !hasStatus());
  const versionBadgeText = (): string => {
    const current = versionText();
    if (current !== '') {
      return current;
    }
    const pinned = pinnedText();
    return pinned === '' ? 'Version unknown' : `Pinned ${pinned}`;
  };

  const headerMatches = (): boolean => {
    const query = search.query().trim();
    if (query === '') {
      return false;
    }
    return matchesSearchQuery(
      query,
      ...T3_ENGINE_SEARCH_TERMS,
      status()?.binaryPath ?? '',
      status()?.version ?? '',
      status()?.pinnedVersion ?? '',
      status()?.protocolVersion ?? '',
      status()?.baseDir ?? '',
      status()?.configBaseDir ?? '',
      status()?.configBinaryPath ?? '',
      status()?.lastError ?? '',
    );
  };

  const actionBlockReason = (): string =>
    t3ActionBlockReason(manageable(), busyAction(), loading(), hasStatus());

  const restartDisabledTitle = (): string => {
    const blocked = actionBlockReason();
    if (blocked !== '') {
      return blocked;
    }
    return installed() ? '' : 'Install the T3 engine first';
  };

  const configDirty = (): boolean =>
    baseDirDraft().trim() !== (status()?.configBaseDir ?? '').trim() ||
    binaryPathDraft().trim() !== (status()?.configBinaryPath ?? '').trim();

  const hasNonEmptyConfig = (): boolean =>
    baseDirDraft().trim() !== '' ||
    binaryPathDraft().trim() !== '' ||
    (status()?.configBaseDir ?? '').trim() !== '' ||
    (status()?.configBinaryPath ?? '').trim() !== '';

  const canRestart = (): boolean =>
    installed() && manageable() && busyAction() === null && !loading();
  const canInstall = (): boolean =>
    hasStatus() && manageable() && busyAction() === null && !loading();
  const canEditConfig = (): boolean =>
    hasStatus() && manageable() && busyAction() === null && !loading();
  const canSaveConfig = (): boolean =>
    canEditConfig() && local.onUpdateConfig !== undefined && configDirty();
  const canResetConfig = (): boolean =>
    canEditConfig() && local.onUpdateConfig !== undefined && hasNonEmptyConfig();
  const canWireMCP = (): boolean =>
    hasStatus() &&
    manageable() &&
    busyAction() === null &&
    !loading() &&
    repo() !== '' &&
    local.onWireMCP !== undefined;

  const restartLabel = (): string => t3RestartLabel(busyAction(), attached());

  const installLabel = (): string =>
    t3InstallLabel(busyAction(), state(), versionText(), pinnedText());

  const saveConfigDisabledTitle = (): string => {
    const blocked = actionBlockReason();
    if (blocked !== '') {
      return blocked;
    }
    return configDirty() ? '' : 'No configuration changes to save';
  };

  return (
    <div data-testid="t3-engine-card">
      <GroupLabel>T3 Engine</GroupLabel>
      <SettingCard>
        <T3SetupChecklist
          status={status()}
          loading={loading()}
          providerReadyCount={local.providerReadyCount}
          hasReadyProvider={local.hasReadyProvider}
          mcpWired={status()?.mcpWired}
          repoPath={repo()}
          runtimeAction={t3ChecklistRuntimeAction({
            status: status(),
            manageable: manageable(),
            busyAction: busyAction(),
            canInstall: canInstall(),
            canRestart: canRestart(),
            restartLabel: restartLabel(),
            onInstallOrUpdate: () => local.onInstallOrUpdate(),
            onRestart: () => local.onRestart(),
          })}
          mcpAction={t3ChecklistMcpAction({
            status: status(),
            repoPath: repo(),
            busyAction: busyAction(),
            canWireMCP: canWireMCP(),
            onWireMCP: local.onWireMCP,
          })}
        />
        <div
          data-search-match={headerMatches() ? 'true' : undefined}
          class={cn(
            'flex flex-wrap items-center gap-2 border-b border-line px-4 py-3',
            searchRowClass(search.query(), headerMatches()),
          )}
        >
          <span class="i-mdi-engine size-4 shrink-0 text-muted" aria-hidden="true" />
          <span class="text-body-strong text-fg">
            <HighlightText text="Engine status" />
          </span>
          <Badge variant={stateBadge().variant} dot data-testid="t3-engine-state-badge">
            {stateBadge().label}
          </Badge>
          <Show when={hasStatus() && state() === 'running'}>
            <Badge
              variant={attached() ? 'info' : 'neutral'}
              data-testid="t3-engine-ownership-badge"
            >
              {attached() ? 'Attached (external)' : 'Managed'}
            </Badge>
          </Show>
          <Show when={hasStatus() || !loading()}>
            <Badge variant="neutral" data-testid="t3-engine-version-badge" class="gap-1">
              <span class="i-mdi-tag-outline size-3" aria-hidden="true" />
              {versionBadgeText()}
            </Badge>
          </Show>
          <Show when={loading()}>
            <Spinner size="xs" label="Refreshing T3 engine status" />
          </Show>
          <span class="flex-1" />
          <Button
            type="button"
            variant="ghost"
            size="sm"
            disabled={loading()}
            onClick={() => local.onRefresh()}
            data-testid="t3-engine-refresh"
          >
            <Show
              when={loading()}
              fallback={<span class="i-mdi-refresh size-3.5" aria-hidden="true" />}
            >
              <Spinner size="sm" />
            </Show>
            Refresh
          </Button>
        </div>

        <Show when={!hasStatus()}>
          <Show
            when={loading()}
            fallback={
              <div class="px-4 py-3" role="status" data-testid="t3-engine-unavailable">
                <p class="text-body text-fg">T3 engine status unavailable.</p>
                <p class="mt-0.5 text-meta text-muted">
                  Refresh to check whether the local engine is installed and running.
                </p>
              </div>
            }
          >
            <div
              class="flex items-center gap-2 px-4 py-3 text-body text-muted"
              role="status"
              data-testid="t3-engine-loading"
            >
              <Spinner size="sm" />
              <span>Checking T3 engine status…</span>
            </div>
          </Show>
        </Show>

        <Show when={hasStatus()}>
          <Show when={loading()}>
            <div
              class="flex items-center gap-2 border-b border-line px-4 py-2 text-meta text-muted"
              role="status"
              data-testid="t3-engine-refreshing"
            >
              <Spinner size="xs" />
              <span>Refreshing T3 engine status…</span>
            </div>
          </Show>

          <Show when={state() === 'not_installed'}>
            <div class="border-b border-line px-4 py-3" data-testid="t3-engine-not-installed">
              <p class="text-body text-fg">T3 Code is not installed on this machine.</p>
              <p class="mt-0.5 text-meta text-muted">
                Install the T3 Code runtime to run t3code provider sessions.
              </p>
            </div>
          </Show>

          <Show when={errorText() !== '' || state() === 'error'}>
            <div class="border-b border-line px-4 py-3" role="alert" data-testid="t3-engine-error">
              <p class="flex items-start gap-2 text-body text-danger">
                <span
                  class="i-mdi-alert-circle-outline mt-0.5 size-4 shrink-0"
                  aria-hidden="true"
                />
                <span>{errorText() !== '' ? errorText() : 'The T3 engine reported an error.'}</span>
              </p>
            </div>
          </Show>

          <SettingRow
            label="Binary"
            hint="Resolved T3 Code binary path"
            searchKeywords="t3 engine binary path executable"
          >
            <span
              class="block max-w-64 truncate text-code text-fg"
              title={t3TextOr(status()?.binaryPath, '')}
              data-testid="t3-engine-binary"
            >
              {t3TextOr(status()?.binaryPath, 'Not reported')}
            </span>
          </SettingRow>

          <SettingRow
            label="Installed version"
            hint="Version reported by the running T3 engine"
            searchKeywords="t3 engine installed version"
          >
            <span class="text-code text-fg" data-testid="t3-engine-version">
              {versionText() !== '' ? versionText() : 'Unknown'}
            </span>
          </SettingRow>

          <SettingRow
            label="Pinned version"
            hint="Version expected by this Fabrik build"
            searchKeywords="t3 engine pinned version expected"
          >
            <span class="text-code text-fg" data-testid="t3-engine-pinned-version">
              {pinnedText() !== '' ? pinnedText() : 'Not pinned'}
            </span>
          </SettingRow>

          <SettingRow
            label="Protocol"
            hint="Orchestration WebSocket RPC protocol version"
            searchKeywords="t3 engine protocol version mcp"
          >
            <span class="text-code text-fg" data-testid="t3-engine-protocol">
              {t3TextOr(status()?.protocolVersion, 'Not reported')}
            </span>
          </SettingRow>

          <SettingRow
            label="Base directory"
            hint="State and runtime files owned by the T3 engine"
            searchKeywords="t3 engine base directory state path"
          >
            <span
              class="block max-w-64 truncate text-code text-fg"
              title={t3TextOr(status()?.baseDir, '')}
              data-testid="t3-engine-base-dir"
            >
              {t3TextOr(status()?.baseDir, 'Not reported')}
            </span>
          </SettingRow>

          <SettingRow
            label="Port"
            hint="Local port the engine listens on"
            searchKeywords="t3 engine port local listen"
          >
            <span class="text-code text-fg" data-testid="t3-engine-port">
              {(status()?.port ?? 0) > 0 ? String(status()?.port) : 'Not listening'}
            </span>
          </SettingRow>

          <T3EngineConfigRows
            baseDirDraft={baseDirDraft()}
            binaryPathDraft={binaryPathDraft()}
            canEditConfig={canEditConfig()}
            canResetConfig={canResetConfig()}
            canSaveConfig={canSaveConfig()}
            hasNonEmptyConfig={hasNonEmptyConfig()}
            saving={busyAction() === 'config'}
            actionBlockReason={actionBlockReason()}
            saveConfigDisabledTitle={saveConfigDisabledTitle()}
            showSaveRow={local.onUpdateConfig !== undefined}
            onBaseDirInput={setBaseDirDraft}
            onBinaryPathInput={setBinaryPathDraft}
            onReset={() => {
              setBaseDirDraft('');
              setBinaryPathDraft('');
              local.onUpdateConfig?.('', '');
            }}
            onSave={() => {
              local.onUpdateConfig?.(baseDirDraft().trim(), binaryPathDraft().trim());
            }}
          />

          <SettingRow
            label="MCP wiring"
            hint="Whether Fabrik MCP tools are wired for the active repository"
            searchKeywords="t3 engine mcp wired tools configure wire"
          >
            <div class="flex flex-wrap items-center justify-end gap-2">
              <Badge
                variant={status()?.mcpWired === true ? 'success' : 'warning'}
                dot
                data-testid="t3-engine-mcp"
              >
                {status()?.mcpWired === true ? 'Wired' : 'Not wired'}
              </Badge>
              <Show
                when={status()?.mcpWired !== true && repo() !== '' && local.onWireMCP !== undefined}
              >
                <Button
                  type="button"
                  variant="primary"
                  size="sm"
                  disabled={!canWireMCP()}
                  title={canWireMCP() ? undefined : actionBlockReason()}
                  onClick={() => local.onWireMCP?.()}
                  data-testid="t3-engine-wire-mcp"
                >
                  <Show
                    when={busyAction() === 'mcp'}
                    fallback={
                      <span class="i-mdi-puzzle-plus-outline size-3.5" aria-hidden="true" />
                    }
                  >
                    <Spinner size="sm" />
                  </Show>
                  {busyAction() === 'mcp' ? 'Wiring…' : 'Wire Fabrik MCP'}
                </Button>
              </Show>
              <Show when={local.onOpenMcpSettings !== undefined}>
                <Button
                  type="button"
                  variant="ghost"
                  size="sm"
                  onClick={() => local.onOpenMcpSettings?.()}
                  data-testid="t3-engine-configure-mcp"
                >
                  Configure MCP
                </Button>
              </Show>
            </div>
          </SettingRow>

          <SettingRow
            label="Engine actions"
            hint={
              attached()
                ? 'Reconnect to the external engine or install/update the local T3 runtime'
                : 'Restart the local engine or install/update the T3 runtime'
            }
            searchKeywords="t3 engine restart reconnect install update actions"
          >
            <div class="flex flex-wrap items-center justify-end gap-2">
              <Button
                type="button"
                variant="secondary"
                size="sm"
                disabled={!canRestart()}
                title={canRestart() ? undefined : restartDisabledTitle()}
                onClick={() => local.onRestart()}
                data-testid="t3-engine-restart"
              >
                <Show
                  when={busyAction() === 'restart'}
                  fallback={
                    <span
                      class={cn('size-3.5', attached() ? 'i-mdi-lan-connect' : 'i-mdi-restart')}
                      aria-hidden="true"
                    />
                  }
                >
                  <Spinner size="sm" />
                </Show>
                {restartLabel()}
              </Button>
              <Button
                type="button"
                variant={state() === 'not_installed' ? 'primary' : 'secondary'}
                size="sm"
                disabled={!canInstall()}
                title={canInstall() ? undefined : actionBlockReason()}
                onClick={() => local.onInstallOrUpdate()}
                data-testid="t3-engine-install"
              >
                <Show
                  when={busyAction() === 'install'}
                  fallback={<span class="i-mdi-download-outline size-3.5" aria-hidden="true" />}
                >
                  <Spinner size="sm" />
                </Show>
                {installLabel()}
              </Button>
            </div>
          </SettingRow>

          <Show when={!manageable()}>
            <p class="px-4 py-2.5 text-meta text-muted" data-testid="t3-engine-readonly">
              Engine changes are managed on the host machine.
            </p>
          </Show>
        </Show>
        <T3ChatSettingsRows />
      </SettingCard>
    </div>
  );
}
