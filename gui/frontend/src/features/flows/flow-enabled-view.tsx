import { For, Show, createMemo, createSignal, splitProps, type JSX } from 'solid-js';
import { Badge } from '../../components/ui/badge';
import { Button } from '../../components/ui/button';
import { EmptyState } from '../../components/ui/empty-state';
import { Input } from '../../components/ui/input';
import { RowButton } from '../../components/ui/row-button';
import { SegmentedControl } from '../../components/ui/segmented-control';
import { Switch } from '../../components/ui/switch';
import { cn } from '../../lib/utils';
import { parseFlowDefinitionJson } from '../../stores/flow-store-helpers';
import type {
  CatalogPreset,
  FlowNode,
  FlowTriggerStatusInfo,
  WorkflowRecord,
  WorkflowTriggerEventItem,
} from '../../types/flow';

export interface FlowEnabledViewProps {
  readonly workflows: readonly WorkflowRecord[];
  readonly catalogPresets: readonly CatalogPreset[];
  readonly activeSlug: string | null;
  readonly triggerStatus: FlowTriggerStatusInfo | null;
  readonly triggerEvents: readonly WorkflowTriggerEventItem[];
  readonly repoPath: string;
  readonly onToggleWorkflowEnabled: (workflowId: string, enabled: boolean) => void;
  readonly onOpenWorkflow: (slug: string) => void;
  readonly onRunWorkflow: (wf: WorkflowRecord) => void;
  readonly onRefreshStatus: () => void;
  readonly onInstallGitHooks: () => void;
}

type FlowFilterMode = 'all' | 'enabled' | 'disabled';

function strCfg(node: FlowNode, key: string): string {
  const v = node.config?.[key];
  return typeof v === 'string' ? v.trim() : '';
}

function summarizeTrigger(node: FlowNode): string {
  const short = node.kind.replace(/^trigger\./, '');
  if (node.kind === 'trigger.git_hook') {
    const hook = strCfg(node, 'hook') || 'pre-push';
    return `git_hook: ${hook}`;
  }
  if (node.kind === 'trigger.schedule') {
    const cron = strCfg(node, 'cron');
    return cron ? `schedule: ${cron}` : 'schedule';
  }
  if (node.kind === 'trigger.file_watch') {
    const raw = node.config?.paths;
    const list = Array.isArray(raw) ? raw.filter((p): p is string => typeof p === 'string') : [];
    return list.length > 0 ? `watch: ${list.slice(0, 2).join(', ')}` : 'file_watch';
  }
  if (node.kind === 'trigger.webhook_event') {
    const slug = strCfg(node, 'slug') || node.id;
    return `webhook: ${slug}`;
  }
  if (node.kind === 'trigger.fabrik_event') {
    const raw = node.config?.events;
    const list = Array.isArray(raw) ? raw.filter((p): p is string => typeof p === 'string') : [];
    return list.length > 0 ? `event: ${list.slice(0, 2).join(', ')}` : 'fabrik_event';
  }
  return short;
}

export function FlowEnabledView(props: FlowEnabledViewProps): JSX.Element {
  const [local] = splitProps(props, [
    'workflows',
    'catalogPresets',
    'activeSlug',
    'triggerStatus',
    'triggerEvents',
    'repoPath',
    'onToggleWorkflowEnabled',
    'onOpenWorkflow',
    'onRunWorkflow',
    'onRefreshStatus',
    'onInstallGitHooks',
  ]);
  const [filterMode, setFilterMode] = createSignal<FlowFilterMode>('all');
  const [query, setQuery] = createSignal('');

  const presetMeta = createMemo(
    () => new Map(local.catalogPresets.map((p) => [p.slug, p] as const)),
  );

  const lastEventByWorkflow = createMemo(() => {
    const map = new Map<string, WorkflowTriggerEventItem>();
    for (const ev of local.triggerEvents) {
      if (!map.has(ev.workflow_id)) {
        map.set(ev.workflow_id, ev);
      }
    }
    return map;
  });

  const enabledCount = createMemo(() => local.workflows.filter((w) => w.enabled === true).length);
  const disabledCount = createMemo(() => local.workflows.length - enabledCount());

  const parsedRows = createMemo(() => {
    const q = query().trim().toLowerCase();
    const mode = filterMode();
    return local.workflows
      .filter((wf) => {
        if (mode === 'enabled' && wf.enabled !== true) return false;
        if (mode === 'disabled' && wf.enabled === true) return false;
        if (!q) return true;
        return (
          wf.title.toLowerCase().includes(q) ||
          wf.slug.toLowerCase().includes(q) ||
          wf.description.toLowerCase().includes(q) ||
          wf.scope.toLowerCase().includes(q)
        );
      })
      .toSorted((a, b) => (a.enabled === true ? 0 : 1) - (b.enabled === true ? 0 : 1))
      .map((wf) => {
        const def = parseFlowDefinitionJson(wf.definition_json);
        const triggers = def.nodes.filter((n) => n.kind.startsWith('trigger.'));
        return {
          wf,
          triggers: triggers.map(summarizeTrigger),
          stepsCount: def.nodes.length,
          category: presetMeta().get(wf.slug)?.category ?? def.category ?? '',
          lastEvent: lastEventByWorkflow().get(wf.id),
        };
      });
  });

  const runtimeLabel = (): string => {
    const st = local.triggerStatus;
    if (!st || !st.running) return 'Trigger daemon idle';
    return `Running (${st.host || 'gui'}) · ${st.armed_count} active`;
  };

  return (
    <div class="flex min-h-0 flex-1 flex-col overflow-hidden bg-base">
      <div class="flex flex-wrap items-center justify-between gap-2 border-b border-line bg-panel/25 px-4 py-2.5">
        <div class="flex flex-wrap items-center gap-2">
          <SegmentedControl
            size="sm"
            aria-label="Flow status filter"
            value={filterMode()}
            onChange={(val) => {
              if (val === 'all' || val === 'enabled' || val === 'disabled') {
                setFilterMode(val);
              }
            }}
            options={[
              { value: 'all', label: `All (${local.workflows.length})` },
              { value: 'enabled', label: `Enabled (${enabledCount()})` },
              { value: 'disabled', label: `Disabled (${disabledCount()})` },
            ]}
          />
          <Input
            type="search"
            size="sm"
            aria-label="Filter flows"
            value={query()}
            onInput={(e) => setQuery(e.currentTarget.value)}
            placeholder="Search workflows or triggers…"
            class="h-7 w-56"
          />
        </div>

        <div class="flex flex-wrap items-center gap-2">
          <span class="text-meta text-muted">{runtimeLabel()}</span>
          <Show when={local.repoPath && local.triggerStatus?.git_hooks?.all_synced === false}>
            <Button size="sm" variant="outline" onClick={() => local.onInstallGitHooks()}>
              Sync Git Hooks
            </Button>
          </Show>
          <Button size="sm" variant="ghost" onClick={() => local.onRefreshStatus()}>
            Refresh
          </Button>
        </div>
      </div>

      <div class="min-h-0 flex-1 overflow-y-auto">
        <div class="mx-auto w-full max-w-5xl px-4 py-2">
          <Show
            when={parsedRows().length > 0}
            fallback={
              <div class="flex flex-col items-center justify-center gap-3 py-14">
                <EmptyState
                  icon="i-mdi-lightning-bolt-outline"
                  title={
                    filterMode() === 'enabled' && enabledCount() === 0
                      ? 'No enabled flows yet'
                      : 'No matching workflows'
                  }
                  hint={
                    filterMode() === 'enabled' && enabledCount() === 0
                      ? 'Switch to All to enable workflows so git hooks, file watchers, schedules, and webhooks run automatically.'
                      : 'Try clearing the search query or switching filters.'
                  }
                />
                <Show when={filterMode() === 'enabled' && local.workflows.length > 0}>
                  <Button size="sm" variant="outline" onClick={() => setFilterMode('all')}>
                    Show All Flows ({local.workflows.length})
                  </Button>
                </Show>
              </div>
            }
          >
            <div class="divide-y divide-line/60">
              <For each={parsedRows()}>
                {(row) => {
                  const isSelected = () => row.wf.slug === local.activeSlug;
                  return (
                    <div
                      class={cn(
                        'flex flex-wrap items-center justify-between gap-4 py-3 text-left',
                        isSelected() && '-mx-2 rounded-control bg-accent/6 px-2',
                      )}
                    >
                      <div class="flex min-w-0 flex-1 flex-col gap-1">
                        <div class="flex flex-wrap items-center gap-1.5">
                          <RowButton
                            onClick={() => local.onOpenWorkflow(row.wf.slug)}
                            class="-mx-1 inline-flex w-auto items-center gap-1.5 rounded-control px-1 py-0.5 text-left text-body-strong text-fg hover:text-accent-text"
                          >
                            <span>{row.wf.title || row.wf.slug}</span>
                          </RowButton>
                          <Badge variant={row.wf.enabled ? 'success' : 'neutral'}>
                            {row.wf.enabled ? 'Enabled' : 'Disabled'}
                          </Badge>
                          <Show when={row.category}>
                            {(cat) => <Badge variant="neutral">{cat()}</Badge>}
                          </Show>
                          <Show when={row.wf.scope !== 'preset'}>
                            <Badge variant={row.wf.scope === 'repo' ? 'purple' : 'neutral'}>
                              {row.wf.scope}
                            </Badge>
                          </Show>
                        </div>

                        <Show when={row.wf.description}>
                          <p class="line-clamp-2 text-meta text-muted">{row.wf.description}</p>
                        </Show>

                        <div class="flex flex-wrap items-center gap-1.5 pt-0.5">
                          <For each={row.triggers}>
                            {(label) => <Badge variant="info">{label}</Badge>}
                          </For>
                          <span class="text-code text-muted/80">
                            {row.wf.slug} · {row.stepsCount}{' '}
                            {row.stepsCount === 1 ? 'step' : 'steps'}
                          </span>
                          <Show when={row.lastEvent}>
                            {(ev) => (
                              <span class="text-code text-muted">
                                · Last fired: {ev().trigger_kind} ({ev().outcome})
                              </span>
                            )}
                          </Show>
                        </div>
                      </div>

                      <div class="flex shrink-0 items-center gap-2">
                        <Switch
                          size="sm"
                          checked={row.wf.enabled === true}
                          onChange={(checked) => local.onToggleWorkflowEnabled(row.wf.id, checked)}
                          label={row.wf.enabled ? 'Enabled' : 'Disabled'}
                        />
                        <Button
                          size="sm"
                          variant="outline"
                          onClick={() => local.onRunWorkflow(row.wf)}
                        >
                          Run
                        </Button>
                        <Button
                          size="sm"
                          variant="ghost"
                          onClick={() => local.onOpenWorkflow(row.wf.slug)}
                        >
                          Edit
                        </Button>
                      </div>
                    </div>
                  );
                }}
              </For>
            </div>
          </Show>
        </div>
      </div>
    </div>
  );
}
