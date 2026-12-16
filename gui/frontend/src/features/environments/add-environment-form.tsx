import { createEffect, createSignal, onCleanup, Show, type JSX } from 'solid-js';
import { toast } from 'solid-sonner';
import { Button } from '../../components/ui/button';
import { Input } from '../../components/ui/input';
import {
  SegmentedControl,
  type SegmentedControlOption,
} from '../../components/ui/segmented-control';
import { messageOf } from '../../lib/error-message';
import { EnvironmentService } from '../../lib/api/services.gen';
import {
  APPROVAL_MESSAGES,
  approvalFailureText,
  startApprovalFlow,
  type ApprovalFailure,
  type ApprovalFlow,
} from './approval-flow';
import { ApprovalWait } from './approval-wait';
import { consumePairPrefill, pairPrefill, type PairPrefill } from './deeplink-handler';
import { useEnvironmentsStore } from './use-environments';

export interface AddEnvironmentFormProps {
  /** Called after a successful pairing, once the list has refreshed. */
  readonly onAdded?: () => void;
}

type AddMode = 'link' | 'address';
/**
 * form: fields shown. starting: request being opened (Cancel is shown). waiting: the code is shown and
 * the server decides. code: this machine cannot approve, so a pair code is typed. adding: the typed code
 * is being checked.
 */
type AddressPhase = 'form' | 'starting' | 'waiting' | 'code' | 'adding';

const MODE_OPTIONS: readonly SegmentedControlOption[] = [
  { value: 'link', label: 'Pair link' },
  { value: 'address', label: 'Connect by address' },
];

function isAddMode(value: string): value is AddMode {
  return value === 'link' || value === 'address';
}

/**
 * Adds a server as an environment: from a fabrik://pair link, or from a host:port address whose user
 * approves the request on their screen. Shared by Settings and the engine-lock dialog.
 */
export function AddEnvironmentForm(props: AddEnvironmentFormProps): JSX.Element {
  const store = useEnvironmentsStore();
  const [mode, setMode] = createSignal<AddMode>('link');

  // Pair-link mode.
  const [pairLink, setPairLink] = createSignal('');
  const [pairName, setPairName] = createSignal('');
  // Set when the form was opened from a fabrik:// link. The Pair button then pairs with that link.
  const [pairInfo, setPairInfo] = createSignal<PairPrefill | null>(null);
  const [addError, setAddError] = createSignal<string | null>(null);
  const [adding, setAdding] = createSignal(false);

  // Connect-by-address mode.
  const [address, setAddress] = createSignal('');
  const [addressName, setAddressName] = createSignal('');
  const [phase, setPhase] = createSignal<AddressPhase>('form');
  const [flow, setFlow] = createSignal<ApprovalFlow | null>(null);
  const [pairCode, setPairCode] = createSignal('');
  const [addressError, setAddressError] = createSignal<string | null>(null);
  // The hint above the pair-code field. It explains why a code is needed and where to read it.
  const [codeMessage, setCodeMessage] = createSignal<string>(APPROVAL_MESSAGES.unavailable);
  // The approval this form is on. Every cancel and unmount bumps `attempt`, so a connect that is still
  // opening or waiting sees that it is stale and stops without changing the form or adding anything.
  let active: ApprovalFlow | null = null;
  let attempt = 0;

  const resetAddress = (): void => {
    active = null;
    setFlow(null);
    setPhase('form');
    setAddress('');
    setAddressName('');
    setPairCode('');
    setAddressError(null);
    setCodeMessage(APPROVAL_MESSAGES.unavailable);
  };

  const finishAdded = async (): Promise<void> => {
    resetAddress();
    await store.refresh();
    toast.success('Environment added');
    props.onAdded?.();
  };

  /** Stops the connect in progress, if any, and returns to the form. Also runs on unmount. */
  const cancelWait = (): void => {
    attempt += 1;
    const current = active;
    active = null;
    setFlow(null);
    setPhase('form');
    current?.cancel();
  };
  onCleanup(cancelWait);

  // A link from outside the app (fabrik://) prefills pair-link mode. Nothing pairs until the user clicks Pair.
  createEffect(() => {
    const next = pairPrefill();
    if (next === null) {
      return;
    }
    consumePairPrefill();
    cancelWait();
    setMode('link');
    setPairLink(next.raw);
    setPairName('');
    setAddError(null);
    setPairInfo(next);
  });

  /** Shows a failure. A missing or console-logged code moves to manual code entry; "canceled" is silent. */
  const showFailure = (reason: ApprovalFailure, message: string): void => {
    if (reason === 'canceled') {
      setPhase('form');
      return;
    }
    if (reason === 'unavailable') {
      setAddressError(null);
      setCodeMessage(APPROVAL_MESSAGES.unavailable);
      setPhase('code');
      return;
    }
    if (reason === 'code_logged') {
      setAddressError(null);
      setCodeMessage(APPROVAL_MESSAGES.code_logged);
      setPhase('code');
      return;
    }
    setAddressError(approvalFailureText(reason, message));
    setPhase('form');
  };

  const connect = async (): Promise<void> => {
    attempt += 1;
    const mine = attempt;
    setAddressError(null);
    setPhase('starting');
    const start = await startApprovalFlow(address().trim(), addressName().trim());
    if (mine !== attempt) {
      // Cancelled or unmounted while the request was opening. The request exists now, so close it.
      if (start.ok) {
        start.flow.cancel();
      }
      return;
    }
    if (!start.ok) {
      showFailure(start.reason, start.message);
      return;
    }
    active = start.flow;
    setFlow(start.flow);
    setPhase('waiting');
    const outcome = await start.flow.result;
    if (mine !== attempt) {
      // Cancelled or unmounted while waiting. If the host approved at the same moment, the environment
      // exists, so the list still has to show it. No toast and no onAdded: the user chose to stop.
      if (outcome.ok) {
        await store.refresh();
      }
      return;
    }
    active = null;
    setFlow(null);
    if (outcome.ok) {
      await finishAdded();
      return;
    }
    showFailure(outcome.reason, outcome.message);
  };

  const addWithCode = (): void => {
    setAddressError(null);
    setPhase('adding');
    EnvironmentService.AddWithCode(address().trim(), pairCode().trim(), addressName().trim())
      .then(() => finishAdded())
      .catch((error: unknown) => {
        setAddressError(messageOf(error));
        setPhase('code');
      });
  };

  const handleAdd = (): void => {
    setAddError(null);
    setAdding(true);
    EnvironmentService.Add(pairLink().trim(), pairName().trim())
      .then(async () => {
        setPairLink('');
        setPairName('');
        setPairInfo(null);
        await store.refresh();
        toast.success('Environment added');
        props.onAdded?.();
      })
      .catch((error: unknown) => {
        setAddError(messageOf(error));
      })
      .finally(() => {
        setAdding(false);
      });
  };

  const chooseMode = (value: string): void => {
    if (isAddMode(value)) {
      setMode(value);
    }
  };

  const addressBusy = (): boolean => phase() === 'starting' || phase() === 'adding';

  const addressFields = (): JSX.Element => (
    <div class="flex flex-col gap-3">
      <p class="text-meta text-muted">
        Connect to a Fabrik server on the network. The user at that server approves the request on
        their screen.
      </p>
      <Input
        aria-label="Server address"
        placeholder="host:port"
        value={address()}
        invalid={addressError() !== null}
        disabled={addressBusy()}
        onInput={(event) => setAddress(event.currentTarget.value)}
        class="h-8 text-body"
      />
      <Input
        aria-label="Environment name"
        placeholder="Name (optional)"
        value={addressName()}
        disabled={addressBusy()}
        onInput={(event) => setAddressName(event.currentTarget.value)}
        class="h-8 text-body"
      />
      <Show when={phase() === 'code' || phase() === 'adding'}>
        <p class="text-meta text-muted">{codeMessage()}</p>
        <Input
          aria-label="Pair code"
          placeholder="Pair code (fbk-… or 739-418)"
          autocomplete="off"
          spellcheck={false}
          value={pairCode()}
          invalid={addressError() !== null}
          disabled={phase() === 'adding'}
          onInput={(event) => setPairCode(event.currentTarget.value)}
          onKeyDown={(event) => {
            if (event.key === 'Enter') {
              event.preventDefault();
              addWithCode();
            }
          }}
          class="h-8 font-mono text-body"
        />
      </Show>
      <Show when={addressError()}>
        {(message) => (
          <p role="alert" class="text-meta text-danger">
            {message()}
          </p>
        )}
      </Show>
      <div class="flex justify-end gap-2">
        <Show when={phase() === 'starting'}>
          <Button variant="ghost" size="sm" onClick={cancelWait}>
            Cancel
          </Button>
        </Show>
        <Show
          when={phase() === 'code' || phase() === 'adding'}
          fallback={
            <Button
              variant="primary"
              size="sm"
              disabled={addressBusy() || address().trim() === ''}
              onClick={() => void connect()}
            >
              Connect
            </Button>
          }
        >
          <Button
            variant="primary"
            size="sm"
            disabled={phase() === 'adding' || pairCode().trim() === ''}
            onClick={addWithCode}
          >
            Add environment
          </Button>
        </Show>
      </div>
    </div>
  );

  const linkFields = (): JSX.Element => (
    <div class="flex flex-col gap-3">
      <p class="text-meta text-muted">
        On the server run <code class="text-code">fabrik-server pair</code>, or on another PC open
        Settings → This machine → Pair a device.
      </p>
      <Show when={pairInfo()}>
        {(info) => (
          <div class="flex flex-col gap-1 text-meta text-muted">
            <span>
              Server <code class="text-code text-fg">{info().host}</code>
            </span>
            <span>
              Fingerprint <code class="text-code text-fg">{info().fingerprintShort}</code>
            </span>
          </div>
        )}
      </Show>
      <Input
        aria-label="Pair link"
        placeholder="fabrik://pair?…"
        value={pairLink()}
        invalid={addError() !== null}
        onInput={(event) => {
          setPairLink(event.currentTarget.value);
          setPairInfo(null);
        }}
        class="h-8 text-body"
      />
      <Input
        aria-label="Environment name"
        placeholder="Name (optional)"
        value={pairName()}
        onInput={(event) => setPairName(event.currentTarget.value)}
        class="h-8 text-body"
      />
      <Show when={addError()}>
        {(message) => (
          <p role="alert" class="text-meta text-danger">
            {message()}
          </p>
        )}
      </Show>
      <div class="flex justify-end">
        <Button
          variant="primary"
          size="sm"
          disabled={adding() || pairLink().trim() === ''}
          onClick={handleAdd}
        >
          {pairInfo() === null ? 'Add environment' : 'Pair'}
        </Button>
      </div>
    </div>
  );

  const addressForm = (): JSX.Element => (
    <Show when={phase() === 'waiting' ? flow() : null} fallback={addressFields()}>
      {(current) => (
        <ApprovalWait host={address().trim()} code={current().code} onCancel={cancelWait} />
      )}
    </Show>
  );

  return (
    <div class="flex flex-col gap-3">
      <SegmentedControl
        aria-label="How to add the environment"
        fullWidth
        options={MODE_OPTIONS}
        value={mode()}
        // A request that is opening or waiting belongs to the mode it was started in: switching now would leave it
        // running behind another form.
        disabled={phase() === 'starting' || phase() === 'waiting'}
        onChange={chooseMode}
      />
      <Show when={mode() === 'link'} fallback={addressForm()}>
        {linkFields()}
      </Show>
    </div>
  );
}
