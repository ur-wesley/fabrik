import { For, Show, createMemo, createSignal, splitProps, type JSX } from 'solid-js';
import { FastTip, TruncateTooltip } from '../../components/ui/action-tooltip';
import { useActionBarContext } from '../../components/ui/action-bar';
import { PopoverContent, PopoverRoot, PopoverTrigger } from '../../components/ui/popover';
import { RowButton } from '../../components/ui/row-button';
import { SectionLabel } from '../../components/ui/section-label';
import type { SelectFieldOption } from '../../components/ui/select';
import {
  BUILD_ORCHESTRATORS,
  type SubagentModelMap,
  type SubagentModelTierPresetId,
  applySubagentModelTierPreset,
  countSubagentModelOverrides,
  effectiveSubagentsForAgent,
  matchOrchestrationPreset,
  normalizeBuildOrchestrator,
  normalizeBuildSubagents,
  normalizeSubagentModels,
  orchestrationWarnings,
  orchestratorOptionOf,
  type BuildOrchestratorId,
  type BuildSubagentId,
  type BuildSubagentOption,
} from '../../lib/build-orchestration';
import { cn } from '../../lib/utils';
import {
  attachedTriggerToneClass,
  computeOrchestratorPopoverLayout,
  scopeBadgeClass,
  triggerToneClass,
  type PopoverLayout,
  type PopoverLayoutInput,
} from './orchestrator-picker-layout';
import { OrchestratorSubagentSection } from './orchestrator-subagent-section';

export { computeOrchestratorPopoverLayout, type PopoverLayout, type PopoverLayoutInput };

export interface OrchestratorPickerPopoverProps {
  readonly agent: string;
  readonly allowedSubagents: readonly string[];
  readonly subagentModels?: Readonly<Record<string, string | null | undefined>> | null;
  readonly fastSubagentModel?: string;
  readonly modelOptions?: readonly SelectFieldOption[];
  /** Provider of the job/chat owning the picker; flags subagents routed to another provider. */
  readonly parentProvider?: string;
  readonly onChange: (
    agent: BuildOrchestratorId,
    allowedSubagents: readonly BuildSubagentId[],
    subagentModels: SubagentModelMap,
  ) => void;
  readonly disabled?: boolean;
  readonly placement?: 'top' | 'bottom';
  readonly size?: 'sm' | 'md';
  readonly class?: string;
}

export function OrchestratorPickerPopover(props: OrchestratorPickerPopoverProps): JSX.Element {
  const actionBarCtx = useActionBarContext();
  const [local] = splitProps(props, [
    'agent',
    'allowedSubagents',
    'subagentModels',
    'fastSubagentModel',
    'modelOptions',
    'parentProvider',
    'onChange',
    'disabled',
    'placement',
    'size',
    'class',
  ]);
  const attached = (): boolean => actionBarCtx.inAttachedGroup();
  const compact = (): boolean => actionBarCtx.compact();
  const densityHeightClass = (): string =>
    (local.size ?? actionBarCtx.density()) === 'sm' ? 'h-control-sm' : 'h-control-md';
  const [open, setOpen] = createSignal(false);

  const currentAgent = createMemo<BuildOrchestratorId>(() =>
    normalizeBuildOrchestrator(local.agent),
  );
  const currentSubagents = createMemo<readonly BuildSubagentId[]>(() =>
    normalizeBuildSubagents(local.allowedSubagents),
  );
  const currentSubagentModels = createMemo<SubagentModelMap>(() =>
    normalizeSubagentModels(local.subagentModels),
  );
  const fastModel = createMemo<string>(() => (local.fastSubagentModel ?? '').trim());
  const currentOption = createMemo(() => orchestratorOptionOf(currentAgent()));
  const activeEffective = createMemo(() =>
    effectiveSubagentsForAgent(currentAgent(), currentSubagents()),
  );
  const activeEffectiveCount = createMemo(() => activeEffective().length);
  const modelOverrideCount = createMemo(() =>
    countSubagentModelOverrides(currentSubagentModels(), activeEffective()),
  );
  const activePreset = createMemo(() =>
    currentAgent() === 'orchestrator' ? matchOrchestrationPreset(currentSubagents()) : null,
  );
  const warnings = createMemo(() => orchestrationWarnings(currentAgent(), currentSubagents()));

  const selectAgent = (nextAgent: BuildOrchestratorId): void => {
    local.onChange(nextAgent, currentSubagents(), currentSubagentModels());
  };

  const applyPreset = (subagents: readonly BuildSubagentId[]): void => {
    local.onChange(currentAgent(), normalizeBuildSubagents(subagents), currentSubagentModels());
  };

  const toggleSubagent = (entry: BuildSubagentOption): void => {
    if (currentAgent() !== 'orchestrator' && !entry.scout) return;
    const active = currentSubagents();
    const exists = active.includes(entry.id);
    const next = exists ? active.filter((id) => id !== entry.id) : [...active, entry.id];
    local.onChange(currentAgent(), normalizeBuildSubagents(next), currentSubagentModels());
  };

  const setSubagentModel = (id: BuildSubagentId, value: string): void => {
    const next: Record<string, string> = { ...currentSubagentModels() };
    const clean = value.trim();
    if (clean === '') {
      delete next[id];
    } else {
      next[id] = clean;
    }
    local.onChange(currentAgent(), currentSubagents(), normalizeSubagentModels(next));
  };

  const applyTierPreset = (presetId: SubagentModelTierPresetId): void => {
    local.onChange(
      currentAgent(),
      currentSubagents(),
      applySubagentModelTierPreset(presetId, fastModel() !== ''),
    );
  };

  return (
    <PopoverRoot
      open={open()}
      onOpenChange={(next) => setOpen(next)}
      placement={local.placement === 'bottom' ? 'bottom-start' : 'top-start'}
      gutter={8}
    >
      <FastTip
        label={`Build orchestrator: ${currentOption().label} (${activeEffectiveCount()} subagents${modelOverrideCount() > 0 ? `, ${modelOverrideCount()} custom models` : ''})`}
        disabled={local.disabled === true}
        triggerClass="inline-flex shrink-0"
      >
        <PopoverTrigger
          aria-label="Select build orchestrator and subagents"
          disabled={local.disabled === true}
          class={cn(
            'flex cursor-pointer items-center gap-1 px-2 text-meta font-medium transition-fast focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent disabled:cursor-not-allowed disabled:opacity-50',
            attached()
              ? 'rounded-none border-0 focus-visible:ring-inset'
              : 'rounded-control border',
            densityHeightClass(),
            attached()
              ? attachedTriggerToneClass(currentOption().tone, open())
              : triggerToneClass(currentOption().tone, open()),
            local.class,
          )}
        >
          <span class={cn(currentOption().icon, 'size-3.5 shrink-0')} aria-hidden="true" />
          <span class={compact() ? 'sr-only' : undefined}>{currentOption().shortLabel}</span>
          <span class="tnum rounded-pill border border-line/70 bg-base/60 px-1 text-code">
            {activeEffectiveCount()}
          </span>
          <Show when={warnings().length > 0}>
            <span class="i-mdi-alert size-3 shrink-0 text-warning" aria-hidden="true" />
          </Show>
          <span class="i-mdi-chevron-down size-3.5 shrink-0 opacity-75" aria-hidden="true" />
        </PopoverTrigger>
      </FastTip>

      <PopoverContent
        aria-label="Build orchestrator and usable subagents"
        class="w-96 max-w-[94vw] p-2"
      >
        <div class="mb-1.5 flex shrink-0 items-center justify-between px-1">
          <SectionLabel>Build Orchestrator</SectionLabel>
          <span class="text-meta">{currentOption().scope}</span>
        </div>

        <div data-scroll-body="true" class="min-h-0 flex-1 overflow-y-auto pr-0.5">
          <div class="flex flex-col gap-1">
            <For each={BUILD_ORCHESTRATORS}>
              {(entry) => {
                const selected = (): boolean => entry.id === currentAgent();
                return (
                  <RowButton
                    role="radio"
                    aria-checked={selected()}
                    aria-label={`Orchestrator ${entry.label}`}
                    onClick={() => selectAgent(entry.id)}
                    class={cn(
                      'items-start gap-2 rounded-card px-2 py-1.5 transition-colors',
                      selected()
                        ? 'bg-accent/15 text-fg'
                        : 'text-muted hover:bg-panel/60 hover:text-fg',
                    )}
                  >
                    <span
                      class={cn(entry.icon, 'mt-0.5 size-4 shrink-0 text-fg')}
                      aria-hidden="true"
                    />
                    <span class="min-w-0 flex-1">
                      <span class="flex items-center gap-1.5">
                        <span class="text-body-strong text-fg">{entry.label}</span>
                        <span
                          class={cn(
                            'rounded-pill border px-1.5 py-px text-code',
                            scopeBadgeClass(entry.tone),
                          )}
                        >
                          {entry.scope}
                        </span>
                      </span>
                      <TruncateTooltip
                        title={entry.desc}
                        triggerClass="mt-0.5 block truncate text-meta text-muted"
                      >
                        {entry.desc}
                      </TruncateTooltip>
                    </span>
                    <Show when={selected()}>
                      <span
                        class="i-mdi-check mt-0.5 size-3.5 shrink-0 text-accent"
                        aria-hidden="true"
                      />
                    </Show>
                  </RowButton>
                );
              }}
            </For>
          </div>

          <div class="my-2 border-t border-line" />

          <OrchestratorSubagentSection
            currentAgent={currentAgent()}
            currentSubagents={currentSubagents()}
            currentSubagentModels={currentSubagentModels()}
            fastModel={fastModel()}
            modelOptions={local.modelOptions ?? []}
            activePreset={activePreset()}
            warnings={warnings()}
            parentProvider={local.parentProvider}
            onApplyPreset={applyPreset}
            onApplyTierPreset={applyTierPreset}
            onToggleSubagent={toggleSubagent}
            onSetSubagentModel={setSubagentModel}
          />
        </div>
      </PopoverContent>
    </PopoverRoot>
  );
}
