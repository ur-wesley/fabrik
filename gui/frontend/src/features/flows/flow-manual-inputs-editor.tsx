import { For, Show, splitProps, type JSX } from 'solid-js';
import { Button } from '../../components/ui/button';
import { Checkbox } from '../../components/ui/checkbox';
import { FormField } from '../../components/ui/form-field';
import { Input } from '../../components/ui/input';
import { SelectField } from '../../components/ui/select';
import { isPlainRecord } from '../../lib/record-utils';
import type { ManualInputSpec } from '../../types/flow';

export interface FlowManualInputsEditorProps {
  readonly config: Readonly<Record<string, unknown>> | undefined;
  readonly onUpdateInputs: (next: readonly ManualInputSpec[]) => void;
}

function readManualInputsFromConfig(
  cfg: Readonly<Record<string, unknown>> | undefined,
): readonly ManualInputSpec[] {
  const raw = cfg?.inputs;
  if (!Array.isArray(raw)) return [];
  const out: ManualInputSpec[] = [];
  for (const item of raw) {
    if (!isPlainRecord(item)) continue;
    const name = typeof item.name === 'string' ? item.name : '';
    const options = Array.isArray(item.options)
      ? item.options.filter((o): o is string => typeof o === 'string')
      : undefined;
    const def = item.default;
    const typedDefault =
      typeof def === 'string' || typeof def === 'number' || typeof def === 'boolean'
        ? def
        : undefined;
    out.push({
      name,
      ...(typeof item.label === 'string' ? { label: item.label } : {}),
      ...(typeof item.type === 'string' ? { type: item.type } : {}),
      ...(typedDefault !== undefined ? { default: typedDefault } : {}),
      ...(item.required === true ? { required: true } : {}),
      ...(options ? { options } : {}),
    });
  }
  return out;
}

function parseCommaList(raw: string): string[] {
  return raw
    .split(/[\n,]/)
    .map((s) => s.trim())
    .filter(Boolean);
}

export function FlowManualInputsEditor(props: FlowManualInputsEditorProps): JSX.Element {
  const [local] = splitProps(props, ['config', 'onUpdateInputs']);
  const manualInputs = () => readManualInputsFromConfig(local.config);

  const updateManualInput = (idx: number, patch: Partial<ManualInputSpec>): void => {
    local.onUpdateInputs(
      manualInputs().map((item, i) => (i === idx ? { ...item, ...patch } : item)),
    );
  };

  const removeManualInput = (idx: number): void => {
    local.onUpdateInputs(manualInputs().filter((_, i) => i !== idx));
  };

  const addManualInput = (): void => {
    local.onUpdateInputs([
      ...manualInputs(),
      { name: `input_${manualInputs().length + 1}`, label: '', type: 'string', required: false },
    ]);
  };

  return (
    <div class="flex flex-col gap-2">
      <div class="flex items-center justify-between gap-2">
        <span class="text-body-strong text-fg">Dispatch Inputs</span>
        <Button size="sm" variant="outline" onClick={addManualInput}>
          Add Input
        </Button>
      </div>
      <Show
        when={manualInputs().length > 0}
        fallback={
          <p class="text-meta text-muted">
            No typed inputs yet — Run executes immediately without a prompt.
          </p>
        }
      >
        <div class="flex flex-col gap-2">
          <For each={manualInputs()}>
            {(inp, idx) => (
              <div class="flex flex-col gap-2 rounded-control border border-card-line bg-card p-2">
                <div class="flex items-center justify-between gap-2">
                  <span class="text-code text-muted">#{idx() + 1}</span>
                  <Button
                    size="sm"
                    variant="ghost"
                    class="text-danger"
                    onClick={() => removeManualInput(idx())}
                  >
                    Remove
                  </Button>
                </div>
                <FormField label="Key (inputs.<name>)">
                  <Input
                    value={inp.name}
                    placeholder="profile"
                    onInput={(e) => updateManualInput(idx(), { name: e.currentTarget.value })}
                  />
                </FormField>
                <FormField label="Label">
                  <Input
                    value={inp.label ?? ''}
                    placeholder="Gate Profile"
                    onInput={(e) => updateManualInput(idx(), { label: e.currentTarget.value })}
                  />
                </FormField>
                <FormField label="Type">
                  <SelectField
                    aria-label={`Input ${idx() + 1} type`}
                    value={inp.type ?? 'string'}
                    options={[
                      { value: 'string', label: 'string' },
                      { value: 'choice', label: 'choice (select)' },
                      { value: 'boolean', label: 'boolean' },
                      { value: 'number', label: 'number' },
                    ]}
                    onChange={(v) => updateManualInput(idx(), { type: v })}
                  />
                </FormField>
                <Show when={inp.type === 'choice'}>
                  <FormField label="Options (comma-separated)">
                    <Input
                      value={(inp.options ?? []).join(', ')}
                      placeholder="fast, full, lint"
                      onInput={(e) =>
                        updateManualInput(idx(), {
                          options: parseCommaList(e.currentTarget.value),
                        })
                      }
                    />
                  </FormField>
                </Show>
                <FormField label="Default Value">
                  <Input
                    value={inp.default !== undefined ? String(inp.default) : ''}
                    onInput={(e) => updateManualInput(idx(), { default: e.currentTarget.value })}
                  />
                </FormField>
                <Checkbox
                  size="sm"
                  checked={inp.required === true}
                  onChange={(checked) => updateManualInput(idx(), { required: checked })}
                  label="Required input"
                />
              </div>
            )}
          </For>
        </div>
      </Show>
    </div>
  );
}
