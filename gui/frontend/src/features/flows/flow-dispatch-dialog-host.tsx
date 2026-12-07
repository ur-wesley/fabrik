import { Show, Suspense, createEffect, createSignal, type JSX } from 'solid-js';
import type { ManualInputSpec } from '../../types/flow';
import { LazyFlowDispatchDialog } from './flow-lazy-panes';

export interface FlowDispatchDialogHostProps {
  readonly open: boolean;
  readonly workflowTitle: string;
  readonly inputs: readonly ManualInputSpec[];
  readonly onOpenChange: (open: boolean) => void;
  readonly onSubmit: (values: Record<string, unknown>) => void;
}

/**
 * Mounts the lazy dispatch dialog on its first open and keeps it afterwards, so the chunk is
 * only fetched when a run actually needs manual inputs and the close transition still runs.
 */
export function FlowDispatchDialogHost(props: FlowDispatchDialogHostProps): JSX.Element {
  const [mounted, setMounted] = createSignal(false);
  createEffect(() => {
    if (props.open) {
      setMounted(true);
    }
  });
  return (
    <Show when={mounted()}>
      <Suspense>
        <LazyFlowDispatchDialog
          open={props.open}
          workflowTitle={props.workflowTitle}
          inputs={props.inputs}
          onOpenChange={props.onOpenChange}
          onSubmit={props.onSubmit}
        />
      </Suspense>
    </Show>
  );
}
