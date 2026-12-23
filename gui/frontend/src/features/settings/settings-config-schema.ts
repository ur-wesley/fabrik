import {
  DEFAULT_BUILD_ORCHESTRATION,
  normalizeBuildOrchestrator,
  normalizeBuildSubagents,
} from '../../lib/build-orchestration';
import {
  acpProviderLabel,
  normalizeCanvasACPProvider,
  normalizeCanvasAccessMode,
  normalizeCanvasChatAgent,
  type CanvasACPDiscovery,
  type CanvasACPProviderConfig,
  type CanvasConfigPublic,
  type IdleCompactionMode,
} from '../../types/canvas';
import { providerConfigOf, type ProviderId } from './provider-config-helpers';

export const PROVIDERS: readonly { readonly id: ProviderId; readonly title: string }[] = [
  { id: 'opencode', title: 'OpenCode' },
  { id: 'cursor', title: 'Grok Build' },
  { id: 'antigravity', title: 'Antigravity' },
  { id: 'claude', title: 'Claude Code' },
  { id: 'acp', title: 'ACP (Generic)' },
] as const;

export function buildProviderList(
  discovery: readonly CanvasACPDiscovery[] | null,
): readonly { readonly id: ProviderId; readonly title: string }[] {
  const out: { readonly id: ProviderId; readonly title: string }[] = [...PROVIDERS];
  const seen = new Set<string>(PROVIDERS.map((p) => p.id));
  for (const item of discovery ?? []) {
    const id = normalizeCanvasACPProvider(item.provider);
    if (!seen.has(id)) {
      seen.add(id);
      out.push({ id, title: acpProviderLabel(id) });
    }
  }
  return out;
}

function defaultProviderConfig(): CanvasACPProviderConfig {
  return {
    enabled: true,
    binary_path: '',
    default_model: '',
    thinking_enabled: true,
    thinking_level: 'auto',
    title_enabled: true,
    title_model: '',
    model_access: 'all',
    disabled_models: [],
    enabled_models: [],
    extra_args: [],
    env: {},
    idle_compaction: 'default',
    auto_compact_window: 0,
  };
}

function defaultACPProviderConfig(): CanvasACPProviderConfig {
  return {
    enabled: false,
    binary_path: '',
    default_model: 'default',
    thinking_enabled: true,
    thinking_level: 'auto',
    title_enabled: true,
    title_model: '',
    model_access: 'all',
    disabled_models: [],
    enabled_models: [],
    extra_args: [],
    env: {},
    idle_compaction: 'default',
    auto_compact_window: 0,
  };
}

function normalizeIdleCompaction(value: string | undefined): IdleCompactionMode {
  const clean = (value ?? '').trim().toLowerCase();
  if (clean === 'off' || clean === 'before_cache_expires') {
    return clean;
  }
  return 'on_return';
}

export function createDefaultCanvasConfig(): CanvasConfigPublic {
  return {
    acp: {
      default_provider: 'opencode',
      default_agent: 'general',
      default_access_mode: 'full',
      timeout_seconds: 600,
      failover_chain: [],
      auto_failover: true,
      max_auto_continue: 3,
      idle_compaction: 'on_return',
      background_compaction: true,
      providers: {
        opencode: defaultProviderConfig(),
        cursor: defaultProviderConfig(),
        antigravity: defaultProviderConfig(),
        claude: defaultProviderConfig(),
        acp: defaultACPProviderConfig(),
      },
    },
    build: {
      default_orchestrator: DEFAULT_BUILD_ORCHESTRATION.agent,
      default_subagents: [...DEFAULT_BUILD_ORCHESTRATION.allowedSubagents],
      fast_subagent_model: '',
      subagent_models: {},
      subagent_pool: [],
      prefer_cross_provider: true,
      max_retries: 2,
    },
    decision: {
      default_model: 'local',
      auto_fallback_to_local: true,
      models: {},
    },
    classifier: {
      fast_path_confidence_threshold: 70,
      require_working_backwards_for_type1: true,
      graph_communities_threshold: 3,
      graph_impacted_threshold: 25,
      type1_keywords: [],
      type2_keywords: [],
      migration_path_patterns: [],
    },
    rubric: {
      default_criteria: [],
      score_scale_min: 1,
      score_scale_max: 5,
      auto_score_options_with_model: true,
    },
    compression: {
      in_enabled: false,
      in_mode: 'smart_max',
      out_enabled: false,
      out_mode: 'full',
    },
    rtk: {
      enabled: true,
      auto_rewrite_workflows: true,
      ultra_compact: false,
      binary_path: '',
    },
  };
}

export function discoveryFor(
  discovery: readonly CanvasACPDiscovery[] | null,
  provider: ProviderId,
): CanvasACPDiscovery | null {
  if (discovery === null) {
    return null;
  }
  for (const d of discovery) {
    if (d.provider === provider) {
      return d;
    }
  }
  return null;
}

export interface SaveRequestShape {
  readonly config: {
    readonly acp: {
      readonly default_provider: string;
      readonly default_agent: string;
      readonly default_access_mode: string;
      readonly timeout_seconds: number;
      readonly failover_chain: string[];
      readonly auto_failover: boolean;
      readonly max_auto_continue: number;
      readonly idle_compaction: IdleCompactionMode;
      readonly background_compaction: boolean;
      readonly providers: Record<string, CanvasACPProviderConfig>;
    };
    readonly build: {
      readonly default_orchestrator: string;
      readonly default_subagents: string[];
      readonly fast_subagent_model: string;
      readonly subagent_models: Record<string, string>;
      readonly subagent_pool: string[];
      readonly prefer_cross_provider: boolean;
      readonly max_retries: number;
    };
    readonly decision: {
      readonly default_model: string;
      readonly auto_fallback_to_local: boolean;
      readonly models: Record<
        string,
        {
          readonly enabled: boolean;
          readonly model_id: string;
          readonly endpoint: string;
          readonly api_key_env: string;
          readonly api_key: string;
          readonly noul_type1_threshold: number;
          readonly confidence_floor: number;
          readonly timeout_ms: number;
        }
      >;
    };
    readonly classifier: {
      readonly fast_path_confidence_threshold: number;
      readonly require_working_backwards_for_type1: boolean;
      readonly graph_communities_threshold: number;
      readonly graph_impacted_threshold: number;
      readonly type1_keywords: string[];
      readonly type2_keywords: string[];
      readonly migration_path_patterns: string[];
    };
    readonly rubric: {
      readonly default_criteria: { readonly name: string; readonly weight: number }[];
      readonly score_scale_min: number;
      readonly score_scale_max: number;
      readonly auto_score_options_with_model: boolean;
    };
    readonly compression: {
      readonly in_enabled: boolean;
      readonly in_mode: string;
      readonly out_enabled: boolean;
      readonly out_mode: string;
    };
    readonly rtk: {
      readonly enabled: boolean;
      readonly auto_rewrite_workflows: boolean;
      readonly ultra_compact: boolean;
      readonly binary_path: string;
    };
  };
  readonly api_key_updates: Record<string, string>;
  readonly clear_api_keys: Record<string, boolean>;
}

export function toSaveRequest(config: CanvasConfigPublic): SaveRequestShape {
  const acpProviders: Record<string, CanvasACPProviderConfig> = {};
  const providerKeys = new Set<string>(PROVIDERS.map((p) => p.id));
  for (const key of Object.keys(config.acp?.providers ?? {})) {
    providerKeys.add(key);
  }
  for (const id of providerKeys) {
    const normalized = providerConfigOf(config, id);
    const raw = config.acp?.providers?.[id];
    acpProviders[id] = raw === undefined ? normalized : { ...raw, ...normalized };
  }
  const decisionModels: SaveRequestShape['config']['decision']['models'] = {};
  const rawModels = config.decision?.models ?? {};
  for (const [key, m] of Object.entries(rawModels)) {
    if (m === undefined) {
      continue;
    }
    decisionModels[key] = {
      enabled: m.enabled ?? true,
      model_id: m.model_id ?? '',
      endpoint: m.endpoint ?? '',
      api_key_env: m.api_key_env ?? '',
      api_key: '',
      noul_type1_threshold: m.noul_type1_threshold ?? 0,
      confidence_floor: m.confidence_floor ?? 0,
      timeout_ms: m.timeout_ms ?? 0,
    };
  }
  return {
    config: {
      acp: {
        default_provider: config.acp?.default_provider ?? 'opencode',
        default_agent: normalizeCanvasChatAgent(config.acp?.default_agent),
        default_access_mode: normalizeCanvasAccessMode(config.acp?.default_access_mode),
        timeout_seconds: config.acp?.timeout_seconds ?? 600,
        failover_chain: [...(config.acp?.failover_chain ?? [])],
        auto_failover: config.acp?.auto_failover ?? true,
        max_auto_continue: config.acp?.max_auto_continue ?? 3,
        idle_compaction: normalizeIdleCompaction(config.acp?.idle_compaction),
        background_compaction: config.acp?.background_compaction ?? true,
        providers: acpProviders,
      },
      build: {
        default_orchestrator: normalizeBuildOrchestrator(config.build?.default_orchestrator),
        default_subagents: [...normalizeBuildSubagents(config.build?.default_subagents)],
        fast_subagent_model: config.build?.fast_subagent_model?.trim() ?? '',
        subagent_models: Object.fromEntries(
          Object.entries(config.build?.subagent_models ?? {}).filter(
            (pair): pair is [string, string] =>
              typeof pair[1] === 'string' && pair[1].trim() !== '',
          ),
        ),
        subagent_pool: [...(config.build?.subagent_pool ?? [])],
        prefer_cross_provider: config.build?.prefer_cross_provider ?? true,
        max_retries:
          typeof config.build?.max_retries === 'number' && Number.isFinite(config.build.max_retries)
            ? config.build.max_retries
            : 2,
      },
      decision: {
        default_model: config.decision?.default_model ?? 'local',
        auto_fallback_to_local: config.decision?.auto_fallback_to_local ?? true,
        models: decisionModels,
      },
      classifier: {
        fast_path_confidence_threshold: config.classifier?.fast_path_confidence_threshold ?? 70,
        require_working_backwards_for_type1:
          config.classifier?.require_working_backwards_for_type1 ?? true,
        graph_communities_threshold: config.classifier?.graph_communities_threshold ?? 3,
        graph_impacted_threshold: config.classifier?.graph_impacted_threshold ?? 25,
        type1_keywords: [...(config.classifier?.type1_keywords ?? [])],
        type2_keywords: [...(config.classifier?.type2_keywords ?? [])],
        migration_path_patterns: [...(config.classifier?.migration_path_patterns ?? [])],
      },
      rubric: {
        default_criteria: [...(config.rubric?.default_criteria ?? [])].map((c) => ({
          name: c.name,
          weight: c.weight,
        })),
        score_scale_min: config.rubric?.score_scale_min ?? 1,
        score_scale_max: config.rubric?.score_scale_max ?? 5,
        auto_score_options_with_model: config.rubric?.auto_score_options_with_model ?? true,
      },
      compression: {
        in_enabled: config.compression?.in_enabled ?? false,
        in_mode: config.compression?.in_mode ?? 'smart_max',
        out_enabled: config.compression?.out_enabled ?? false,
        out_mode: config.compression?.out_mode ?? 'full',
      },
      rtk: {
        enabled: config.rtk?.enabled ?? true,
        auto_rewrite_workflows: config.rtk?.auto_rewrite_workflows ?? true,
        ultra_compact: config.rtk?.ultra_compact ?? false,
        binary_path: config.rtk?.binary_path ?? '',
      },
    },
    api_key_updates: {},
    clear_api_keys: {},
  };
}
