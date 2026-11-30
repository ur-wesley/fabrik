import { Show, type JSX } from 'solid-js';
import {
  ActionBar,
  ActionBarButton,
  ActionBarGroup,
  ActionBarSeparator,
  ActionBarSpacer,
} from '../../../components/ui/action-bar';
import { IconButton } from '../../../components/ui/icon-button';
import { SegmentedControl } from '../../../components/ui/segmented-control';
import { SelectField, type SelectFieldOption } from '../../../components/ui/select';
import type { GanttGroupMode, GanttZoomPreset } from './gantt-model';

const ZOOM_PRESETS: readonly GanttZoomPreset[] = ['fit', 'live', '15m', '1h'] as const;

export interface FeatureGanttToolbarProps {
  readonly activeRootId: string;
  readonly activeRootTitle: string;
  readonly rootOptions: readonly SelectFieldOption[];
  readonly groupMode: GanttGroupMode;
  readonly showMilestones: boolean;
  readonly showPlanned: boolean;
  readonly showArchived: boolean;
  readonly zoomPreset: GanttZoomPreset;
  readonly plannedCount: number;
  readonly failedRunId: string | null;
  readonly busy: boolean;
  readonly onBackToCanvas: () => void;
  readonly onSelectRoot: (rootId: string) => void;
  readonly onGroupModeChange: (mode: GanttGroupMode) => void;
  readonly onToggleMilestones: () => void;
  readonly onTogglePlanned: () => void;
  readonly onToggleArchived: () => void;
  readonly onSelectPreset: (preset: GanttZoomPreset) => void;
  readonly onZoomStep: (factor: number) => void;
  readonly onJumpToNow: () => void;
  readonly onRetryFailed: (runId: string) => void;
  readonly onBuildSubtree: (rootId: string) => void;
}

export function FeatureGanttToolbar(props: FeatureGanttToolbarProps): JSX.Element {
  return (
    <ActionBar
      variant="bar"
      density="md"
      compactBelow={680}
      aria-label="Feature Gantt controls"
      class="surface-toolbar py-2"
    >
      <ActionBarButton
        label="Back to Canvas"
        tooltip="Back to spatial Canvas"
        icon="i-mdi-arrow-left"
        variant="ghost"
        collapseLabel="auto"
        onClick={() => props.onBackToCanvas()}
      />

      <ActionBarSeparator />

      <div class="flex min-w-0 items-center gap-1.5">
        <span class="i-mdi-chart-gantt size-4 shrink-0 text-accent" aria-hidden="true" />
        <Show
          when={props.rootOptions.length > 1}
          fallback={
            <span class="truncate text-title text-fg">
              {props.activeRootTitle || props.activeRootId || 'Feature Gantt'}
            </span>
          }
        >
          <SelectField
            size="sm"
            aria-label="Feature root"
            value={props.activeRootId}
            onChange={(next) => props.onSelectRoot(next)}
            options={[...props.rootOptions]}
            class="w-56 text-body-strong"
          />
        </Show>
      </div>

      <SegmentedControl
        size="sm"
        aria-label="Grouping mode"
        value={props.groupMode}
        onChange={(next) => {
          if (next === 'task' || next === 'run') {
            props.onGroupModeChange(next);
          }
        }}
        options={[
          { value: 'task', label: 'By Task' },
          { value: 'run', label: 'By Run' },
        ]}
      />

      <ActionBarGroup variant="attached" label="Timeline filters">
        <ActionBarButton
          label="Milestones"
          tooltip="Toggle milestones"
          variant="ghost"
          active={props.showMilestones}
          class={props.showMilestones ? 'bg-purple-bg text-purple hover:bg-purple-bg' : undefined}
          onClick={() => props.onToggleMilestones()}
        />
        <ActionBarButton
          label="Planned"
          tooltip="Toggle planned items"
          variant="ghost"
          active={props.showPlanned}
          onClick={() => props.onTogglePlanned()}
        />
        <ActionBarButton
          label="Archived"
          tooltip="Toggle archived items"
          variant="ghost"
          active={props.showArchived}
          onClick={() => props.onToggleArchived()}
        />
      </ActionBarGroup>

      <ActionBarSpacer />

      <ActionBarGroup>
        <SegmentedControl
          size="sm"
          aria-label="Zoom preset"
          value={props.zoomPreset}
          onChange={(next) => {
            const preset = ZOOM_PRESETS.find((candidate) => candidate === next);
            if (preset !== undefined) {
              props.onSelectPreset(preset);
            }
          }}
          options={ZOOM_PRESETS.map((preset) => ({
            value: preset,
            label: <span class="capitalize">{preset}</span>,
          }))}
        />
        <ActionBarGroup variant="attached" label="Timeline zoom controls">
          <IconButton
            size="md"
            label="Zoom out timeline"
            icon="i-mdi-minus"
            onClick={() => props.onZoomStep(1 / 1.4)}
          />
          <IconButton
            size="md"
            label="Zoom in timeline"
            icon="i-mdi-plus"
            onClick={() => props.onZoomStep(1.4)}
          />
          <ActionBarButton
            label="Now"
            tooltip="Jump to NOW"
            variant="ghost"
            class="text-code font-medium text-accent-text"
            onClick={() => props.onJumpToNow()}
          />
        </ActionBarGroup>
      </ActionBarGroup>

      <Show when={props.failedRunId !== null || props.plannedCount > 0}>
        <ActionBarGroup variant="attached" label="Build actions">
          <Show when={props.failedRunId}>
            {(runId) => (
              <ActionBarButton
                label="Retry Failed"
                tooltip="Retry failed run"
                icon="i-mdi-refresh"
                variant="secondary"
                collapseLabel="auto"
                disabled={props.busy}
                onClick={() => props.onRetryFailed(runId())}
              />
            )}
          </Show>
          <Show when={props.plannedCount > 0}>
            <ActionBarButton
              label={`Build Subtree (${props.plannedCount})`}
              tooltip="Build subtree"
              icon="i-mdi-hammer-wrench"
              variant="primary"
              collapseLabel="never"
              disabled={props.busy}
              onClick={() => props.onBuildSubtree(props.activeRootId)}
            />
          </Show>
        </ActionBarGroup>
      </Show>
    </ActionBar>
  );
}
