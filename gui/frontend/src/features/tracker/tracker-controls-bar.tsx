import { Show, splitProps, type JSX } from 'solid-js';
import {
  ActionBar,
  ActionBarButton,
  ActionBarGroup,
  ActionBarSpacer,
} from '../../components/ui/action-bar';
import { FastTip } from '../../components/ui/action-tooltip';
import { Badge } from '../../components/ui/badge';
import { PaneHeader } from '../../components/ui/pane-header';
import { SectionLabel } from '../../components/ui/section-label';
import {
  SegmentedControl,
  type SegmentedControlOption,
} from '../../components/ui/segmented-control';
import { SelectField, type SelectFieldOption } from '../../components/ui/select';
import type {
  BuildOrchestratorId,
  BuildSubagentId,
  SubagentModelMap,
} from '../../lib/build-orchestration';
import { ModelPickerPopover } from '../chats/model-picker-popover';
import { OrchestratorPickerPopover } from './orchestrator-picker-popover';
import type { ParallelJobKind } from './parallel-workers-pane';
import type { TrackerStatusFilter } from './tracker-model';

export type EnqueueKind = 'build' | 'verify' | ParallelJobKind;

export function parseEnqueueKind(raw: string): EnqueueKind | null {
  switch (raw) {
    case 'build':
    case 'verify':
    case 'discuss':
    case 'thread':
    case 'improve':
    case 'drop-triage':
      return raw;
    default:
      return null;
  }
}

export function parseTrackerStatusFilter(raw: string): TrackerStatusFilter | null {
  switch (raw) {
    case 'all':
    case 'active':
    case 'issues':
    case 'done':
      return raw;
    default:
      return null;
  }
}

const ENQUEUE_KIND_OPTIONS: readonly SelectFieldOption[] = [
  { value: 'build', label: 'Build' },
  { value: 'verify', label: 'Verify' },
  { value: 'discuss', label: 'Discuss' },
  { value: 'thread', label: 'Thread' },
  { value: 'improve', label: 'Improve' },
  { value: 'drop-triage', label: 'Drop Triage' },
];

const STATUS_FILTER_OPTIONS: readonly SegmentedControlOption[] = [
  { value: 'all', label: 'All' },
  { value: 'active', label: 'Active' },
  { value: 'issues', label: 'Failed' },
  { value: 'done', label: 'Done' },
];

export interface TrackerControlsBarProps {
  readonly statusFilter: TrackerStatusFilter;
  readonly sequentialCount: number;
  readonly queuedCount: number;
  readonly runningCount: number;
  readonly finishedCount: number;
  readonly paused: boolean;
  readonly busy: boolean;
  readonly provider: string;
  readonly providerOptions: readonly SelectFieldOption[];
  readonly model: string;
  readonly modelOptions: readonly SelectFieldOption[];
  /** Multi-provider `provider:model` options for routing subagents outside the job provider. */
  readonly subagentModelOptions?: readonly SelectFieldOption[];
  readonly orchestrator: BuildOrchestratorId;
  readonly allowedSubagents: readonly BuildSubagentId[];
  readonly subagentModels: SubagentModelMap;
  readonly fastSubagentModel: string;
  readonly allProvidersDisabled: boolean;
  readonly enqueueKind: EnqueueKind;
  readonly worktreeMode: boolean;
  readonly dependsOnId: string;
  readonly dependsOnOptions: readonly SelectFieldOption[];
  readonly onStatusFilterChange: (next: TrackerStatusFilter) => void;
  readonly onProviderChange: (next: string) => void;
  readonly onModelChange: (next: string) => void;
  readonly onOrchestrationChange: (
    agent: BuildOrchestratorId,
    subagents: readonly BuildSubagentId[],
    subagentModels: SubagentModelMap,
  ) => void;
  readonly onEnqueueKindChange: (next: EnqueueKind) => void;
  readonly onToggleWorktreeMode: () => void;
  readonly onDependsOnChange: (next: string) => void;
  readonly onRunQueue: () => void;
  readonly onPauseQueue: () => void;
  readonly onEnqueue: (kind: EnqueueKind) => void;
  readonly onClearFinished: () => void;
}

export function TrackerControlsBar(props: TrackerControlsBarProps): JSX.Element {
  const [local] = splitProps(props, [
    'statusFilter',
    'sequentialCount',
    'queuedCount',
    'runningCount',
    'finishedCount',
    'paused',
    'busy',
    'provider',
    'providerOptions',
    'model',
    'modelOptions',
    'subagentModelOptions',
    'orchestrator',
    'allowedSubagents',
    'subagentModels',
    'fastSubagentModel',
    'allProvidersDisabled',
    'enqueueKind',
    'worktreeMode',
    'dependsOnId',
    'dependsOnOptions',
    'onStatusFilterChange',
    'onProviderChange',
    'onModelChange',
    'onOrchestrationChange',
    'onEnqueueKindChange',
    'onToggleWorktreeMode',
    'onDependsOnChange',
    'onRunQueue',
    'onPauseQueue',
    'onEnqueue',
    'onClearFinished',
  ]);

  return (
    <>
      <PaneHeader>
        <SectionLabel class="min-w-0 flex-1 truncate">Build Queue</SectionLabel>
        <SegmentedControl
          size="sm"
          aria-label="Queue status filter"
          value={local.statusFilter}
          onChange={(next) => {
            const parsed = parseTrackerStatusFilter(next);
            if (parsed !== null) {
              local.onStatusFilterChange(parsed);
            }
          }}
          options={STATUS_FILTER_OPTIONS}
        />
        <FastTip label={`${local.sequentialCount} build jobs`}>
          <Badge variant="neutral" class="tnum shrink-0">
            {local.sequentialCount}
          </Badge>
        </FastTip>
      </PaneHeader>

      <div class="flex shrink-0 flex-col gap-1.5 border-b border-card-line bg-panel/20 px-2.5 py-2">
        <ActionBar
          variant="attached"
          density="md"
          compactBelow={380}
          aria-label="Build configuration"
        >
          <ModelPickerPopover
            provider={local.provider}
            onProviderChange={local.onProviderChange}
            providerOptions={local.providerOptions}
            providerLocked={false}
            model={local.model}
            onModelChange={local.onModelChange}
            modelOptions={local.modelOptions}
            disabled={local.busy || local.allProvidersDisabled}
            placement="bottom"
            shortcut={false}
            class="min-w-0 flex-1"
          />
          <SelectField
            size="sm"
            aria-label="Queue job kind"
            title="Queue job kind"
            value={local.enqueueKind}
            onChange={(next) => {
              const parsed = parseEnqueueKind(next);
              if (parsed !== null) {
                local.onEnqueueKindChange(parsed);
              }
            }}
            options={[...ENQUEUE_KIND_OPTIONS]}
            disabled={local.busy}
            class="w-auto shrink-0 gap-1"
          />
          <Show when={local.enqueueKind === 'build'}>
            <OrchestratorPickerPopover
              agent={local.orchestrator}
              allowedSubagents={local.allowedSubagents}
              subagentModels={local.subagentModels}
              fastSubagentModel={local.fastSubagentModel}
              modelOptions={local.subagentModelOptions ?? local.modelOptions}
              parentProvider={local.provider}
              onChange={local.onOrchestrationChange}
              disabled={local.busy || local.allProvidersDisabled}
              placement="bottom"
            />
            <ActionBarButton
              label="Worktree"
              tooltip="Run build in isolated git worktree"
              icon="i-mdi-source-branch-plus"
              variant="ghost"
              active={local.worktreeMode}
              collapseLabel="auto"
              onClick={() => local.onToggleWorktreeMode()}
            />
          </Show>
        </ActionBar>

        <Show
          when={
            (local.enqueueKind === 'build' || local.enqueueKind === 'verify') &&
            local.dependsOnOptions.length > 1
          }
        >
          <SelectField
            size="sm"
            aria-label="Depends on job"
            title="Depends on job"
            value={local.dependsOnId}
            onChange={(next) => local.onDependsOnChange(next)}
            options={[...local.dependsOnOptions]}
            disabled={local.busy}
            class="w-full"
          />
        </Show>

        <ActionBar variant="plain" density="md" compactBelow={320} aria-label="Queue actions">
          <ActionBarGroup variant="attached" label="Queue execution">
            <ActionBarButton
              label={local.paused ? 'Resume' : 'Run Queue'}
              tooltip={local.paused ? 'Resume Queue' : 'Run Queue'}
              icon="i-mdi-play"
              variant="primary"
              collapseLabel="never"
              disabled={local.busy || (!local.paused && local.queuedCount === 0)}
              onClick={() => local.onRunQueue()}
            />
            <Show when={!local.paused && (local.runningCount > 0 || local.queuedCount > 0)}>
              <ActionBarButton
                label="Pause"
                tooltip="Pause new dispatch (active jobs finish)"
                icon="i-mdi-pause"
                variant="secondary"
                collapseLabel="auto"
                disabled={local.busy}
                onClick={() => local.onPauseQueue()}
              />
            </Show>
            <ActionBarButton
              label="Enqueue"
              tooltip={`Enqueue ${local.enqueueKind}`}
              icon="i-mdi-plus"
              variant="secondary"
              collapseLabel="auto"
              disabled={local.busy || local.allProvidersDisabled}
              onClick={() => local.onEnqueue(local.enqueueKind)}
            />
          </ActionBarGroup>
          <ActionBarSpacer />
          <Show when={local.finishedCount > 0}>
            <ActionBarButton
              label="Clear"
              tooltip="Clear finished jobs"
              icon="i-mdi-broom"
              variant="ghost"
              collapseLabel="auto"
              disabled={local.busy}
              onClick={() => local.onClearFinished()}
            />
          </Show>
        </ActionBar>
      </div>
    </>
  );
}
