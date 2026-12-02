import { Events } from '@wailsio/runtime';
import { createSignal, For, onCleanup, onMount, Show, type JSX } from 'solid-js';
import { toast } from 'solid-sonner';
import type { DiscoveredServer } from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteclient/models';
import { Badge } from '../../components/ui/badge';
import { Button } from '../../components/ui/button';
import { EnvironmentService } from '../../lib/api/services.gen';
import { messageOf } from '../../lib/error-message';
import { GroupLabel, SettingCard } from '../settings/settings-ui';
import {
  APPROVAL_MESSAGES,
  approvalFailureText,
  startApprovalFlow,
  type ApprovalFailure,
  type ApprovalFlow,
} from './approval-flow';
import { ApprovalWait } from './approval-wait';
import { PairCodeEntry } from './pair-code-entry';
import { useEnvironmentsStore } from './use-environments';

/** How long the list says "Searching…" before the empty message. */
const SEARCHING_MS = 5000;
/** Well inside the backend's 10-minute safety timer. */
const DISCOVERY_REFRESH_MS = 5 * 60 * 1000;
const NO_MACHINES_TEXT =
  'No Fabrik machines found. Make sure sharing is on and UDP 7421 is allowed.';
const CODE_MESSAGE = 'Enter a pair code from fabrik-server pair on that machine.';
const CONFLICT_TEXT = 'Several machines claim this identity';

/** The one pairing in progress: waiting for the server's decision, or typing a pair code. */
type PairState =
  | { readonly kind: 'waiting'; readonly server: DiscoveredServer; readonly flow: ApprovalFlow }
  | { readonly kind: 'code'; readonly server: DiscoveredServer; readonly message: string };

function isDiscoveredList(raw: unknown): raw is DiscoveredServer[] {
  return Array.isArray(raw);
}

/** Control, bidi override and isolate, and zero-width characters: none of them may reach a display name. */
function isStrippedCodePoint(code: number): boolean {
  return (
    code < 0x20 ||
    (code >= 0x7f && code <= 0x9f) ||
    code === 0xad ||
    (code >= 0x200b && code <= 0x200f) ||
    (code >= 0x202a && code <= 0x202e) ||
    (code >= 0x2060 && code <= 0x206f) ||
    code === 0xfeff
  );
}

/** A server-supplied name with control and bidi characters removed. */
export function cleanName(name: string): string {
  let out = '';
  for (const ch of name) {
    if (!isStrippedCodePoint(ch.codePointAt(0) ?? 0)) {
      out += ch;
    }
  }
  return out.trim();
}

export interface DiscoveredListProps {
  /** Test seam: how long "Searching…" shows. Defaults to five seconds. */
  readonly searchingMs?: number;
  /** False keeps discovery off. The settings pane passes true only while it is shown. Defaults to true. */
  readonly active?: boolean;
}

interface DiscoveredRowProps {
  readonly server: DiscoveredServer;
  readonly onPair: () => void;
}

function DiscoveredRow(props: DiscoveredRowProps): JSX.Element {
  const viaLabel = (): string => (props.server.via === 'tailscale' ? 'via Tailscale' : 'via LAN');
  return (
    <div
      data-testid={`discovered-${props.server.server_id}`}
      class="flex flex-wrap items-center gap-2 border-b border-line px-4 py-3 last:border-b-0"
    >
      <div class="min-w-0 flex-1">
        <div class="flex flex-wrap items-center gap-2">
          <span class="text-body-strong text-fg">{cleanName(props.server.name)}</span>
          <Badge variant="neutral">{viaLabel()}</Badge>
          <Show when={!props.server.reachable}>
            <span class="text-meta text-muted">LAN only</span>
          </Show>
          <Show when={props.server.conflict}>
            <Badge variant="warning">{CONFLICT_TEXT}</Badge>
          </Show>
        </div>
        <div class="truncate text-meta text-muted">{props.server.address}</div>
      </div>
      <Show
        when={props.server.paired}
        fallback={
          <Button
            variant="outline"
            size="sm"
            disabled={props.server.conflict}
            onClick={() => props.onPair()}
          >
            Pair
          </Button>
        }
      >
        <Badge variant="success">Paired</Badge>
      </Show>
    </div>
  );
}

/**
 * "Found on your network": Fabrik servers that answer discovery probes. Discovery runs while this component
 * is mounted with active set, which is only while Settings → Environments is shown.
 */
export function DiscoveredList(props: DiscoveredListProps): JSX.Element {
  const store = useEnvironmentsStore();
  const [servers, setServers] = createSignal<readonly DiscoveredServer[]>([]);
  const [searching, setSearching] = createSignal(true);
  const [tailscaleMissing, setTailscaleMissing] = createSignal(false);
  const [pairing, setPairing] = createSignal<PairState | null>(null);
  const [notice, setNotice] = createSignal<string | null>(null);

  let disposed = false;
  let unsubscribe: (() => void) | undefined;
  let searchTimer: ReturnType<typeof setTimeout> | undefined;
  let refreshTimer: ReturnType<typeof setInterval> | undefined;

  const loadTailscaleState = (): void => {
    EnvironmentService.DiscoveryTailscaleMissing()
      .then((missing) => setTailscaleMissing(missing))
      .catch(() => {
        setTailscaleMissing(false);
      });
  };

  const loadServers = (): void => {
    EnvironmentService.Discovered()
      .then((list) => setServers(Array.isArray(list) ? list : []))
      .catch(() => {
        setServers([]);
      });
    loadTailscaleState();
  };

  /**
   * Starts discovery. When the page went away while the call was in flight, the start is undone here, because
   * cleanup's stop may have reached the backend before the start did.
   */
  const startSearch = (): Promise<void> =>
    EnvironmentService.StartDiscovery().then(() => {
      if (disposed) {
        EnvironmentService.StopDiscovery().catch(() => {
          /* already stopped */
        });
        return;
      }
      loadServers();
    });

  const reportStartFailure = (error: unknown): void => {
    if (!disposed) {
      setNotice(`Could not search the network: ${messageOf(error)}`);
    }
  };

  onMount(() => {
    if (props.active === false) {
      return;
    }
    try {
      unsubscribe = Events.On('env:discovered', (ev: { data?: unknown }) => {
        if (isDiscoveredList(ev?.data)) {
          setServers(ev.data);
        }
        loadTailscaleState();
      });
    } catch {
      /* browser / unit test runtime: no event bus */
    }
    searchTimer = setTimeout(() => {
      setSearching(false);
    }, props.searchingMs ?? SEARCHING_MS);
    startSearch().catch(reportStartFailure);
    // Each Start refreshes the backend's safety timer, so keep calling it while this pane stays open.
    refreshTimer = setInterval(() => {
      startSearch().catch(() => {
        /* the next tick retries */
      });
    }, DISCOVERY_REFRESH_MS);
  });

  const cancelPairing = (): void => {
    const current = pairing();
    setPairing(null);
    if (current?.kind === 'waiting') {
      current.flow.cancel();
    }
  };

  onCleanup(() => {
    disposed = true;
    if (searchTimer !== undefined) {
      clearTimeout(searchTimer);
    }
    if (refreshTimer !== undefined) {
      clearInterval(refreshTimer);
    }
    unsubscribe?.();
    cancelPairing();
    EnvironmentService.StopDiscovery().catch(() => {
      /* already stopped */
    });
  });

  const finishAdded = (name: string): void => {
    setPairing(null);
    toast.success(`Added ${name}`);
    void store.refresh();
  };

  /** Shows a failed approval. "unavailable" moves to code entry; "canceled" is silent. */
  const approvalFailed = (
    server: DiscoveredServer,
    reason: ApprovalFailure,
    message: string,
  ): void => {
    if (reason === 'canceled') {
      setPairing(null);
      return;
    }
    if (reason === 'unavailable') {
      setPairing({ kind: 'code', server, message: APPROVAL_MESSAGES.unavailable });
      return;
    }
    setPairing(null);
    setNotice(approvalFailureText(reason, message));
  };

  const pair = async (server: DiscoveredServer): Promise<void> => {
    cancelPairing();
    setNotice(null);
    if (!server.approval) {
      setPairing({ kind: 'code', server, message: CODE_MESSAGE });
      return;
    }
    const start = await startApprovalFlow(`https://${server.address}`, server.name);
    if (!start.ok) {
      approvalFailed(server, start.reason, start.message);
      return;
    }
    setPairing({ kind: 'waiting', server, flow: start.flow });
    const outcome = await start.flow.result;
    const current = pairing();
    if (current === null || current.kind !== 'waiting' || current.flow !== start.flow) {
      // Cancelled or replaced while waiting. A cancel has already stopped the request.
      return;
    }
    if (outcome.ok) {
      finishAdded(server.name);
      return;
    }
    approvalFailed(server, outcome.reason, outcome.message);
  };

  /** A click handler's promise must never go unhandled: a failure is shown as a notice. */
  const pairFromRow = (server: DiscoveredServer): void => {
    pair(server).catch((error: unknown) => {
      setPairing(null);
      setNotice(`Could not pair: ${messageOf(error)}`);
    });
  };

  const pairingView = (state: PairState): JSX.Element => {
    if (state.kind === 'waiting') {
      return (
        <ApprovalWait host={state.server.address} code={state.flow.code} onCancel={cancelPairing} />
      );
    }
    return (
      <PairCodeEntry
        address={state.server.address}
        name={state.server.name}
        message={state.message}
        onAdded={() => finishAdded(state.server.name)}
        onCancel={cancelPairing}
      />
    );
  };

  return (
    <>
      <GroupLabel>Found on your network</GroupLabel>
      <SettingCard class="mb-6">
        <Show
          when={servers().length > 0}
          fallback={
            <p class="px-4 py-3 text-meta text-muted">
              {searching() ? 'Searching…' : NO_MACHINES_TEXT}
            </p>
          }
        >
          <For each={servers()}>
            {(server) => <DiscoveredRow server={server} onPair={() => pairFromRow(server)} />}
          </For>
        </Show>
        <Show when={tailscaleMissing()}>
          <p class="px-4 pb-3 text-meta text-muted">Tailscale not found — showing LAN only</p>
        </Show>
      </SettingCard>
      <Show when={notice()}>
        {(text) => (
          <p role="alert" class="mb-4 text-meta text-danger">
            {text()}
          </p>
        )}
      </Show>
      <Show when={pairing()}>{(state) => <div class="mb-6 px-1">{pairingView(state())}</div>}</Show>
    </>
  );
}
