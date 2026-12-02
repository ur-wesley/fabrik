import { For, onMount, Show, type JSX } from 'solid-js';
import type { ConnectedDevice } from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';
import { Tooltip } from '../../components/ui/tooltip';
import { isLocalEnv } from '../../lib/api/env-runtime';
import { useEnvironmentsStore } from './use-environments';

/** "1 connected" or "2 connected". */
export function connectedLabel(count: number): string {
  return count === 1 ? '1 connected' : `${String(count)} connected`;
}

/** The hover and focus tooltip body: each connected device by name, with its address in muted text. */
export function ConnectedDeviceList(props: {
  readonly devices: () => readonly ConnectedDevice[];
}): JSX.Element {
  return (
    <ul class="flex flex-col gap-0.5" data-testid="connected-device-list">
      <For each={props.devices()}>
        {(device) => (
          <li class="flex min-w-0 items-baseline gap-2">
            <span class="truncate">{device.name}</span>
            <span class="shrink-0 font-mono text-2xs text-muted">{device.ip}</span>
          </li>
        )}
      </For>
    </ul>
  );
}

/**
 * Footer indicator for "This machine" sharing: how many devices are connected right now. It shows only on
 * the local environment while sharing runs and at least one device is connected. Clicking it calls
 * onOpenSettings, which opens Settings → This machine.
 */
export function ConnectedDevicesIndicator(props: {
  readonly onOpenSettings: () => void;
}): JSX.Element {
  const store = useEnvironmentsStore();
  onMount(() => {
    if (store.shareState() === null) {
      void store.refreshShare();
    }
  });

  const connected = (): readonly ConnectedDevice[] => store.shareState()?.connected ?? [];
  const visible = (): boolean =>
    isLocalEnv() && store.shareState()?.running === true && connected().length > 0;

  return (
    <Show when={visible()}>
      <Tooltip
        triggerAs="button"
        triggerClass="inline-flex h-5 shrink-0 items-center gap-1 rounded-control px-1 text-dense text-muted hover:text-accent-fg focus-visible:outline-hidden focus-visible:ring-1 focus-visible:ring-accent"
        content={<ConnectedDeviceList devices={connected} />}
        triggerProps={{
          type: 'button',
          'data-testid': 'connected-devices',
          onClick: () => props.onOpenSettings(),
        }}
      >
        <span class="i-mdi-lan-connect size-3.5 shrink-0" aria-hidden="true" />
        <span class="whitespace-nowrap tabular-nums tnum">
          {connectedLabel(connected().length)}
        </span>
      </Tooltip>
    </Show>
  );
}
