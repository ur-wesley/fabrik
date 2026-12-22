import { createEffect, on, type Accessor, type JSX } from 'solid-js';
import { createAsyncDecisionPreset } from '../../lib/decision-machine';
import { Button } from '../ui/button';

export function createWorkbenchRead<TInput, T>(
  id: string,
  scope: Accessor<TInput | null>,
  run: (input: TInput, signal: AbortSignal) => Promise<T>,
) {
  const machine = createAsyncDecisionPreset<TInput, T>({ id, run });
  const refresh = () => {
    const input = scope();
    if (input !== null) machine.send({ type: 'LOAD', input });
  };
  createEffect(
    on(scope, () => {
      machine.send({ type: 'RESET' });
      refresh();
    }),
  );
  const current = () => machine.context().input === scope();
  return {
    refresh,
    data: () => (current() ? machine.context().data : null),
    failed: () => current() && machine.context().error !== null,
    loading: () =>
      scope() !== null &&
      (!current() || machine.status() === 'loading' || machine.status() === 'revalidating'),
    checkedAt: () =>
      new Date(machine.context().lastLoadedAt ?? 0).toLocaleTimeString([], {
        hour: '2-digit',
        minute: '2-digit',
      }),
  };
}

export function WorkbenchWarning(props: {
  readonly message: string;
  readonly action: string;
  readonly retry: () => void;
}): JSX.Element {
  return (
    <div
      role="status"
      class="flex flex-wrap items-center gap-1.5 rounded-control bg-warning-bg px-2 py-1 text-body text-fg"
    >
      <span aria-hidden="true" class="i-mdi-alert-circle-outline size-4 shrink-0" />
      <span class="min-w-0 flex-1 basis-32">{props.message}</span>
      <Button variant="outline" size="sm" onClick={() => props.retry()}>
        {props.action}
      </Button>
    </div>
  );
}
