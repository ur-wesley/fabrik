import { For, Show, createMemo, splitProps, type JSX } from 'solid-js';
import { FastTip } from '../../components/ui/action-tooltip';
import { AgentGlyph } from '../../components/ui/agent-glyph';
import { Button } from '../../components/ui/button';
import { SelectField, type SelectFieldOption } from '../../components/ui/select';
import {
  BUILD_ORCHESTRATION_PRESETS,
  BUILD_ORCHESTRATORS,
  BUILD_SUBAGENTS,
  SUBAGENT_MODEL_TIER_PRESETS,
  type SubagentModelMap,
  type SubagentModelTierPresetId,
  applySubagentModelTierPreset,
  buildSubagentModelSelectOptions,
  effectiveSubagentsForAgent,
  matchOrchestrationPreset,
  normalizeBuildOrchestrator,
  normalizeBuildSubagents,
  normalizeSubagentModels,
  orchestrationWarnings,
  type BuildOrchestratorId,
  type BuildSubagentId,
} from '../../lib/build-orchestration';
import { cn } from '../../lib/utils';
import type { CanvasACPDiscovery, CanvasConfigPublic } from '../../types/canvas';
import { acpProviderLabel } from '../../types/canvas';
import { shortModelLabel } from '../tracker/queue-progress';
import { HighlightText, searchRowClass, useSettingsSearch } from './settings-highlight';
import { matchesSearchQuery } from './settings-search';
import { GroupLabel, SettingCard, SettingRow } from './settings-ui';

export interface BuildOrchestrationSavePatch {
  readonly default_orchestrator: BuildOrchestratorId;
  readonly default_subagents: readonly BuildSubagentId[];
  readonly fast_subagent_model: string;
  readonly subagent_models: Readonly<Record<string, string>>;
  readonly max_retries: number;
}

export interface BuildOrchestrationCardProps {
  readonly config: CanvasConfigPublic;
  readonly discovery: readonly CanvasACPDiscovery[] | null;
  readonly saving: boolean;
  readonly onSave: (patch: BuildOrchestrationSavePatch) => Promise<unknown>;
}

const ORCHESTRATOR_OPTIONS: readonly SelectFieldOption[] = BUILD_ORCHESTRATORS.map((entry) => ({
  value: entry.id,
  label: `${entry.label} (${entry.scope})`,
}));

const RETRY_OPTIONS: readonly SelectFieldOption[] = [0, 1, 2, 3, 4, 5].map((n) => ({
  value: String(n),
  label: n === 0 ? '0 (fail fast)' : `${n} retr${n === 1 ? 'y' : 'ies'}`,
}));

const ORCHESTRATOR_KEYWORDS = BUILD_ORCHESTRATORS.map(
  (o) => `${o.label} ${o.scope} ${o.desc}`,
).join(' ');
const SUBAGENTS_KEYWORDS = [
  ...BUILD_ORCHESTRATION_PRESETS.map((p) => `${p.label} ${p.desc}`),
  ...BUILD_SUBAGENTS.map((s) => `${s.label} ${s.capability} ${s.desc}`),
].join(' ');
const TIER_PRESETS_KEYWORDS = [
  ...SUBAGENT_MODEL_TIER_PRESETS.map((p) => `${p.label} ${p.desc}`),
  ...BUILD_SUBAGENTS.map((s) => s.label),
].join(' ');

export function BuildOrchestrationCard(props: BuildOrchestrationCardProps): JSX.Element {
  const [local] = splitProps(props, ['config', 'discovery', 'saving', 'onSave']);
  const search = useSettingsSearch();
  const hasQuery = (): boolean => search.query().trim() !== '';
  const subagentsRowMatch = (): boolean =>
    hasQuery() &&
    matchesSearchQuery(search.query(), 'Default usable subagents', SUBAGENTS_KEYWORDS);
  const perSubagentRowMatch = (): boolean =>
    hasQuery() &&
    matchesSearchQuery(
      search.query(),
      'Per-subagent model defaults',
      'Route heavy orchestration/coding to flagship models and scouting to lighter models',
      TIER_PRESETS_KEYWORDS,
    );

  const currentOrch = createMemo<BuildOrchestratorId>(() =>
    normalizeBuildOrchestrator(local.config.build?.default_orchestrator),
  );
  const currentSubagents = createMemo<readonly BuildSubagentId[]>(() =>
    normalizeBuildSubagents(local.config.build?.default_subagents),
  );
  const currentFastModel = createMemo<string>(
    () => local.config.build?.fast_subagent_model?.trim() ?? '',
  );
  const currentSubagentModels = createMemo<SubagentModelMap>(() =>
    normalizeSubagentModels(local.config.build?.subagent_models),
  );
  const currentMaxRetries = createMemo<number>(() => {
    const raw = local.config.build?.max_retries;
    return typeof raw === 'number' && Number.isFinite(raw) ? raw : 2;
  });
  const activePreset = createMemo(() =>
    currentOrch() === 'orchestrator' ? matchOrchestrationPreset(currentSubagents()) : null,
  );
  const warnings = createMemo(() => orchestrationWarnings(currentOrch(), currentSubagents()));

  const discoveredModelOptions = createMemo<readonly SelectFieldOption[]>(() => {
    const opts: SelectFieldOption[] = [];
    const seen = new Set<string>(['']);
    const defProv = (local.config.acp?.default_provider || 'opencode').trim();
    const list = local.discovery ?? [];
    const ordered = [
      ...list.filter((entry) => entry.provider === defProv),
      ...list.filter((entry) => entry.provider !== defProv),
    ];
    for (const card of ordered) {
      if (!card.enabled) {
        continue;
      }
      const provider = (card.provider ?? '').trim();
      const providerLabel = acpProviderLabel(provider);
      for (const m of card.available_models ?? []) {
        if (m.id === '') {
          continue;
        }
        // Qualified so picking an OpenCode model while Claude is the default keeps its provider.
        const value = `${provider}:${m.id}`;
        if (seen.has(value)) {
          continue;
        }
        seen.add(value);
        opts.push({ value, label: `${providerLabel} · ${m.label || m.id}` });
      }
    }
    return opts;
  });

  const fastModelOptions = createMemo<readonly SelectFieldOption[]>(() => {
    const base = discoveredModelOptions();
    const opts: SelectFieldOption[] = [{ value: '', label: 'Inherit job model' }, ...base];
    const cur = currentFastModel();
    if (cur !== '' && !opts.some((o) => o.value === cur)) {
      opts.push({ value: cur, label: cur });
    }
    return opts;
  });

  const emitSave = (partial: Partial<BuildOrchestrationSavePatch>): void => {
    void local.onSave({
      default_orchestrator: partial.default_orchestrator ?? currentOrch(),
      default_subagents: partial.default_subagents ?? currentSubagents(),
      fast_subagent_model: partial.fast_subagent_model ?? currentFastModel(),
      subagent_models: partial.subagent_models ?? currentSubagentModels(),
      max_retries: partial.max_retries ?? currentMaxRetries(),
    });
  };

  const setSubagentModel = (id: BuildSubagentId, model: string): void => {
    const next: Record<string, string> = { ...currentSubagentModels() };
    const clean = model.trim();
    if (clean === '') {
      delete next[id];
    } else {
      next[id] = clean;
    }
    emitSave({ subagent_models: normalizeSubagentModels(next) });
  };

  const applyTierPreset = (presetId: SubagentModelTierPresetId): void => {
    emitSave({
      subagent_models: applySubagentModelTierPreset(presetId, currentFastModel() !== ''),
    });
  };

  const toggleSubagent = (id: BuildSubagentId): void => {
    const active = currentSubagents();
    const next = active.includes(id) ? active.filter((item) => item !== id) : [...active, id];
    emitSave({ default_subagents: normalizeBuildSubagents(next) });
  };

  return (
    <div>
      <GroupLabel>Build Orchestration</GroupLabel>
      <SettingCard>
        <SettingRow
          label="Default build orchestrator"
          hint="Coordinator used for new Tracker, Graph subtree, and Tasks build jobs"
          searchKeywords={ORCHESTRATOR_KEYWORDS}
        >
          <SelectField
            value={currentOrch()}
            onChange={(value) =>
              emitSave({ default_orchestrator: normalizeBuildOrchestrator(value) })
            }
            options={ORCHESTRATOR_OPTIONS}
            disabled={local.saving}
            aria-label="Default build orchestrator"
            class="w-64"
          />
        </SettingRow>

        <div
          data-search-match={subagentsRowMatch() ? 'true' : undefined}
          class={cn(
            'flex flex-col gap-2 border-b border-line px-4 py-3',
            searchRowClass(search.query(), subagentsRowMatch()),
          )}
        >
          <div class="flex flex-wrap items-center justify-between gap-2">
            <div>
              <div class="text-body text-fg">
                <HighlightText text="Default usable subagents" />
              </div>
              <div class="text-meta text-muted">
                {effectiveSubagentsForAgent(currentOrch(), currentSubagents()).length} active for{' '}
                {currentOrch()}
              </div>
            </div>
            <Show when={currentOrch() === 'orchestrator'}>
              <div class="flex items-center gap-1">
                <For each={BUILD_ORCHESTRATION_PRESETS}>
                  {(preset) => (
                    <Button
                      type="button"
                      size="sm"
                      variant={activePreset() === preset.id ? 'secondary' : 'ghost'}
                      aria-pressed={activePreset() === preset.id}
                      disabled={local.saving}
                      onClick={() => emitSave({ default_subagents: [...preset.subagents] })}
                    >
                      <HighlightText text={preset.label} />
                    </Button>
                  )}
                </For>
              </div>
            </Show>
          </div>

          <div class="flex flex-wrap gap-1.5">
            <For each={BUILD_SUBAGENTS}>
              {(entry) => {
                const allowedInMode = (): boolean =>
                  currentOrch() === 'orchestrator' || entry.scout;
                const active = (): boolean =>
                  allowedInMode() && currentSubagents().includes(entry.id);
                const pillMatches = (): boolean =>
                  hasQuery() &&
                  matchesSearchQuery(search.query(), entry.label, entry.capability, entry.desc);
                return (
                  <FastTip
                    label={
                      allowedInMode() ? entry.desc : `${entry.label} requires Orchestrator mode`
                    }
                    disabled={local.saving || !allowedInMode()}
                  >
                    <Button
                      type="button"
                      size="sm"
                      variant={active() ? 'secondary' : 'ghost'}
                      aria-pressed={active()}
                      aria-label={`Default subagent ${entry.label}`}
                      disabled={local.saving || !allowedInMode()}
                      onClick={() => toggleSubagent(entry.id)}
                      class={cn('rounded-pill', pillMatches() && 'ring-1 ring-accent')}
                    >
                      <AgentGlyph name={entry.id} class="size-3.5 shrink-0" />
                      <HighlightText text={entry.label} />
                      <span class="text-code opacity-75">
                        <HighlightText text={entry.capability} />
                      </span>
                      <Show when={entry.fastTier}>
                        <span class="rounded-control bg-base/70 px-1 text-code text-muted">
                          fast
                        </span>
                      </Show>
                    </Button>
                  </FastTip>
                );
              }}
            </For>
          </div>

          <Show when={warnings().length > 0}>
            <p role="alert" class="rounded-card bg-warning-bg px-3 py-1.5 text-meta text-warning">
              {warnings()[0]}
            </p>
          </Show>
        </div>

        <SettingRow
          label="Fast subagent model"
          hint="Optional model override for fast-tier scouts (explore, researcher, planner)"
        >
          <SelectField
            value={currentFastModel()}
            onChange={(value) => emitSave({ fast_subagent_model: value.trim() })}
            options={fastModelOptions()}
            disabled={local.saving}
            aria-label="Fast subagent model"
            class="w-64"
          />
        </SettingRow>

        <div
          data-search-match={perSubagentRowMatch() ? 'true' : undefined}
          class={cn(
            'flex flex-col gap-2.5 border-b border-line px-4 py-3',
            searchRowClass(search.query(), perSubagentRowMatch()),
          )}
        >
          <div class="flex flex-wrap items-center justify-between gap-2">
            <div>
              <div class="text-body text-fg">
                <HighlightText text="Per-subagent model defaults" />
              </div>
              <div class="text-meta text-muted">
                <HighlightText text="Route heavy orchestration/coding to flagship models and scouting to lighter models" />
              </div>
            </div>
            <div class="flex flex-wrap items-center gap-1">
              <For each={SUBAGENT_MODEL_TIER_PRESETS}>
                {(preset) => (
                  <FastTip label={preset.desc} disabled={local.saving}>
                    <Button
                      type="button"
                      size="sm"
                      variant="outline"
                      disabled={local.saving}
                      onClick={() => applyTierPreset(preset.id)}
                    >
                      <HighlightText text={preset.label} />
                    </Button>
                  </FastTip>
                )}
              </For>
            </div>
          </div>

          <div class="grid grid-cols-1 gap-x-6 gap-y-2 md:grid-cols-2">
            <For each={BUILD_SUBAGENTS}>
              {(entry) => {
                const currentVal = (): string => currentSubagentModels()[entry.id] ?? '';
                const options = (): readonly SelectFieldOption[] =>
                  buildSubagentModelSelectOptions({
                    entry,
                    currentValue: currentVal(),
                    fastModel: currentFastModel(),
                    providerModels: discoveredModelOptions(),
                    shortLabelFn: shortModelLabel,
                  });
                return (
                  <div class="flex items-center justify-between gap-2">
                    <span class="flex min-w-0 items-center gap-1.5 text-body text-fg">
                      <AgentGlyph name={entry.id} class="size-3.5 shrink-0" />
                      <span class="truncate text-body-strong">
                        <HighlightText text={entry.label} />
                      </span>
                      <span class="text-code text-muted">
                        <HighlightText text={entry.capability} />
                      </span>
                    </span>
                    <SelectField
                      value={currentVal()}
                      onChange={(value) => setSubagentModel(entry.id, value)}
                      options={options()}
                      disabled={local.saving}
                      aria-label={`Default model for ${entry.label}`}
                      class="h-7 w-44 shrink-0"
                    />
                  </div>
                );
              }}
            </For>
          </div>
        </div>

        <SettingRow
          label="Max wave retries"
          hint="Maximum builder retry hops when tester reports failures (default 2)"
          searchKeywords="fail fast retry"
        >
          <SelectField
            value={String(currentMaxRetries())}
            onChange={(value) => emitSave({ max_retries: Number.parseInt(value, 10) || 0 })}
            options={RETRY_OPTIONS}
            disabled={local.saving}
            aria-label="Max wave retries"
            class="w-64"
          />
        </SettingRow>
        <SettingRow
          label="Team squads and agents"
          hint="Delivery squads, teammate defaults, and skills live in one place"
          searchKeywords="team squad agents teammates skills"
        >
          <Button
            type="button"
            variant="secondary"
            size="sm"
            disabled={local.saving}
            onClick={() => {
              window.location.hash = '#/team';
            }}
          >
            <span class="i-mdi-account-group-outline size-3.5" aria-hidden="true" />
            <span>Open Team</span>
          </Button>
        </SettingRow>
      </SettingCard>
    </div>
  );
}
