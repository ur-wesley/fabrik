import { messageOf } from '../../lib/error-message';
import { For, Show, createSignal, onMount, type JSX } from 'solid-js';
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
import { getActiveEnv, setActiveEnv } from '../../lib/api/env-runtime';
import { EnvironmentService } from '../../lib/api/services.gen';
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
  readonly onDraftName: (name: string) => void;
  readonly onStartRename: () => void;
  readonly onSaveRename: () => void;
  readonly onCancelRename: () => void;
  readonly onForget: () => void;
}

function EnvironmentRow(props: EnvRowProps): JSX.Element {
  const isActive = (): boolean => props.env.id === getActiveEnv();
  const tone = (): ReturnType<typeof envStatusTone> => envStatusTone(props.env.status);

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

/** Settings → Environments: paired servers, the local engine, and adding a new pairing. */
export function EnvironmentsPane(): JSX.Element {
  const store = useEnvironmentsStore();
  const [renameTarget, setRenameTarget] = createSignal<string | null>(null);
  const [renameDraft, setRenameDraft] = createSignal('');
  const [forgetTarget, setForgetTarget] = createSignal<EnvironmentView | null>(null);
  const [forgetting, setForgetting] = createSignal(false);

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

      <DiscoveredList />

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
