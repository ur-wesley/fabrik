import { createSignal, onCleanup, onMount } from 'solid-js';
import { z } from 'zod';
import { STORAGE_BUILD_ORCHESTRATION_PREFS_KEY } from '../core/constants';
import { readString } from '../core/storage';
import { CANVAS_ACP_CONFIG_CHANGED_EVENT } from '../types/canvas';
import { api } from './api';
import {
  BUILD_ORCHESTRATORS,
  BUILD_ORCHESTRATION_PRESETS,
  BUILD_SUBAGENTS,
  DEFAULT_BUILD_ORCHESTRATION,
  SUBAGENT_MODEL_FAST,
  SUBAGENT_MODEL_INHERIT,
  type BuildOrchestrationPresetId,
  type BuildOrchestratorId,
  type BuildOrchestratorOption,
  type BuildSubagentId,
  type BuildSubagentOption,
  type StoredBuildOrchestration,
  type SubagentModelMap,
  type SubagentModelTierPresetId,
} from './build-orchestration-catalog';
import {
  loadZodPersistedOrLegacy,
  saveZodPersisted,
  type PersistenceConfig,
} from './decision-machine';

export * from './build-orchestration-catalog';

const VALID_SUBAGENT_SET = new Set<string>(BUILD_SUBAGENTS.map((s) => s.id));
const SCOUT_SUBAGENT_SET = new Set<string>(BUILD_SUBAGENTS.filter((s) => s.scout).map((s) => s.id));

export function isBuildOrchestratorId(value: string): value is BuildOrchestratorId {
  return value === 'orchestrator' || value === 'queue-build' || value === 'build';
}

export function normalizeBuildOrchestrator(
  value: string | null | undefined,
  fallback: BuildOrchestratorId = DEFAULT_BUILD_ORCHESTRATION.agent,
): BuildOrchestratorId {
  const clean = (value ?? '').trim().toLowerCase();
  return isBuildOrchestratorId(clean) ? clean : fallback;
}

export function isBuildSubagentId(value: string): value is BuildSubagentId {
  return VALID_SUBAGENT_SET.has(value);
}

export function normalizeBuildSubagents(
  list: readonly string[] | null | undefined,
  fallback: readonly BuildSubagentId[] = DEFAULT_BUILD_ORCHESTRATION.allowedSubagents,
): readonly BuildSubagentId[] {
  if (list === null || list === undefined) {
    return [...fallback];
  }
  const seen = new Set<BuildSubagentId>();
  const out: BuildSubagentId[] = [];
  for (const raw of list) {
    const clean = raw.trim().toLowerCase();
    if (isBuildSubagentId(clean) && !seen.has(clean)) {
      seen.add(clean);
      out.push(clean);
    }
  }
  return out;
}

export function normalizeSubagentModels(
  raw: Readonly<Record<string, string | null | undefined>> | null | undefined,
): SubagentModelMap {
  if (raw === null || raw === undefined) {
    return {};
  }
  const out: Partial<Record<BuildSubagentId, string>> = {};
  for (const [k, v] of Object.entries(raw)) {
    const key = k.trim().toLowerCase();
    if (!isBuildSubagentId(key) || typeof v !== 'string') {
      continue;
    }
    const val = v.trim();
    if (val === '') {
      continue;
    }
    const lower = val.toLowerCase();
    if (lower === SUBAGENT_MODEL_FAST) {
      out[key] = SUBAGENT_MODEL_FAST;
    } else if (lower === SUBAGENT_MODEL_INHERIT) {
      out[key] = SUBAGENT_MODEL_INHERIT;
    } else {
      out[key] = val;
    }
  }
  return out;
}

export function applySubagentModelTierPreset(
  preset: SubagentModelTierPresetId,
  fastModelConfigured = false,
): SubagentModelMap {
  if (preset === 'inherit') {
    if (!fastModelConfigured) {
      return {};
    }
    const uniform: Partial<Record<BuildSubagentId, string>> = {};
    for (const entry of BUILD_SUBAGENTS) {
      if (entry.fastTier) {
        uniform[entry.id] = SUBAGENT_MODEL_INHERIT;
      }
    }
    return uniform;
  }
  if (preset === 'scouts-fast') {
    return {
      explore: SUBAGENT_MODEL_FAST,
      researcher: SUBAGENT_MODEL_FAST,
      planner: SUBAGENT_MODEL_FAST,
      briefer: SUBAGENT_MODEL_FAST,
    };
  }
  return {
    explore: SUBAGENT_MODEL_FAST,
    researcher: SUBAGENT_MODEL_FAST,
    planner: SUBAGENT_MODEL_FAST,
    briefer: SUBAGENT_MODEL_FAST,
    tester: SUBAGENT_MODEL_FAST,
  };
}

export function countSubagentModelOverrides(
  subagentModels: SubagentModelMap,
  allowedSubagents?: readonly BuildSubagentId[],
): number {
  const allowedSet = allowedSubagents ? new Set<string>(allowedSubagents) : null;
  let count = 0;
  for (const [k, v] of Object.entries(subagentModels)) {
    if ((allowedSet === null || allowedSet.has(k)) && typeof v === 'string' && v.trim() !== '') {
      count += 1;
    }
  }
  return count;
}

export function subagentModelSummaryLabel(
  entry: BuildSubagentOption,
  override: string | undefined,
  fastModel: string,
): string {
  const ov = (override ?? '').trim();
  if (ov === SUBAGENT_MODEL_INHERIT) {
    return 'inherit';
  }
  if (ov === SUBAGENT_MODEL_FAST) {
    return fastModel !== '' ? `fast (${fastModel})` : 'fast';
  }
  if (ov !== '') {
    return ov;
  }
  if (entry.fastTier && fastModel !== '') {
    return `fast (${fastModel})`;
  }
  return 'inherit';
}

export interface SubagentModelSelectOption {
  readonly value: string;
  readonly label: string;
}

export interface BuildSubagentModelSelectOptionsInput {
  readonly entry: BuildSubagentOption;
  readonly currentValue: string;
  readonly fastModel: string;
  readonly providerModels: readonly SubagentModelSelectOption[];
  readonly shortLabelFn: (model: string) => string;
}

export function buildSubagentModelSelectOptions(
  input: BuildSubagentModelSelectOptionsInput,
): readonly SubagentModelSelectOption[] {
  const cleanFast = input.fastModel.trim();
  const defaultLabel =
    input.entry.fastTier && cleanFast !== ''
      ? `Default (${input.shortLabelFn(cleanFast)})`
      : 'Default (inherit)';
  const fastLabel = cleanFast !== '' ? `Fast tier (${input.shortLabelFn(cleanFast)})` : 'Fast tier';
  const opts: SubagentModelSelectOption[] = [
    { value: '', label: defaultLabel },
    { value: SUBAGENT_MODEL_FAST, label: fastLabel },
    { value: SUBAGENT_MODEL_INHERIT, label: 'Inherit job model' },
  ];
  const seen = new Set<string>(['', SUBAGENT_MODEL_FAST, SUBAGENT_MODEL_INHERIT]);
  for (const m of input.providerModels) {
    if (m.value !== '' && !seen.has(m.value)) {
      seen.add(m.value);
      opts.push({ value: m.value, label: m.label || m.value });
    }
  }
  const cur = input.currentValue.trim();
  if (cur !== '' && !seen.has(cur)) {
    opts.push({ value: cur, label: cur });
  }
  return opts;
}

export function effectiveSubagentsForAgent(
  agent: BuildOrchestratorId,
  subagents: readonly BuildSubagentId[],
): readonly BuildSubagentId[] {
  if (agent === 'orchestrator') {
    return subagents;
  }
  return subagents.filter((id) => SCOUT_SUBAGENT_SET.has(id));
}

export function matchOrchestrationPreset(
  subagents: readonly BuildSubagentId[],
): BuildOrchestrationPresetId | null {
  const active = new Set(subagents);
  for (const preset of BUILD_ORCHESTRATION_PRESETS) {
    if (preset.subagents.length === active.size && preset.subagents.every((id) => active.has(id))) {
      return preset.id;
    }
  }
  return null;
}

export function orchestrationWarnings(
  agent: BuildOrchestratorId,
  subagents: readonly BuildSubagentId[],
): readonly string[] {
  if (agent === 'orchestrator' && !subagents.includes('builder')) {
    return [
      'Orchestrator never edits files directly — enable Builder unless this job is read-only or planning-only.',
    ];
  }
  return [];
}

export function orchestratorOptionOf(agent: string | null | undefined): BuildOrchestratorOption {
  const norm = normalizeBuildOrchestrator(agent);
  for (const entry of BUILD_ORCHESTRATORS) {
    if (entry.id === norm) {
      return entry;
    }
  }
  return {
    id: 'orchestrator',
    label: 'Orchestrator',
    shortLabel: 'Orchestrator',
    scope: 'multi-agent',
    desc: 'Triages scope, fans out read-only scouts, runs single-writer builder + independent tester + conditional review',
    icon: 'i-mdi-transit-connection-variant',
    tone: 'accent',
    supportsSubagents: 'all',
  };
}

export function shortOrchestratorLabel(agent: string | null | undefined): string {
  return orchestratorOptionOf(agent).shortLabel;
}

const UnknownRecordSchema = z.record(z.string(), z.unknown());

const OrchestrationSchema = z.object({
  agent: z.string(),
  allowedSubagents: z.array(z.string()),
  subagentModels: z.record(z.string(), z.string()).optional(),
});

const ORCHESTRATION_PERSIST_CONFIG: PersistenceConfig<
  'ready',
  {
    readonly agent: string;
    readonly allowedSubagents: readonly string[];
    readonly subagentModels?: Readonly<Record<string, string>>;
  }
> = {
  storageKey: STORAGE_BUILD_ORCHESTRATION_PREFS_KEY,
  version: 2,
  statusSchema: z.literal('ready'),
  contextSchema: OrchestrationSchema,
};

function hasStoredBuildOrchestration(): boolean {
  return readString(STORAGE_BUILD_ORCHESTRATION_PREFS_KEY, null) !== null;
}

export function readPreferredBuildOrchestration(
  fallback: StoredBuildOrchestration = DEFAULT_BUILD_ORCHESTRATION,
): StoredBuildOrchestration {
  const loaded = loadZodPersistedOrLegacy({
    config: ORCHESTRATION_PERSIST_CONFIG,
    fallback: () => fallback,
    parseLegacy: (raw) => {
      const parsed = UnknownRecordSchema.safeParse(raw);
      if (!parsed.success) {
        return null;
      }
      const rec = parsed.data;
      const agent = typeof rec['agent'] === 'string' ? rec['agent'] : fallback.agent;
      const subs = Array.isArray(rec['allowedSubagents'])
        ? rec['allowedSubagents'].filter((s): s is string => typeof s === 'string')
        : [...fallback.allowedSubagents];
      const rawModels = UnknownRecordSchema.safeParse(rec['subagentModels']);
      const subagentModels: Record<string, string> = {};
      if (rawModels.success) {
        for (const [k, v] of Object.entries(rawModels.data)) {
          if (typeof v === 'string') {
            subagentModels[k] = v;
          }
        }
      }
      return { agent, allowedSubagents: subs, subagentModels };
    },
  });
  return {
    agent: normalizeBuildOrchestrator(loaded.agent, fallback.agent),
    allowedSubagents: normalizeBuildSubagents(loaded.allowedSubagents, fallback.allowedSubagents),
    subagentModels: normalizeSubagentModels(loaded.subagentModels),
  };
}

export function writePreferredBuildOrchestration(
  agent: string,
  allowedSubagents: readonly string[],
  subagentModels: Readonly<Record<string, string | null | undefined>> = {},
): StoredBuildOrchestration {
  const normalized: StoredBuildOrchestration = {
    agent: normalizeBuildOrchestrator(agent),
    allowedSubagents: normalizeBuildSubagents(allowedSubagents),
    subagentModels: normalizeSubagentModels(subagentModels),
  };
  saveZodPersisted(ORCHESTRATION_PERSIST_CONFIG, normalized);
  return normalized;
}

export interface BuildOrchestrationSelection {
  readonly agent: () => BuildOrchestratorId;
  readonly allowedSubagents: () => readonly BuildSubagentId[];
  readonly subagentModels: () => SubagentModelMap;
  readonly fastSubagentModel: () => string;
  readonly setOrchestration: (
    agent: BuildOrchestratorId,
    allowedSubagents: readonly BuildSubagentId[],
    subagentModels?: SubagentModelMap,
  ) => void;
}

export function createBuildOrchestrationSelection(): BuildOrchestrationSelection {
  const initial = readPreferredBuildOrchestration();
  const [agent, setAgent] = createSignal<BuildOrchestratorId>(initial.agent);
  const [allowedSubagents, setAllowedSubagents] = createSignal<readonly BuildSubagentId[]>(
    initial.allowedSubagents,
  );
  const [subagentModels, setSubagentModels] = createSignal<SubagentModelMap>(
    initial.subagentModels,
  );
  const [fastSubagentModel, setFastSubagentModel] = createSignal<string>('');

  const hydrateFromConfig = async (forceWhenUnsetOnly: boolean): Promise<void> => {
    const res = await api.canvasGetConfig();
    if (!res.isOk()) {
      return;
    }
    const buildCfg = res.value.build;
    if (buildCfg === undefined || buildCfg === null) {
      return;
    }
    setFastSubagentModel(buildCfg.fast_subagent_model?.trim() ?? '');
    if (forceWhenUnsetOnly && hasStoredBuildOrchestration()) {
      return;
    }
    setAgent(normalizeBuildOrchestrator(buildCfg.default_orchestrator));
    setAllowedSubagents(normalizeBuildSubagents(buildCfg.default_subagents));
    setSubagentModels(normalizeSubagentModels(buildCfg.subagent_models));
  };

  onMount(() => {
    void hydrateFromConfig(true);
    const onConfigChanged = (): void => {
      void hydrateFromConfig(true);
    };
    window.addEventListener(CANVAS_ACP_CONFIG_CHANGED_EVENT, onConfigChanged);
    onCleanup(() => {
      window.removeEventListener(CANVAS_ACP_CONFIG_CHANGED_EVENT, onConfigChanged);
    });
  });

  const setOrchestration = (
    nextAgent: BuildOrchestratorId,
    nextSubagents: readonly BuildSubagentId[],
    nextSubagentModels?: SubagentModelMap,
  ): void => {
    const saved = writePreferredBuildOrchestration(
      nextAgent,
      nextSubagents,
      nextSubagentModels ?? subagentModels(),
    );
    setAgent(saved.agent);
    setAllowedSubagents(saved.allowedSubagents);
    setSubagentModels(saved.subagentModels);
  };

  return {
    agent,
    allowedSubagents,
    subagentModels,
    fastSubagentModel,
    setOrchestration,
  };
}
