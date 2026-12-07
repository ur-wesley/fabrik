/**
 * Maps an ACP provider and model to the quota provider IDs whose windows govern it.
 * Mirrors cli/internal/canvasstore/quota_provider_map.go (QuotaProviderIDsFor). Keep both
 * tables in sync when a new quota probe or model prefix is added.
 */

const ACP_PROVIDER_CLAUDE = 'claude';
const ACP_PROVIDER_CURSOR = 'cursor';
const ACP_PROVIDER_ANTIGRAVITY = 'antigravity';

const MODEL_PREFIX_QUOTA_PROVIDERS: Readonly<Record<string, string>> = {
  anthropic: 'anthropic',
  openai: 'openai',
  'github-copilot': 'copilot',
  'minimax-coding-plan': 'minimax-coding-plan',
  'minimax-china-coding-plan': 'minimax-china-coding-plan',
  'minimax-cn-coding-plan': 'minimax-china-coding-plan',
  zai: 'zai',
  'zai-coding-plan': 'zai',
  zhipuai: 'zhipu',
  'zhipuai-coding-plan': 'zhipu',
  mistral: 'mistral',
  'kimi-for-coding': 'kimi-for-coding',
  synthetic: 'synthetic',
  chutes: 'chutes',
  'opencode-go': 'opencode-go',
  opencode: 'opencode-zen',
  cursor: 'cursor',
  antigravity: 'antigravity',
};

/**
 * Quota provider IDs that bill a job running on `provider` with `model`. Returns an empty
 * array when the combination is unknown (callers treat that as "no quota data").
 */
export function quotaProviderIdsFor(provider: string, model: string): string[] {
  switch (provider.trim().toLowerCase()) {
    case ACP_PROVIDER_CLAUDE:
      return ['anthropic'];
    case ACP_PROVIDER_CURSOR:
      return ['cursor'];
    case ACP_PROVIDER_ANTIGRAVITY:
      return ['antigravity'];
    default:
      break;
  }
  const trimmed = model.trim().toLowerCase();
  const slash = trimmed.indexOf('/');
  if (slash < 0) {
    return [];
  }
  const prefix = trimmed.slice(0, slash).trim();
  const id = Object.prototype.hasOwnProperty.call(MODEL_PREFIX_QUOTA_PROVIDERS, prefix)
    ? MODEL_PREFIX_QUOTA_PROVIDERS[prefix]
    : undefined;
  return id === undefined ? [] : [id];
}
