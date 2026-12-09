import { For, Show, createSignal, splitProps, type JSX } from 'solid-js';
import { toast } from 'solid-sonner';
import { TruncateTooltip } from '../../components/ui/action-tooltip';
import { Badge, type BadgeVariant } from '../../components/ui/badge';
import { Button } from '../../components/ui/button';
import { cn } from '../../lib/utils';
import type { CanvasProviderAuthStatus } from '../../types/canvas';
import type { ProviderId } from './provider-config-helpers';
import type { ProviderActionOutput } from './provider-versions-store';
import { HighlightText, searchRowClass, useSettingsSearch } from './settings-highlight';
import { matchesSearchQuery } from './settings-search';
import { SettingCard, SettingRow } from './settings-ui';
import { Spinner } from '../../components/ui/spinner';
import { createConfirmGatePreset } from '../../lib/decision-machine';
import { useRemotePermissions } from '../environments/use-remote-permissions';
import { Capability } from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';

export function authStatusBadge(
  info: CanvasProviderAuthStatus | null,
  checking: boolean,
): { readonly label: string; readonly variant: BadgeVariant } {
  if (checking && info === null) {
    return { label: 'Checking…', variant: 'neutral' };
  }
  if (info === null) {
    return { label: 'Auth unchecked', variant: 'neutral' };
  }
  if (!info.installed) {
    return { label: 'Not installed', variant: 'danger' };
  }
  if (info.authenticated) {
    return { label: 'Signed in', variant: 'success' };
  }
  if (!info.can_login && !info.can_logout) {
    return { label: 'Managed externally', variant: 'neutral' };
  }
  return { label: 'Not signed in', variant: 'warning' };
}

export function ProviderAuthCard(props: {
  readonly provider: ProviderId;
  readonly title: string;
  readonly authInfo: CanvasProviderAuthStatus | null;
  readonly checking: boolean;
  readonly busy: boolean;
  readonly actionOutput: ProviderActionOutput | null;
  readonly onCheck: () => void;
  readonly onStartLogin: (mode: 'login' | 'logout') => void;
  readonly onLogout: (target: string) => void;
  readonly onDismissOutput?: () => void;
}): JSX.Element {
  const perms = useRemotePermissions();
  const [local] = splitProps(props, [
    'provider',
    'title',
    'authInfo',
    'checking',
    'busy',
    'actionOutput',
    'onCheck',
    'onStartLogin',
    'onLogout',
    'onDismissOutput',
  ]);
  const search = useSettingsSearch();
  const [showOutput, setShowOutput] = createSignal(false);

  const logoutGate = createConfirmGatePreset({
    id: 'settings-provider-auth:logout',
    timeoutMs: 4000,
    onConfirm: (target) => {
      local.onLogout(target);
    },
  });

  const headerMatches = (): boolean =>
    search.query().trim() !== '' &&
    matchesSearchQuery(
      search.query(),
      local.title,
      'Account & Authentication',
      'Signed-in account',
      'Start login',
      'Log out',
    );

  const badge = () => authStatusBadge(local.authInfo, local.checking);
  const installed = (): boolean => local.authInfo?.installed === true;
  const authenticated = (): boolean => local.authInfo?.authenticated === true;
  const isGenericAcp = (): boolean => local.provider === 'acp';
  const externallyManaged = (): boolean =>
    local.authInfo !== null && !local.authInfo.can_login && !local.authInfo.can_logout;
  const canLogin = (): boolean => local.authInfo?.can_login === true;
  const canLogout = (): boolean => local.authInfo?.can_logout === true;
  const loginInteractive = (): boolean => local.authInfo?.login_interactive === true;
  const logoutInteractive = (): boolean => local.authInfo?.logout_interactive === true;

  const accountLabel = (): string => {
    const info = local.authInfo;
    if (info === null || !info.authenticated) {
      return 'Not signed in';
    }
    return info.account_label?.trim() !== '' ? (info.account_label ?? '') : 'Signed in';
  };

  const authError = (): string => (local.authInfo?.error ?? '').trim();

  const accountHint = (): string => {
    const info = local.authInfo;
    if (info === null || !info.authenticated) {
      if (authError() !== '') {
        return 'Authentication required or session expired';
      }
      return 'No active session for this provider';
    }
    const parts: string[] = [];
    if ((info.display_name ?? '').trim() !== '') {
      parts.push(info.display_name ?? '');
    }
    if ((info.auth_method ?? '').trim() !== '') {
      parts.push(`via ${info.auth_method}`);
    }
    if ((info.plan_tier ?? '').trim() !== '' && local.provider !== 'opencode') {
      parts.push(info.plan_tier ?? '');
    }
    return parts.length > 0 ? parts.join(' · ') : 'Active session';
  };

  const integrations = (): readonly string[] => {
    if (local.provider !== 'opencode') {
      return [];
    }
    const list = local.authInfo?.auth_providers ?? [];
    return list.filter((s) => s.trim() !== '');
  };

  const showIntegrations = (): boolean => authenticated() && integrations().length > 0;

  const loginLabel = (): string => {
    if (!authenticated()) {
      return 'Start login';
    }
    if (local.provider === 'opencode') {
      return 'Add account';
    }
    return 'Re-authenticate';
  };

  /**
   * Interactive login drives a provider CLI in a terminal on the active machine, so it needs
   * both machine setup (start the process) and terminal access (type into its PTY).
   */
  const missingLoginCapability = (): Capability | undefined => {
    if (!perms.can(Capability.CapMachineSetup)) {
      return Capability.CapMachineSetup;
    }
    if (!perms.can(Capability.CapTerminal)) {
      return Capability.CapTerminal;
    }
    return undefined;
  };

  const loginDeniedTitle = (): string | undefined => {
    const missing = missingLoginCapability();
    if (missing === undefined) {
      return undefined;
    }
    const denied = perms.deniedTitle(missing) ?? 'Not permitted';
    const need = missing === Capability.CapTerminal ? 'terminal access' : 'machine setup';
    return `${denied} · interactive login needs ${need}`;
  };

  const loginDisabled = (): boolean =>
    !installed() ||
    !canLogin() ||
    local.busy ||
    local.checking ||
    missingLoginCapability() !== undefined;

  const logoutDisabled = (): boolean =>
    !installed() ||
    !authenticated() ||
    !canLogout() ||
    local.busy ||
    local.checking ||
    !perms.can(Capability.CapMachineSetup);

  const requestLogout = (target: string): void => {
    if (!logoutGate.isArmed(target)) {
      logoutGate.trigger(target);
      toast.warning('Click Confirm log out again to confirm', { duration: 4000 });
      return;
    }
    logoutGate.trigger(target);
  };

  const isManageLogout = (): boolean =>
    local.provider === 'opencode' && authenticated() && logoutInteractive();

  const authenticationHint = (): string => {
    if (isGenericAcp() || externallyManaged()) {
      const note = local.authInfo?.note?.trim() ?? '';
      if (note !== '') {
        return note;
      }
      return 'This provider manages credentials outside Fabrik';
    }
    if (loginInteractive() || logoutInteractive()) {
      return 'Interactive terminal session via provider CLI';
    }
    return 'Uses provider CLI credentials';
  };

  const fallbackNote = (): string => {
    const note = local.authInfo?.note?.trim() ?? '';
    if (note !== '') {
      return note;
    }
    return 'This provider manages credentials outside Fabrik.';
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
        <span class="i-mdi-account-circle-outline size-4 shrink-0 text-muted" aria-hidden="true" />
        <span class="text-body-strong text-fg">
          <HighlightText text="Account & Authentication" />
        </span>
        <Badge variant={badge().variant} data-testid="provider-auth-badge">
          {badge().label}
        </Badge>
        <Show when={(local.authInfo?.plan_tier ?? '').trim() !== ''}>
          <Badge variant="info" data-testid="provider-auth-plan-badge">
            {local.authInfo?.plan_tier}
          </Badge>
        </Show>
        <span class="flex-1" />
        <Button
          type="button"
          variant="ghost"
          size="sm"
          disabled={local.checking || local.busy}
          onClick={() => local.onCheck()}
          data-testid="provider-auth-check"
        >
          <Show
            when={local.checking}
            fallback={<span class="i-mdi-refresh size-3.5" aria-hidden="true" />}
          >
            <Spinner size="sm" />
          </Show>
          Check auth
        </Button>
      </div>

      <SettingRow
        label="Signed-in account"
        hint={accountHint()}
        searchKeywords={`${local.title} signed-in account ${accountLabel()} ${integrations().join(' ')}`}
      >
        <div class="flex max-w-full flex-col items-end gap-1.5">
          <TruncateTooltip
            title={accountLabel()}
            triggerClass="block max-w-72 truncate text-code text-fg"
          >
            <span data-testid="provider-auth-account">{accountLabel()}</span>
          </TruncateTooltip>
          <Show when={showIntegrations()}>
            <div class="flex max-w-full flex-wrap items-center justify-end gap-1.5">
              <For each={integrations()}>
                {(integration) => (
                  <span class="inline-flex items-center gap-1 rounded-pill bg-fg/[0.06] px-2 py-0.5 text-meta text-fg ring-1 ring-inset ring-fg/10">
                    <span
                      class="i-mdi-check-circle-outline size-3 text-success"
                      aria-hidden="true"
                    />
                    <span class="max-w-36 truncate">{integration}</span>
                    <Show when={!logoutInteractive() && canLogout()}>
                      <Button
                        type="button"
                        variant="ghost"
                        size="sm"
                        aria-label={`Log out ${integration}`}
                        title={
                          perms.can(Capability.CapMachineSetup)
                            ? `Log out ${integration}`
                            : perms.deniedTitle(Capability.CapMachineSetup)
                        }
                        disabled={logoutDisabled()}
                        onClick={() => requestLogout(integration)}
                        class="h-5 px-1 text-muted hover:text-danger"
                      >
                        <span class="i-mdi-close size-3" aria-hidden="true" />
                      </Button>
                    </Show>
                  </span>
                )}
              </For>
            </div>
          </Show>
        </div>
      </SettingRow>

      <SettingRow
        label="Authentication"
        hint={authenticationHint()}
        searchKeywords={`${local.title} start login log out re-authenticate add account`}
      >
        <Show
          when={!isGenericAcp() && !externallyManaged()}
          fallback={<span class="max-w-72 text-meta text-muted">{fallbackNote()}</span>}
        >
          <div class="flex flex-wrap items-center justify-end gap-2">
            <Button
              type="button"
              size="sm"
              variant="secondary"
              disabled={loginDisabled()}
              title={loginDeniedTitle()}
              onClick={() => local.onStartLogin('login')}
              data-testid="provider-auth-login-btn"
            >
              <span class="i-mdi-login size-4" aria-hidden="true" />
              <span>{loginLabel()}</span>
            </Button>
            <Show when={isManageLogout()}>
              <Button
                type="button"
                size="sm"
                variant="ghost"
                disabled={logoutDisabled()}
                title={perms.deniedTitle(Capability.CapMachineSetup)}
                onClick={() => local.onStartLogin('logout')}
                data-testid="provider-auth-logout-btn"
              >
                <span class="i-mdi-logout size-4" aria-hidden="true" />
                <span>Manage logout…</span>
              </Button>
            </Show>
            <Show when={!isManageLogout() && authenticated() && canLogout()}>
              <Button
                type="button"
                size="sm"
                variant={logoutGate.isArmed('') ? 'primary' : 'ghost'}
                disabled={logoutDisabled()}
                title={perms.deniedTitle(Capability.CapMachineSetup)}
                onClick={() => requestLogout('')}
                data-testid="provider-auth-logout-btn"
              >
                <span class="i-mdi-logout size-4" aria-hidden="true" />
                <span>{logoutGate.isArmed('') ? 'Confirm log out' : 'Log out'}</span>
              </Button>
            </Show>
          </div>
        </Show>
      </SettingRow>
      <Show when={!authenticated() && authError() !== ''}>
        <p
          class="border-t border-line px-4 py-2.5 text-meta text-danger"
          role="alert"
          data-testid="provider-auth-status-error"
        >
          {authError()}
        </p>
      </Show>

      <Show when={local.actionOutput}>
        {(out) => (
          <div class="border-t border-line px-4 py-2.5" data-testid="provider-auth-output">
            <div class="flex items-center justify-between gap-2">
              <span
                class={cn('text-meta font-medium', out().success ? 'text-success' : 'text-danger')}
              >
                {out().success ? 'Last logout output' : 'Log out failed'}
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
                    aria-label="Dismiss logout output"
                    onClick={() => local.onDismissOutput?.()}
                    data-testid="provider-auth-output-dismiss"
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
                data-testid="provider-auth-error"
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
