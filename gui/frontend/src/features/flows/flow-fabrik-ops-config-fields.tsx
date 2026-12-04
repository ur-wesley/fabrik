import { Show, splitProps, type JSX } from 'solid-js';
import { Checkbox } from '../../components/ui/checkbox';
import { FormField } from '../../components/ui/form-field';
import { Input } from '../../components/ui/input';
import { SelectField } from '../../components/ui/select';
import { Textarea } from '../../components/ui/textarea';
import type { FlowNode } from '../../types/flow';

export interface FlowFabrikOpsConfigFieldsProps {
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

function labelsText(cfg: Readonly<Record<string, unknown>> | undefined): string {
  const raw = cfg?.labels;
  if (Array.isArray(raw)) {
    return raw.filter((v): v is string => typeof v === 'string').join(', ');
  }
  return typeof raw === 'string' ? raw : '';
}

export function FlowFabrikOpsConfigFields(props: FlowFabrikOpsConfigFieldsProps): JSX.Element {
  const [local] = splitProps(props, ['node', 'onUpdateConfig']);

  const updateKey = (key: string, value: unknown): void => {
    local.onUpdateConfig({ ...local.node.config, [key]: value });
  };

  const issueOp = (): string => strVal(local.node.config, 'op', 'claim') || 'claim';
  const memoryOp = (): string => strVal(local.node.config, 'op', 'context') || 'context';

  return (
    <>
      <Show when={local.node.kind === 'fabrik.git_worktree'}>
        <FormField label="Worktree Operation" class="flex flex-col gap-1">
          <SelectField
            aria-label="Worktree operation"
            value={strVal(local.node.config, 'op', 'create')}
            options={[
              { value: 'create', label: 'create (isolate HEAD)' },
              { value: 'cleanup', label: 'cleanup (remove temporary worktree)' },
            ]}
            onChange={(v) => updateKey('op', v)}
          />
        </FormField>
      </Show>

      <Show when={local.node.kind === 'fabrik.issue_ops'}>
        <FormField label="Operation" class="flex flex-col gap-1">
          <SelectField
            aria-label="Issue operation"
            value={issueOp()}
            options={[
              { value: 'claim', label: 'claim' },
              { value: 'create', label: 'create' },
              { value: 'note', label: 'note' },
              { value: 'close', label: 'close' },
              { value: 'unclaim', label: 'unclaim' },
              { value: 'dep', label: 'dep (link blocker)' },
            ]}
            onChange={(v) => updateKey('op', v)}
          />
        </FormField>

        <Show when={issueOp() !== 'create'}>
          <FormField label="Issue ID Override" helper="Leave empty to use workflow issue">
            <Input
              class="text-code"
              value={strVal(local.node.config, 'issue_id', '')}
              placeholder="${{ trigger.issue.id }}"
              onInput={(e) => updateKey('issue_id', e.currentTarget.value)}
            />
          </FormField>
        </Show>

        <Show when={issueOp() === 'create'}>
          <FormField label="Issue Title">
            <Input
              value={strVal(local.node.config, 'title', '')}
              placeholder="Follow-up from workflow ${{ run.id }}"
              onInput={(e) => updateKey('title', e.currentTarget.value)}
            />
          </FormField>
          <FormField label="Issue Kind" class="flex flex-col gap-1">
            <SelectField
              aria-label="Issue kind"
              value={strVal(local.node.config, 'kind', 'task')}
              options={[
                { value: 'task', label: 'task' },
                { value: 'bug', label: 'bug' },
                { value: 'feature', label: 'feature' },
                { value: 'chore', label: 'chore' },
              ]}
              onChange={(v) => updateKey('kind', v)}
            />
          </FormField>
          <FormField label="Priority" class="flex flex-col gap-1">
            <SelectField
              aria-label="Issue priority"
              value={strVal(local.node.config, 'priority', '2')}
              options={[
                { value: '0', label: 'P0 — Critical' },
                { value: '1', label: 'P1 — High' },
                { value: '2', label: 'P2 — Medium' },
                { value: '3', label: 'P3 — Low' },
                { value: '4', label: 'P4 — Backlog' },
              ]}
              onChange={(v) => updateKey('priority', Number(v))}
            />
          </FormField>
          <FormField label="Body">
            <Textarea
              rows={2}
              value={strVal(local.node.config, 'body', '')}
              onInput={(e) => updateKey('body', e.currentTarget.value)}
            />
          </FormField>
          <FormField label="Acceptance Criteria">
            <Textarea
              rows={2}
              value={strVal(local.node.config, 'acceptance', '')}
              onInput={(e) => updateKey('acceptance', e.currentTarget.value)}
            />
          </FormField>
          <FormField label="Labels (comma separated)">
            <Input
              value={labelsText(local.node.config)}
              placeholder="ci, automated"
              onInput={(e) =>
                updateKey(
                  'labels',
                  e.currentTarget.value
                    .split(',')
                    .map((s) => s.trim())
                    .filter(Boolean),
                )
              }
            />
          </FormField>
        </Show>

        <Show when={issueOp() === 'dep'}>
          <FormField label="Blocker Issue ID">
            <Input
              class="text-code"
              value={strVal(local.node.config, 'blocker_id', '')}
              placeholder="f-abc1"
              onInput={(e) => updateKey('blocker_id', e.currentTarget.value)}
            />
          </FormField>
          <FormField label="Dependency Kind" class="flex flex-col gap-1">
            <SelectField
              aria-label="Dependency kind"
              value={strVal(local.node.config, 'dep_kind', 'blocks')}
              options={[
                { value: 'blocks', label: 'blocks' },
                { value: 'related', label: 'related' },
                { value: 'duplicates', label: 'duplicates' },
              ]}
              onChange={(v) => updateKey('dep_kind', v)}
            />
          </FormField>
        </Show>

        <Show when={issueOp() === 'close' || issueOp() === 'note'}>
          <FormField label="Reason / Note" class="flex flex-col gap-1">
            <Textarea
              rows={2}
              value={strVal(local.node.config, 'reason', '')}
              placeholder="Verified by Flow"
              onInput={(e) => updateKey('reason', e.currentTarget.value)}
            />
          </FormField>
        </Show>

        <Show when={issueOp() === 'close' || issueOp() === 'unclaim'}>
          <Checkbox
            size="sm"
            checked={boolVal(local.node.config, 'force', false)}
            onChange={(checked) => updateKey('force', checked)}
            label="Force operation (ignore assignee / blockers)"
          />
        </Show>
      </Show>

      <Show when={local.node.kind === 'fabrik.graph_explore'}>
        <FormField label="Mode" class="flex flex-col gap-1">
          <SelectField
            aria-label="Graph explore mode"
            value={strVal(local.node.config, 'mode', 'smart')}
            options={[
              { value: 'smart', label: 'smart (natural-language / keyword search)' },
              { value: 'context360', label: 'context360 (callers/callees of symbol)' },
            ]}
            onChange={(v) => updateKey('mode', v)}
          />
        </FormField>
        <FormField label="Query / Symbol" helper="Leave empty for workflow issue or entrypoints">
          <Input
            class="text-code"
            value={strVal(local.node.config, 'query', '')}
            placeholder="architecture entrypoints or RunWorkflow"
            onInput={(e) => updateKey('query', e.currentTarget.value)}
          />
        </FormField>
        <FormField label="Token Budget" class="flex flex-col gap-1">
          <Input
            type="number"
            value={strVal(local.node.config, 'budget', '4000')}
            onInput={(e) => updateKey('budget', Number(e.currentTarget.value) || 4000)}
          />
        </FormField>
        <Checkbox
          size="sm"
          checked={boolVal(local.node.config, 'fail_if_missing', false)}
          onChange={(checked) => updateKey('fail_if_missing', checked)}
          label="Fail step if .fabrik/graph.db is missing"
        />
      </Show>

      <Show when={local.node.kind === 'fabrik.memory_ops'}>
        <FormField label="Memory Operation" class="flex flex-col gap-1">
          <SelectField
            aria-label="Memory operation"
            value={memoryOp()}
            options={[
              { value: 'context', label: 'context (load recent project observations)' },
              { value: 'search', label: 'search (FTS query)' },
              { value: 'save', label: 'save (persist observation)' },
            ]}
            onChange={(v) => updateKey('op', v)}
          />
        </FormField>
        <Show when={memoryOp() === 'search'}>
          <FormField label="Search Query" class="flex flex-col gap-1">
            <Input
              value={strVal(local.node.config, 'query', '')}
              placeholder="architecture or feature keyword…"
              onInput={(e) => updateKey('query', e.currentTarget.value)}
            />
          </FormField>
          <FormField label="Kind Filter (optional)">
            <Input
              value={strVal(local.node.config, 'kind', '')}
              placeholder="decision | bugfix | pattern"
              onInput={(e) => updateKey('kind', e.currentTarget.value)}
            />
          </FormField>
          <Checkbox
            size="sm"
            checked={boolVal(local.node.config, 'all_projects', true)}
            onChange={(checked) => updateKey('all_projects', checked)}
            label="Search across all projects"
          />
        </Show>
        <Show when={memoryOp() === 'context' || memoryOp() === 'search'}>
          <FormField label="Project Override (optional)">
            <Input
              value={strVal(local.node.config, 'project', '')}
              placeholder="Current repo project"
              onInput={(e) => updateKey('project', e.currentTarget.value)}
            />
          </FormField>
          <FormField label="Result Limit">
            <Input
              type="number"
              min="1"
              max="100"
              value={strVal(local.node.config, 'limit', '10')}
              onInput={(e) => updateKey('limit', Number(e.currentTarget.value) || 10)}
            />
          </FormField>
        </Show>
        <Show when={memoryOp() === 'save'}>
          <FormField label="Observation Title" class="flex flex-col gap-1">
            <Input
              value={strVal(local.node.config, 'title', '')}
              placeholder="Decision or run summary…"
              onInput={(e) => updateKey('title', e.currentTarget.value)}
            />
          </FormField>
          <FormField label="Observation Kind" class="flex flex-col gap-1">
            <SelectField
              aria-label="Observation kind"
              value={strVal(local.node.config, 'kind', 'decision')}
              options={[
                { value: 'decision', label: 'decision' },
                { value: 'discovery', label: 'discovery' },
                { value: 'bugfix', label: 'bugfix' },
                { value: 'pattern', label: 'pattern' },
                { value: 'handoff', label: 'handoff' },
              ]}
              onChange={(v) => updateKey('kind', v)}
            />
          </FormField>
          <FormField label="Topic Key (optional)" helper="Upsert existing decision topic">
            <Input
              class="text-code"
              value={strVal(local.node.config, 'topic_key', '')}
              placeholder="arch/flow-actions"
              onInput={(e) => updateKey('topic_key', e.currentTarget.value)}
            />
          </FormField>
          <FormField label="Body" class="flex flex-col gap-1">
            <Textarea
              rows={2}
              value={strVal(local.node.config, 'body', '')}
              onInput={(e) => updateKey('body', e.currentTarget.value)}
            />
          </FormField>
        </Show>
      </Show>
    </>
  );
}
