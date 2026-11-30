import type { CanvasConfigPublic } from '../../types/canvas';

export type HostedDecisionModelKey = 'jev' | 'gemini-decision-1';

export const DECISION_MODEL_OPTIONS: readonly { readonly value: string; readonly label: string }[] =
  [
    { value: 'local', label: 'local — Graph & heuristic classifier' },
    { value: 'jev', label: 'jev — Typesafe SystemOne' },
    { value: 'gemini-decision-1', label: 'gemini-decision-1 — Gemini Decision' },
  ] as const;

export const JEV_MODEL_META = {
  key: 'jev',
  title: 'Jev',
  defaultModelId: 'jev-latest',
  defaultEndpoint: 'https://api.typesafe.ai/v1/systemone',
  defaultEnv: 'TYPESAFE_API_KEY',
} as const;

export const GEMINI_MODEL_META = {
  key: 'gemini-decision-1',
  title: 'Gemini Decision',
  defaultModelId: 'gemini-decision-1',
  defaultEndpoint: 'https://generativelanguage.googleapis.com/v1beta/decisions',
  defaultEnv: 'GEMINI_API_KEY',
} as const;

export type HostedModelMeta = typeof JEV_MODEL_META | typeof GEMINI_MODEL_META;

export const HOSTED_MODELS: readonly HostedModelMeta[] = [
  JEV_MODEL_META,
  GEMINI_MODEL_META,
] as const;

export interface DecisionModelSavePatch {
  readonly default_model?: string;
  readonly auto_fallback_to_local?: boolean;
  readonly auto_score_options_with_model?: boolean;
  readonly modelUpdate?: {
    readonly key: HostedDecisionModelKey;
    readonly enabled?: boolean;
    readonly model_id?: string;
    readonly endpoint?: string;
    readonly api_key_env?: string;
    readonly noul_type1_threshold?: number;
    readonly confidence_floor?: number;
    readonly timeout_ms?: number;
  };
  readonly apiKeyUpdates?: Readonly<Record<string, string>>;
  readonly clearApiKeys?: Readonly<Record<string, boolean>>;
}

export interface DecisionModelDraft {
  readonly enabled: boolean;
  readonly model_id: string;
  readonly endpoint: string;
  readonly api_key_env: string;
  readonly api_key_set: boolean;
  readonly api_key_preview: string;
  readonly noul_type1_threshold: number;
  readonly confidence_floor: number;
  readonly timeout_ms: number;
}

export function modelDraftOf(
  config: CanvasConfigPublic,
  meta: HostedModelMeta,
): DecisionModelDraft {
  const raw = config.decision?.models?.[meta.key];
  return {
    enabled: raw?.enabled ?? true,
    model_id:
      typeof raw?.model_id === 'string' && raw.model_id !== '' ? raw.model_id : meta.defaultModelId,
    endpoint:
      typeof raw?.endpoint === 'string' && raw.endpoint !== ''
        ? raw.endpoint
        : meta.defaultEndpoint,
    api_key_env:
      typeof raw?.api_key_env === 'string' && raw.api_key_env !== ''
        ? raw.api_key_env
        : meta.defaultEnv,
    api_key_set: raw?.api_key_set ?? false,
    api_key_preview: raw?.api_key_preview ?? '',
    noul_type1_threshold:
      typeof raw?.noul_type1_threshold === 'number' && raw.noul_type1_threshold > 0
        ? raw.noul_type1_threshold
        : 0.65,
    confidence_floor:
      typeof raw?.confidence_floor === 'number' && raw.confidence_floor > 0
        ? raw.confidence_floor
        : 0.7,
    timeout_ms: typeof raw?.timeout_ms === 'number' && raw.timeout_ms > 0 ? raw.timeout_ms : 15000,
  };
}
