import { splitProps, type JSX } from 'solid-js';
import { Button } from '../../components/ui/button';
import { Checkbox } from '../../components/ui/checkbox';
import { Disclosure } from '../../components/ui/collapsible';
import { FormField } from '../../components/ui/form-field';
import { Input } from '../../components/ui/input';
import { Textarea } from '../../components/ui/textarea';
import type { FlowNode } from '../../types/flow';

export interface FlowStepExecutionFieldsProps {
  readonly node: FlowNode;
  readonly onUpdateNode: (
    id: string,
    patch: Partial<
      Pick<FlowNode, 'if' | 'env' | 'working_directory' | 'timeout_sec' | 'continue_on_error'>
    >,
  ) => void;
}

function formatEnvLines(env?: Readonly<Record<string, string>>): string {
  if (!env) return '';
  return Object.entries(env)
    .map(([k, v]) => `${k}=${v}`)
    .join('\n');
}

function parseEnvLines(raw: string): Record<string, string> {
  const out: Record<string, string> = {};
  for (const line of raw.split('\n')) {
    const trimmed = line.trim();
    if (!trimmed) continue;
    const eq = trimmed.indexOf('=');
    if (eq <= 0) continue;
    const key = trimmed.slice(0, eq).trim();
    const val = trimmed.slice(eq + 1).trim();
    if (key) out[key] = val;
  }
  return out;
}

export function FlowStepExecutionFields(props: FlowStepExecutionFieldsProps): JSX.Element {
  const [local] = splitProps(props, ['node', 'onUpdateNode']);

  return (
    <Disclosure
      summary={<span class="text-body-strong text-fg">Execution &amp; Conditions</span>}
      summaryClass="border border-card-line bg-card px-2.5 py-1.5"
      contentClass="flex flex-col gap-2.5 pt-2"
    >
      <FormField label="If Condition (GitHub Actions expression)">
        <div class="flex flex-col gap-1">
          <Input
            class="text-code"
            value={local.node.if ?? ''}
            placeholder="success() | failure() | always() | trigger.branch == 'main'"
            onInput={(e) => local.onUpdateNode(local.node.id, { if: e.currentTarget.value })}
          />
          <div class="flex flex-wrap gap-1">
            <Button
              size="sm"
              variant="ghost"
              onClick={() => local.onUpdateNode(local.node.id, { if: 'success()' })}
            >
              success()
            </Button>
            <Button
              size="sm"
              variant="ghost"
              onClick={() => local.onUpdateNode(local.node.id, { if: 'failure()' })}
            >
              failure()
            </Button>
            <Button
              size="sm"
              variant="ghost"
              onClick={() => local.onUpdateNode(local.node.id, { if: 'always()' })}
            >
              always()
            </Button>
          </div>
        </div>
      </FormField>
      <FormField label="Working Directory (relative to repo)">
        <Input
          class="text-code"
          value={local.node.working_directory ?? ''}
          placeholder="cli or gui/frontend"
          onInput={(e) =>
            local.onUpdateNode(local.node.id, { working_directory: e.currentTarget.value })
          }
        />
      </FormField>
      <FormField label="Step Timeout (seconds, 0 = default)">
        <Input
          type="number"
          min="0"
          value={local.node.timeout_sec ? String(local.node.timeout_sec) : ''}
          placeholder="300"
          onInput={(e) =>
            local.onUpdateNode(local.node.id, {
              timeout_sec: Number(e.currentTarget.value) || 0,
            })
          }
        />
      </FormField>
      <Checkbox
        size="sm"
        checked={local.node.continue_on_error === true}
        onChange={(checked) => local.onUpdateNode(local.node.id, { continue_on_error: checked })}
        label="Continue workflow on step error"
      />
      <FormField label="Step Env (KEY=VALUE per line)">
        <Textarea
          rows={2}
          class="text-code"
          value={formatEnvLines(local.node.env)}
          placeholder="NODE_ENV=test"
          onInput={(e) =>
            local.onUpdateNode(local.node.id, { env: parseEnvLines(e.currentTarget.value) })
          }
        />
      </FormField>
    </Disclosure>
  );
}
