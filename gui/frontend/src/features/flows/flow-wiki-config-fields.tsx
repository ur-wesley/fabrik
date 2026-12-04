import { Show, splitProps, type JSX } from 'solid-js';
import { Checkbox } from '../../components/ui/checkbox';
import { FormField } from '../../components/ui/form-field';
import { Input } from '../../components/ui/input';
import { SegmentedControl } from '../../components/ui/segmented-control';
import { SelectField } from '../../components/ui/select';
import { Textarea } from '../../components/ui/textarea';
import type { FlowNode } from '../../types/flow';
import { FlowModelSelector } from './flow-model-selector';

export interface FlowWikiConfigFieldsProps {
  readonly node: FlowNode;
  readonly onUpdateConfig: (next: Record<string, unknown>) => void;
}

function strVal(
  cfg: Readonly<Record<string, unknown>> | undefined,
  key: string,
  fallback = '',
): string {
  const val = cfg?.[key];
  if (typeof val === 'string') return val;
  if (typeof val === 'number' || typeof val === 'boolean') return String(val);
  return fallback;
}

function boolVal(
  cfg: Readonly<Record<string, unknown>> | undefined,
  key: string,
  fallback = false,
): boolean {
  const val = cfg?.[key];
  return typeof val === 'boolean' ? val : fallback;
}

type WikiBuildScope = 'update' | 'replan' | 'fresh';

export function FlowWikiConfigFields(props: FlowWikiConfigFieldsProps): JSX.Element {
  const [local] = splitProps(props, ['node', 'onUpdateConfig']);

  const updateKey = (key: string, value: unknown): void => {
    local.onUpdateConfig({ ...local.node.config, [key]: value });
  };

  const patchConfig = (patch: Record<string, unknown>): void => {
    local.onUpdateConfig({ ...local.node.config, ...patch });
  };

  const op = (): string => strVal(local.node.config, 'op', 'build') || 'build';
  const mode = (): string => strVal(local.node.config, 'mode', 'auto') || 'auto';

  const buildScope = (): WikiBuildScope => {
    if (boolVal(local.node.config, 'fresh', false)) return 'fresh';
    if (boolVal(local.node.config, 'replan', false)) return 'replan';
    return 'update';
  };

  const setBuildScope = (next: string): void => {
    if (next === 'fresh') {
      patchConfig({ fresh: true, replan: false });
    } else if (next === 'replan') {
      patchConfig({ fresh: false, replan: true });
    } else {
      patchConfig({ fresh: false, replan: false });
    }
  };

  const concurrencyText = (): string => {
    const raw = local.node.config?.concurrency;
    return typeof raw === 'number' && raw > 0 ? String(raw) : '';
  };

  return (
    <div class="flex flex-col gap-3">
      <FormField label="Wiki Operation" class="flex flex-col gap-1">
        <SelectField
          aria-label="Wiki operation"
          value={op()}
          options={[
            { value: 'build', label: 'Build / Update Wiki' },
            { value: 'export_site', label: 'Export Static GitBook Site' },
            { value: 'status', label: 'Check Freshness / Status' },
            { value: 'ask', label: 'Ask Wiki Question' },
          ]}
          onChange={(v) => updateKey('op', v)}
        />
      </FormField>

      <Show when={op() === 'build'}>
        <div class="flex flex-col gap-1">
          <span class="text-meta font-medium text-muted">Build Kind</span>
          <SegmentedControl
            size="sm"
            fullWidth
            aria-label="Wiki build kind"
            value={mode()}
            onChange={(next) => {
              if (next === 'deterministic' && buildScope() === 'replan') {
                patchConfig({ mode: next, replan: false });
                return;
              }
              updateKey('mode', next);
            }}
            options={[
              { value: 'ai', label: 'AI Wiki' },
              { value: 'auto', label: 'Auto' },
              { value: 'deterministic', label: 'Quick (No AI)' },
            ]}
          />
        </div>

        <div class="flex flex-col gap-1">
          <span class="text-meta font-medium text-muted">Build Scope</span>
          <SegmentedControl
            size="sm"
            fullWidth
            aria-label="Wiki build scope"
            value={buildScope()}
            onChange={setBuildScope}
            options={
              mode() === 'deterministic'
                ? [
                    { value: 'update', label: 'Update' },
                    { value: 'fresh', label: 'Fresh' },
                  ]
                : [
                    { value: 'update', label: 'Update' },
                    { value: 'replan', label: 'Re-plan' },
                    { value: 'fresh', label: 'Fresh' },
                  ]
            }
          />
        </div>

        <Show when={mode() !== 'deterministic'}>
          <FlowModelSelector
            provider={strVal(local.node.config, 'provider', '')}
            model={strVal(local.node.config, 'model', '')}
            onChange={(provider, model) => patchConfig({ provider, model })}
          />
        </Show>

        <Checkbox
          size="sm"
          checked={boolVal(local.node.config, 'site', true)}
          onChange={(checked) => updateKey('site', checked)}
          label="Generate static GitBook HTML site"
        />

        <Checkbox
          size="sm"
          checked={boolVal(local.node.config, 'root_llms_txt', false)}
          onChange={(checked) => updateKey('root_llms_txt', checked)}
          label="Also write /llms.txt at repo root"
        />

        <FormField label="Parallel Page Concurrency" helper="Leave empty for default">
          <Input
            type="number"
            min="1"
            max="16"
            placeholder="4"
            value={concurrencyText()}
            onInput={(e) => {
              const parsed = Number(e.currentTarget.value);
              updateKey('concurrency', parsed > 0 ? parsed : 0);
            }}
          />
        </FormField>

        <FormField label="Wiki Output Directory" helper="Default: .fabrik/wiki">
          <Input
            class="text-code"
            placeholder=".fabrik/wiki"
            value={strVal(local.node.config, 'out_dir', '')}
            onInput={(e) => updateKey('out_dir', e.currentTarget.value)}
          />
        </FormField>
      </Show>

      <Show when={op() === 'export_site'}>
        <FormField label="Wiki Source Directory" helper="Default: .fabrik/wiki">
          <Input
            class="text-code"
            placeholder=".fabrik/wiki"
            value={strVal(local.node.config, 'out_dir', '')}
            onInput={(e) => updateKey('out_dir', e.currentTarget.value)}
          />
        </FormField>
        <FormField label="Site Output Directory" helper="Default: .fabrik/wiki/site">
          <Input
            class="text-code"
            placeholder=".fabrik/wiki/site"
            value={strVal(local.node.config, 'site_dir', '')}
            onInput={(e) => updateKey('site_dir', e.currentTarget.value)}
          />
        </FormField>
      </Show>

      <Show when={op() === 'status'}>
        <FormField label="Wiki Directory" helper="Default: .fabrik/wiki">
          <Input
            class="text-code"
            placeholder=".fabrik/wiki"
            value={strVal(local.node.config, 'out_dir', '')}
            onInput={(e) => updateKey('out_dir', e.currentTarget.value)}
          />
        </FormField>
        <Checkbox
          size="sm"
          checked={boolVal(local.node.config, 'fail_if_stale', false)}
          onChange={(checked) => updateKey('fail_if_stale', checked)}
          label="Fail step if wiki is missing or stale"
        />
      </Show>

      <Show when={op() === 'ask'}>
        <FormField label="Question" helper="Supports ${{ ... }} trigger/step expressions">
          <Textarea
            rows={3}
            placeholder="How does trigger execution work across CLI and GUI?"
            value={strVal(local.node.config, 'question', '')}
            onInput={(e) => updateKey('question', e.currentTarget.value)}
          />
        </FormField>
        <FlowModelSelector
          provider={strVal(local.node.config, 'provider', '')}
          model={strVal(local.node.config, 'model', '')}
          onChange={(provider, model) => patchConfig({ provider, model })}
        />
        <FormField label="Wiki Directory" helper="Default: .fabrik/wiki">
          <Input
            class="text-code"
            placeholder=".fabrik/wiki"
            value={strVal(local.node.config, 'out_dir', '')}
            onInput={(e) => updateKey('out_dir', e.currentTarget.value)}
          />
        </FormField>
      </Show>
    </div>
  );
}
