import { Tabs, TabsList, TabsTrigger } from '../ui/tabs';
import { createEffect, createSignal, splitProps, type JSX } from 'solid-js';
import { useQuickReachStore } from '../../stores/quick-reach-store';
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '../ui/dialog';
import { WorkspaceLauncherActionsTab } from './workspace-launcher-actions-tab';
import { WorkspaceLauncherLogsTab } from './workspace-launcher-logs-tab';
import {
  WorkspaceLauncherToolsTab,
  WorkspaceLauncherVarsTab,
} from './workspace-launcher-vars-tools-tab';

export interface WorkspaceLauncherDialogProps {
  readonly open: boolean;
  readonly initialStackId?: string;
  readonly initialTab?: 'stacks' | 'variables' | 'tools' | 'logs';
  readonly initialActionId?: string;
  readonly activeProjectKey: string;
  readonly activeProjectLabel: string;
  readonly repoPath: string | null;
  readonly onClose: () => void;
}

export function WorkspaceLauncherDialog(props: WorkspaceLauncherDialogProps): JSX.Element {
  const [local] = splitProps(props, [
    'open',
    'initialStackId',
    'initialTab',
    'initialActionId',
    'activeProjectKey',
    'activeProjectLabel',
    'repoPath',
    'onClose',
  ]);
  const store = useQuickReachStore();

  const [tab, setTab] = createSignal('stacks');
  const [selectedStackId, setSelectedStackId] = createSignal('');
  const [selectedActionId, setSelectedActionId] = createSignal('');

  createEffect(() => {
    if (!local.open) {
      return;
    }
    const preferred = local.initialStackId ?? '';
    if (preferred !== '') {
      setSelectedStackId(preferred);
    } else if (selectedStackId() === '' && store.state.stacks().length > 0) {
      setSelectedStackId(store.state.stacks()[0]?.id ?? '');
    }
    setTab(local.initialTab ?? 'stacks');
    setSelectedActionId(local.initialActionId ?? '');
  });

  return (
    <Dialog open={local.open} onOpenChange={(next) => !next && local.onClose()} modal>
      <DialogContent size="lg" height="h-[min(44rem,88vh)]">
        <DialogHeader
          closeLabel="Close workspace launcher"
          icon={<span class="i-mdi-layers-outline size-5 text-accent-text" aria-hidden="true" />}
        >
          <DialogTitle>Workspace Launcher</DialogTitle>
          <DialogDescription>
            Multi-action launch stacks, {'${VAR}'} variables, reusable tools, and tracked PIDs
            persisted in SQLite.
          </DialogDescription>
        </DialogHeader>

        <Tabs
          value={tab()}
          onChange={setTab}
          class="flex min-h-0 flex-1 flex-col overflow-hidden px-4 pb-4 pt-3"
        >
          <TabsList class="mb-2.5 shrink-0">
            <TabsTrigger value="stacks">Stacks &amp; Actions</TabsTrigger>
            <TabsTrigger value="variables">
              Variables ({store.state.variables().length})
            </TabsTrigger>
            <TabsTrigger value="tools">Tools &amp; PATH ({store.state.tools().length})</TabsTrigger>
            <TabsTrigger value="logs">
              Running &amp; Logs ({store.state.running().length})
            </TabsTrigger>
          </TabsList>

          <Tabs.Content value="stacks" class="flex min-h-0 flex-1 flex-col overflow-hidden">
            <WorkspaceLauncherActionsTab
              stacks={store.state.stacks()}
              selectedStackId={selectedStackId()}
              activeProjectKey={local.activeProjectKey}
              activeProjectLabel={local.activeProjectLabel}
              repoPath={local.repoPath}
              onSelectStack={setSelectedStackId}
              onInspectActionLogs={(actionId) => {
                setSelectedActionId(actionId);
                setTab('logs');
              }}
            />
          </Tabs.Content>

          <Tabs.Content value="variables" class="flex min-h-0 flex-1 flex-col overflow-hidden">
            <WorkspaceLauncherVarsTab
              stacks={store.state.stacks()}
              selectedStackId={selectedStackId()}
            />
          </Tabs.Content>

          <Tabs.Content value="tools" class="flex min-h-0 flex-1 flex-col overflow-hidden">
            <WorkspaceLauncherToolsTab />
          </Tabs.Content>

          <Tabs.Content value="logs" class="flex min-h-0 flex-1 flex-col overflow-hidden">
            <WorkspaceLauncherLogsTab
              selectedStackId={selectedStackId()}
              initialActionId={selectedActionId()}
              repoPath={local.repoPath}
            />
          </Tabs.Content>
        </Tabs>
      </DialogContent>
    </Dialog>
  );
}
