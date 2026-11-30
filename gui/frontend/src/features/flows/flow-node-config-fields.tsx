import { Show, createEffect, createSignal, splitProps, type JSX } from 'solid-js';
import { Checkbox } from '../../components/ui/checkbox';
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
        <label class="flex flex-col gap-1">
          <span class="text-meta font-medium">Gate Mode / Profile</span>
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
        </label>
        <label class="flex flex-col gap-1">
          <span class="text-meta font-medium">Custom Commands Override (one per line)</span>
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
        </label>
        <label class="flex flex-col gap-1">
          <span class="text-meta font-medium">Max Retries</span>
          <Input
            type="number"
            min="0"
            max="10"
            value={configTextValue(local.node.config, 'max_retries', '3')}
            onInput={(e) => updateKey('max_retries', Number(e.currentTarget.value) || 0)}
          />
        </label>
      </Show>

      <Show when={local.node.kind === 'fabrik.git_worktree'}>
        <label class="flex flex-col gap-1">
          <span class="text-meta font-medium">Worktree Operation</span>
          <SelectField
            aria-label="Worktree operation"
            value={configTextValue(local.node.config, 'op', 'create')}
            options={[
              { value: 'create', label: 'create (isolate HEAD)' },
              { value: 'cleanup', label: 'cleanup (remove temporary worktree)' },
            ]}
            onChange={(v) => updateKey('op', v)}
          />
        </label>
      </Show>

      <Show when={local.node.kind === 'control.condition'}>
        <label class="flex flex-col gap-1">
          <span class="text-meta font-medium">Variable / Step Field</span>
          <Input
            value={configTextValue(local.node.config, 'field', 'steps.n_gate.exit_code')}
            placeholder="steps.<node_id>.stdout"
            onInput={(e) => updateKey('field', e.currentTarget.value)}
          />
        </label>
        <label class="flex flex-col gap-1">
          <span class="text-meta font-medium">Operator</span>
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
        </label>
        <label class="flex flex-col gap-1">
          <span class="text-meta font-medium">Expected Value</span>
          <Input
            value={configTextValue(local.node.config, 'value', '')}
            onInput={(e) => updateKey('value', e.currentTarget.value)}
          />
        </label>
      </Show>

      <Show when={local.node.kind === 'connector.mcp_tool'}>
        <label class="flex flex-col gap-1">
          <span class="text-meta font-medium">MCP Server Name</span>
          <Input
            value={configTextValue(local.node.config, 'server', '')}
            placeholder="fabrik"
            onInput={(e) => updateKey('server', e.currentTarget.value)}
          />
        </label>
        <label class="flex flex-col gap-1">
          <span class="text-meta font-medium">Tool Name</span>
          <Input
            value={configTextValue(local.node.config, 'tool', '')}
            placeholder="issue_ready"
            onInput={(e) => updateKey('tool', e.currentTarget.value)}
          />
        </label>
        <label class="flex flex-col gap-1">
          <span class="text-meta font-medium">Arguments (JSON)</span>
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
          <Show when={mcpArgsError()}>
            <span class="text-body text-danger">{mcpArgsError()}</span>
          </Show>
        </label>
      </Show>

      <Show when={local.node.kind === 'connector.notify'}>
        <label class="flex flex-col gap-1">
          <span class="text-meta font-medium">Notification Title</span>
          <Input
            value={configTextValue(local.node.config, 'title', '')}
            placeholder="Local Machine CI"
            onInput={(e) => updateKey('title', e.currentTarget.value)}
          />
        </label>
        <label class="flex flex-col gap-1">
          <span class="text-meta font-medium">Message</span>
          <Textarea
            rows={2}
            value={configTextValue(local.node.config, 'message', '')}
            onInput={(e) => updateKey('message', e.currentTarget.value)}
          />
        </label>
        <label class="flex flex-col gap-1">
          <span class="text-meta font-medium">Level</span>
          <SelectField
            aria-label="Notification level"
            value={configTextValue(local.node.config, 'level', 'info')}
            options={[
              { value: 'info', label: 'info' },
              { value: 'error', label: 'error' },
            ]}
            onChange={(v) => updateKey('level', v)}
          />
        </label>
      </Show>

      <Show when={local.node.kind === 'connector.app_cli'}>
        <label class="flex flex-col gap-1">
          <span class="text-meta font-medium">Command</span>
          <Input
            class="text-code"
            value={configTextValue(local.node.config, 'command', '')}
            placeholder="git status --short"
            onInput={(e) => updateKey('command', e.currentTarget.value)}
          />
        </label>
      </Show>

      <Show when={local.node.kind === 'fabrik.issue_ops'}>
        <label class="flex flex-col gap-1">
          <span class="text-meta font-medium">Operation</span>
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
        </label>
        <label class="flex flex-col gap-1">
          <span class="text-meta font-medium">Reason / Note</span>
          <Input
            value={configTextValue(local.node.config, 'reason', '')}
            placeholder="Verified by Flow"
            onInput={(e) => updateKey('reason', e.currentTarget.value)}
          />
        </label>
      </Show>

      <Show when={local.node.kind === 'fabrik.graph_explore'}>
        <label class="flex flex-col gap-1">
          <span class="text-meta font-medium">Mode</span>
          <SelectField
            aria-label="Graph explore mode"
            value={configTextValue(local.node.config, 'mode', 'smart')}
            options={[
              { value: 'smart', label: 'smart' },
              { value: 'context360', label: 'context360' },
            ]}
            onChange={(v) => updateKey('mode', v)}
          />
        </label>
        <label class="flex flex-col gap-1">
          <span class="text-meta font-medium">Token Budget</span>
          <Input
            type="number"
            value={configTextValue(local.node.config, 'budget', '4000')}
            onInput={(e) => updateKey('budget', Number(e.currentTarget.value) || 4000)}
          />
        </label>
      </Show>

      <Show when={local.node.kind === 'connector.http_request'}>
        <label class="flex flex-col gap-1">
          <span class="text-meta font-medium">Method</span>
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
        </label>
        <label class="flex flex-col gap-1">
          <span class="text-meta font-medium">URL</span>
          <Input
            value={configTextValue(local.node.config, 'url', '')}
            placeholder="https://…"
            onInput={(e) => updateKey('url', e.currentTarget.value)}
          />
        </label>
      </Show>

      <Show when={local.node.kind === 'fabrik.memory_ops'}>
        <label class="flex flex-col gap-1">
          <span class="text-meta font-medium">Memory Operation</span>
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
        </label>
        <Show when={configTextValue(local.node.config, 'op', 'context') === 'search'}>
          <label class="flex flex-col gap-1">
            <span class="text-meta font-medium">Search Query</span>
            <Input
              value={configTextValue(local.node.config, 'query', '')}
              placeholder="architecture or feature keyword…"
              onInput={(e) => updateKey('query', e.currentTarget.value)}
            />
          </label>
        </Show>
        <Show when={configTextValue(local.node.config, 'op', 'context') === 'save'}>
          <label class="flex flex-col gap-1">
            <span class="text-meta font-medium">Observation Title</span>
            <Input
              value={configTextValue(local.node.config, 'title', '')}
              placeholder="Decision or run summary…"
              onInput={(e) => updateKey('title', e.currentTarget.value)}
            />
          </label>
          <label class="flex flex-col gap-1">
            <span class="text-meta font-medium">Observation Kind</span>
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
          </label>
          <label class="flex flex-col gap-1">
            <span class="text-meta font-medium">Body</span>
            <Textarea
              rows={2}
              value={configTextValue(local.node.config, 'body', '')}
              onInput={(e) => updateKey('body', e.currentTarget.value)}
            />
          </label>
        </Show>
      </Show>

      <Show when={local.node.kind === 'control.foreach_issue'}>
        <label class="flex flex-col gap-1">
          <span class="text-meta font-medium">Mode</span>
          <SelectField
            aria-label="ForEach issue mode"
            value={configTextValue(local.node.config, 'mode', 'collect')}
            options={[
              { value: 'collect', label: 'collect (emit ready issues + first trigger.issue)' },
              { value: 'iterate', label: 'iterate (run downstream subgraph per issue)' },
            ]}
            onChange={(v) => updateKey('mode', v)}
          />
        </label>
        <label class="flex flex-col gap-1">
          <span class="text-meta font-medium">Issue Kind Filter (optional)</span>
          <Input
            value={configTextValue(local.node.config, 'kind', '')}
            placeholder="task | bug | feature"
            onInput={(e) => updateKey('kind', e.currentTarget.value)}
          />
        </label>
        <label class="flex flex-col gap-1">
          <span class="text-meta font-medium">Max Items</span>
          <Input
            type="number"
            min="1"
            max="50"
            value={configTextValue(local.node.config, 'max_items', '10')}
            onInput={(e) => updateKey('max_items', Number(e.currentTarget.value) || 10)}
          />
        </label>
      </Show>

      <Show when={local.node.kind === 'control.human_cta'}>
        <label class="flex flex-col gap-1">
          <span class="text-meta font-medium">Review Instructions</span>
          <Textarea
            rows={2}
            value={configTextValue(local.node.config, 'prompt', '')}
            placeholder="What should the reviewer verify before approving?"
            onInput={(e) => updateKey('prompt', e.currentTarget.value)}
          />
        </label>
      </Show>

      <Show when={local.node.kind === 'connector.cross_repo'}>
        <label class="flex flex-col gap-1">
          <span class="text-meta font-medium">Target Repository Path</span>
          <Input
            class="text-code"
            value={configTextValue(local.node.config, 'repo_path', '')}
            placeholder="../other-repo or C:\\path\\to\\repo"
            onInput={(e) => updateKey('repo_path', e.currentTarget.value)}
          />
        </label>
      </Show>

      <Show when={local.node.kind === 'sandbox.unkernel'}>
        <label class="flex flex-col gap-1">
          <span class="text-meta font-medium">Sandbox Command</span>
          <Textarea
            rows={2}
            class="text-code"
            value={configTextValue(local.node.config, 'command', '')}
            placeholder="sh -c 'ls -la'"
            onInput={(e) => updateKey('command', e.currentTarget.value)}
          />
        </label>
        <label class="flex flex-col gap-1">
          <span class="text-meta font-medium">Distro</span>
          <SelectField
            aria-label="Sandbox distro"
            value={configTextValue(local.node.config, 'distro', 'alpine')}
            options={[
              { value: 'alpine', label: 'alpine' },
              { value: 'ubuntu', label: 'ubuntu' },
            ]}
            onChange={(v) => updateKey('distro', v)}
          />
        </label>
        <label class="flex flex-col gap-1">
          <span class="text-meta font-medium">Memory (MiB)</span>
          <Input
            type="number"
            min="128"
            max="2048"
            value={configTextValue(local.node.config, 'memory_mib', '512')}
            onInput={(e) => updateKey('memory_mib', Number(e.currentTarget.value) || 512)}
          />
        </label>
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
