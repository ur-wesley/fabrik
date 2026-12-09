import type {
  CanvasACPDiscovery,
  CanvasACPProvider,
  CanvasACPProviderConfig,
  CanvasConfigPublic,
  ThinkingLevel,
} from '../../types/canvas';

export type ProviderId = CanvasACPProvider;

export function defaultBinaryPlaceholder(provider: ProviderId): string {
  switch (provider) {
    case 'cursor':
      return 'cursor-agent';
    case 'antigravity':
      return 'agy';
    case 'claude':
      return 'claude';
    case 'acp':
      return 'e.g. opencode, gemini, claude-code-acp';
    default:
      return 'opencode';
  }
}

const THINKING_LEVELS: readonly ThinkingLevel[] = [
  'auto',
  'off',
  'minimal',
  'low',
  'medium',
  'high',
  'xhigh',
  'max',
] as const;

function isThinkingLevel(value: string): value is ThinkingLevel {
  return (THINKING_LEVELS as readonly string[]).includes(value);
}

export function normalizeThinkingLevel(value: string | undefined): ThinkingLevel {
  if (typeof value === 'string' && isThinkingLevel(value)) {
    return value;
  }
  return 'auto';
}

export const QUOTA_GUARD_MAX_PERCENT = 50;

const QUOTA_GUARD_PRESETS: readonly number[] = [0, 5, 10, 15, 20, 25, 30, 40, 50];

/** Clamps a stored guard threshold to 0..50. Missing or non-finite values mean Off. */
export function normalizeQuotaGuardPercent(value: number | undefined): number {
  if (typeof value !== 'number' || !Number.isFinite(value)) {
    return 0;
  }
  return Math.min(QUOTA_GUARD_MAX_PERCENT, Math.max(0, Math.round(value)));
}

/**
 * Select options for the queue quota guard. A stored value outside the presets is kept
 * as its own option so the control never shows a blank value.
 */
export function quotaGuardOptions(current: number): { value: string; label: string }[] {
  const values = QUOTA_GUARD_PRESETS.includes(current)
    ? QUOTA_GUARD_PRESETS
    : [...QUOTA_GUARD_PRESETS, current].toSorted((a, b) => a - b);
  return values.map((percent) => ({
    value: String(percent),
    label: percent === 0 ? 'Off' : `${percent}%`,
  }));
}

export function emptyProviderConfig(): CanvasACPProviderConfig {
  return {
    enabled: true,
    binary_path: '',
    default_model: '',
    thinking_enabled: false,
    thinking_level: 'auto',
    title_enabled: true,
    title_model: '',
    model_access: 'all',
    disabled_models: [],
    enabled_models: [],
    extra_args: [],
    env: {},
  };
}

function normalizeEnvMap(raw: unknown): Record<string, string> {
  if (raw === null || typeof raw !== 'object') {
    return {};
  }
  const out: Record<string, string> = {};
  for (const [k, v] of Object.entries(raw)) {
    if (typeof v === 'string') {
      out[k] = v;
    }
  }
  return out;
}

export function providerConfigOf(
  config: CanvasConfigPublic | null,
  provider: ProviderId,
): CanvasACPProviderConfig {
  const raw = config?.acp?.providers?.[provider];
  const base = emptyProviderConfig();
  if (raw === null || raw === undefined) {
    return base;
  }
  return {
    enabled: raw.enabled ?? base.enabled,
    binary_path: raw.binary_path ?? '',
    default_model: raw.default_model ?? '',
    thinking_enabled: raw.thinking_enabled ?? false,
    thinking_level:
      typeof raw.thinking_level === 'string' && raw.thinking_level !== ''
        ? raw.thinking_level
        : 'auto',
    title_enabled: raw.title_enabled ?? true,
    title_model: typeof raw.title_model === 'string' ? raw.title_model : '',
    model_access: raw.model_access ?? 'all',
    disabled_models: Array.isArray(raw.disabled_models) ? [...raw.disabled_models] : [],
    enabled_models: Array.isArray(raw.enabled_models) ? [...raw.enabled_models] : [],
    extra_args: Array.isArray(raw.extra_args) ? [...raw.extra_args] : [],
    env: normalizeEnvMap(raw.env),
  };
}

export function argsToText(args: readonly string[]): string {
  return args.join(' ');
}

export function envToText(env: Readonly<Record<string, string | undefined>> | undefined): string {
  if (env === undefined) {
    return '';
  }
  const lines: string[] = [];
  for (const [k, v] of Object.entries(env)) {
    if (typeof v === 'string') {
      lines.push(`${k}=${v}`);
    }
  }
  return lines.join('\n');
}

export function providerStatusBadge(d: CanvasACPDiscovery | null): {
  readonly label: string;
  readonly variant: 'success' | 'warning' | 'neutral';
} {
  if (d === null) {
    return { label: 'Offline fallback', variant: 'neutral' };
  }
  if (!d.enabled) {
    return { label: 'Disabled', variant: 'neutral' };
  }
  if (d.fallback) {
    return { label: 'Offline fallback', variant: 'warning' };
  }
  if (d.installed) {
    const v = typeof d.version === 'string' && d.version !== '' ? d.version : null;
    return { label: v !== null ? `Installed ${v}` : 'Installed', variant: 'success' };
  }
  return { label: 'Offline fallback', variant: 'warning' };
}

export function isAuthDiscoveryError(error: string): boolean {
  return /authentication required|api key is invalid|not signed in|session expired/i.test(error);
}

export function resolveThinkingValue(thinkingEnabled: boolean, level: unknown): ThinkingLevel {
  if (!thinkingEnabled) return 'off';
  return normalizeThinkingLevel(typeof level === 'string' ? level : undefined);
}

export function resolveTitleValue(titleEnabled: boolean, titleModel: unknown): string {
  if (!titleEnabled) return 'off';
  const current = typeof titleModel === 'string' ? titleModel.trim() : '';
  return current !== '' ? current : 'auto';
}

export function resolveTitleHint(
  titleEnabled: boolean,
  titleModel: unknown,
  defaultModel: unknown,
): string {
  if (!titleEnabled) return 'Heuristic only — no LLM call.';
  const explicit = typeof titleModel === 'string' ? titleModel.trim() : '';
  if (explicit !== '') return `Uses ${explicit} · 1 call per thread.`;
  const fallback = typeof defaultModel === 'string' ? defaultModel.trim() : '';
  if (fallback !== '') return `Auto: session model, else ${fallback} · 1 call per thread.`;
  return 'Auto: current session model · 1 call per thread.';
}

export function resolveDefaultModelHint(
  availableCount: number,
  enabledCount: number,
  defaultModel: string,
  defaultEnabled: boolean,
): string | null {
  if (availableCount === 0) return null;
  if (enabledCount === 0) return 'No models enabled for this provider.';
  if (defaultModel !== '' && !defaultEnabled) return 'Default model is currently disabled.';
  return null;
}
