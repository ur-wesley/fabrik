import { For, Show, type JSX } from 'solid-js';
import { Button } from '../../components/ui/button';
import { AgentGlyph } from '../../components/ui/agent-glyph';
import { RowButton } from '../../components/ui/row-button';
import { SelectField, type SelectFieldOption } from '../../components/ui/select';
import { SectionLabel } from '../../components/ui/section-label';
import { Tooltip } from '../../components/ui/tooltip';
import {
  BUILD_ORCHESTRATION_PRESETS,
  BUILD_SUBAGENTS,
  BUILD_SUBAGENT_PHASES,
  SUBAGENT_MODEL_TIER_PRESETS,
  type SubagentModelMap,
  type SubagentModelTierPresetId,
  buildSubagentModelSelectOptions,
  parseSubagentModelSpec,
  type BuildOrchestratorId,
  type BuildSubagentId,
  type BuildSubagentOption,
} from '../../lib/build-orchestration';
import { acpProviderLabel } from '../../types/canvas';
import { cn } from '../../lib/utils';
import { shortModelLabel } from './queue-progress';

export interface OrchestratorSubagentSectionProps {
  readonly currentAgent: BuildOrchestratorId;
  readonly currentSubagents: readonly BuildSubagentId[];
  readonly currentSubagentModels: SubagentModelMap;
  readonly fastModel: string;
  readonly modelOptions: readonly SelectFieldOption[];
  readonly activePreset: string | null;
  readonly warnings: readonly string[];
  /** The job/chat's own provider; a subagent routed elsewhere gets a cross-provider badge. */
  readonly parentProvider?: string;
  readonly onApplyPreset: (subagents: readonly BuildSubagentId[]) => void;
  readonly onApplyTierPreset: (presetId: SubagentModelTierPresetId) => void;
  readonly onToggleSubagent: (entry: BuildSubagentOption) => void;
  readonly onSetSubagentModel: (id: BuildSubagentId, value: string) => void;
}

export function OrchestratorSubagentSection(props: OrchestratorSubagentSectionProps): JSX.Element {
  return (
    <>
      <div class="mb-1.5 flex items-center justify-between gap-2 px-1">
        <SectionLabel>Usable Subagents</SectionLabel>
        <Show when={props.currentAgent === 'orchestrator'}>
          <div class="flex items-center gap-1">
            <For each={BUILD_ORCHESTRATION_PRESETS}>
              {(preset) => (
                <Tooltip content={preset.desc}>
                  <Button
                    variant="outline"
                    size="sm"
                    onClick={() => props.onApplyPreset(preset.subagents)}
                    class={cn(
                      'rounded-control px-1.5 text-meta transition-colors',
                      props.activePreset === preset.id
                        ? 'border-accent bg-accent-bg font-medium text-accent-text'
                        : 'border-line bg-panel text-muted hover:text-fg',
                    )}
                  >
                    {preset.label}
                  </Button>
                </Tooltip>
              )}
            </For>
          </div>
        </Show>
      </div>

      <div class="mb-1.5 flex flex-wrap items-center justify-between gap-1 px-1">
        <span class="text-meta">Model routing:</span>
        <div class="flex items-center gap-1">
          <For each={SUBAGENT_MODEL_TIER_PRESETS}>
            {(preset) => (
              <Tooltip content={preset.desc}>
                <Button
                  variant="outline"
                  size="sm"
                  onClick={() => props.onApplyTierPreset(preset.id)}
                  class="rounded-control px-1.5 text-meta text-muted hover:text-fg"
                >
                  {preset.label}
                </Button>
              </Tooltip>
            )}
          </For>
        </div>
      </div>

      <Show when={props.currentAgent !== 'orchestrator'}>
        <p class="mb-1.5 rounded-control border border-line bg-panel/60 px-2 py-1 text-meta">
          {props.currentAgent === 'queue-build'
            ? 'Single-agent fast path — optionally enable read-only scouts.'
            : 'Hybrid mode — only read-only scouts can be delegated.'}
        </p>
      </Show>

      <For each={BUILD_SUBAGENT_PHASES}>
        {(phase) => {
          const items = BUILD_SUBAGENTS.filter((entry) => entry.phase === phase);
          return (
            <div class="mb-2 last:mb-0">
              <div class="px-1 pb-0.5 text-meta font-medium">{phase}</div>
              <div class="flex flex-col gap-1">
                <For each={items}>
                  {(entry) => {
                    const allowedInMode = (): boolean =>
                      props.currentAgent === 'orchestrator' || entry.scout;
                    const checked = (): boolean =>
                      allowedInMode() && props.currentSubagents.includes(entry.id);
                    const currentModelVal = (): string =>
                      props.currentSubagentModels[entry.id] ?? '';
                    const crossProviderLabel = (): string | null => {
                      const spec = parseSubagentModelSpec(currentModelVal());
                      const parent = (props.parentProvider ?? '').trim().toLowerCase();
                      if (spec.provider === '' || parent === '' || spec.provider === parent) {
                        return null;
                      }
                      return acpProviderLabel(spec.provider);
                    };
                    const modelChoices = (): readonly SelectFieldOption[] =>
                      buildSubagentModelSelectOptions({
                        entry,
                        currentValue: currentModelVal(),
                        fastModel: props.fastModel,
                        providerModels: props.modelOptions,
                        shortLabelFn: shortModelLabel,
                      });
                    return (
                      <div class="flex items-center gap-1.5">
                        <Tooltip
                          content={
                            allowedInMode()
                              ? entry.desc
                              : `${entry.label} requires Orchestrator mode`
                          }
                          triggerClass="inline-flex min-w-0 flex-1"
                        >
                          <RowButton
                            role="checkbox"
                            aria-checked={checked()}
                            aria-label={`Toggle ${entry.label} subagent`}
                            disabled={!allowedInMode()}
                            onClick={() => props.onToggleSubagent(entry)}
                            class={cn(
                              'min-w-0 gap-1.5 px-2 py-1 transition-colors disabled:cursor-not-allowed disabled:opacity-45',
                              checked()
                                ? 'bg-panel text-fg'
                                : 'text-muted hover:bg-panel/50 hover:text-fg',
                            )}
                          >
                            <span
                              class={cn(
                                checked()
                                  ? 'i-mdi-checkbox-marked text-accent'
                                  : 'i-mdi-checkbox-blank-outline text-muted',
                                'size-4 shrink-0',
                              )}
                              aria-hidden="true"
                            />
                            <AgentGlyph name={entry.id} class="size-3.5 shrink-0" />
                            <span class="min-w-0 flex-1 truncate text-body-strong text-fg">
                              {entry.label}
                            </span>
                            <span class="rounded-control border border-line bg-base px-1 text-code text-muted">
                              {entry.capability}
                            </span>
                          </RowButton>
                        </Tooltip>
                        <SelectField
                          value={currentModelVal()}
                          onChange={(val) => props.onSetSubagentModel(entry.id, val)}
                          options={modelChoices()}
                          disabled={!checked()}
                          aria-label={`Model for ${entry.label} subagent`}
                          title={
                            checked()
                              ? `Model for ${entry.label} subagent`
                              : `Enable ${entry.label} to pick a model`
                          }
                          class="h-6 w-32 shrink-0 rounded-control px-1.5 py-0 text-meta"
                        />
                        <Show when={crossProviderLabel() !== null}>
                          <Tooltip
                            content={`Runs on ${crossProviderLabel() ?? ''} over MCP`}
                            triggerClass="inline-flex shrink-0"
                          >
                            <span
                              data-cross-provider={crossProviderLabel() ?? undefined}
                              class="rounded-control border border-line bg-base px-1 text-code text-muted"
                            >
                              via MCP
                            </span>
                          </Tooltip>
                        </Show>
                      </div>
                    );
                  }}
                </For>
              </div>
            </div>
          );
        }}
      </For>

      <Show when={props.warnings.length > 0}>
        <div
          role="alert"
          class="mt-2 flex items-start gap-1.5 rounded-card border border-line bg-warning-bg px-2 py-1.5 text-body text-warning"
        >
          <span class="i-mdi-alert-outline mt-0.5 size-3.5 shrink-0" aria-hidden="true" />
          <span>{props.warnings[0]}</span>
        </div>
      </Show>
    </>
  );
}
