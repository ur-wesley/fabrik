import { messageOf } from '../../lib/error-message';
import { For, Show, createEffect, createSignal, onMount, splitProps, type JSX } from 'solid-js';
import { toast } from 'solid-sonner';
import type { EnvironmentView } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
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
import { StatusDot } from '../../components/ui/status-dot';
import { getActiveEnv, isLocalEnv, setActiveEnv } from '../../lib/api/env-runtime';
import { EnvironmentService } from '../../lib/api/services.gen';
import { getServerInfo, type ServerInfo } from '../../lib/api/server-info';
import { GroupLabel, PaneTitle, SettingCard, sectionById } from '../settings/settings-ui';
import { AddEnvironmentForm } from './add-environment-form';
import { DiscoveredList } from './discovered-list';
import { copyToClipboard } from './env-clipboard';
import { shortFingerprint } from './env-format';
import { envStatusLabel, envStatusTone } from './env-status';
import { forgetEnvironment, useEnvironmentsStore } from './use-environments';

function switchEnvironment(id: string): void {
  setActiveEnv(id).catch((error: unknown) => {
    toast.error(`Could not switch environment: ${messageOf(error)}`);
  });
}

interface EnvRowProps {
  readonly env: EnvironmentView;
  readonly renaming: boolean;
  readonly draftName: string;
  /** Sandbox metadata for the active remote, or null when unknown or local. */
  readonly sandbox: ServerInfo | null;
  readonly onDraftName: (name: string) => void;
  readonly onStartRename: () => void;
  readonly onSaveRename: () => void;
  readonly onCancelRename: () => void;
  readonly onForget: () => void;
}

/** Human hint for the Sandbox badge: the profile name, else the detected tool count. */
function sandboxHint(info: ServerInfo): string {
  const profile = info.sandbox_profile?.trim() ?? '';
  if (profile !== '') {
    return `Sandbox profile: ${profile}`;
  }
  const tools = info.tools?.length ?? 0;
  return tools > 0 ? `Sandbox with ${tools} tools available` : 'Sandbox environment';
}

function EnvironmentRow(props: EnvRowProps): JSX.Element {
  const isActive = (): boolean => props.env.id === getActiveEnv();
  const tone = (): ReturnType<typeof envStatusTone> => envStatusTone(props.env.status);
  const sandbox = (): ServerInfo | null =>
    props.sandbox !== null && props.sandbox.sandbox === true ? props.sandbox : null;

  return (
    <div
      data-testid={`env-row-${props.env.id}`}
      class="flex flex-col gap-2 border-b border-line px-4 py-3 last:border-b-0"
    >
      <div class="flex flex-wrap items-center gap-2">
        <StatusDot tone={tone()} label={envStatusLabel(props.env.status)} />
        <Show
          when={props.renaming}
          fallback={<span class="text-body-strong text-fg">{props.env.name}</span>}
        >
          <Input
            aria-label={`Rename ${props.env.name}`}
            value={props.draftName}
            onInput={(event) => props.onDraftName(event.currentTarget.value)}
            class="h-8 w-56 text-body"
          />
          <Button variant="primary" size="sm" onClick={props.onSaveRename}>
            Save
          </Button>
          <Button variant="ghost" size="sm" onClick={props.onCancelRename}>
            Cancel
          </Button>
        </Show>
        <Show when={isActive()}>
          <Badge variant="info">Active</Badge>
        </Show>
        <Badge variant={tone()}>{envStatusLabel(props.env.status)}</Badge>
        <Show when={sandbox()}>
          {(info) => (
            <Badge variant="purple" title={sandboxHint(info())}>
              <span class="i-mdi-cube-outline size-3.5" aria-hidden="true" />
              Sandbox
            </Badge>
          )}
        </Show>
        <Show when={props.env.server_version !== ''}>
          <span class="text-meta text-muted">v{props.env.server_version}</span>
        </Show>
      </div>

      <div class="truncate text-meta text-muted">
        {props.env.local ? 'Local engine on this machine' : props.env.url}
      </div>

      <Show when={props.env.fingerprint !== ''}>
        <div class="flex items-center gap-1.5 text-meta text-muted">
          <span>Fingerprint</span>
          <code class="text-code text-fg" title={props.env.fingerprint}>
            {shortFingerprint(props.env.fingerprint)}
          </code>
          <IconButton
            icon="i-mdi-content-copy"
            label="Copy fingerprint"
            size="sm"
            onClick={() => copyToClipboard(props.env.fingerprint, 'fingerprint')}
          />
        </div>
      </Show>

      <div class="flex flex-wrap justify-end gap-2">
        <Show when={!isActive()}>
          <Button variant="outline" size="sm" onClick={() => switchEnvironment(props.env.id)}>
            Switch
          </Button>
        </Show>
        <Show when={!props.env.local && !props.renaming}>
          <Button variant="ghost" size="sm" onClick={props.onStartRename}>
            Rename
          </Button>
        </Show>
        <Show when={!props.env.local}>
          <Button variant="ghost" size="sm" onClick={props.onForget}>
            Forget
          </Button>
        </Show>
      </div>
    </div>
  );
}

export interface EnvironmentsPaneProps {
  /** False stops LAN/Tailscale discovery while another screen is shown. Defaults to true. */
  readonly active?: boolean;
}

/** Settings → Environments: paired servers, the local engine, and adding a new pairing. */
export function EnvironmentsPane(props: EnvironmentsPaneProps): JSX.Element {
  const [local] = splitProps(props, ['active']);
  const store = useEnvironmentsStore();
  const [renameTarget, setRenameTarget] = createSignal<string | null>(null);
  const [renameDraft, setRenameDraft] = createSignal('');
  const [forgetTarget, setForgetTarget] = createSignal<EnvironmentView | null>(null);
  const [forgetting, setForgetting] = createSignal(false);
  const [sandboxInfo, setSandboxInfo] = createSignal<ServerInfo | null>(null);

  // Sandbox metadata belongs to one remote machine. It is fetched once per connected env id, so a
  // sandbox that finishes connecting after Settings opened still gets its badge, while re-renders
  // and status flapping never storm the server.
  let sandboxEnvId = '';
  const loadSandboxInfo = (envId: string): void => {
    if (sandboxEnvId === envId) {
      return;
    }
    sandboxEnvId = envId;
    setSandboxInfo(null);
    void getServerInfo().then((res) => {
      if (sandboxEnvId !== envId) {
        return;
      }
      setSandboxInfo(res.isOk() ? res.value : null);
    });
  };

  createEffect(() => {
    const env = store.activeEnvironment();
    if (isLocalEnv() || env === undefined || env.status !== 'connected') {
      // A later connect re-runs this effect; forgetting the id lets the badge come back.
      sandboxEnvId = '';
      return;
    }
    loadSandboxInfo(env.id);
  });

  onMount(() => {
    void store.refresh();
  });

  const handleSaveRename = (id: string): void => {
    const name = renameDraft().trim();
    if (name === '') {
      return;
    }
    EnvironmentService.Rename(id, name)
      .then(() => store.refresh())
      .catch((error: unknown) => {
        toast.error(`Rename failed: ${messageOf(error)}`);
      })
      .finally(() => {
        setRenameTarget(null);
      });
  };

  // The dialog stays open, with its button disabled, until the forget call settles.
  const confirmForget = (): void => {
    const env = forgetTarget();
    if (env === null || forgetting()) {
      return;
    }
    const wasActive = env.id === getActiveEnv();
    setForgetting(true);
    forgetEnvironment(env.id)
      .then(() => {
        setForgetTarget(null);
        toast.success(`Forgot ${env.name}`);
        if (wasActive) {
          // The backend moved the app to This machine; reload so the frontend follows.
          window.location.reload();
        }
      })
      .catch((error: unknown) => {
        toast.error(`Could not forget ${env.name}: ${messageOf(error)}`);
      })
      .finally(() => {
        setForgetting(false);
      });
  };

  return (
    <section data-testid="settings-environments">
      <PaneTitle section={sectionById('environments')} />

      <GroupLabel>Environments</GroupLabel>
      <SettingCard class="mb-6">
        <For each={store.environments()}>
          {(env) => (
            <EnvironmentRow
              env={env}
              renaming={renameTarget() === env.id}
              draftName={renameDraft()}
              sandbox={env.id === getActiveEnv() && !env.local ? sandboxInfo() : null}
              onDraftName={setRenameDraft}
              onStartRename={() => {
                setRenameDraft(env.name);
                setRenameTarget(env.id);
              }}
              onSaveRename={() => handleSaveRename(env.id)}
              onCancelRename={() => setRenameTarget(null)}
              onForget={() => setForgetTarget(env)}
            />
          )}
        </For>
      </SettingCard>

      <DiscoveredList active={local.active !== false} />

      <GroupLabel>Add environment</GroupLabel>
      <SettingCard>
        <div class="px-4 py-3">
          <AddEnvironmentForm />
        </div>
      </SettingCard>

      <Dialog
        open={forgetTarget() !== null}
        onOpenChange={(open) => {
          if (!open && !forgetting()) {
            setForgetTarget(null);
          }
        }}
      >
        <DialogContent size="sm">
          <DialogHeader
            icon={
              <span class="i-mdi-alert-outline size-5 shrink-0 text-danger" aria-hidden="true" />
            }
          >
            <DialogTitle>Forget {forgetTarget()?.name ?? 'environment'}?</DialogTitle>
          </DialogHeader>
          <DialogBody>
            <DialogDescription>
              This device is revoked on the server when it is reachable, and the stored connection
              and token are removed here.
            </DialogDescription>
          </DialogBody>
          <DialogFooter>
            <Button
              variant="ghost"
              size="sm"
              disabled={forgetting()}
              onClick={() => setForgetTarget(null)}
            >
              Cancel
            </Button>
            <Button variant="danger" size="sm" disabled={forgetting()} onClick={confirmForget}>
              Forget
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </section>
  );
}
