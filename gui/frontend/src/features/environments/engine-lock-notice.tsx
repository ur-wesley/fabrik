import { createSignal, For, onMount, Show, type JSX } from 'solid-js';
import { toast } from 'solid-sonner';
import type { LockInfo } from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';
import { Button } from '../../components/ui/button';
import { StatusDot } from '../../components/ui/status-dot';
import { isLocalEnv, setActiveEnv } from '../../lib/api/env-runtime';
import { ShareService } from '../../lib/api/services.gen';
import { AddEnvironmentForm } from './add-environment-form';
import { formatClock } from './env-format';
import { envStatusLabel, envStatusTone } from './env-status';
import { focusPrimary, trapTab } from './env-modal-focus';
import { useEnvironmentsStore } from './use-environments';
import { glassSurfaceClass } from '../../components/ui/glass-surface';

export interface EngineLockNoticeProps {
  /** Closes the window. */
  readonly onQuit: () => void;
}

async function readEngineLock(): Promise<LockInfo | null> {
  try {
    return await ShareService.EngineLockConflict();
  } catch {
    // Browser preview or a backend without the lock service: there is no conflict to report.
    return null;
  }
}

function lockMessage(lock: LockInfo): string {
  return `Another Fabrik engine is already running on this machine (${lock.kind} pid ${lock.pid}, since ${formatClock(lock.since)}). Local work is disabled to protect your data. Stop it, or connect to it as an environment.`;
}

/**
 * Startup check for a second engine on this machine. While the local engine is active the
 * dialog blocks the app and cannot be dismissed: the only way out is to connect to a remote
 * environment (picked and paired inside the dialog) or to quit. With a remote active it only
 * adds a small notice.
 */
export function EngineLockNotice(props: EngineLockNoticeProps): JSX.Element {
  const store = useEnvironmentsStore();
  const [lock, setLock] = createSignal<LockInfo | null>(null);
  const [showRemotes, setShowRemotes] = createSignal(false);
  const [switchingTo, setSwitchingTo] = createSignal<string | null>(null);

  onMount(() => {
    void readEngineLock().then(setLock);
    void store.refresh();
  });

  const blocking = (): LockInfo | null => (isLocalEnv() ? lock() : null);
  const notice = (): LockInfo | null => (isLocalEnv() ? null : lock());
  const remotes = (): ReturnType<typeof store.environments> =>
    store.environments().filter((env) => !env.local);

  const connect = (id: string): void => {
    setSwitchingTo(id);
    setActiveEnv(id).catch((error: unknown) => {
      setSwitchingTo(null);
      toast.error(`Could not connect: ${error instanceof Error ? error.message : String(error)}`);
    });
  };

  return (
    <>
      <Show when={blocking()}>
        {(info) => {
          let root: HTMLElement | undefined;
          onMount(() => {
            if (root !== undefined) {
              focusPrimary(root);
            }
          });
          return (
            <div
              data-testid="engine-lock-dialog"
              class="fixed inset-0 z-50 flex items-center justify-center bg-base/80 p-4 backdrop-blur-sm"
            >
              <section
                ref={(el) => {
                  root = el;
                }}
                role="alertdialog"
                aria-modal="true"
                aria-labelledby="engine-lock-title"
                onKeyDown={(event) => {
                  if (root !== undefined) {
                    trapTab(event, root);
                  }
                }}
                class={glassSurfaceClass({
                  variant: 'dialog',
                  class:
                    'flex max-h-[88vh] w-[min(34rem,94vw)] flex-col gap-4 overflow-y-auto p-6 text-fg',
                })}
              >
                <div class="flex items-start gap-3">
                  <span
                    class="i-mdi-alert-outline mt-0.5 size-5 shrink-0 text-danger"
                    aria-hidden="true"
                  />
                  <div class="min-w-0">
                    <h2 id="engine-lock-title" class="text-heading text-fg">
                      Engine already running
                    </h2>
                    <p class="mt-1 text-body text-muted">{lockMessage(info())}</p>
                  </div>
                </div>

                <Show when={showRemotes()}>
                  <div class="flex flex-col gap-3 rounded-control border border-line p-3">
                    <p class="text-body-strong text-fg">Connect to a remote environment</p>
                    <Show
                      when={remotes().length > 0}
                      fallback={
                        <p class="text-meta text-muted">
                          No remote environments yet. Add one below.
                        </p>
                      }
                    >
                      <For each={remotes()}>
                        {(env) => (
                          <div class="flex items-center justify-between gap-3">
                            <span class="flex min-w-0 items-center gap-2">
                              <StatusDot tone={envStatusTone(env.status)} />
                              <span class="truncate text-body text-fg">{env.name}</span>
                              <span class="shrink-0 text-meta text-muted">
                                {envStatusLabel(env.status)}
                              </span>
                            </span>
                            <Button
                              variant="outline"
                              size="sm"
                              disabled={switchingTo() !== null}
                              onClick={() => connect(env.id)}
                            >
                              Connect
                            </Button>
                          </div>
                        )}
                      </For>
                    </Show>
                    <AddEnvironmentForm />
                  </div>
                </Show>

                <div class="flex flex-wrap justify-end gap-2">
                  <Button variant="ghost" size="sm" onClick={() => props.onQuit()}>
                    Quit
                  </Button>
                  <Button
                    variant="primary"
                    size="sm"
                    data-primary
                    onClick={() => setShowRemotes(true)}
                  >
                    Use a remote environment
                  </Button>
                </div>
              </section>
            </div>
          );
        }}
      </Show>
      <Show when={notice()}>
        {(info) => (
          <div
            role="status"
            data-testid="engine-lock-notice"
            class="surface-banner mx-4 mt-3 flex shrink-0 items-center gap-3 rounded-floating border-line bg-warning-bg px-3 py-2 text-body text-fg"
          >
            <span class="i-mdi-alert-outline size-4 shrink-0 text-warning" aria-hidden="true" />
            <span>{lockMessage(info())}</span>
          </div>
        )}
      </Show>
    </>
  );
}
