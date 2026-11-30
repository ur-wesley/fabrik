import { Show, splitProps, type JSX } from 'solid-js';
import {
  ActionBar,
  ActionBarButton,
  ActionBarGroup,
  ActionBarSeparator,
  ActionBarSpacer,
} from '../../components/ui/action-bar';
import { PaneHeader } from '../../components/ui/pane-header';
import type { CatalogPreset, WorkflowRecord } from '../../types/flow';
import { FlowPanelToggles } from './flow-panel-toggles';
import { FlowRunControls } from './flow-run-controls';
import { FlowSwitcherPopover } from './flow-switcher-popover';

export interface FlowToolbarProps {
  readonly workflows: readonly WorkflowRecord[];
  readonly catalogPresets: readonly CatalogPreset[];
  readonly activeSlug: string | null;
  readonly activeWorkflow: WorkflowRecord | null;
  readonly hasDefinition: boolean;
  readonly repoPath: string;
  readonly dirty: boolean;
  readonly saving: boolean;
  readonly runStatus: string | null;
  readonly usesIssue: boolean;
  readonly issueId: string;
  readonly paletteOpen: boolean;
  readonly inspectorOpen: boolean;
  readonly onSelectWorkflow: (slug: string) => void;
  readonly onToggleNewFlow: () => void;
  readonly onCloneFlow: () => void;
  readonly onSyncRepo: () => void;
  readonly onSave: () => void;
  readonly onDelete: (id: string) => void;
  readonly onIssueIdChange: (next: string) => void;
  readonly onRun: () => void;
  readonly onCancel: () => void;
  readonly onTogglePalette: () => void;
  readonly onToggleInspector: () => void;
}

export function FlowToolbar(props: FlowToolbarProps): JSX.Element {
  const [local] = splitProps(props, [
    'workflows',
    'catalogPresets',
    'activeSlug',
    'activeWorkflow',
    'hasDefinition',
    'repoPath',
    'dirty',
    'saving',
    'runStatus',
    'usesIssue',
    'issueId',
    'paletteOpen',
    'inspectorOpen',
    'onSelectWorkflow',
    'onToggleNewFlow',
    'onCloneFlow',
    'onSyncRepo',
    'onSave',
    'onDelete',
    'onIssueIdChange',
    'onRun',
    'onCancel',
    'onTogglePalette',
    'onToggleInspector',
  ]);

  const saveLabel = (): string => {
    if (local.saving) return 'Saving…';
    return local.dirty ? 'Save *' : 'Saved';
  };

  return (
    <PaneHeader variant="toolbar" class="surface-toolbar">
      <span class="text-body-strong text-fg">Flows</span>
      <FlowSwitcherPopover
        workflows={local.workflows}
        catalogPresets={local.catalogPresets}
        activeSlug={local.activeSlug}
        onSelect={local.onSelectWorkflow}
      />
      <ActionBar
        variant="plain"
        density="md"
        compactBelow={640}
        aria-label="Flow actions"
        class="w-auto flex-1"
      >
        <ActionBarGroup variant="attached" label="Flow editing actions">
          <ActionBarButton
            label="New"
            tooltip="Create new flow"
            icon="i-mdi-plus"
            variant="ghost"
            collapseLabel="auto"
            onClick={() => local.onToggleNewFlow()}
          />
          <Show when={local.hasDefinition}>
            <ActionBarButton
              label="Fork"
              tooltip="Fork flow"
              icon="i-mdi-source-fork"
              variant="ghost"
              collapseLabel="auto"
              onClick={() => local.onCloneFlow()}
            />
          </Show>
          <Show when={local.repoPath}>
            <ActionBarButton
              label="Sync Repo"
              tooltip="Sync repository flows"
              icon="i-mdi-sync"
              variant="ghost"
              collapseLabel="auto"
              onClick={() => local.onSyncRepo()}
            />
          </Show>
          <ActionBarButton
            label={saveLabel()}
            tooltip="Save flow"
            icon="i-mdi-content-save-outline"
            variant={local.dirty ? 'primary' : 'outline'}
            collapseLabel="never"
            disabled={!local.hasDefinition || local.saving || !local.dirty}
            onClick={() => local.onSave()}
          />
          <Show when={local.activeWorkflow?.scope !== 'preset' ? local.activeWorkflow : null}>
            {(wf) => (
              <ActionBarButton
                label="Delete"
                tooltip="Delete flow"
                icon="i-mdi-trash-can-outline"
                variant="ghost"
                collapseLabel="auto"
                class="text-danger"
                onClick={() => local.onDelete(wf().id)}
              />
            )}
          </Show>
        </ActionBarGroup>

        <ActionBarSpacer />

        <ActionBarGroup>
          <FlowRunControls
            repoPath={local.repoPath}
            activeSlug={local.activeSlug}
            runStatus={local.runStatus}
            usesIssue={local.usesIssue}
            issueId={local.issueId}
            onIssueIdChange={local.onIssueIdChange}
            onRun={local.onRun}
            onCancel={local.onCancel}
          />
          <ActionBarSeparator />
          <FlowPanelToggles
            paletteOpen={local.paletteOpen}
            inspectorOpen={local.inspectorOpen}
            onTogglePalette={local.onTogglePalette}
            onToggleInspector={local.onToggleInspector}
          />
        </ActionBarGroup>
      </ActionBar>
    </PaneHeader>
  );
}
