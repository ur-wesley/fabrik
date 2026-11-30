import { Show, createEffect, createSignal, splitProps, type JSX } from 'solid-js';
import { Checkbox } from '../../components/ui/checkbox';
import { FormField } from '../../components/ui/form-field';
import { Input } from '../../components/ui/input';
import { SelectField } from '../../components/ui/select';
import { Textarea } from '../../components/ui/textarea';
import type { FlowNode } from '../../types/flow';

export interface FlowNodeConfigFieldsProps {
  readonly node: FlowNode;
  readonly onUpdateConfig: (next: Record<string, unknown>) => void;
}

function configTextValue(
  config: Readonly<Record<string, unknown>> | undefined,
  key: string,
  fallback: string,
): string {
  const val = config?.[key];
  if (typeof val === 'string') return val;
  if (typeof val === 'number' || typeof val === 'boolean') return String(val);
  return fallback;
}

function configBoolValue(
  config: Readonly<Record<string, unknown>> | undefined,
  key: string,
  fallback = false,
): boolean {
  const val = config?.[key];
  return typeof val === 'boolean' ? val : fallback;
}

function configCommandsValue(config: Readonly<Record<string, unknown>> | undefined): string {
  const commands = config?.commands;
  if (!Array.isArray(commands)) return '';
  return commands.map((entry) => (typeof entry === 'string' ? entry : '')).join('\n');
}

function configArgsText(config: Readonly<Record<string, unknown>> | undefined): string {
  const args = config?.args;
  if (typeof args === 'string') return args;
  if (typeof args === 'object' && args !== null && !Array.isArray(args)) {
    return JSON.stringify(args, null, 2);
  }
  return '{}';
}

export function FlowNodeConfigFields(props: FlowNodeConfigFieldsProps): JSX.Element {
  const [local] = splitProps(props, ['node', 'onUpdateConfig']);
  const [mcpArgsText, setMcpArgsText] = createSignal('{}');
  const [mcpArgsError, setMcpArgsError] = createSignal<string | null>(null);

  createEffect(() => {
    setMcpArgsText(configArgsText(local.node.config));
    setMcpArgsError(null);
  });

  const updateKey = (key: string, value: unknown): void => {
    local.onUpdateConfig({ ...local.node.config, [key]: value });
  };

  return (
    <>
      <Show when={local.node.kind === 'control.quality_gate'}>
        <Checkbox
          size="sm"
          checked={configBoolValue(local.node.config, 'auto_detect', true)}
          onChange={(checked) => updateKey('auto_detect', checked)}
          label="Auto-detect repo stack commands (Go, Bun, Rust, Python)"
        />
        <FormField label="Gate Mode / Profile" class="flex flex-col gap-1">
          <SelectField
            aria-label="Gate mode or profile"
            value={
              configTextValue(local.node.config, 'mode', '') === 'git_hygiene'
                ? 'git_hygiene'
                : configTextValue(local.node.config, 'profile', 'full')
            }
            options={[
              { value: 'full', label: 'Full CI (test + lint + build)' },
              { value: 'fast', label: 'Fast CI (unit tests + lint)' },
              { value: 'lint', label: 'Lint & Vet only' },
              { value: 'build', label: 'Build only' },
              { value: 'git_hygiene', label: 'Git Diff & Secret Hygiene Scan' },
            ]}
            onChange={(v) => {
              if (v === 'git_hygiene') {
                local.onUpdateConfig({ ...local.node.config, mode: 'git_hygiene' });
              } else {
                const entries = Object.entries({ ...local.node.config, profile: v }).filter(
                  ([k]) => k !== 'mode',
                );
                local.onUpdateConfig(Object.fromEntries(entries));
              }
            }}
          />
        </FormField>
        <FormField label="Custom Commands Override (one per line)" class="flex flex-col gap-1">
          <Textarea
            rows={3}
            class="text-code"
            placeholder="Leave empty when Auto-detect is enabled…"
            value={configCommandsValue(local.node.config)}
            onInput={(e) =>
              updateKey(
                'commands',
                e.currentTarget.value
                  .split('\n')
                  .map((l) => l.trim())
                  .filter(Boolean),
              )
            }
          />
        </FormField>
        <FormField label="Max Retries" class="flex flex-col gap-1">
          <Input
            type="number"
            min="0"
            max="10"
            value={configTextValue(local.node.config, 'max_retries', '3')}
            onInput={(e) => updateKey('max_retries', Number(e.currentTarget.value) || 0)}
          />
        </FormField>
      </Show>

      <Show when={local.node.kind === 'fabrik.git_worktree'}>
        <FormField label="Worktree Operation" class="flex flex-col gap-1">
          <SelectField
            aria-label="Worktree operation"
            value={configTextValue(local.node.config, 'op', 'create')}
            options={[
              { value: 'create', label: 'create (isolate HEAD)' },
              { value: 'cleanup', label: 'cleanup (remove temporary worktree)' },
            ]}
            onChange={(v) => updateKey('op', v)}
          />
        </FormField>
      </Show>

      <Show when={local.node.kind === 'control.condition'}>
        <FormField label="Variable / Step Field" class="flex flex-col gap-1">
          <Input
            value={configTextValue(local.node.config, 'field', 'steps.n_gate.exit_code')}
            placeholder="steps.<node_id>.stdout"
            onInput={(e) => updateKey('field', e.currentTarget.value)}
          />
        </FormField>
        <FormField label="Operator" class="flex flex-col gap-1">
          <SelectField
            aria-label="Condition operator"
            value={configTextValue(local.node.config, 'op', 'nonempty')}
            options={[
              { value: 'nonempty', label: 'nonempty' },
              { value: 'exit_zero', label: 'exit_zero' },
              { value: 'equals', label: 'equals' },
              { value: 'contains', label: 'contains' },
            ]}
            onChange={(v) => updateKey('op', v)}
          />
        </FormField>
        <FormField label="Expected Value" class="flex flex-col gap-1">
          <Input
            value={configTextValue(local.node.config, 'value', '')}
            onInput={(e) => updateKey('value', e.currentTarget.value)}
          />
        </FormField>
      </Show>

      <Show when={local.node.kind === 'connector.mcp_tool'}>
        <FormField label="MCP Server Name" class="flex flex-col gap-1">
          <Input
            value={configTextValue(local.node.config, 'server', '')}
            placeholder="fabrik"
            onInput={(e) => updateKey('server', e.currentTarget.value)}
          />
        </FormField>
        <FormField label="Tool Name" class="flex flex-col gap-1">
          <Input
            value={configTextValue(local.node.config, 'tool', '')}
            placeholder="issue_ready"
            onInput={(e) => updateKey('tool', e.currentTarget.value)}
          />
        </FormField>
        <FormField label="Arguments (JSON)" class="flex flex-col gap-1" error={mcpArgsError()}>
          <Textarea
            rows={3}
            class="text-code"
            value={mcpArgsText()}
            onInput={(e) => {
              const raw = e.currentTarget.value;
              setMcpArgsText(raw);
              try {
                const parsed: unknown = JSON.parse(raw || '{}');
                if (typeof parsed !== 'object' || parsed === null || Array.isArray(parsed)) {
                  setMcpArgsError('Arguments must be a JSON object');
                  return;
                }
                setMcpArgsError(null);
                updateKey('args', parsed);
              } catch (err) {
                setMcpArgsError(err instanceof Error ? err.message : 'Invalid JSON');
              }
            }}
          />
        </FormField>
      </Show>

      <Show when={local.node.kind === 'connector.notify'}>
        <FormField label="Notification Title" class="flex flex-col gap-1">
          <Input
            value={configTextValue(local.node.config, 'title', '')}
            placeholder="Local Machine CI"
            onInput={(e) => updateKey('title', e.currentTarget.value)}
          />
        </FormField>
        <FormField label="Message" class="flex flex-col gap-1">
          <Textarea
            rows={2}
            value={configTextValue(local.node.config, 'message', '')}
            onInput={(e) => updateKey('message', e.currentTarget.value)}
          />
        </FormField>
        <FormField label="Level" class="flex flex-col gap-1">
          <SelectField
            aria-label="Notification level"
            value={configTextValue(local.node.config, 'level', 'info')}
            options={[
              { value: 'info', label: 'info' },
              { value: 'error', label: 'error' },
            ]}
            onChange={(v) => updateKey('level', v)}
          />
        </FormField>
      </Show>

      <Show when={local.node.kind === 'connector.app_cli'}>
        <FormField label="Command" class="flex flex-col gap-1">
          <Input
            class="text-code"
            value={configTextValue(local.node.config, 'command', '')}
            placeholder="git status --short"
            onInput={(e) => updateKey('command', e.currentTarget.value)}
          />
        </FormField>
      </Show>

      <Show when={local.node.kind === 'fabrik.issue_ops'}>
        <FormField label="Operation" class="flex flex-col gap-1">
          <SelectField
            aria-label="Issue operation"
            value={configTextValue(local.node.config, 'op', 'claim')}
            options={[
              { value: 'claim', label: 'claim' },
              { value: 'close', label: 'close' },
              { value: 'note', label: 'note' },
            ]}
            onChange={(v) => updateKey('op', v)}
          />
        </FormField>
        <FormField label="Reason / Note" class="flex flex-col gap-1">
          <Input
            value={configTextValue(local.node.config, 'reason', '')}
            placeholder="Verified by Flow"
            onInput={(e) => updateKey('reason', e.currentTarget.value)}
          />
        </FormField>
      </Show>

      <Show when={local.node.kind === 'fabrik.graph_explore'}>
        <FormField label="Mode" class="flex flex-col gap-1">
          <SelectField
            aria-label="Graph explore mode"
            value={configTextValue(local.node.config, 'mode', 'smart')}
            options={[
              { value: 'smart', label: 'smart' },
              { value: 'context360', label: 'context360' },
            ]}
            onChange={(v) => updateKey('mode', v)}
          />
        </FormField>
        <FormField label="Token Budget" class="flex flex-col gap-1">
          <Input
            type="number"
            value={configTextValue(local.node.config, 'budget', '4000')}
            onInput={(e) => updateKey('budget', Number(e.currentTarget.value) || 4000)}
          />
        </FormField>
      </Show>

      <Show when={local.node.kind === 'connector.http_request'}>
        <FormField label="Method" class="flex flex-col gap-1">
          <SelectField
            aria-label="HTTP method"
            value={configTextValue(local.node.config, 'method', 'GET')}
            options={[
              { value: 'GET', label: 'GET' },
              { value: 'POST', label: 'POST' },
              { value: 'PUT', label: 'PUT' },
              { value: 'DELETE', label: 'DELETE' },
            ]}
            onChange={(v) => updateKey('method', v)}
          />
        </FormField>
        <FormField label="URL" class="flex flex-col gap-1">
          <Input
            value={configTextValue(local.node.config, 'url', '')}
            placeholder="https://…"
            onInput={(e) => updateKey('url', e.currentTarget.value)}
          />
        </FormField>
      </Show>

      <Show when={local.node.kind === 'fabrik.memory_ops'}>
        <FormField label="Memory Operation" class="flex flex-col gap-1">
          <SelectField
            aria-label="Memory operation"
            value={configTextValue(local.node.config, 'op', 'context')}
            options={[
              { value: 'context', label: 'context (load recent project observations)' },
              { value: 'search', label: 'search (FTS query)' },
              { value: 'save', label: 'save (persist observation)' },
            ]}
            onChange={(v) => updateKey('op', v)}
          />
        </FormField>
        <Show when={configTextValue(local.node.config, 'op', 'context') === 'search'}>
          <FormField label="Search Query" class="flex flex-col gap-1">
            <Input
              value={configTextValue(local.node.config, 'query', '')}
              placeholder="architecture or feature keyword…"
              onInput={(e) => updateKey('query', e.currentTarget.value)}
            />
          </FormField>
        </Show>
        <Show when={configTextValue(local.node.config, 'op', 'context') === 'save'}>
          <FormField label="Observation Title" class="flex flex-col gap-1">
            <Input
              value={configTextValue(local.node.config, 'title', '')}
              placeholder="Decision or run summary…"
              onInput={(e) => updateKey('title', e.currentTarget.value)}
            />
          </FormField>
          <FormField label="Observation Kind" class="flex flex-col gap-1">
            <SelectField
              aria-label="Observation kind"
              value={configTextValue(local.node.config, 'kind', 'decision')}
              options={[
                { value: 'decision', label: 'decision' },
                { value: 'discovery', label: 'discovery' },
                { value: 'bugfix', label: 'bugfix' },
                { value: 'feature', label: 'feature' },
              ]}
              onChange={(v) => updateKey('kind', v)}
            />
          </FormField>
          <FormField label="Body" class="flex flex-col gap-1">
            <Textarea
              rows={2}
              value={configTextValue(local.node.config, 'body', '')}
              onInput={(e) => updateKey('body', e.currentTarget.value)}
            />
          </FormField>
        </Show>
      </Show>

      <Show when={local.node.kind === 'control.foreach_issue'}>
        <FormField label="Mode" class="flex flex-col gap-1">
          <SelectField
            aria-label="ForEach issue mode"
            value={configTextValue(local.node.config, 'mode', 'collect')}
            options={[
              { value: 'collect', label: 'collect (emit ready issues + first trigger.issue)' },
              { value: 'iterate', label: 'iterate (run downstream subgraph per issue)' },
            ]}
            onChange={(v) => updateKey('mode', v)}
          />
        </FormField>
        <FormField label="Issue Kind Filter (optional)" class="flex flex-col gap-1">
          <Input
            value={configTextValue(local.node.config, 'kind', '')}
            placeholder="task | bug | feature"
            onInput={(e) => updateKey('kind', e.currentTarget.value)}
          />
        </FormField>
        <FormField label="Max Items" class="flex flex-col gap-1">
          <Input
            type="number"
            min="1"
            max="50"
            value={configTextValue(local.node.config, 'max_items', '10')}
            onInput={(e) => updateKey('max_items', Number(e.currentTarget.value) || 10)}
          />
        </FormField>
      </Show>

      <Show when={local.node.kind === 'control.human_cta'}>
        <FormField label="Review Instructions" class="flex flex-col gap-1">
          <Textarea
            rows={2}
            value={configTextValue(local.node.config, 'prompt', '')}
            placeholder="What should the reviewer verify before approving?"
            onInput={(e) => updateKey('prompt', e.currentTarget.value)}
          />
        </FormField>
      </Show>

      <Show when={local.node.kind === 'connector.cross_repo'}>
        <FormField label="Target Repository Path" class="flex flex-col gap-1">
          <Input
            class="text-code"
            value={configTextValue(local.node.config, 'repo_path', '')}
            placeholder="../other-repo or C:\\path\\to\\repo"
            onInput={(e) => updateKey('repo_path', e.currentTarget.value)}
          />
        </FormField>
      </Show>

      <Show when={local.node.kind === 'sandbox.unkernel'}>
        <FormField label="Sandbox Command" class="flex flex-col gap-1">
          <Textarea
            rows={2}
            class="text-code"
            value={configTextValue(local.node.config, 'command', '')}
            placeholder="sh -c 'ls -la'"
            onInput={(e) => updateKey('command', e.currentTarget.value)}
          />
        </FormField>
        <FormField label="Distro" class="flex flex-col gap-1">
          <SelectField
            aria-label="Sandbox distro"
            value={configTextValue(local.node.config, 'distro', 'alpine')}
            options={[
              { value: 'alpine', label: 'alpine' },
              { value: 'ubuntu', label: 'ubuntu' },
            ]}
            onChange={(v) => updateKey('distro', v)}
          />
        </FormField>
        <FormField label="Memory (MiB)" class="flex flex-col gap-1">
          <Input
            type="number"
            min="128"
            max="2048"
            value={configTextValue(local.node.config, 'memory_mib', '512')}
            onInput={(e) => updateKey('memory_mib', Number(e.currentTarget.value) || 512)}
          />
        </FormField>
        <Checkbox
          size="sm"
          checked={configBoolValue(local.node.config, 'net', false)}
          onChange={(checked) => updateKey('net', checked)}
          label="Enable sandbox networking"
        />
      </Show>
    </>
  );
}
