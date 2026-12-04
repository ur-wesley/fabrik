import { Show, createEffect, createSignal, splitProps, type JSX } from 'solid-js';
import { Checkbox } from '../../components/ui/checkbox';
import { FormField } from '../../components/ui/form-field';
import { Input } from '../../components/ui/input';
import { SelectField } from '../../components/ui/select';
import { Textarea } from '../../components/ui/textarea';
import type { FlowNode, GitHooksStatusInfo } from '../../types/flow';
import { FlowFabrikOpsConfigFields } from './flow-fabrik-ops-config-fields';
import { FlowMcpConfigFields } from './flow-mcp-config-fields';
import { FlowTriggerConfigFields } from './flow-trigger-config-fields';
import { FlowWikiConfigFields } from './flow-wiki-config-fields';

export interface FlowNodeConfigFieldsProps {
  readonly node: FlowNode;
  readonly workflowSlug?: string;
  readonly repoPath?: string;
  readonly webhookBaseUrl?: string;
  readonly gitHooksStatus?: GitHooksStatusInfo | null;
  readonly onUpdateConfig: (next: Record<string, unknown>) => void;
  readonly onInstallGitHooks?: () => void;
  readonly onTestFire?: (nodeId: string) => void;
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

function configHeadersText(config: Readonly<Record<string, unknown>> | undefined): string {
  const headers = config?.headers;
  if (typeof headers !== 'object' || headers === null || Array.isArray(headers)) {
    return '';
  }
  return Object.entries(headers)
    .filter((entry): entry is [string, string] => typeof entry[1] === 'string')
    .map(([k, v]) => `${k}=${v}`)
    .join('\n');
}

function parseHeadersText(raw: string): Record<string, string> {
  const next: Record<string, string> = {};
  for (const line of raw.split('\n')) {
    const trimmed = line.trim();
    if (!trimmed) continue;
    const eq = trimmed.indexOf('=');
    const colon = trimmed.indexOf(':');
    const sep = eq > 0 && (colon < 0 || eq < colon) ? eq : colon;
    if (sep <= 0) continue;
    const key = trimmed.slice(0, sep).trim();
    const val = trimmed.slice(sep + 1).trim();
    if (key) {
      next[key] = val;
    }
  }
  return next;
}

export function FlowNodeConfigFields(props: FlowNodeConfigFieldsProps): JSX.Element {
  const [local] = splitProps(props, [
    'node',
    'workflowSlug',
    'repoPath',
    'webhookBaseUrl',
    'gitHooksStatus',
    'onUpdateConfig',
    'onInstallGitHooks',
    'onTestFire',
  ]);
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
      <Show when={local.node.kind.startsWith('trigger.')}>
        <FlowTriggerConfigFields
          node={local.node}
          workflowSlug={local.workflowSlug}
          repoPath={local.repoPath}
          webhookBaseUrl={local.webhookBaseUrl}
          gitHooksStatus={local.gitHooksStatus}
          onUpdateConfig={local.onUpdateConfig}
          onInstallGitHooks={local.onInstallGitHooks}
          onTestFire={local.onTestFire}
        />
      </Show>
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

      <Show when={local.node.kind === 'fabrik.wiki_ops'}>
        <FlowWikiConfigFields node={local.node} onUpdateConfig={local.onUpdateConfig} />
      </Show>

      <Show when={local.node.kind.startsWith('fabrik.') && local.node.kind !== 'fabrik.wiki_ops'}>
        <FlowFabrikOpsConfigFields node={local.node} onUpdateConfig={local.onUpdateConfig} />
      </Show>

      <Show when={local.node.kind === 'control.condition'}>
        <FormField label="Operator" class="flex flex-col gap-1">
          <SelectField
            aria-label="Condition operator"
            value={configTextValue(local.node.config, 'op', 'nonempty')}
            options={[
              { value: 'nonempty', label: 'nonempty' },
              { value: 'exit_zero', label: 'exit_zero' },
              { value: 'equals', label: 'equals' },
              { value: 'not_equals', label: 'not_equals' },
              { value: 'starts_with', label: 'starts_with' },
              { value: 'contains', label: 'contains' },
              { value: 'expr', label: 'expr (GitHub Actions expression)' },
            ]}
            onChange={(v) => updateKey('op', v)}
          />
        </FormField>
        <Show
          when={configTextValue(local.node.config, 'op', 'nonempty') === 'expr'}
          fallback={
            <>
              <FormField label="Variable / Step Field" class="flex flex-col gap-1">
                <Input
                  value={configTextValue(local.node.config, 'field', 'steps.n_gate.exit_code')}
                  placeholder="steps.<node_id>.stdout"
                  onInput={(e) => updateKey('field', e.currentTarget.value)}
                />
              </FormField>
              <FormField label="Expected Value" class="flex flex-col gap-1">
                <Input
                  value={configTextValue(local.node.config, 'value', '')}
                  onInput={(e) => updateKey('value', e.currentTarget.value)}
                />
              </FormField>
            </>
          }
        >
          <FormField
            label="Condition Expression"
            helper="Example: ${{ contains(steps.n_gate.stdout, 'ok') }}"
            class="flex flex-col gap-1"
          >
            <Textarea
              rows={2}
              class="text-code"
              placeholder="${{ steps.n_gate.status == 'passed' }}"
              value={configTextValue(local.node.config, 'expr', '')}
              onInput={(e) => updateKey('expr', e.currentTarget.value)}
            />
          </FormField>
        </Show>
      </Show>

      <Show when={local.node.kind === 'connector.mcp_tool'}>
        <FlowMcpConfigFields
          repoPath={local.repoPath}
          config={local.node.config}
          argsText={mcpArgsText()}
          argsError={mcpArgsError()}
          onUpdateKey={updateKey}
          onArgsInput={(raw) => {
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
              { value: 'success', label: 'success' },
              { value: 'warning', label: 'warning' },
              { value: 'error', label: 'error' },
            ]}
            onChange={(v) => updateKey('level', v)}
          />
        </FormField>
      </Show>

      <Show when={local.node.kind === 'connector.app_cli'}>
        <FormField
          label="Command"
          helper="Supports ${{ ... }} expressions and multiline scripts"
          class="flex flex-col gap-1"
        >
          <Textarea
            rows={3}
            class="text-code"
            value={configTextValue(local.node.config, 'command', '')}
            placeholder="git status --short"
            onInput={(e) => updateKey('command', e.currentTarget.value)}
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
              { value: 'PATCH', label: 'PATCH' },
              { value: 'DELETE', label: 'DELETE' },
              { value: 'HEAD', label: 'HEAD' },
            ]}
            onChange={(v) => updateKey('method', v)}
          />
        </FormField>
        <FormField label="URL" class="flex flex-col gap-1">
          <Input
            class="text-code"
            value={configTextValue(local.node.config, 'url', '')}
            placeholder="https://…"
            onInput={(e) => updateKey('url', e.currentTarget.value)}
          />
        </FormField>
        <FormField label="Headers (Key=Value per line)" class="flex flex-col gap-1">
          <Textarea
            rows={2}
            class="text-code"
            placeholder="Authorization=Bearer ${{ env.API_TOKEN }}"
            value={configHeadersText(local.node.config)}
            onInput={(e) => updateKey('headers', parseHeadersText(e.currentTarget.value))}
          />
        </FormField>
        <FormField label="Request Body" class="flex flex-col gap-1">
          <Textarea
            rows={3}
            class="text-code"
            placeholder='{"status":"${{ steps.n_gate.status }}"}'
            value={configTextValue(local.node.config, 'body', '')}
            onInput={(e) => updateKey('body', e.currentTarget.value)}
          />
        </FormField>
        <FormField label="Expected Status Code (optional)">
          <Input
            type="number"
            min="100"
            max="599"
            placeholder="200"
            value={
              typeof local.node.config?.expected_status === 'number' &&
              local.node.config.expected_status > 0
                ? String(local.node.config.expected_status)
                : ''
            }
            onInput={(e) => {
              const code = Number(e.currentTarget.value);
              updateKey('expected_status', code > 0 ? code : 0);
            }}
          />
        </FormField>
        <Checkbox
          size="sm"
          checked={configBoolValue(local.node.config, 'fail_on_error_status', false)}
          onChange={(checked) => updateKey('fail_on_error_status', checked)}
          label="Fail step on HTTP 4xx / 5xx status"
        />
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
        <FormField label="Max Priority (optional)" class="flex flex-col gap-1">
          <SelectField
            aria-label="Max priority filter"
            value={
              typeof local.node.config?.max_priority === 'number'
                ? String(local.node.config.max_priority)
                : ''
            }
            options={[
              { value: '', label: 'Any priority' },
              { value: '0', label: 'P0 only' },
              { value: '1', label: 'P0–P1' },
              { value: '2', label: 'P0–P2' },
              { value: '3', label: 'P0–P3' },
              { value: '4', label: 'P0–P4' },
            ]}
            onChange={(v) => {
              if (v === '') {
                const entries = Object.entries({ ...local.node.config }).filter(
                  ([k]) => k !== 'max_priority',
                );
                local.onUpdateConfig(Object.fromEntries(entries));
              } else {
                updateKey('max_priority', Number(v));
              }
            }}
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
