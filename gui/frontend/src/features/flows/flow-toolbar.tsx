import { Show, splitProps, type JSX } from 'solid-js';
import {
  ActionBar,
  ActionBarButton,
  ActionBarGroup,
  ActionBarSeparator,
  ActionBarSpacer,
} from '../../components/ui/action-bar';
import { PaneHeader } from '../../components/ui/pane-header';
import { SegmentedControl } from '../../components/ui/segmented-control';
import { Switch } from '../../components/ui/switch';
import type { CatalogPreset, WorkflowRecord } from '../../types/flow';
import { FlowPanelToggles } from './flow-panel-toggles';
import { FlowRunControls } from './flow-run-controls';
import { FlowSwitcherPopover } from './flow-switcher-popover';

export type FlowViewTab = 'flows' | 'editor' | 'runs';
export type FlowEditorMode = 'canvas' | 'yaml';

export interface FlowToolbarProps {
  readonly workflows: readonly WorkflowRecord[];
  readonly catalogPresets: readonly CatalogPreset[];
  readonly activeSlug: string | null;
  readonly activeWorkflow: WorkflowRecord | null;
  readonly hasDefinition: boolean;
  readonly activeTab?: FlowViewTab;
  readonly editorMode?: FlowEditorMode;
  readonly workflowEnabled?: boolean;
  readonly repoPath: string;
  readonly dirty: boolean;
  readonly saving: boolean;
  readonly runStatus: string | null;
  readonly usesIssue: boolean;
  readonly issueId: string;
  readonly paletteOpen: boolean;
  readonly inspectorOpen: boolean;
  readonly onSelectWorkflow: (slug: string) => void;
  readonly onChangeEditorMode?: (mode: FlowEditorMode) => void;
  readonly onToggleEnabled?: (enabled: boolean) => void;
  readonly onCloneFlow: () => void;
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
    'activeTab',
    'editorMode',
    'workflowEnabled',
    'repoPath',
    'dirty',
    'saving',
    'runStatus',
    'usesIssue',
    'issueId',
    'paletteOpen',
    'inspectorOpen',
    'onSelectWorkflow',
    'onChangeEditorMode',
    'onToggleEnabled',
    'onCloneFlow',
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
  const isEditorTab = (): boolean => (local.activeTab ?? 'editor') === 'editor';
  const isCanvasEditor = (): boolean =>
    isEditorTab() && (local.editorMode ?? 'canvas') === 'canvas';

  return (
    <PaneHeader variant="toolbar" class="surface-toolbar">
      <FlowSwitcherPopover
        workflows={local.workflows}
        catalogPresets={local.catalogPresets}
        activeSlug={local.activeSlug}
        onSelect={local.onSelectWorkflow}
      />

      <Show when={isEditorTab() && local.hasDefinition && local.onToggleEnabled}>
        <Switch
          size="sm"
          checked={local.workflowEnabled === true}
          onChange={(checked) => local.onToggleEnabled?.(checked)}
          label={local.workflowEnabled ? 'Enabled' : 'Disabled'}
        />
      </Show>

      <Show when={isEditorTab() && local.onChangeEditorMode}>
        <SegmentedControl
          size="sm"
          aria-label="Editor mode"
          value={local.editorMode ?? 'canvas'}
          options={[
            { value: 'canvas', label: 'Visual' },
            { value: 'yaml', label: 'YAML' },
          ]}
          onChange={(val) => {
            if (val === 'canvas' || val === 'yaml') {
              local.onChangeEditorMode?.(val);
            }
          }}
        />
      </Show>

      <ActionBar
        variant="plain"
        density="md"
        compactBelow={640}
        aria-label="Flow editing actions"
        class="w-auto flex-1"
      >
        <Show when={isEditorTab()}>
          <ActionBarGroup variant="attached" label="Workflow file actions">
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
        </Show>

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
          <Show when={isCanvasEditor()}>
            <ActionBarSeparator />
            <FlowPanelToggles
              paletteOpen={local.paletteOpen}
              inspectorOpen={local.inspectorOpen}
              onTogglePalette={local.onTogglePalette}
              onToggleInspector={local.onToggleInspector}
            />
          </Show>
        </ActionBarGroup>
      </ActionBar>
    </PaneHeader>
  );
}
