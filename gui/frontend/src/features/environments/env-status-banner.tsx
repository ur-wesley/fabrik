import { createSignal, onMount, Show, type JSX } from 'solid-js';
import { toast } from 'solid-sonner';
import type { EnvironmentView } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import { Button } from '../../components/ui/button';
import { isActiveEnvUncertain, setActiveEnv } from '../../lib/api/env-runtime';
import { useCliStatusStore } from '../../stores/cli-status-store';
import { requestEnvironmentsPaneOnStart } from './env-pending-pane';
import { focusPrimary, trapTab } from './env-modal-focus';
import { blockingCopyFor, isTerminalEnvStatus, isTransientEnvStatus } from './env-status';
import { forgetEnvironment, useEnvironmentsStore } from './use-environments';
import { glassSurfaceClass } from '../../components/ui/glass-surface';

/** The active environment when it is a remote one, otherwise undefined. */
function useActiveRemote(): () => EnvironmentView | undefined {
  const store = useEnvironmentsStore();
  return () => {
    const env = store.activeEnvironment();
    return env !== undefined && !env.local ? env : undefined;
  };
}

function reportError(prefix: string, error: unknown): void {
  toast.error(`${prefix}: ${error instanceof Error ? error.message : String(error)}`);
}

function switchToThisMachine(): void {
  setActiveEnv('local').catch((error: unknown) => {
    reportError('Could not switch to This machine', error);
  });
}

/** Slim notice while the active remote is offline, reconnecting or connecting. */
export function EnvStatusBanner(): JSX.Element {
  const activeRemote = useActiveRemote();
  const [showDetail, setShowDetail] = createSignal(false);
  const transient = (): EnvironmentView | undefined => {
    const env = activeRemote();
    return env !== undefined && isTransientEnvStatus(env.status) ? env : undefined;
  };

  return (
    <Show when={transient()}>
      {(env) => (
        <div
          role="status"
          data-testid="env-status-banner"
          title={env().status_detail === '' ? undefined : env().status_detail}
          class="surface-banner mx-4 mt-3 flex shrink-0 flex-col gap-2 rounded-floating border-line bg-warning-bg px-3 py-2 text-body text-fg"
        >
          <div class="flex items-center gap-3">
            <span
              class="i-mdi-cloud-sync-outline size-4 shrink-0 text-warning"
              aria-hidden="true"
            />
            <span class="min-w-0 flex-1">
              {env().status === 'offline'
                ? `${env().name} is offline — work continues on the server; reconnecting automatically`
                : `Reconnecting to ${env().name}…`}
            </span>
            <Show when={env().status_detail !== ''}>
              <Button
                variant="ghost"
                size="sm"
                class="shrink-0"
                aria-expanded={showDetail()}
                onClick={() => setShowDetail(!showDetail())}
              >
                Details
              </Button>
            </Show>
          </div>
          <Show when={showDetail() && env().status_detail !== ''}>
            <pre class="overflow-x-auto whitespace-pre-wrap break-all font-mono text-meta text-muted">
              {env().status_detail}
            </pre>
          </Show>
        </div>
      )}
    </Show>
  );
}

/** Shown when the startup lookup never answered: the app is on This machine by default. */
export function ActiveEnvUncertainBanner(): JSX.Element {
  return (
    <Show when={isActiveEnvUncertain()}>
      <div
        role="alert"
        data-testid="active-env-uncertain-banner"
        class="surface-banner mx-4 mt-3 flex shrink-0 items-center gap-3 rounded-floating border-line bg-warning-bg px-3 py-2 text-body text-fg"
      >
        <span class="i-mdi-help-circle-outline size-4 shrink-0 text-warning" aria-hidden="true" />
        <span class="min-w-0 flex-1">
          Couldn't confirm which environment is active — showing This machine
        </span>
        <Button variant="secondary" size="sm" onClick={() => window.location.reload()}>
          Retry
        </Button>
      </div>
    </Show>
  );
}

/** Full-content panel for a remote that cannot be used until the user acts on it. */
export function EnvBlockingPanel(): JSX.Element {
  const activeRemote = useActiveRemote();
  const cliStore = useCliStatusStore();
  const [forgetting, setForgetting] = createSignal(false);

  const blocking = (): EnvironmentView | undefined => {
    const env = activeRemote();
    return env !== undefined && isTerminalEnvStatus(env.status) ? env : undefined;
  };

  const handleForgetAndRepair = (env: EnvironmentView): void => {
    if (forgetting()) {
      return;
    }
    setForgetting(true);
    forgetEnvironment(env.id)
      .then(() => {
        // The reload below opens Settings → Environments once the app starts again.
        requestEnvironmentsPaneOnStart();
        // The backend moves the active environment to This machine when the forgotten one was active.
        window.location.reload();
      })
      .catch((error: unknown) => {
        setForgetting(false);
        reportError('Could not forget environment', error);
      });
  };

  return (
    <Show when={blocking()}>
      {(env) => {
        const copy = (): ReturnType<typeof blockingCopyFor> =>
          blockingCopyFor(env().status, env().server_version, cliStore.appVersion());
        let root: HTMLElement | undefined;
        onMount(() => {
          if (root !== undefined) {
            focusPrimary(root);
          }
        });
        return (
          <div
            data-testid="env-blocking-panel"
            class="fixed inset-0 z-50 flex items-center justify-center bg-base/80 p-4 backdrop-blur-sm"
          >
            <section
              ref={(el) => {
                root = el;
              }}
              role="alertdialog"
              aria-modal="true"
              aria-labelledby="env-blocking-title"
              onKeyDown={(event) => {
                if (root !== undefined) {
                  trapTab(event, root);
                }
              }}
              class={glassSurfaceClass({
                variant: 'dialog',
                class: 'flex w-[min(34rem,94vw)] flex-col gap-4 p-6 text-fg',
              })}
            >
              <div class="flex items-start gap-3">
                <span
                  class="i-mdi-alert-outline mt-0.5 size-5 shrink-0 text-danger"
                  aria-hidden="true"
                />
                <div class="min-w-0">
                  <h2 id="env-blocking-title" class="text-heading text-fg">
                    {copy().title}
                  </h2>
                  <p class="mt-1 text-body text-muted">
                    {env().name}: {copy().body}
                  </p>
                  <Show when={env().status_detail !== ''}>
                    <p
                      data-testid="env-status-detail"
                      class="mt-2 break-all font-mono text-meta text-muted"
                    >
                      {`Details: ${env().status_detail}`}
                    </p>
                  </Show>
                </div>
              </div>
              <div class="flex flex-wrap justify-end gap-2">
                <Button
                  variant="secondary"
                  size="sm"
                  disabled={forgetting()}
                  onClick={switchToThisMachine}
                >
                  Switch to This machine
                </Button>
                <Button
                  variant="primary"
                  size="sm"
                  data-primary
                  disabled={forgetting()}
                  onClick={() => handleForgetAndRepair(env())}
                >
                  Forget &amp; re-pair
                </Button>
              </div>
            </section>
          </div>
        );
      }}
    </Show>
  );
}
