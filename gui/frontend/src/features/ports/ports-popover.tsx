import { createMemo, createSignal, For, Show, type JSX } from 'solid-js';
import { Badge } from '../../components/ui/badge';
import { Button } from '../../components/ui/button';
import { EmptyState } from '../../components/ui/empty-state';
import { IconButton } from '../../components/ui/icon-button';
import { Input } from '../../components/ui/input';
import {
  PopoverBody,
  PopoverContent,
  PopoverFooter,
  PopoverHeader,
} from '../../components/ui/popover';
import { StatusDot } from '../../components/ui/status-dot';
import { Switch } from '../../components/ui/switch';
import { isNoVncForward, usePortsStore } from '../../stores/ports-store';

const MIN_PORT = 1;
const MAX_PORT = 65535;

/** Parses a port field: digits only, 1..65535. Returns null when invalid. */
function parsePort(raw: string): number | null {
  const trimmed = raw.trim();
  if (!/^\d+$/.test(trimmed)) {
    return null;
  }
  const value = Number(trimmed);
  if (!Number.isInteger(value) || value < MIN_PORT || value > MAX_PORT) {
    return null;
  }
  return value;
}

/** Header, active forwards, detected ports, a manual form and the auto-forward toggle. */
export function PortsPopover(): JSX.Element {
  const store = usePortsStore();
  const [remoteDraft, setRemoteDraft] = createSignal('');
  const [localDraft, setLocalDraft] = createSignal('');
  const [formError, setFormError] = createSignal<string | null>(null);
  // One manual request at a time, so a double click or Enter repeat cannot send two forwards.
  const [submitting, setSubmitting] = createSignal(false);

  const detected = createMemo(() => {
    const forwarded = new Set(store.forwards().map((item) => item.remote_port));
    return store.remotePorts().filter((port) => !forwarded.has(port.port));
  });

  const isEmpty = (): boolean => store.forwards().length === 0 && detected().length === 0;

  const submitManual = (): void => {
    if (submitting()) {
      return;
    }
    const remote = parsePort(remoteDraft());
    if (remote === null) {
      setFormError('Enter a remote port between 1 and 65535');
      return;
    }
    const localRaw = localDraft().trim();
    const local = localRaw === '' ? 0 : parsePort(localRaw);
    if (local === null) {
      setFormError('Enter a local port between 1 and 65535, or leave it blank');
      return;
    }
    setFormError(null);
    setSubmitting(true);
    void store
      .forward(remote, local)
      .then((accepted) => {
        // A failed forward keeps the drafts so the user can correct and retry.
        if (accepted) {
          setRemoteDraft('');
          setLocalDraft('');
        }
      })
      .finally(() => {
        setSubmitting(false);
      });
  };

  return (
    <PopoverContent size="lg">
      <PopoverHeader
        title="Forwarded Ports"
        description="Listening ports on the remote machine, available on your localhost"
        actions={
          <IconButton
            icon="i-mdi-refresh"
            label="Refresh ports"
            size="sm"
            disabled={store.loading()}
            onClick={() => void store.refresh()}
          />
        }
      />
      <PopoverBody>
        <Show when={store.error()}>
          {(message) => (
            <p role="alert" class="m-0 text-meta text-danger">
              {message()}
            </p>
          )}
        </Show>

        <Show when={store.forwards().length > 0}>
          <section class="flex flex-col gap-1">
            <p class="m-0 text-label">Active forwards</p>
            <For each={store.forwards()}>
              {(forward) => {
                const failed = (): boolean => (forward.last_error ?? '').trim() !== '';
                return (
                  <div
                    data-testid={`forward-${forward.remote_port}`}
                    class="flex items-center gap-2 rounded-card border border-line-subtle bg-card px-2 py-1.5"
                  >
                    <StatusDot
                      tone={failed() ? 'danger' : 'success'}
                      label={failed() ? 'Forward error' : 'Forward active'}
                      pulse={!failed()}
                    />
                    <div class="flex min-w-0 flex-1 flex-col">
                      <div class="flex flex-wrap items-center gap-1.5 text-code text-fg">
                        <span>:{forward.remote_port}</span>
                        <span class="text-muted" aria-hidden="true">
                          →
                        </span>
                        <span>127.0.0.1:{forward.local_port}</span>
                        <Show when={(forward.label ?? '').trim() !== ''}>
                          <Badge variant="neutral">{forward.label}</Badge>
                        </Show>
                        <Show when={isNoVncForward(forward)}>
                          <Badge variant="info" title="Copied URL points at /vnc.html">
                            noVNC · /vnc.html
                          </Badge>
                        </Show>
                      </div>
                      <Show when={failed()}>
                        <span class="text-meta text-danger">{forward.last_error}</span>
                      </Show>
                    </div>
                    <div class="flex shrink-0 items-center gap-0.5">
                      <IconButton
                        icon="i-mdi-open-in-new"
                        label={`Open port ${forward.remote_port} in browser`}
                        size="sm"
                        onClick={() => void store.openInBrowser(forward.remote_port)}
                      />
                      <IconButton
                        icon="i-mdi-content-copy"
                        label={`Copy URL for port ${forward.remote_port}`}
                        size="sm"
                        onClick={() => void store.copyUrl(forward.remote_port)}
                      />
                      <IconButton
                        icon="i-mdi-close"
                        label={`Stop forwarding port ${forward.remote_port}`}
                        size="sm"
                        variant="danger"
                        disabled={store.isPending(forward.remote_port)}
                        onClick={() => void store.stop(forward.remote_port)}
                      />
                    </div>
                  </div>
                );
              }}
            </For>
          </section>
        </Show>

        <Show when={detected().length > 0}>
          <section class="flex flex-col gap-1">
            <p class="m-0 text-label">Detected on remote</p>
            <For each={detected()}>
              {(port) => (
                <div
                  data-testid={`detected-port-${port.port}`}
                  class="flex items-center gap-2 rounded-card border border-line-subtle bg-card px-2 py-1.5"
                >
                  <span class="i-mdi-lan size-4 shrink-0 text-muted" aria-hidden="true" />
                  <div class="flex min-w-0 flex-1 items-center gap-2">
                    <span class="text-code text-fg">:{port.port}</span>
                    <Show when={port.process.trim() !== ''}>
                      <span class="truncate text-meta text-muted">{port.process}</span>
                    </Show>
                  </div>
                  <Button
                    variant="outline"
                    size="sm"
                    disabled={store.isPending(port.port)}
                    onClick={() => void store.forward(port.port, 0, port.process)}
                  >
                    {store.isPending(port.port) ? 'Forwarding…' : 'Forward'}
                  </Button>
                </div>
              )}
            </For>
          </section>
        </Show>

        <Show when={isEmpty()}>
          <EmptyState
            variant="compact"
            icon="i-mdi-lan-disconnect"
            title="No listening ports"
            hint="Ports detected on the remote and your forwards appear here."
          />
        </Show>

        <form
          class="flex flex-col gap-1 border-t border-line pt-2"
          onSubmit={(event) => {
            event.preventDefault();
            submitManual();
          }}
        >
          <p class="m-0 text-label">Forward a port</p>
          <div class="flex items-center gap-1.5">
            <Input
              type="number"
              aria-label="Remote port"
              placeholder="Remote"
              min={MIN_PORT}
              max={MAX_PORT}
              value={remoteDraft()}
              onInput={(event) => setRemoteDraft(event.currentTarget.value)}
              class="w-24"
            />
            <Input
              type="number"
              aria-label="Local port (optional)"
              placeholder="Local (optional)"
              min={MIN_PORT}
              max={MAX_PORT}
              value={localDraft()}
              onInput={(event) => setLocalDraft(event.currentTarget.value)}
              class="w-32"
            />
            <Button type="submit" variant="primary" size="sm" disabled={submitting()}>
              {submitting() ? 'Forwarding…' : 'Forward'}
            </Button>
          </div>
          <Show when={formError()}>
            {(message) => (
              <p role="alert" class="m-0 text-meta text-danger">
                {message()}
              </p>
            )}
          </Show>
        </form>
      </PopoverBody>
      <PopoverFooter class="items-center justify-between">
        <Switch
          size="sm"
          label="Auto-forward detected ports"
          checked={store.autoForward()}
          onChange={(value) => store.setAutoForward(value)}
        />
      </PopoverFooter>
    </PopoverContent>
  );
}
