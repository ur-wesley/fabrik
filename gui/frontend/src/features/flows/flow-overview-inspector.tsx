import { runStatusTone, toneBadgeVariant } from '../../lib/status-tone';
import { For, Show, createSignal, splitProps, type JSX } from 'solid-js';
import { Badge } from '../../components/ui/badge';
import { Button } from '../../components/ui/button';
import { RowButton } from '../../components/ui/row-button';
import { FormField } from '../../components/ui/form-field';
import { Input } from '../../components/ui/input';
import { SelectField } from '../../components/ui/select';
import { Switch } from '../../components/ui/switch';
import { Textarea } from '../../components/ui/textarea';
import { cn } from '../../lib/utils';
import type {
  FlowConcurrency,
  FlowDefinition,
  FlowValidationReport,
  WorkflowRunRecord,
  WorkflowTriggerEventItem,
} from '../../types/flow';
import { EmptyState } from '../../components/ui/empty-state';

export interface FlowOverviewInspectorProps {
  readonly definition: FlowDefinition;
  readonly workflowScope?: string;
  readonly validation?: FlowValidationReport;
  readonly recentRuns?: readonly WorkflowRunRecord[];
  readonly selectedRunId?: string | null;
  readonly triggerEvents?: readonly WorkflowTriggerEventItem[];
  readonly onUpdateWorkflowMeta?: (patch: {
    readonly title?: string;
    readonly description?: string;
    readonly enabled?: boolean;
    readonly env?: Readonly<Record<string, string>>;
    readonly concurrency?: FlowConcurrency | null;
    readonly timeout_sec?: number;
  }) => void;
  readonly onToggleEnabled?: (enabled: boolean) => void;
  readonly onSelectRun?: (run: WorkflowRunRecord) => void;
  readonly onSelectNode?: (nodeId: string) => void;
  readonly onCloneFlow?: () => void;
  readonly onCopyJson?: () => void;
  readonly onImportJson?: (rawJson: string) => string | null;
}

function formatEnvText(env?: Readonly<Record<string, string>>): string {
  if (!env) return '';
  return Object.entries(env)
    .map(([k, v]) => `${k}=${v}`)
    .join('\n');
}

function parseEnvText(raw: string): Record<string, string> {
  const out: Record<string, string> = {};
  for (const line of raw.split('\n')) {
    const t = line.trim();
    if (!t) continue;
    const eq = t.indexOf('=');
    if (eq <= 0) continue;
    const k = t.slice(0, eq).trim();
    const v = t.slice(eq + 1).trim();
    if (k) out[k] = v;
  }
  return out;
}

function formatRunTime(raw: string): string {
  if (!raw) return '';
  const d = new Date(raw);
  if (Number.isNaN(d.getTime())) return raw;
  return d.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit', second: '2-digit' });
}

function validationBadgeVariant(rep: FlowValidationReport): 'danger' | 'warning' | 'success' {
  if (rep.errors.length > 0) return 'danger';
  if (rep.warnings.length > 0) return 'warning';
  return 'success';
}

function validationBadgeLabel(rep: FlowValidationReport): string {
  if (rep.errors.length > 0) return `${rep.errors.length} error(s)`;
  if (rep.warnings.length > 0) return `${rep.warnings.length} warning(s)`;
  return 'valid';
}

function triggerOutcomeBadgeVariant(outcome: string): 'success' | 'danger' | 'neutral' {
  if (outcome === 'fired') return 'success';
  if (outcome === 'failed' || outcome === 'rejected') return 'danger';
  return 'neutral';
}

export function FlowOverviewInspector(props: FlowOverviewInspectorProps): JSX.Element {
  const [local] = splitProps(props, [
    'definition',
    'workflowScope',
    'validation',
    'recentRuns',
    'selectedRunId',
    'triggerEvents',
    'onUpdateWorkflowMeta',
    'onToggleEnabled',
    'onSelectRun',
    'onSelectNode',
    'onCloneFlow',
    'onCopyJson',
    'onImportJson',
  ]);
  const [sourceOpen, setSourceOpen] = createSignal(false);
  const [importDraft, setImportDraft] = createSignal('');
  const [importError, setImportError] = createSignal<string | null>(null);

  const issueCount = () =>
    (local.validation?.errors.length ?? 0) + (local.validation?.warnings.length ?? 0);

  return (
    <div class="flex flex-col gap-3">
      <div class="flex items-center justify-between gap-2">
        <h2 class="text-title text-fg">Workflow Overview</h2>
        <div class="flex items-center gap-1.5">
          <Show when={local.workflowScope}>
            {(scope) => <Badge variant="neutral">{scope()}</Badge>}
          </Show>
          <Show when={local.onCloneFlow}>
            <Button size="sm" variant="ghost" onClick={() => local.onCloneFlow?.()}>
              Fork
            </Button>
          </Show>
        </div>
      </div>

      <FormField label="Title">
        {(f) => (
          <Input
            id={f.id}
            aria-describedby={f.describedBy}
            value={local.definition.title}
            onInput={(e) => local.onUpdateWorkflowMeta?.({ title: e.currentTarget.value })}
          />
        )}
      </FormField>

      <FormField label="Description">
        {(f) => (
          <Textarea
            id={f.id}
            aria-describedby={f.describedBy}
            rows={3}
            value={local.definition.description}
            placeholder="Describe what this CI / automation flow does…"
            onInput={(e) => local.onUpdateWorkflowMeta?.({ description: e.currentTarget.value })}
          />
        )}
      </FormField>

      <div class="flex items-center gap-2 text-code text-muted">
        <span>{local.definition.slug}</span>
        <span>·</span>
        <span>{local.definition.nodes.length} nodes</span>
        <span>·</span>
        <span>{local.definition.edges.length} edges</span>
      </div>

      <div class="flex flex-col gap-2 rounded-control border border-card-line bg-card p-2.5">
        <Switch
          size="sm"
          checked={local.definition.enabled === true}
          onChange={(checked) => {
            if (local.onToggleEnabled) {
              local.onToggleEnabled(checked);
            } else {
              local.onUpdateWorkflowMeta?.({ enabled: checked });
            }
          }}
          label="Armed (enable automatic triggers)"
        />
        <FormField label="Concurrency Group">
          <Input
            class="text-code"
            value={local.definition.concurrency?.group ?? ''}
            placeholder="ci-${{ trigger.repo }}-${{ trigger.branch }}"
            onInput={(e) => {
              const g = e.currentTarget.value;
              const mode = local.definition.concurrency?.mode || 'cancel';
              local.onUpdateWorkflowMeta?.({
                concurrency: g.trim() ? { group: g, mode } : null,
              });
            }}
          />
        </FormField>
        <Show when={local.definition.concurrency}>
          {(conc) => (
            <FormField label="Concurrency Mode">
              <SelectField
                aria-label="Concurrency mode"
                value={conc().mode || 'cancel'}
                options={[
                  { value: 'cancel', label: 'cancel in-progress' },
                  { value: 'queue', label: 'queue' },
                  { value: 'skip', label: 'skip if busy' },
                ]}
                onChange={(mode) =>
                  local.onUpdateWorkflowMeta?.({
                    concurrency: { group: conc().group, mode },
                  })
                }
              />
            </FormField>
          )}
        </Show>
        <FormField label="Workflow Timeout (seconds)">
          <Input
            type="number"
            min="0"
            value={local.definition.timeout_sec ? String(local.definition.timeout_sec) : ''}
            placeholder="0 (unlimited)"
            onInput={(e) =>
              local.onUpdateWorkflowMeta?.({
                timeout_sec: Number(e.currentTarget.value) || 0,
              })
            }
          />
        </FormField>
        <FormField label="Workflow Env (KEY=VALUE per line)">
          <Textarea
            rows={2}
            class="text-code"
            value={formatEnvText(local.definition.env)}
            placeholder="CI=true"
            onInput={(e) =>
              local.onUpdateWorkflowMeta?.({ env: parseEnvText(e.currentTarget.value) })
            }
          />
        </FormField>
      </div>

      <Show when={local.validation}>
        {(rep) => (
          <div class="flex flex-col gap-1.5 rounded-control border border-card-line bg-card p-2">
            <div class="flex items-center justify-between gap-2">
              <span class="text-body-strong text-fg">Blueprint Checks</span>
              <Badge variant={validationBadgeVariant(rep())}>{validationBadgeLabel(rep())}</Badge>
            </div>
            <Show when={issueCount() > 0}>
              <div class="flex flex-col gap-1">
                <For each={[...rep().errors, ...rep().warnings]}>
                  {(item) => (
                    <RowButton
                      disabled={!item.node_id}
                      onClick={() => {
                        if (item.node_id) local.onSelectNode?.(item.node_id);
                      }}
                      class={cn(
                        'rounded-control px-1.5 py-1 text-left text-body transition-colors',
                        item.severity === 'error'
                          ? 'bg-danger-bg text-danger'
                          : 'bg-panel text-warning',
                        item.node_id ? 'cursor-pointer hover:underline' : 'cursor-default',
                      )}
                    >
                      {item.message}
                    </RowButton>
                  )}
                </For>
              </div>
            </Show>
          </div>
        )}
      </Show>

      <Show when={local.onCopyJson || local.onImportJson}>
        <div class="flex flex-col gap-2 border-t border-line pt-2.5">
          <div class="flex items-center justify-between gap-2">
            <Button
              variant="ghost"
              size="sm"
              onClick={() => {
                const next = !sourceOpen();
                setSourceOpen(next);
                if (next) {
                  setImportDraft(JSON.stringify(local.definition, null, 2));
                  setImportError(null);
                }
              }}
              class="text-accent-text"
            >
              {sourceOpen() ? 'Hide Blueprint JSON' : 'Blueprint JSON / Import'}
            </Button>
            <Show when={local.onCopyJson}>
              <Button size="sm" variant="ghost" onClick={() => local.onCopyJson?.()}>
                Copy JSON
              </Button>
            </Show>
          </div>
          <Show when={sourceOpen()}>
            <Textarea
              rows={6}
              class="text-code"
              value={importDraft()}
              onInput={(e) => setImportDraft(e.currentTarget.value)}
            />
            <Show when={importError()}>
              {(err) => <span class="text-body text-danger">{err()}</span>}
            </Show>
            <Show when={local.onImportJson}>
              <Button
                size="sm"
                variant="outline"
                onClick={() => {
                  const err = local.onImportJson?.(importDraft()) ?? null;
                  setImportError(err);
                  if (!err) {
                    setSourceOpen(false);
                  }
                }}
              >
                Apply Blueprint JSON
              </Button>
            </Show>
          </Show>
        </div>
      </Show>

      <div class="flex flex-col gap-1.5 border-t border-line pt-3">
        <div class="flex items-center justify-between">
          <span class="text-label">Recent Runs</span>
          <span class="tnum text-meta">{local.recentRuns?.length ?? 0}</span>
        </div>
        <Show
          when={(local.recentRuns?.length ?? 0) > 0}
          fallback={
            <EmptyState
              variant="compact"
              title="No recorded runs yet — click Run to execute locally"
            />
          }
        >
          <div class="flex flex-col gap-1.5">
            <For each={local.recentRuns ?? []}>
              {(run) => (
                <RowButton
                  onClick={() => local.onSelectRun?.(run)}
                  class={cn(
                    'flex w-full cursor-pointer items-center justify-between gap-2 rounded-control border px-2.5 py-1.5 text-left text-body transition-colors',
                    local.selectedRunId === run.id
                      ? 'border-accent bg-accent/12 text-fg'
                      : 'border-card-line bg-card text-fg hover:border-accent/50',
                  )}
                >
                  <div class="min-w-0 flex-1">
                    <div class="truncate text-code">{run.id}</div>
                    <div class="truncate text-meta">
                      {formatRunTime(run.created_at)}
                      {run.trigger_ref ? ` · ${run.trigger_ref}` : ''}
                    </div>
                  </div>
                  <Badge variant={toneBadgeVariant(runStatusTone(run.status))}>{run.status}</Badge>
                </RowButton>
              )}
            </For>
          </div>
        </Show>
      </div>

      <Show when={(local.triggerEvents?.length ?? 0) > 0}>
        <div class="flex flex-col gap-1.5 border-t border-line pt-3">
          <div class="flex items-center justify-between">
            <span class="text-label">Trigger Audit Log</span>
            <span class="tnum text-meta">{local.triggerEvents?.length ?? 0}</span>
          </div>
          <div class="flex flex-col gap-1">
            <For each={(local.triggerEvents ?? []).slice(0, 8)}>
              {(ev) => (
                <div class="flex items-center justify-between gap-2 rounded-control border border-card-line bg-card px-2 py-1 text-meta">
                  <div class="min-w-0 flex-1">
                    <div class="truncate text-fg">
                      {ev.trigger_kind.replace('trigger.', '')} · {ev.event_name}
                    </div>
                    <Show when={ev.reason}>
                      <div class="truncate text-muted">{ev.reason}</div>
                    </Show>
                  </div>
                  <Badge variant={triggerOutcomeBadgeVariant(ev.outcome)}>{ev.outcome}</Badge>
                </div>
              )}
            </For>
          </div>
        </div>
      </Show>
    </div>
  );
}
