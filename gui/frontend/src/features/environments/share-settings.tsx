import { messageOf } from '../../lib/error-message';
import { Suspense, createSignal, For, lazy, onCleanup, onMount, Show, type JSX } from 'solid-js';
import { toast } from 'solid-sonner';
import type { ShareState } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import type { PublicDevice } from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';
import { Badge } from '../../components/ui/badge';
import { Button } from '../../components/ui/button';
import {
  Dialog,
  DialogBody,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '../../components/ui/dialog';
import { IconButton } from '../../components/ui/icon-button';
import { Input } from '../../components/ui/input';
import { SelectField } from '../../components/ui/select';
import { Switch } from '../../components/ui/switch';
import { isLocalEnv } from '../../lib/api/env-runtime';
import { LOCAL_ONLY_TOOLTIP } from '../../lib/local-only';
import { ShareService } from '../../lib/api/services.gen';
import {
  GroupLabel,
  PaneTitle,
  SettingCard,
  SettingRow,
  sectionById,
} from '../settings/settings-ui';
import { copyToClipboard } from './env-clipboard';
import { formatRelativeTime, shortFingerprint } from './env-format';
import { DevicePermissionsDialog } from './device-permissions-dialog';
import { presetLabel, presetOf } from './permission-presets';
import { useEnvironmentsStore } from './use-environments';

// The pairing dialog pulls `qrcode`; only fetch it once the user asks to pair a device.
const LazyPairDeviceDialog = lazy(() =>
  import('./pair-device-dialog').then((m) => ({ default: m.PairDeviceDialog })),
);

// Host sharing always configures the machine running this engine, so a remote environment can read
// it but never change it. Local stays unrestricted.
function hostLocked(): boolean {
  return !isLocalEnv();
}

function hostTitle(): string | undefined {
  return hostLocked() ? LOCAL_ONLY_TOOLTIP : undefined;
}

/** Settings → This machine: share this engine, its folders and terminal access, and paired devices. */
export function ShareSettingsPane(): JSX.Element {
  const store = useEnvironmentsStore();
  const [suggested, setSuggested] = createSignal<readonly string[]>([]);
  const [chosenAddr, setChosenAddr] = createSignal('');
  const [customAddr, setCustomAddr] = createSignal('');
  const [devices, setDevices] = createSignal<readonly PublicDevice[]>([]);
  const [newRoot, setNewRoot] = createSignal('');
  const [pairOpen, setPairOpen] = createSignal(false);
  const [revokeTarget, setRevokeTarget] = createSignal<PublicDevice | null>(null);
  const [revoking, setRevoking] = createSignal(false);
  const [permissionsTarget, setPermissionsTarget] = createSignal<PublicDevice | null>(null);

  const share = (): ShareState | null => store.shareState();
  const running = (): boolean => share()?.running === true;
  const roots = (): readonly string[] => share()?.roots ?? [];
  // Discovery is wanted but its UDP port is taken, typically by another Fabrik on this machine.
  const discoveryUnavailable = (): boolean =>
    running() && share()?.discovery === true && share()?.discovery_active !== true;
  const addrToUse = (): string => (customAddr().trim() !== '' ? customAddr().trim() : chosenAddr());

  const addrOptions = (): { value: string; label: string }[] =>
    suggested().map((addr) => ({ value: addr, label: addr }));

  // Late replies from an earlier request (or from an unmounted pane) must not overwrite state.
  let disposed = false;
  let devicesSeq = 0;
  let addrsSeq = 0;

  onCleanup(() => {
    disposed = true;
  });

  const refreshDevices = async (): Promise<void> => {
    const seq = ++devicesSeq;
    try {
      const list = await ShareService.ListDevices();
      if (disposed || seq !== devicesSeq) {
        return;
      }
      setDevices(list ?? []);
    } catch (error) {
      if (disposed || seq !== devicesSeq) {
        return;
      }
      toast.error(`Could not load paired devices: ${messageOf(error)}`);
    }
  };

  onMount(() => {
    void store.refreshShare();
    void refreshDevices();
    const seq = ++addrsSeq;
    ShareService.SuggestedAddrs()
      .then((addrs) => {
        if (disposed || seq !== addrsSeq) {
          return;
        }
        const list = addrs ?? [];
        setSuggested(list);
        if (chosenAddr() === '' && list.length > 0) {
          setChosenAddr(list[0] ?? '');
        }
      })
      .catch(() => {
        // No suggestions: the custom address field still works.
      });
  });

  const applyShareResult = (next: ShareState): void => {
    store.setShareState(next);
  };

  const handleToggleSharing = (enabled: boolean): void => {
    ShareService.SetSharing(enabled, addrToUse())
      .then(applyShareResult)
      .catch((error: unknown) => {
        toast.error(`Could not change sharing: ${messageOf(error)}`);
      });
  };

  const handleToggleTerminal = (on: boolean): void => {
    ShareService.SetShareTerminal(on)
      .then(applyShareResult)
      .catch((error: unknown) => {
        toast.error(`Could not change terminal access: ${messageOf(error)}`);
      });
  };

  const handleTogglePortForward = (on: boolean): void => {
    ShareService.SetSharePortForward(on)
      .then(applyShareResult)
      .catch((error: unknown) => {
        toast.error(`Could not change port forwarding: ${messageOf(error)}`);
      });
  };

  const handleToggleDiscovery = (on: boolean): void => {
    ShareService.SetShareDiscovery(on)
      .then(applyShareResult)
      .catch((error: unknown) => {
        toast.error(`Could not change discovery: ${messageOf(error)}`);
      });
  };

  const saveRoots = (next: string[]): void => {
    ShareService.SetShareRoots(next)
      .then(applyShareResult)
      .catch((error: unknown) => {
        toast.error(`Could not update shared folders: ${messageOf(error)}`);
      });
  };

  const handleAddRoot = (): void => {
    const root = newRoot().trim();
    if (root === '') {
      return;
    }
    if (roots().includes(root)) {
      setNewRoot('');
      return;
    }
    setNewRoot('');
    saveRoots([...roots(), root]);
  };

  // The dialog stays open, with its button disabled, until the revoke call settles.
  const confirmRevoke = (): void => {
    const device = revokeTarget();
    if (device === null || revoking()) {
      return;
    }
    setRevoking(true);
    ShareService.RevokeDevice(device.id)
      .then(() => {
        setRevokeTarget(null);
        return refreshDevices();
      })
      .catch((error: unknown) => {
        toast.error(`Could not revoke ${device.name}: ${messageOf(error)}`);
      })
      .finally(() => {
        setRevoking(false);
      });
  };

  return (
    <section data-testid="settings-this-machine">
      <PaneTitle
        section={sectionById('this-machine')}
        actions={
          <Button
            variant="outline"
            size="sm"
            disabled={!running() || hostLocked()}
            title={hostTitle()}
            onClick={() => setPairOpen(true)}
          >
            Pair a device
          </Button>
        }
      />

      <Show when={!isLocalEnv()}>
        <p
          role="status"
          class="surface-banner mb-6 rounded-floating border-line bg-warning-bg px-4 py-3 text-body text-fg"
        >
          Sharing settings apply to this machine. Switch to This machine to change them.
        </p>
      </Show>

      <Show when={share()?.error}>
        {(message) => (
          <p
            role="alert"
            class="surface-banner mb-6 rounded-floating border-danger/40 bg-danger-bg px-4 py-3 text-body text-danger"
          >
            {message()}
          </p>
        )}
      </Show>

      <GroupLabel>Sharing</GroupLabel>
      <SettingCard class="mb-6">
        <SettingRow
          label="Share this machine"
          hint="Lets paired Fabrik clients connect to this engine"
        >
          <span class="inline-flex shrink-0" title={hostTitle()}>
            <Switch
              checked={share()?.enabled === true}
              disabled={hostLocked()}
              onChange={handleToggleSharing}
              aria-label="Share this machine"
            />
          </span>
        </SettingRow>

        <SettingRow
          label="Address"
          hint="Used the next time sharing starts"
          searchKeywords="address bind ip interface lan"
        >
          <SelectField
            aria-label="Share address"
            class="w-56"
            value={chosenAddr()}
            options={addrOptions()}
            disabled={hostLocked()}
            title={hostTitle()}
            onChange={setChosenAddr}
          />
        </SettingRow>

        <SettingRow
          label="Custom address"
          hint="IP, or host:port to pin a port; overrides the address above"
        >
          <Input
            aria-label="Custom share address"
            placeholder="192.168.1.20:7443"
            value={customAddr()}
            disabled={hostLocked()}
            title={hostTitle()}
            onInput={(event) => setCustomAddr(event.currentTarget.value)}
            class="h-8 w-56 text-body"
          />
        </SettingRow>

        <Show when={running()}>
          <SettingRow label="Address in use" hint="Give this to the other device">
            <code class="text-code text-fg">{share()?.url}</code>
          </SettingRow>
          <SettingRow label="Fingerprint" hint="Compare with the other device before trusting it">
            <div class="flex items-center gap-1.5">
              <code class="text-code text-fg" title={share()?.fingerprint}>
                {shortFingerprint(share()?.fingerprint ?? '')}
              </code>
              <IconButton
                icon="i-mdi-content-copy"
                label="Copy fingerprint"
                size="sm"
                onClick={() => copyToClipboard(share()?.fingerprint ?? '', 'fingerprint')}
              />
            </div>
          </SettingRow>
        </Show>

        <SettingRow
          label="Terminal access"
          hint="Allow paired devices to open terminals on this machine"
        >
          <span class="inline-flex shrink-0" title={hostTitle()}>
            <Switch
              checked={share()?.terminal === true}
              disabled={hostLocked()}
              onChange={handleToggleTerminal}
              aria-label="Allow terminal access"
            />
          </span>
        </SettingRow>

        <SettingRow
          label="Port forwarding"
          hint="Allow paired devices to forward listening ports to their localhost"
        >
          <span class="inline-flex shrink-0" title={hostTitle()}>
            <Switch
              checked={share()?.port_forward === true}
              disabled={hostLocked()}
              onChange={handleTogglePortForward}
              aria-label="Allow port forwarding"
            />
          </span>
        </SettingRow>

        <SettingRow
          label="Let other machines find this one"
          hint="Answers discovery probes on the LAN and Tailscale (UDP port 7421)"
        >
          <div class="flex flex-col items-end gap-1">
            <span class="inline-flex shrink-0" title={hostTitle()}>
              <Switch
                checked={share()?.discovery === true}
                disabled={hostLocked()}
                onChange={handleToggleDiscovery}
                aria-label="Let other machines find this one"
              />
            </span>
            <Show when={discoveryUnavailable()}>
              <span role="status" class="text-meta text-muted">
                Discovery unavailable (port 7421 in use)
              </span>
            </Show>
          </div>
        </SettingRow>
      </SettingCard>

      <GroupLabel>Shared folders</GroupLabel>
      <SettingCard class="mb-6">
        <div class="flex flex-col gap-2 px-4 py-3">
          <Show
            when={roots().length > 0}
            fallback={<p class="text-meta text-muted">No folders shared yet.</p>}
          >
            <For each={roots()}>
              {(root) => (
                <div class="flex items-center justify-between gap-2">
                  <code class="min-w-0 truncate text-code text-fg">{root}</code>
                  <IconButton
                    icon="i-mdi-close"
                    label={`Stop sharing ${root}`}
                    size="sm"
                    disabled={hostLocked()}
                    title={hostTitle()}
                    onClick={() => saveRoots(roots().filter((item) => item !== root))}
                  />
                </div>
              )}
            </For>
          </Show>
          <div class="flex items-center gap-2 pt-1">
            <Input
              aria-label="Shared folder path"
              placeholder="C:\\path\\to\\folder"
              value={newRoot()}
              disabled={hostLocked()}
              title={hostTitle()}
              onInput={(event) => setNewRoot(event.currentTarget.value)}
              class="h-8 min-w-0 flex-1 text-body"
            />
            <Button
              variant="outline"
              size="sm"
              disabled={hostLocked()}
              title={hostTitle()}
              onClick={handleAddRoot}
            >
              Add folder
            </Button>
          </div>
        </div>
      </SettingCard>

      <GroupLabel>Paired devices</GroupLabel>
      <SettingCard>
        <Show
          when={devices().length > 0}
          fallback={<p class="px-4 py-3 text-meta text-muted">No devices paired yet.</p>}
        >
          <For each={devices()}>
            {(device) => (
              <div class="flex flex-wrap items-center justify-between gap-3 border-b border-line px-4 py-3 last:border-b-0">
                <div class="min-w-0">
                  <div class="flex flex-wrap items-center gap-2">
                    <span class="text-body-strong text-fg">{device.name}</span>
                    <Badge variant="neutral">
                      {presetLabel(
                        presetOf(device.permissions.caps, device.permissions.all_projects),
                      )}
                    </Badge>
                  </div>
                  <div class="text-meta text-muted">
                    Last seen {formatRelativeTime(device.last_seen_at)}
                    {device.last_ip !== '' ? ` · ${device.last_ip}` : ''}
                  </div>
                </div>
                <div class="flex items-center gap-1">
                  <Button
                    variant="ghost"
                    size="sm"
                    disabled={hostLocked()}
                    title={hostTitle()}
                    onClick={() => setPermissionsTarget(device)}
                  >
                    Edit permissions
                  </Button>
                  <Button
                    variant="ghost"
                    size="sm"
                    disabled={hostLocked()}
                    title={hostTitle()}
                    onClick={() => setRevokeTarget(device)}
                  >
                    Revoke
                  </Button>
                </div>
              </div>
            )}
          </For>
        </Show>
      </SettingCard>

      <Show when={pairOpen()}>
        <Suspense fallback={null}>
          <LazyPairDeviceDialog open={pairOpen()} onOpenChange={setPairOpen} />
        </Suspense>
      </Show>

      <DevicePermissionsDialog
        device={permissionsTarget()}
        onClose={() => setPermissionsTarget(null)}
        onSaved={(updated) => {
          setDevices((list) => list.map((item) => (item.id === updated.id ? updated : item)));
        }}
      />

      <Dialog
        open={revokeTarget() !== null}
        onOpenChange={(open) => {
          if (!open && !revoking()) {
            setRevokeTarget(null);
          }
        }}
      >
        <DialogContent size="sm">
          <DialogHeader>
            <DialogTitle>Revoke {revokeTarget()?.name ?? 'device'}?</DialogTitle>
          </DialogHeader>
          <DialogBody>
            <DialogDescription>
              The device loses access immediately and must pair again to connect.
            </DialogDescription>
          </DialogBody>
          <DialogFooter>
            <Button
              variant="ghost"
              size="sm"
              disabled={revoking()}
              onClick={() => setRevokeTarget(null)}
            >
              Cancel
            </Button>
            <Button variant="danger" size="sm" disabled={revoking()} onClick={confirmRevoke}>
              Revoke
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </section>
  );
}
