import { Show, splitProps, type JSX } from 'solid-js';
import type { EnvironmentView } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import { Badge, type BadgeVariant } from '../../components/ui/badge';
import { Button } from '../../components/ui/button';
import { TruncateTooltip } from '../../components/ui/action-tooltip';
import { isLocalEnv } from '../../lib/api/env-runtime';
import { cn } from '../../lib/utils';
import { useEnvironmentsStore } from '../environments/use-environments';
import type { SectionMeta, SettingsScope } from './settings-ui';

export interface SettingsEnvContext {
  readonly isLocal: boolean;
  readonly machineName: string;
  readonly address: string;
}

function readEnvAddress(env: EnvironmentView | undefined): string {
  if (env === undefined) {
    return '';
  }
  const candidate: unknown = env;
  if (typeof candidate === 'object' && candidate !== null && 'address' in candidate) {
    const value = candidate.address;
    if (typeof value === 'string' && value.trim() !== '') {
      return value.trim();
    }
  }
  return env.url.trim();
}

/** Where the active Settings surface lives: this machine or a connected remote. */
export function resolveSettingsEnvContext(): SettingsEnvContext {
  const env = useEnvironmentsStore().activeEnvironment();
  const isLocal = isLocalEnv();
  return {
    isLocal,
    machineName: isLocal ? 'This machine' : env?.name?.trim() || 'Remote',
    address: readEnvAddress(env),
  };
}

function envContext(): SettingsEnvContext {
  return resolveSettingsEnvContext();
}

function localMode(): boolean {
  return envContext().isLocal;
}

/** Small title-bar chip that names the scope of the current Settings pane. */
export function SettingsScopeBadge(props: { readonly scope: SettingsScope }): JSX.Element {
  const [local] = splitProps(props, ['scope']);
  // Environment and remote-scoped panes both act on the active machine; only `local` panes are
  // pinned to this device.
  const onMachine = (): boolean => local.scope === 'environment' || local.scope === 'remote';

  const variant = (): BadgeVariant => {
    if (localMode()) {
      return 'neutral';
    }
    return onMachine() ? 'info' : 'warning';
  };
  const icon = (): string => {
    if (localMode()) {
      return 'i-mdi-laptop';
    }
    return onMachine() ? 'i-mdi-server-network' : 'i-mdi-laptop';
  };
  const label = (): string => {
    if (localMode()) {
      return onMachine() ? 'Local · This machine' : 'Local · This device';
    }
    return onMachine() ? `Remote · ${envContext().machineName}` : 'Local only · This device';
  };

  return (
    <Badge data-testid="settings-scope-badge" variant={variant()} dot={!localMode() && onMachine()}>
      <span class={cn(icon(), 'size-3.5 shrink-0')} aria-hidden="true" />
      <span>{label()}</span>
    </Badge>
  );
}

/** Compact sidebar target indicator: which machine or remote the app is talking to. */
export function SettingsInstanceCard(props: {
  readonly onOpenEnvironments: () => void;
}): JSX.Element {
  const [local] = splitProps(props, ['onOpenEnvironments']);

  return (
    <Button
      variant="outline"
      size="sm"
      data-testid="settings-active-instance"
      aria-label="Active instance — open Environments"
      onClick={() => local.onOpenEnvironments()}
      class="h-auto w-full items-center justify-start gap-2 rounded-card px-2.5 py-2 text-left"
    >
      <span
        class={cn(
          envContext().isLocal ? 'i-mdi-laptop' : 'i-mdi-server-network',
          'size-4 shrink-0 text-muted',
        )}
        aria-hidden="true"
      />
      <span class="flex min-w-0 flex-1 flex-col items-start gap-0.5">
        <span class="w-full truncate text-body-strong text-fg">{envContext().machineName}</span>
        <Show when={!envContext().isLocal && envContext().address !== ''}>
          <TruncateTooltip
            title={envContext().address}
            triggerClass="w-full truncate font-mono text-meta text-muted"
          >
            {envContext().address}
          </TruncateTooltip>
        </Show>
      </span>
      <Badge
        variant={envContext().isLocal ? 'neutral' : 'info'}
        dot={!envContext().isLocal}
        class="shrink-0"
      >
        {envContext().isLocal ? 'Local' : 'Remote'}
      </Badge>
    </Button>
  );
}

/** Top-of-column banner that keeps remote/local scope explicit on every pane. */
export function SettingsScopeBanner(props: {
  readonly section: SectionMeta;
  readonly onOpenEnvironments: () => void;
}): JSX.Element {
  const [local] = splitProps(props, ['section', 'onOpenEnvironments']);
  const showsEnvironment = (): boolean =>
    !envContext().isLocal &&
    (local.section.scope === 'environment' || local.section.scope === 'remote');
  const showsLocal = (): boolean =>
    !envContext().isLocal &&
    local.section.scope === 'local' &&
    local.section.id !== 'this-machine' &&
    local.section.id !== 'environments';

  return (
    <Show when={showsEnvironment() || showsLocal()}>
      <div
        role="status"
        data-testid="settings-scope-banner"
        class="surface-banner mb-6 flex flex-wrap items-center gap-3 rounded-floating px-4 py-3 text-body text-fg"
      >
        <Show
          when={showsEnvironment()}
          fallback={
            <>
              <span class="i-mdi-laptop size-4 shrink-0 text-muted" aria-hidden="true" />
              <span class="min-w-0 flex-1">
                {`Local to this device — changes here do not affect ${envContext().machineName}.`}
              </span>
            </>
          }
        >
          <span class="i-mdi-server-network size-4 shrink-0 text-accent-text" aria-hidden="true" />
          <div class="min-w-0 flex-1">
            <p class="text-body text-fg">{`Viewing remote settings on ${envContext().machineName}`}</p>
            <Show when={envContext().address !== ''}>
              <p class="mt-0.5 truncate font-mono text-meta text-muted">{envContext().address}</p>
            </Show>
          </div>
          <Button variant="secondary" size="sm" onClick={() => local.onOpenEnvironments()}>
            Switch
          </Button>
        </Show>
      </div>
    </Show>
  );
}
