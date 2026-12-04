import { For, Show, createEffect, createSignal, splitProps, type JSX } from 'solid-js';
import { Button } from '../../components/ui/button';
import { Checkbox } from '../../components/ui/checkbox';
import {
  Dialog,
  DialogBody,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '../../components/ui/dialog';
import { FormField } from '../../components/ui/form-field';
import { Input } from '../../components/ui/input';
import { SelectField } from '../../components/ui/select';
import type { ManualInputSpec } from '../../types/flow';

export interface FlowDispatchDialogProps {
  readonly open: boolean;
  readonly workflowTitle: string;
  readonly inputs: readonly ManualInputSpec[];
  readonly onOpenChange: (open: boolean) => void;
  readonly onSubmit: (values: Record<string, unknown>) => void;
}

export function FlowDispatchDialog(props: FlowDispatchDialogProps): JSX.Element {
  const [local] = splitProps(props, [
    'open',
    'workflowTitle',
    'inputs',
    'onOpenChange',
    'onSubmit',
  ]);
  const [values, setValues] = createSignal<Record<string, unknown>>({});
  const [error, setError] = createSignal<string | null>(null);

  createEffect(() => {
    if (!local.open) return;
    const initial: Record<string, unknown> = {};
    for (const inp of local.inputs) {
      if (inp.default !== undefined) {
        initial[inp.name] = inp.default;
      } else if (inp.type === 'boolean') {
        initial[inp.name] = false;
      } else if (inp.type === 'choice' && inp.options && inp.options.length > 0) {
        initial[inp.name] = inp.options[0];
      } else {
        initial[inp.name] = '';
      }
    }
    setValues(initial);
    setError(null);
  });

  const setField = (name: string, val: unknown): void => {
    setValues((prev) => ({ ...prev, [name]: val }));
  };

  const handleSubmit = (): void => {
    const cur = values();
    for (const inp of local.inputs) {
      if (!inp.required) continue;
      const v = cur[inp.name];
      if (v === undefined || v === null || (typeof v === 'string' && v.trim() === '')) {
        setError(`Input "${inp.label || inp.name}" is required`);
        return;
      }
    }
    const out: Record<string, unknown> = {};
    for (const inp of local.inputs) {
      const v = cur[inp.name];
      if (inp.type === 'number' && typeof v === 'string' && v.trim() !== '') {
        const parsed = Number(v);
        out[inp.name] = Number.isNaN(parsed) ? v : parsed;
      } else {
        out[inp.name] = v;
      }
    }
    setError(null);
    local.onSubmit(out);
    local.onOpenChange(false);
  };

  return (
    <Dialog open={local.open} onOpenChange={local.onOpenChange}>
      <DialogContent size="md">
        <DialogHeader>
          <DialogTitle>Run Workflow — {local.workflowTitle}</DialogTitle>
          <DialogDescription>
            Provide manual dispatch inputs before launching this local flow.
          </DialogDescription>
        </DialogHeader>
        <DialogBody class="flex flex-col gap-3">
          <For each={local.inputs}>
            {(inp) => {
              const label = () => `${inp.label || inp.name}${inp.required ? ' *' : ''}`;
              const val = () => values()[inp.name];
              return (
                <Show
                  when={inp.type !== 'boolean'}
                  fallback={
                    <Checkbox
                      size="sm"
                      checked={val() === true || val() === 'true'}
                      onChange={(checked) => setField(inp.name, checked)}
                      label={label()}
                    />
                  }
                >
                  <FormField label={label()} helper={inp.description}>
                    <Show
                      when={inp.type === 'choice' && (inp.options?.length ?? 0) > 0}
                      fallback={
                        <Input
                          type={inp.type === 'number' ? 'number' : 'text'}
                          value={val() !== undefined ? String(val()) : ''}
                          onInput={(e) => setField(inp.name, e.currentTarget.value)}
                        />
                      }
                    >
                      <SelectField
                        aria-label={label()}
                        value={val() !== undefined ? String(val()) : ''}
                        options={(inp.options ?? []).map((o) => ({ value: o, label: o }))}
                        onChange={(next) => setField(inp.name, next)}
                      />
                    </Show>
                  </FormField>
                </Show>
              );
            }}
          </For>
          <Show when={error()}>{(err) => <p class="text-body text-danger">{err()}</p>}</Show>
        </DialogBody>
        <DialogFooter>
          <Button variant="ghost" onClick={() => local.onOpenChange(false)}>
            Cancel
          </Button>
          <Button variant="primary" onClick={handleSubmit}>
            <span class="i-mdi-play size-4" aria-hidden="true" />
            <span>Run Workflow</span>
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
