import { createSignal, Show, type JSX } from 'solid-js';
import { Button } from '../../components/ui/button';
import { Input } from '../../components/ui/input';
import { EnvironmentService } from '../../lib/api/services.gen';
import { messageOf } from '../../lib/error-message';

export interface PairCodeEntryProps {
  /** The server address the code belongs to, as host:port. */
  readonly address: string;
  /** The name to store the environment under; empty uses the server's own name. */
  readonly name: string;
  /** Explains why a code is needed on this machine. */
  readonly message: string;
  /** Called after the environment was added. */
  readonly onAdded: () => void;
  readonly onCancel: () => void;
}

/** Typed pair-code entry for a server that cannot approve requests. Adds the environment with AddWithCode. */
export function PairCodeEntry(props: PairCodeEntryProps): JSX.Element {
  const [code, setCode] = createSignal('');
  const [busy, setBusy] = createSignal(false);
  const [error, setError] = createSignal<string | null>(null);

  const submit = (): void => {
    if (busy() || code().trim() === '') {
      return;
    }
    setBusy(true);
    setError(null);
    EnvironmentService.AddWithCode(props.address, code().trim(), props.name)
      .then(() => {
        props.onAdded();
      })
      .catch((failure: unknown) => {
        setError(messageOf(failure));
      })
      .finally(() => {
        setBusy(false);
      });
  };

  return (
    <div class="flex flex-col gap-3">
      <p class="text-meta text-muted">{props.message}</p>
      <Input
        aria-label="Pair code"
        placeholder="Pair code (fbk-… or 739-418)"
        autocomplete="off"
        spellcheck={false}
        value={code()}
        invalid={error() !== null}
        disabled={busy()}
        onInput={(event) => setCode(event.currentTarget.value)}
        onKeyDown={(event) => {
          if (event.key === 'Enter') {
            event.preventDefault();
            submit();
          }
        }}
        class="h-8 font-mono text-body"
      />
      <Show when={error()}>
        {(text) => (
          <p role="alert" class="text-meta text-danger">
            {text()}
          </p>
        )}
      </Show>
      <div class="flex justify-end gap-2">
        <Button variant="ghost" size="sm" disabled={busy()} onClick={() => props.onCancel()}>
          Cancel
        </Button>
        <Button
          variant="primary"
          size="sm"
          disabled={busy() || code().trim() === ''}
          onClick={submit}
        >
          Add environment
        </Button>
      </div>
    </div>
  );
}
