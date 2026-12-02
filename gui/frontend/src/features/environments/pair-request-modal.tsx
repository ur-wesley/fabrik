import { Events } from '@wailsio/runtime';
import { createEffect, createSignal, on, Show, type JSX } from 'solid-js';
import { toast } from 'solid-sonner';
import type { ShareProject } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import type { Permissions } from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';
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
import { messageOf } from '../../lib/error-message';
import { ShareService } from '../../lib/api/services.gen';
import { formatPairCode } from './approval-flow';
import { needsProjectPick, PermissionsEditor } from './device-permissions-dialog';
import { presetPermissions } from './permission-presets';

/** A pair request waiting for this machine's user, as the share:pair-request event carries it. */
export interface PairRequestPayload {
  readonly id: string;
  readonly device_name: string;
  readonly device_id: string;
  readonly ip: string;
  readonly code: string;
  readonly expires_at: string;
  readonly replaces_device: string;
}

const [queue, setQueue] = createSignal<readonly PairRequestPayload[]>([]);
// Requests whose decision is being sent. Their buttons stay disabled until the call settles.
const [deciding, setDeciding] = createSignal<ReadonlySet<string>>(new Set());
// The last failed decision, shown inline on its request until the request is decided or ends.
const [decideError, setDecideError] = createSignal<{
  readonly id: string;
  readonly message: string;
} | null>(null);

const current = (): PairRequestPayload | undefined => queue()[0];

/** Adds a request to the queue. A request already queued is not added twice. */
export function receivePairRequest(req: PairRequestPayload): void {
  setQueue((prev) => (prev.some((item) => item.id === req.id) ? prev : [...prev, req]));
}

/** Removes the request with id, once it has ended on the server or been decided here. */
export function receivePairRequestClosed(id: string): void {
  setQueue((prev) => prev.filter((item) => item.id !== id));
  setDecideError((prev) => (prev?.id === id ? null : prev));
}

/** Test seam: empties the queue. */
export function resetPairRequestsForTest(): void {
  setQueue([]);
  setDeciding(new Set<string>());
  setDecideError(null);
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null;
}

function parsePairRequest(raw: unknown): PairRequestPayload | null {
  if (!isRecord(raw)) {
    return null;
  }
  const { id, device_name, device_id, ip, code, expires_at, replaces_device } = raw;
  if (typeof id !== 'string' || typeof device_name !== 'string' || typeof code !== 'string') {
    return null;
  }
  return {
    id,
    device_name,
    device_id: typeof device_id === 'string' ? device_id : '',
    ip: typeof ip === 'string' ? ip : '',
    code,
    expires_at: typeof expires_at === 'string' ? expires_at : '',
    replaces_device: typeof replaces_device === 'string' ? replaces_device : '',
  };
}

// Live updates from the backend. Outside Wails there is no event bus, so subscribing may throw.
try {
  Events.On('share:pair-request', (ev: { data?: unknown }) => {
    const req = parsePairRequest(ev?.data);
    if (req !== null) {
      receivePairRequest(req);
    }
  });
  Events.On('share:pair-request-closed', (ev: { data?: unknown }) => {
    const id = isRecord(ev?.data) ? ev.data.id : undefined;
    if (typeof id === 'string') {
      receivePairRequestClosed(id);
    }
  });
} catch {
  // No event bus (browser preview): requests cannot arrive, so there is nothing to subscribe to.
}

const setBusy = (id: string, busy: boolean): void => {
  setDeciding((prev) => {
    const next = new Set(prev);
    if (busy) {
      next.add(id);
    } else {
      next.delete(id);
    }
    return next;
  });
};

/** True when the server says the request is over, so a retry could never succeed. */
export function requestIsOver(message: string): boolean {
  return /no longer pending|unknown pair request|expired/i.test(message);
}

/**
 * Asks this machine's user whether a device may pair. It shows the oldest waiting request, with the code
 * the other screen must show, a preset picker that starts at Work on projects, and Allow or Deny.
 */
export function PairRequestModal(): JSX.Element {
  const [perms, setPerms] = createSignal<Permissions>(presetPermissions('work'));
  const [projects, setProjects] = createSignal<readonly ShareProject[]>([]);

  // A new request starts from the Work preset. The project list is loaded for each one.
  createEffect(
    on(
      () => current()?.id,
      (id) => {
        setPerms(presetPermissions('work'));
        setProjects([]);
        if (id === undefined) {
          return;
        }
        ShareService.ListShareProjects()
          .then((list) => {
            if (current()?.id === id) {
              setProjects(list ?? []);
            }
          })
          .catch((error: unknown) => {
            toast.error(`Could not load projects: ${messageOf(error)}`);
          });
      },
    ),
  );

  /**
   * Sends the decision for req, the request the buttons were rendered for. A request that is no longer
   * the current one is not decided. A failure keeps the request queued with the error inline, unless the
   * server says the request is over.
   */
  const decide = (req: PairRequestPayload, allow: boolean): void => {
    if (current()?.id !== req.id || deciding().has(req.id)) {
      return;
    }
    setDecideError(null);
    setBusy(req.id, true);
    ShareService.DecidePairRequest(req.id, allow, perms())
      .then(() => {
        setBusy(req.id, false);
        receivePairRequestClosed(req.id);
      })
      .catch((error: unknown) => {
        const message = messageOf(error);
        setBusy(req.id, false);
        if (requestIsOver(message)) {
          receivePairRequestClosed(req.id);
          return;
        }
        setDecideError({ id: req.id, message });
      });
  };

  const busy = (): boolean => {
    const req = current();
    return req !== undefined && deciding().has(req.id);
  };

  return (
    <Dialog open={current() !== undefined}>
      <DialogContent size="lg">
        <Show when={current()}>
          {(req) => (
            <>
              <DialogHeader>
                <DialogTitle>{req().device_name} wants to connect</DialogTitle>
                <DialogDescription>
                  {req().ip} · check that the other screen shows{' '}
                  <strong class="font-mono text-fg">{formatPairCode(req().code)}</strong>
                </DialogDescription>
              </DialogHeader>
              <DialogBody class="flex flex-col gap-4">
                <Show when={req().replaces_device !== ''}>
                  <p role="note" class="text-meta text-fg">
                    This replaces the paired device {req().replaces_device}.
                  </p>
                </Show>
                <Show when={decideError()?.id === req().id ? decideError() : null}>
                  {(failure) => (
                    <p role="alert" class="text-meta text-danger">
                      Could not answer: {failure().message}
                    </p>
                  )}
                </Show>
                <PermissionsEditor value={perms()} projects={projects()} onChange={setPerms} />
              </DialogBody>
              <DialogFooter>
                <Button
                  variant="ghost"
                  size="sm"
                  disabled={busy()}
                  onClick={() => decide(req(), false)}
                >
                  Deny
                </Button>
                <Button
                  variant="primary"
                  size="sm"
                  disabled={busy() || needsProjectPick(perms())}
                  onClick={() => decide(req(), true)}
                >
                  Allow
                </Button>
              </DialogFooter>
            </>
          )}
        </Show>
      </DialogContent>
    </Dialog>
  );
}
