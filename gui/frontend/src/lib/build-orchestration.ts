import { createSignal, onCleanup, onMount } from 'solid-js';
import { STORAGE_BUILD_ORCHESTRATION_PREFS_KEY } from '../core/constants';
import { readString, writeString } from '../core/storage';
import { CANVAS_ACP_CONFIG_CHANGED_EVENT, acpProviderLabel } from '../types/canvas';
import { api } from './api';
import type { CanvasConfigPublic } from '../types/canvas';
import { queryClient } from './query-client';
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

/** ACP provider prefixes a `provider:model` subagent spec may start with. */
const ACP_MODEL_PROVIDER_PREFIXES: readonly string[] = [
  'opencode',
  'cursor',
  'antigravity',
  'claude',
  'acp',
];

export interface ParsedSubagentModelSpec {
  readonly provider: string;
  readonly model: string;
}

/**
 * Splits a `provider:model` subagent spec. Only known ACP provider prefixes count as a
 * provider; everything else (including bare `provider/model` ids) is treated as a model id.
 */
export function parseSubagentModelSpec(value: string): ParsedSubagentModelSpec {
  const clean = value.trim();
  const colon = clean.indexOf(':');
  if (colon > 0) {
    const prefix = clean.slice(0, colon).trim().toLowerCase();
    if (ACP_MODEL_PROVIDER_PREFIXES.includes(prefix)) {
      return { provider: prefix, model: clean.slice(colon + 1) };
    }
  }
  return { provider: '', model: clean };
}

/** Joins a provider and model into the persisted `provider:model` form. */
export function formatQualifiedSubagentModel(provider: string, model: string): string {
  const cleanProvider = provider.trim().toLowerCase();
  const cleanModel = model.trim();
  if (cleanProvider === '') {
    return cleanModel;
  }
  return `${cleanProvider}:${cleanModel}`;
}

/** Human label for a stored subagent model spec: `OpenCode · deepseek-v4.1-flash`. */
export function formatSubagentModelLabel(value: string): string {
  const spec = parseSubagentModelSpec(value);
  if (spec.provider === '') {
    return spec.model;
  }
  return `${acpProviderLabel(spec.provider)} · ${spec.model}`;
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
      const spec = parseSubagentModelSpec(val);
      // Known provider prefixes are case-insensitive; the model id keeps its casing.
      out[key] =
        spec.provider !== '' && spec.model !== ''
          ? formatQualifiedSubagentModel(spec.provider, spec.model)
          : val;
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
    return fastModel !== '' ? `fast (${formatSubagentModelLabel(fastModel)})` : 'fast';
  }
  if (ov !== '') {
    return formatSubagentModelLabel(ov);
  }
  if (entry.fastTier && fastModel !== '') {
    return `fast (${formatSubagentModelLabel(fastModel)})`;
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
      opts.push({ value: m.value, label: m.label || formatSubagentModelLabel(m.value) });
    }
  }
  const cur = input.currentValue.trim();
  if (cur !== '' && !seen.has(cur)) {
    opts.push({ value: cur, label: formatSubagentModelLabel(cur) });
  }
  return opts;
}

export interface QualifiedProviderSource {
  readonly value: string;
  readonly label: string;
}

/**
 * Flattens every enabled provider's models into `provider:model` options so a subagent can
 * route to a model from another provider than the job's default. Labels read `Provider · Model`.
 */
export function qualifiedProviderModelOptions(
  providers: readonly QualifiedProviderSource[],
  modelsForProvider: (provider: string) => readonly SubagentModelSelectOption[],
): readonly SubagentModelSelectOption[] {
  const out: SubagentModelSelectOption[] = [];
  const seen = new Set<string>();
  for (const entry of providers) {
    const provider = entry.value.trim();
    if (provider === '') {
      continue;
    }
    const providerLabel = entry.label.trim() || acpProviderLabel(provider);
    for (const model of modelsForProvider(provider)) {
      const modelId = model.value.trim();
      if (modelId === '') {
        continue;
      }
      const value = formatQualifiedSubagentModel(provider, modelId);
      if (seen.has(value)) {
        continue;
      }
      seen.add(value);
      out.push({ value, label: `${providerLabel} · ${model.label || modelId}` });
    }
  }
  return out;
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

/** Envelope shared with `saveZodPersisted`: `{version, status, context, savedAt}`. */
const ORCHESTRATION_PERSIST_VERSION = 2;
const ORCHESTRATION_PERSIST_KEY = STORAGE_BUILD_ORCHESTRATION_PREFS_KEY;
const CONFIG_QUERY_KEY = ['canvas', 'config'] as const;
const CONFIG_STALE_MS = 30_000;

interface PersistedOrchestration {
  readonly agent: string;
  readonly allowedSubagents: readonly string[];
  readonly subagentModels?: Readonly<Record<string, string | undefined>>;
}

function isRecord(value: unknown): value is Readonly<Record<string, unknown>> {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}

function asStringRecord(raw: unknown): Readonly<Record<string, string>> | null {
  if (!isRecord(raw)) return null;
  const out: Record<string, string> = {};
  for (const [key, value] of Object.entries(raw)) {
    if (typeof value !== 'string') return null;
    out[key] = value;
  }
  return out;
}

/** Plain-JS mirror of the former Zod schemas, dropping unknown keys like `z.object`. */
function parseOrchestrationContext(
  raw: Readonly<Record<string, unknown>>,
): PersistedOrchestration | null {
  const agent = raw['agent'];
  const rawSubs = raw['allowedSubagents'];
  if (typeof agent !== 'string' || !Array.isArray(rawSubs)) return null;
  const allowedSubagents: string[] = [];
  for (const entry of rawSubs) {
    if (typeof entry !== 'string') return null;
    allowedSubagents.push(entry);
  }
  const rawModels = raw['subagentModels'];
  if (rawModels === undefined) return { agent, allowedSubagents };
  const subagentModels = asStringRecord(rawModels);
  return subagentModels === null ? null : { agent, allowedSubagents, subagentModels };
}

function parseLegacyOrchestration(
  raw: unknown,
  fallback: StoredBuildOrchestration,
): PersistedOrchestration {
  if (!isRecord(raw)) return fallback;
  const agent = typeof raw['agent'] === 'string' ? raw['agent'] : fallback.agent;
  const subs = Array.isArray(raw['allowedSubagents'])
    ? raw['allowedSubagents'].filter((s): s is string => typeof s === 'string')
    : [...fallback.allowedSubagents];
  const models = asStringRecord(raw['subagentModels']);
  return { agent, allowedSubagents: subs, subagentModels: models ?? {} };
}

/**
 * Reads the persisted envelope in plain JS: same storage key, envelope shape and legacy
 * fallback as `loadZodPersistedOrLegacy`, without building Zod schemas on hot mount.
 */
function readStoredOrchestration(fallback: StoredBuildOrchestration): PersistedOrchestration {
  const raw = readString(ORCHESTRATION_PERSIST_KEY, null);
  if (raw === null || raw.trim() === '') return fallback;
  let parsed: unknown;
  try {
    parsed = JSON.parse(raw);
  } catch {
    return fallback;
  }
  if (!isRecord(parsed) || !('version' in parsed && 'context' in parsed)) {
    return parseLegacyOrchestration(parsed, fallback);
  }
  const version = parsed['version'];
  const savedAt = parsed['savedAt'];
  const context = parsed['context'];
  // No migration path is registered for v1, which matches the Zod loader's corrupt outcome.
  if (version !== ORCHESTRATION_PERSIST_VERSION || parsed['status'] !== 'ready') return fallback;
  if (typeof savedAt !== 'number' || !Number.isFinite(savedAt)) return fallback;
  return isRecord(context) ? (parseOrchestrationContext(context) ?? fallback) : fallback;
}

function writeStoredOrchestration(context: PersistedOrchestration): void {
  const savedAt = Date.now();
  const envelope = { version: ORCHESTRATION_PERSIST_VERSION, status: 'ready', context, savedAt };
  writeString(ORCHESTRATION_PERSIST_KEY, JSON.stringify(envelope));
}

export function readPreferredBuildOrchestration(
  fallback: StoredBuildOrchestration = DEFAULT_BUILD_ORCHESTRATION,
): StoredBuildOrchestration {
  const loaded = readStoredOrchestration(fallback);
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
  writeStoredOrchestration(normalized);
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

async function fetchCanvasConfig(): Promise<CanvasConfigPublic | null> {
  const config = await queryClient
    .fetchQuery({
      queryKey: CONFIG_QUERY_KEY,
      queryFn: async (): Promise<CanvasConfigPublic> => {
        const res = await api.canvasGetConfig();
        if (res.isErr()) {
          throw new Error(res.error.message);
        }
        return res.value;
      },
      staleTime: CONFIG_STALE_MS,
      retry: false,
    })
    .catch(() => null);
  return config;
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
  let configSeq = 0;
  let disposed = false;

  const hydrateFromConfig = async (forceWhenUnsetOnly: boolean): Promise<void> => {
    configSeq += 1;
    const seq = configSeq;
    const config = await fetchCanvasConfig();
    // A newer hydrate or an unmount before the config resolves must not commit.
    if (config === null || disposed || seq !== configSeq) {
      return;
    }
    const buildCfg = config.build;
    if (buildCfg === undefined || buildCfg === null) {
      return;
    }
    setFastSubagentModel(buildCfg.fast_subagent_model?.trim() ?? '');
    if (forceWhenUnsetOnly && readString(ORCHESTRATION_PERSIST_KEY, null) !== null) {
      return;
    }
    setAgent(normalizeBuildOrchestrator(buildCfg.default_orchestrator));
    setAllowedSubagents(normalizeBuildSubagents(buildCfg.default_subagents));
    setSubagentModels(normalizeSubagentModels(buildCfg.subagent_models));
  };

  onMount(() => {
    void hydrateFromConfig(true);
    const onConfigChanged = (): void => {
      void queryClient.invalidateQueries({ queryKey: CONFIG_QUERY_KEY });
      void hydrateFromConfig(true);
    };
    window.addEventListener(CANVAS_ACP_CONFIG_CHANGED_EVENT, onConfigChanged);
    onCleanup(() => {
      disposed = true;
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
