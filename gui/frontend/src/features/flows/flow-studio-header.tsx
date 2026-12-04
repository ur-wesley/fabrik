import { Show, createMemo, splitProps, type JSX } from 'solid-js';
import { Badge } from '../../components/ui/badge';
import { Button } from '../../components/ui/button';
import { Tabs, TabsList, TabsTrigger } from '../../components/ui/tabs';
import type {
  FlowTriggerStatusInfo,
  WorkflowRecord,
  WorkflowTriggerEventItem,
} from '../../types/flow';
import type { FlowViewTab } from './flow-toolbar';
import { FlowTriggerStatusPopover } from './flow-trigger-status-popover';

export interface FlowStudioHeaderProps {
  readonly workflows: readonly WorkflowRecord[];
  readonly activeTab: FlowViewTab;
  readonly hasDefinition: boolean;
  readonly dirty: boolean;
  readonly runStatus: string | null;
  readonly recentRunsCount: number;
  readonly repoPath: string;
  readonly triggerStatus: FlowTriggerStatusInfo | null;
  readonly triggerEvents: readonly WorkflowTriggerEventItem[];
  readonly onChangeTab: (tab: FlowViewTab) => void;
  readonly onToggleNewFlow: () => void;
  readonly onSyncRepo: () => void;
  readonly onRefreshTriggerStatus: () => void;
  readonly onInstallGitHooks: () => void;
  readonly onUninstallGitHooks: () => void;
}

export function FlowStudioHeader(props: FlowStudioHeaderProps): JSX.Element {
  const [local] = splitProps(props, [
    'workflows',
    'activeTab',
    'hasDefinition',
    'dirty',
    'runStatus',
    'recentRunsCount',
    'repoPath',
    'triggerStatus',
    'triggerEvents',
    'onChangeTab',
    'onToggleNewFlow',
    'onSyncRepo',
    'onRefreshTriggerStatus',
    'onInstallGitHooks',
    'onUninstallGitHooks',
  ]);

  const enabledCount = createMemo(() => local.workflows.filter((w) => w.enabled === true).length);
  const canOpenWorkflowViews = (): boolean => local.hasDefinition || local.workflows.length > 0;

  return (
    <header class="surface-subheader flex min-h-10 shrink-0 flex-wrap items-center justify-between gap-3 px-4">
      <nav aria-label="Flow Studio views" class="flex items-center">
        <Tabs
          value={local.activeTab}
          onChange={(next) => {
            if (next === 'flows' || next === 'editor' || next === 'runs') {
              local.onChangeTab(next);
            }
          }}
        >
          <TabsList variant="underline" class="border-b-0">
            <TabsTrigger value="flows" data-testid="flow-tab-flows" class="h-10 px-3">
              <span class="i-mdi-format-list-bulleted-square size-4 shrink-0" aria-hidden="true" />
              <span>Flows</span>
              <Badge variant="neutral" class="tnum px-1.5 py-0 text-dense">
                {local.workflows.length}
              </Badge>
            </TabsTrigger>
            <TabsTrigger
              value="editor"
              data-testid="flow-tab-editor"
              disabled={!canOpenWorkflowViews()}
              class="h-10 px-3"
            >
              <span class="i-mdi-sitemap-outline size-4 shrink-0" aria-hidden="true" />
              <span>Editor</span>
              <Show when={local.dirty}>
                <span class="size-1.5 shrink-0 rounded-pill bg-warning" aria-hidden="true" />
              </Show>
            </TabsTrigger>
            <TabsTrigger
              value="runs"
              data-testid="flow-tab-runs"
              disabled={!canOpenWorkflowViews()}
              class="h-10 px-3"
            >
              <span class="i-mdi-history size-4 shrink-0" aria-hidden="true" />
              <span>Runs</span>
              <Show when={local.runStatus === 'running'}>
                <span
                  class="size-1.5 shrink-0 animate-pulse rounded-pill bg-accent"
                  aria-hidden="true"
                />
              </Show>
              <Show when={local.recentRunsCount > 0}>
                <Badge variant="neutral" class="tnum px-1.5 py-0 text-dense">
                  {local.recentRunsCount}
                </Badge>
              </Show>
            </TabsTrigger>
          </TabsList>
        </Tabs>
      </nav>

      <div class="flex shrink-0 flex-wrap items-center gap-1.5 py-1.5">
        <Badge variant={enabledCount() > 0 ? 'success' : 'neutral'} class="tnum">
          {enabledCount()} enabled
        </Badge>
        <FlowTriggerStatusPopover
          status={local.triggerStatus}
          events={local.triggerEvents}
          repoPath={local.repoPath}
          onRefresh={() => local.onRefreshTriggerStatus()}
          onInstallHooks={() => local.onInstallGitHooks()}
          onUninstallHooks={() => local.onUninstallGitHooks()}
        />
        <Show when={local.repoPath}>
          <Button size="sm" variant="ghost" onClick={() => local.onSyncRepo()}>
            <span class="i-mdi-sync size-3.5" aria-hidden="true" />
            <span>Sync Repo</span>
          </Button>
        </Show>
        <Button size="sm" variant="primary" onClick={() => local.onToggleNewFlow()}>
          <span class="i-mdi-plus size-3.5" aria-hidden="true" />
          <span>New Flow</span>
        </Button>
      </div>
    </header>
  );
}
