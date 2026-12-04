import { Show, createEffect, createMemo, createSignal, splitProps, type JSX } from 'solid-js';
import { Sidebar } from '../../components/layout/sidebar';
import { Badge } from '../../components/ui/badge';
import { Button } from '../../components/ui/button';
import { FormField } from '../../components/ui/form-field';
import { Input } from '../../components/ui/input';
import { Textarea } from '../../components/ui/textarea';
import { DEFAULT_SPLIT_WIDTHS, splitPaneKey } from '../../core/constants';
import { runStatusTone, toneBadgeVariant } from '../../lib/status-tone';
import type {
  CatalogAgent,
  CatalogNativeTool,
  CatalogSkill,
  FlowConcurrency,
  FlowDefinition,
  FlowEdge,
  FlowNode,
  FlowTriggerStatusInfo,
  FlowValidationReport,
  WorkflowEventPayload,
  WorkflowRunRecord,
  WorkflowTriggerEventItem,
} from '../../types/flow';
import { FlowNodeConfigFields } from './flow-node-config-fields';
import { FlowOverviewInspector } from './flow-overview-inspector';
import { FlowStepExecutionFields } from './flow-step-execution-fields';
import { FlowSubagentConfigFields } from './flow-subagent-config-fields';

export interface FlowInspectorDrawerProps {
  readonly open: boolean;
  readonly definition: FlowDefinition | null;
  readonly workflowScope?: string;
  readonly repoPath?: string;
  readonly triggerStatus?: FlowTriggerStatusInfo | null;
  readonly triggerEvents?: readonly WorkflowTriggerEventItem[];
  readonly validation?: FlowValidationReport;
  readonly node: FlowNode | null;
  readonly selectedEdge?: FlowEdge | null;
  readonly nativeTools?: readonly CatalogNativeTool[];
  readonly agentsCatalog?: readonly CatalogAgent[];
  readonly skillsCatalog: readonly CatalogSkill[];
  readonly stepState?: WorkflowEventPayload | null;
  readonly activeRunId?: string | null;
  readonly recentRuns?: readonly WorkflowRunRecord[];
  readonly selectedRunId?: string | null;
  readonly onUpdateWorkflowMeta?: (patch: {
    readonly title?: string;
    readonly description?: string;
    readonly enabled?: boolean;
    readonly env?: Readonly<Record<string, string>>;
    readonly concurrency?: FlowConcurrency | null;
    readonly timeout_sec?: number;
  }) => void;
  readonly onToggleEnabled?: (enabled: boolean) => void;
  readonly onInstallGitHooks?: () => void;
  readonly onTestFire?: (nodeId: string) => void;
  readonly onSelectRun?: (run: WorkflowRunRecord) => void;
  readonly onSelectNode?: (nodeId: string) => void;
  readonly onCloneFlow?: () => void;
  readonly onCopyJson?: () => void;
  readonly onImportJson?: (rawJson: string) => string | null;
  readonly onUpdateNode: (
    id: string,
    patch: Partial<
      Pick<
        FlowNode,
        | 'title'
        | 'description'
        | 'provider'
        | 'skills'
        | 'config'
        | 'if'
        | 'env'
        | 'working_directory'
        | 'timeout_sec'
        | 'continue_on_error'
      >
    >,
  ) => void;
  readonly onDeleteNode: (id: string) => void;
  readonly onDeleteEdge?: (id: string) => void;
  readonly onResumeRun?: (runId: string, choice: 'approve' | 'review' | 'stop') => void;
}

function compiledPromptFromStep(step?: WorkflowEventPayload | null): string {
  const payload: unknown = step?.output?.payload;
  if (typeof payload !== 'object' || payload === null || !('compiled_prompt' in payload)) {
    return '';
  }
  const value = payload.compiled_prompt;
  return typeof value === 'string' ? value : '';
}

function parseConfigObject(raw: string): Record<string, unknown> | null {
  const parsed: unknown = JSON.parse(raw);
  if (typeof parsed !== 'object' || parsed === null || Array.isArray(parsed)) {
    return null;
  }
  return Object.fromEntries(Object.entries(parsed));
}

export function FlowInspectorDrawer(props: FlowInspectorDrawerProps): JSX.Element {
  const [local] = splitProps(props, [
    'open',
    'definition',
    'workflowScope',
    'repoPath',
    'triggerStatus',
    'triggerEvents',
    'validation',
    'node',
    'selectedEdge',
    'nativeTools',
    'agentsCatalog',
    'skillsCatalog',
    'stepState',
    'activeRunId',
    'recentRuns',
    'selectedRunId',
    'onUpdateWorkflowMeta',
    'onToggleEnabled',
    'onInstallGitHooks',
    'onTestFire',
    'onSelectRun',
    'onSelectNode',
    'onCloneFlow',
    'onCopyJson',
    'onImportJson',
    'onUpdateNode',
    'onDeleteNode',
    'onDeleteEdge',
    'onResumeRun',
  ]);
  const [configText, setConfigText] = createSignal('');
  const [configError, setConfigError] = createSignal<string | null>(null);

  createEffect(() => {
    const n = local.node;
    setConfigText(n?.config ? JSON.stringify(n.config, null, 2) : '{}');
    setConfigError(null);
  });

  const catalogKindDescription = createMemo(() => {
    const n = local.node;
    if (!n) return '';
    const tool = local.nativeTools?.find((t) => t.kind === n.kind);
    if (tool?.description) return tool.description;
    if (n.kind.startsWith('subagent.')) {
      const agentId = n.kind.slice('subagent.'.length);
      const agent = local.agentsCatalog?.find((a) => a.id === agentId || a.id === n.kind);
      if (agent?.description) return agent.description;
    }
    return '';
  });

  const compiledPrompt = () => compiledPromptFromStep(local.stepState);

  const resumeActiveRun = (choice: 'approve' | 'review' | 'stop'): void => {
    const runId = local.activeRunId;
    if (runId && local.onResumeRun) {
      local.onResumeRun(runId, choice);
    }
  };

  return (
    <Sidebar
      side="right"
      mode="docked"
      open={local.open}
      resizable
      defaultSize={DEFAULT_SPLIT_WIDTHS['flow-inspector'] ?? 380}
      minSize={240}
      maxSize={560}
      storageKey={splitPaneKey('flow-inspector')}
      ariaLabel="Flow inspector"
      class="bg-panel/40"
    >
      <div class="flex min-h-0 flex-1 flex-col gap-4 overflow-y-auto p-3">
        <Show
          when={local.node}
          fallback={
            <Show
              when={local.selectedEdge}
              fallback={
                <Show
                  when={local.definition}
                  fallback={
                    <p class="text-body text-muted">
                      Select a workflow, node, or connection to inspect and edit.
                    </p>
                  }
                >
                  {(def) => (
                    <FlowOverviewInspector
                      definition={def()}
                      workflowScope={local.workflowScope}
                      validation={local.validation}
                      recentRuns={local.recentRuns}
                      selectedRunId={local.selectedRunId}
                      triggerEvents={local.triggerEvents}
                      onUpdateWorkflowMeta={local.onUpdateWorkflowMeta}
                      onToggleEnabled={local.onToggleEnabled}
                      onSelectRun={local.onSelectRun}
                      onSelectNode={local.onSelectNode}
                      onCloneFlow={local.onCloneFlow}
                      onCopyJson={local.onCopyJson}
                      onImportJson={local.onImportJson}
                    />
                  )}
                </Show>
              }
            >
              {(edge) => (
                <div class="flex flex-col gap-3">
                  <div>
                    <h2 class="text-title text-fg">Connection</h2>
                    <p class="mt-1 text-code text-muted">
                      {edge().from}:{edge().from_port} → {edge().to}:{edge().to_port}
                    </p>
                  </div>
                  <Show when={local.onDeleteEdge}>
                    <Button
                      size="sm"
                      variant="outline"
                      class="text-danger"
                      onClick={() => local.onDeleteEdge?.(edge().id)}
                    >
                      Delete Connection
                    </Button>
                  </Show>
                </div>
              )}
            </Show>
          }
        >
          {(node) => (
            <div class="flex flex-col gap-3">
              <div class="flex items-start justify-between gap-2">
                <div class="min-w-0 flex-1">
                  <Badge variant="neutral" class="mb-1">
                    {node().kind}
                  </Badge>
                  <div class="text-code text-muted">{node().id}</div>
                </div>
                <Button
                  size="sm"
                  variant="ghost"
                  class="text-danger"
                  onClick={() => local.onDeleteNode(node().id)}
                >
                  Delete
                </Button>
              </div>

              <Show when={catalogKindDescription()}>
                {(desc) => (
                  <p class="rounded-control border border-card-line bg-card px-2.5 py-1.5 text-meta">
                    {desc()}
                  </p>
                )}
              </Show>

              <FormField label="Title">
                {(f) => (
                  <Input
                    id={f.id}
                    aria-describedby={f.describedBy}
                    value={node().title}
                    onInput={(e) => local.onUpdateNode(node().id, { title: e.currentTarget.value })}
                  />
                )}
              </FormField>

              <FormField label="Step Description">
                {(f) => (
                  <Textarea
                    id={f.id}
                    aria-describedby={f.describedBy}
                    rows={2}
                    value={node().description ?? ''}
                    placeholder="Explain what this step verifies or produces…"
                    onInput={(e) =>
                      local.onUpdateNode(node().id, { description: e.currentTarget.value })
                    }
                  />
                )}
              </FormField>

              <Show when={node().kind.startsWith('subagent.')}>
                <FlowSubagentConfigFields
                  node={node()}
                  skillsCatalog={local.skillsCatalog}
                  onUpdateNode={local.onUpdateNode}
                />
              </Show>

              <FlowNodeConfigFields
                node={node()}
                workflowSlug={local.definition?.slug}
                repoPath={local.repoPath}
                webhookBaseUrl={local.triggerStatus?.webhook_base_url}
                gitHooksStatus={local.triggerStatus?.git_hooks}
                onUpdateConfig={(next) => local.onUpdateNode(node().id, { config: next })}
                onInstallGitHooks={local.onInstallGitHooks}
                onTestFire={local.onTestFire}
              />

              <Show when={!node().kind.startsWith('trigger.')}>
                <FlowStepExecutionFields node={node()} onUpdateNode={local.onUpdateNode} />
              </Show>

              <FormField label="Config (JSON)" error={configError()}>
                {(f) => (
                  <Textarea
                    id={f.id}
                    aria-describedby={f.describedBy}
                    invalid={f.invalid}
                    rows={4}
                    class="text-code"
                    value={configText()}
                    onInput={(e) => {
                      const raw = e.currentTarget.value;
                      setConfigText(raw);
                      try {
                        const parsed = parseConfigObject(raw);
                        if (parsed === null) {
                          setConfigError('Config must be a JSON object');
                          return;
                        }
                        setConfigError(null);
                        local.onUpdateNode(node().id, { config: parsed });
                      } catch (err) {
                        setConfigError(err instanceof Error ? err.message : 'Invalid JSON');
                      }
                    }}
                  />
                )}
              </FormField>

              <Show when={local.stepState}>
                {(step) => (
                  <div class="flex flex-col gap-2 rounded-control border border-line bg-card p-2.5">
                    <div class="flex items-center justify-between">
                      <span class="text-body-strong text-fg">Last Step Output</span>
                      <Badge variant={toneBadgeVariant(runStatusTone(step().status))}>
                        {step().status}
                      </Badge>
                    </div>
                    <Show
                      when={
                        step().status === 'waiting_human' && local.activeRunId && local.onResumeRun
                      }
                    >
                      <div class="flex flex-wrap gap-1.5 pt-1">
                        <Button
                          size="sm"
                          variant="primary"
                          onClick={() => resumeActiveRun('approve')}
                        >
                          Approve
                        </Button>
                        <Button
                          size="sm"
                          variant="outline"
                          onClick={() => resumeActiveRun('review')}
                        >
                          Review
                        </Button>
                        <Button
                          size="sm"
                          variant="ghost"
                          class="text-danger"
                          onClick={() => resumeActiveRun('stop')}
                        >
                          Stop
                        </Button>
                      </div>
                    </Show>
                    <Show when={compiledPrompt()}>
                      <pre class="max-h-48 overflow-auto rounded-control border border-card-line bg-base p-2 text-code whitespace-pre-wrap text-fg">
                        {compiledPrompt()}
                      </pre>
                    </Show>
                    <Show when={step().output?.stdout}>
                      <pre class="max-h-40 overflow-auto rounded-control border border-card-line bg-base p-2 text-code whitespace-pre-wrap text-fg">
                        {step().output?.stdout}
                      </pre>
                    </Show>
                    <Show when={step().output?.stderr || step().output?.error || step().message}>
                      <pre class="max-h-32 overflow-auto rounded-control border border-danger/40 bg-danger-bg p-2 text-code whitespace-pre-wrap text-danger">
                        {step().output?.error || step().output?.stderr || step().message}
                      </pre>
                    </Show>
                  </div>
                )}
              </Show>
            </div>
          )}
        </Show>
      </div>
    </Sidebar>
  );
}
