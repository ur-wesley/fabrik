import { createEffect, Show, type JSX } from 'solid-js';
import { Capability } from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';
import { FastTip } from '../../components/ui/action-tooltip';
import { Button } from '../../components/ui/button';
import { PopoverRoot, PopoverTrigger } from '../../components/ui/popover';
import { StatusDot } from '../../components/ui/status-dot';
import { isLocalEnv } from '../../lib/api/env-runtime';
import { cn } from '../../lib/utils';
import { usePortsStore } from '../../stores/ports-store';
import { useRemotePermissions } from '../environments/use-remote-permissions';
import { PortsPopover } from './ports-popover';

/** Footer pill that opens the Ports popover on a remote machine with port forwarding allowed. */
export function PortsPill(): JSX.Element {
  const perms = useRemotePermissions();
  const store = usePortsStore();
  const enabled = (): boolean => !isLocalEnv() && perms.can(Capability.CapPortForward);
  const activeCount = (): number => store.forwards().length;
  const detectedCount = (): number => store.remotePorts().length;

  createEffect(() => {
    if (enabled()) {
      void store.refresh();
    }
  });

  return (
    <Show when={enabled()}>
      <PopoverRoot placement="top-start" gutter={6} flip fitViewport overflowPadding={8}>
        <FastTip label="Forwarded Ports" triggerClass="shrink-0">
          <PopoverTrigger
            as={Button}
            variant={activeCount() > 0 ? 'secondary' : 'ghost'}
            size="sm"
            data-testid="footer-ports-toggle"
            aria-label="Forwarded Ports"
            class="h-5 shrink-0 gap-1.5 px-1.5 py-0 text-dense"
          >
            <span class="i-mdi-lan-connect size-3.5 shrink-0 text-muted" aria-hidden="true" />
            <Show when={activeCount() > 0}>
              <StatusDot
                tone={store.connected() ? 'success' : 'neutral'}
                label={store.connected() ? 'Port forwarding active' : 'Environment offline'}
                pulse={store.connected()}
              />
            </Show>
            <span>Ports</span>
            <Show
              when={activeCount() > 0}
              fallback={
                <Show when={detectedCount() > 0}>
                  <span class="font-mono tabular-nums tnum text-muted">{detectedCount()}</span>
                </Show>
              }
            >
              <span
                class={cn(
                  'font-mono tabular-nums tnum',
                  store.connected() ? 'text-success' : 'text-muted',
                )}
              >
                {activeCount()}
              </span>
            </Show>
          </PopoverTrigger>
        </FastTip>
        <PortsPopover />
      </PopoverRoot>
    </Show>
  );
}
