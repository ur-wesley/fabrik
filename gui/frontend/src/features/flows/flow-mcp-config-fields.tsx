import { For, Show, createEffect, createMemo, createSignal, splitProps, type JSX } from 'solid-js';
import type { MCPToolInfo } from '../../../bindings/github.com/ur-wesley/fabrik/cli/canvasapi/models';
import type {
  DiscoveredServer,
  MCPToolResult,
} from '../../../bindings/github.com/ur-wesley/fabrik/cli/internal/connectors/models';
import { isReadOnlyMCPTool } from '../../components/markdown/widget-bridge';
import { Badge } from '../../components/ui/badge';
import { Button } from '../../components/ui/button';
import { ComboboxField, type ComboboxFieldOption } from '../../components/ui/combobox';
import { FormField } from '../../components/ui/form-field';
import { IconButton } from '../../components/ui/icon-button';
import { Input } from '../../components/ui/input';
import { Spinner } from '../../components/ui/spinner';
import { Textarea } from '../../components/ui/textarea';
import { api } from '../../lib/api';
import { isPlainRecord } from '../../lib/record-utils';
import {
  type SchemaParamHint,
  buildSchemaTemplate,
  extractSchemaParams,
  formatMCPResult,
} from './flow-mcp-schema';

export { buildSchemaTemplate, extractSchemaParams, type SchemaParamHint };

export interface FlowMcpConfigFieldsProps {
  readonly repoPath?: string;
  readonly config: Readonly<Record<string, unknown>> | undefined;
  readonly argsText: string;
  readonly argsError: string | null;
  readonly onUpdateKey: (key: string, value: unknown) => void;
  readonly onArgsInput: (raw: string) => void;
}

function configString(config: Readonly<Record<string, unknown>> | undefined, key: string): string {
  const val = config?.[key];
  return typeof val === 'string' ? val : '';
}

export function FlowMcpConfigFields(props: FlowMcpConfigFieldsProps): JSX.Element {
  const [local] = splitProps(props, [
    'repoPath',
    'config',
    'argsText',
    'argsError',
    'onUpdateKey',
    'onArgsInput',
  ]);

  const [servers, setServers] = createSignal<readonly DiscoveredServer[]>([]);
  const [serversLoading, setServersLoading] = createSignal(false);
  const [serversError, setServersError] = createSignal<string | null>(null);
  const [customServer, setCustomServer] = createSignal(false);

  const [tools, setTools] = createSignal<readonly MCPToolInfo[]>([]);
  const [toolsLoading, setToolsLoading] = createSignal(false);
  const [toolsError, setToolsError] = createSignal<string | null>(null);
  const [customTool, setCustomTool] = createSignal(false);

  const [confirmMutating, setConfirmMutating] = createSignal(false);
  const [testRunning, setTestRunning] = createSignal(false);
  const [testError, setTestError] = createSignal<string | null>(null);
  const [testResult, setTestResult] = createSignal<MCPToolResult | null>(null);

  let serverLoadSeq = 0;
  let toolLoadSeq = 0;

  const repo = (): string => (local.repoPath ?? '').trim();
  const serverName = (): string => configString(local.config, 'server').trim();
  const toolName = (): string => configString(local.config, 'tool').trim();

  const loadServers = async (): Promise<void> => {
    const seq = ++serverLoadSeq;
    setServersLoading(true);
    setServersError(null);
    const res = await api.canvasDiscoverMCPConnectors(repo());
    if (seq !== serverLoadSeq) {
      return;
    }
    setServersLoading(false);
    if (res.isErr()) {
      setServersError(res.error.message);
      setServers([]);
      return;
    }
    setServers(res.value);
  };

  createEffect(() => {
    repo();
    void loadServers();
  });

  createEffect(() => {
    const srv = serverName();
    const seq = ++toolLoadSeq;
    setConfirmMutating(false);
    setTestResult(null);
    setTestError(null);
    if (srv === '') {
      setTools([]);
      setToolsError(null);
      setToolsLoading(false);
      return;
    }
    setToolsLoading(true);
    setToolsError(null);
    void api.canvasListMCPTools(repo(), srv).then((res) => {
      if (seq !== toolLoadSeq) {
        return;
      }
      setToolsLoading(false);
      if (res.isErr()) {
        setToolsError(res.error.message);
        setTools([]);
        return;
      }
      setTools(res.value);
    });
  });

  const serverOptions = createMemo<readonly ComboboxFieldOption[]>(() => {
    const out: ComboboxFieldOption[] = servers().map((s) => ({
      value: s.name,
      label: s.source !== '' ? `${s.name} (${s.source})` : s.name,
    }));
    const current = serverName();
    if (current !== '' && !out.some((o) => o.value === current)) {
      out.unshift({ value: current, label: current });
    }
    return out;
  });

  const toolOptions = createMemo<readonly ComboboxFieldOption[]>(() => {
    const out: ComboboxFieldOption[] = tools().map((t) => ({
      value: t.name,
      label: t.name,
    }));
    const current = toolName();
    if (current !== '' && !out.some((o) => o.value === current)) {
      out.unshift({ value: current, label: current });
    }
    return out;
  });

  const selectedTool = createMemo<MCPToolInfo | undefined>(() => {
    const target = toolName();
    return target === '' ? undefined : tools().find((t) => t.name === target);
  });

  const schemaParams = createMemo<readonly SchemaParamHint[]>(() => {
    const t = selectedTool();
    return t !== undefined ? extractSchemaParams(t.input_schema) : [];
  });

  const toolIsReadOnly = createMemo<boolean>(() => {
    const t = selectedTool();
    if (t === undefined) {
      return isReadOnlyMCPTool(toolName(), undefined);
    }
    if (t.destructive === true) {
      return false;
    }
    return isReadOnlyMCPTool(t.name, t.read_only);
  });

  const handleFillTemplate = (): void => {
    const t = selectedTool();
    if (t === undefined) {
      return;
    }
    const template = buildSchemaTemplate(t.input_schema);
    local.onArgsInput(JSON.stringify(template, null, 2));
  };

  const executeTestTool = async (): Promise<void> => {
    const srv = serverName();
    const tl = toolName();
    if (srv === '' || tl === '' || local.argsError !== null) {
      return;
    }
    let parsedArgs: Record<string, unknown> = {};
    try {
      const parsed: unknown = JSON.parse(local.argsText.trim() === '' ? '{}' : local.argsText);
      if (isPlainRecord(parsed)) {
        parsedArgs = { ...parsed };
      }
    } catch {
      return;
    }
    setConfirmMutating(false);
    setTestRunning(true);
    setTestError(null);
    const res = await api.canvasCallMCPTool(repo(), srv, tl, parsedArgs);
    setTestRunning(false);
    if (res.isErr()) {
      setTestError(res.error.message);
      setTestResult(null);
      return;
    }
    setTestResult(res.value);
  };

  const handleTestClick = (): void => {
    if (!toolIsReadOnly()) {
      setConfirmMutating(true);
      return;
    }
    void executeTestTool();
  };

  return (
    <div class="flex flex-col gap-2.5">
      <FormField label="MCP Server Name" class="flex flex-col gap-1" error={serversError()}>
        <div class="flex items-center gap-1">
          <div class="min-w-0 flex-1">
            <Show
              when={!customServer() && serverOptions().length > 0}
              fallback={
                <Input
                  value={serverName()}
                  placeholder="fabrik"
                  aria-label="MCP Server Name"
                  onInput={(e) => local.onUpdateKey('server', e.currentTarget.value)}
                />
              }
            >
              <ComboboxField
                aria-label="MCP Server Name"
                value={serverName()}
                options={serverOptions()}
                placeholder="Select MCP server…"
                onChange={(next) => local.onUpdateKey('server', next)}
              />
            </Show>
          </div>
          <IconButton
            label="Refresh MCP servers"
            aria-label="Refresh MCP servers"
            disabled={serversLoading()}
            onClick={() => void loadServers()}
          >
            <Show when={!serversLoading()} fallback={<Spinner size="xs" />}>
              <span class="i-mdi-refresh size-3.5" aria-hidden="true" />
            </Show>
          </IconButton>
          <Button
            type="button"
            size="sm"
            variant="ghost"
            onClick={() => setCustomServer((prev) => !prev)}
          >
            {customServer() ? 'List' : 'Custom'}
          </Button>
        </div>
      </FormField>

      <FormField label="Tool Name" class="flex flex-col gap-1" error={toolsError()}>
        <div class="flex items-center gap-1">
          <div class="min-w-0 flex-1">
            <Show
              when={!customTool() && toolOptions().length > 0}
              fallback={
                <Input
                  value={toolName()}
                  placeholder="issue_ready"
                  aria-label="Tool Name"
                  onInput={(e) => {
                    setConfirmMutating(false);
                    local.onUpdateKey('tool', e.currentTarget.value);
                  }}
                />
              }
            >
              <ComboboxField
                aria-label="Tool Name"
                value={toolName()}
                options={toolOptions()}
                placeholder={toolsLoading() ? 'Loading tools…' : 'Select tool…'}
                onChange={(next) => {
                  setConfirmMutating(false);
                  local.onUpdateKey('tool', next);
                }}
              />
            </Show>
          </div>
          <Show when={toolsLoading()}>
            <Spinner size="xs" />
          </Show>
          <Button
            type="button"
            size="sm"
            variant="ghost"
            onClick={() => setCustomTool((prev) => !prev)}
          >
            {customTool() ? 'List' : 'Custom'}
          </Button>
        </div>
      </FormField>

      <Show when={selectedTool()}>
        {(tool) => (
          <div class="flex flex-col gap-2 rounded-card border border-line-subtle bg-surface/60 px-2.5 py-2">
            <div class="flex flex-wrap items-center justify-between gap-1.5">
              <span class="text-code font-medium text-fg">{tool().name}</span>
              <div class="flex items-center gap-1">
                <Show when={(tool().resource_uri ?? '') !== ''}>
                  <Badge variant="info">UI</Badge>
                </Show>
                <Show
                  when={tool().destructive === true}
                  fallback={
                    <Badge variant={toolIsReadOnly() ? 'success' : 'warning'}>
                      {toolIsReadOnly() ? 'read-only' : 'mutating'}
                    </Badge>
                  }
                >
                  <Badge variant="danger">destructive</Badge>
                </Show>
              </div>
            </div>

            <Show when={tool().description !== ''}>
              <p class="text-meta text-muted">{tool().description}</p>
            </Show>

            <Show when={schemaParams().length > 0}>
              <div class="flex flex-col gap-1 border-t border-line-subtle pt-1.5">
                <div class="flex items-center justify-between gap-2">
                  <span class="text-code text-muted">Parameters</span>
                  <Button type="button" size="sm" variant="secondary" onClick={handleFillTemplate}>
                    Fill template
                  </Button>
                </div>
                <ul class="flex flex-col gap-1">
                  <For each={schemaParams()}>
                    {(param) => (
                      <li class="flex flex-col gap-0.5 text-dense">
                        <div class="flex items-center gap-1.5">
                          <span class="font-mono text-code text-fg">{param.name}</span>
                          <span class="text-code text-muted">{param.type}</span>
                          <Show when={param.required}>
                            <Badge variant="neutral">required</Badge>
                          </Show>
                        </div>
                        <Show when={param.description !== ''}>
                          <span class="text-meta text-muted">{param.description}</span>
                        </Show>
                      </li>
                    )}
                  </For>
                </ul>
              </div>
            </Show>
          </div>
        )}
      </Show>

      <FormField label="Arguments (JSON)" class="flex flex-col gap-1" error={local.argsError}>
        <Textarea
          rows={3}
          class="text-code"
          aria-label="Arguments (JSON)"
          value={local.argsText}
          onInput={(e) => local.onArgsInput(e.currentTarget.value)}
        />
      </FormField>

      <div class="flex items-center justify-between gap-2">
        <Button
          type="button"
          size="sm"
          variant="secondary"
          disabled={
            testRunning() || serverName() === '' || toolName() === '' || local.argsError !== null
          }
          onClick={handleTestClick}
        >
          <Show when={!testRunning()} fallback={<Spinner size="xs" />}>
            <span class="i-mdi-play-outline size-3.5" aria-hidden="true" />
          </Show>
          <span>Test tool</span>
        </Button>
        <Show when={testResult() !== null || testError() !== null}>
          <Button
            type="button"
            size="sm"
            variant="ghost"
            onClick={() => {
              setTestResult(null);
              setTestError(null);
            }}
          >
            Clear output
          </Button>
        </Show>
      </div>

      <Show when={confirmMutating()}>
        <div
          role="alertdialog"
          aria-label="Confirm mutating MCP tool execution"
          class="flex flex-col gap-2 rounded-card border border-warning/30 bg-warning/10 px-2.5 py-2"
        >
          <p class="text-meta text-fg">
            Run mutating MCP tool <span class="font-mono">{toolName()}</span> against{' '}
            <span class="font-mono">{serverName()}</span>?
          </p>
          <div class="flex items-center gap-1.5">
            <Button type="button" size="sm" variant="danger" onClick={() => void executeTestTool()}>
              Confirm &amp; Run
            </Button>
            <Button
              type="button"
              size="sm"
              variant="ghost"
              onClick={() => setConfirmMutating(false)}
            >
              Cancel
            </Button>
          </div>
        </div>
      </Show>

      <Show when={testError() !== null}>
        <p
          role="alert"
          class="rounded-card border border-danger/30 bg-danger/10 px-2.5 py-2 text-meta text-danger"
        >
          {testError() ?? ''}
        </p>
      </Show>

      <Show when={testResult()}>
        {(result) => (
          <div class="flex flex-col gap-1 rounded-card border border-line-subtle bg-surface/60 px-2.5 py-2">
            <div class="flex items-center justify-between gap-2">
              <Badge variant={result().is_error ? 'danger' : 'success'}>
                {result().is_error ? 'Tool Error' : 'Preview Result'}
              </Badge>
            </div>
            <pre class="max-h-36 overflow-auto whitespace-pre-wrap break-words text-code text-fg">
              {formatMCPResult(result())}
            </pre>
          </div>
        )}
      </Show>
    </div>
  );
}
