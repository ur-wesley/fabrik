import type {
  CanvasACPDiscovery as CanvasACPDiscoveryModel,
  CanvasProviderCapabilities as ProviderCapabilities,
} from './bindings';

/**
 * Core t3code providers in display order. Dynamic providers returned by
 * `api.canvasACPDiscovery()` are valid too, so `CanvasACPProvider` also
 * accepts any provider slug.
 */
export const KNOWN_CANVAS_ACP_PROVIDERS = [
  'opencode',
  'claude',
  'codex',
  'cursor',
  'antigravity',
  'grok',
  'acp',
  'kiro',
  'pi',
  'fx',
  'muse',
] as const;

export type KnownCanvasACPProvider = (typeof KNOWN_CANVAS_ACP_PROVIDERS)[number];

/** Known provider ids plus any dynamic provider slug returned by t3code discovery. */
export type CanvasACPProvider = KnownCanvasACPProvider | (string & {});

/** Back-compat alias: the core known providers in display order. */
export const CANVAS_ACP_PROVIDERS: readonly KnownCanvasACPProvider[] = KNOWN_CANVAS_ACP_PROVIDERS;

const PROVIDER_SLUG = /^[a-z0-9][a-z0-9._-]*$/u;

function normalizeProviderText(value: string | null | undefined): string {
  return (value ?? '').trim().toLowerCase();
}

/** `claudeAgent`, `claude-agent`, `claude_agent` and `claude-code` all map to `claude`. */
function canonicalProviderAlias(value: string): string {
  const compact = value.replace(/[-_\s]+/gu, '');
  if (compact === 'claudeagent' || compact === 'claudecode') {
    return 'claude';
  }
  return value;
}

const KNOWN_PROVIDER_SET: ReadonlySet<string> = new Set(KNOWN_CANVAS_ACP_PROVIDERS);

export function isKnownCanvasACPProvider(value: string): value is KnownCanvasACPProvider {
  if (typeof value !== 'string') {
    return false;
  }
  const canonical = canonicalProviderAlias(normalizeProviderText(value));
  return KNOWN_PROVIDER_SET.has(canonical);
}

export function isCanvasACPProvider(value: string): value is CanvasACPProvider {
  if (typeof value !== 'string') {
    return false;
  }
  return PROVIDER_SLUG.test(normalizeProviderText(value));
}

export function normalizeCanvasACPProvider(value: string | null | undefined): CanvasACPProvider {
  const clean = normalizeProviderText(value);
  if (clean === '') {
    return 'opencode';
  }
  const canonical = canonicalProviderAlias(clean);
  return PROVIDER_SLUG.test(canonical) ? canonical : 'opencode';
}

function titleCaseProviderSlug(value: string): string {
  const words = value.split(/[-_.\s]+/u).filter((part) => part !== '');
  if (words.length === 0) {
    return value;
  }
  return words.map((part) => `${part.charAt(0).toUpperCase()}${part.slice(1)}`).join(' ');
}

export function acpProviderLabel(value: string): string {
  const provider = normalizeCanvasACPProvider(value);
  switch (provider) {
    case 'opencode':
      return 'OpenCode';
    case 'claude':
      return 'Claude Code';
    case 'codex':
      return 'Codex';
    case 'cursor':
      return 'Cursor';
    case 'antigravity':
      return 'Antigravity';
    case 'grok':
      return 'Grok';
    case 'acp':
      return 'ACP (Generic)';
    case 'kiro':
      return 'Kiro';
    case 'pi':
      return 'Pi';
    case 'fx':
      return 'fx';
    case 'muse':
      return 'Muse Code';
    default:
      return titleCaseProviderSlug(provider);
  }
}

export function acpProviderIcon(value: string): string {
  switch (normalizeCanvasACPProvider(value)) {
    case 'opencode':
      return 'i-simple-icons-opencode';
    case 'claude':
      return 'i-simple-icons-claude';
    case 'codex':
      return 'i-simple-icons-openai';
    case 'cursor':
      return 'i-simple-icons-cursor';
    case 'antigravity':
      return 'i-bxl-google-antigravity';
    case 'grok':
      return 'i-mdi-robot-outline';
    case 'acp':
      return 'i-mdi-lan-connect';
    case 'kiro':
      return 'i-mdi-sparkles';
    case 'pi':
      return 'i-mdi-console';
    case 'fx':
      return 'i-mdi-flash-outline';
    case 'muse':
      return 'i-mdi-auto-fix';
    default:
      return 'i-mdi-robot-outline';
  }
}

/**
 * Brand text color for a provider icon. Uses Tailwind palette utilities because
 * class-guard forbids arbitrary hex values; nearest palette steps are used for
 * brands without an exact match (Claude, Antigravity).
 */
export function acpProviderIconColor(value: string): string {
  switch (normalizeCanvasACPProvider(value)) {
    case 'opencode':
      return 'text-emerald-500';
    case 'claude':
      return 'text-orange-500';
    case 'codex':
      return 'text-fg';
    case 'cursor':
      return 'text-fg';
    case 'antigravity':
      return 'text-blue-500';
    case 'grok':
      return 'text-fg';
    case 'acp':
      return 'text-accent';
    case 'kiro':
      return 'text-amber-500';
    case 'pi':
      return 'text-purple-500';
    case 'fx':
      return 'text-sky-500';
    case 'muse':
      return 'text-pink-500';
    default:
      return 'text-fg';
  }
}

export const CANVAS_ACP_CONFIG_CHANGED_EVENT = 'fabrik:acp-config-changed';

export function dispatchCanvasACPConfigChanged(
  discovery?: readonly CanvasACPDiscoveryModel[] | null,
): void {
  try {
    if (typeof window !== 'undefined' && typeof window.dispatchEvent === 'function') {
      window.dispatchEvent(
        new CustomEvent<readonly CanvasACPDiscoveryModel[] | null>(
          CANVAS_ACP_CONFIG_CHANGED_EVENT,
          {
            detail: discovery ?? null,
          },
        ),
      );
    }
  } catch {
    // No-op: event is advisory; a missing window must not break saves.
  }
}

export type IdleCompactionMode = 'off' | 'on_return' | 'before_cache_expires';

export type ProviderIdleCompactionOverride = '' | 'default' | IdleCompactionMode;

export type ThinkingLevel =
  | 'auto'
  | 'off'
  | 'minimal'
  | 'low'
  | 'medium'
  | 'high'
  | 'xhigh'
  | 'max';

export const ACP_THINKING_OPTIONS: readonly {
  readonly value: ThinkingLevel;
  readonly label: string;
}[] = [
  { value: 'auto', label: 'Auto (Default)' },
  { value: 'off', label: 'Off' },
  { value: 'minimal', label: 'Minimal' },
  { value: 'low', label: 'Low' },
  { value: 'medium', label: 'Medium' },
  { value: 'high', label: 'High' },
  { value: 'xhigh', label: 'Extra High' },
  { value: 'max', label: 'Max' },
] as const;

export type CanvasChatAgentId =
  | 'general'
  | 'canvas'
  | 'discuss'
  | 'architect'
  | 'dispatch'
  | 'build';

export interface CanvasChatAgentOption {
  readonly id: CanvasChatAgentId;
  readonly label: string;
  readonly desc: string;
  readonly scope: string;
  readonly tone: 'accent' | 'purple' | 'success' | 'neutral';
}

export const CANVAS_CHAT_AGENTS: readonly CanvasChatAgentOption[] = [
  {
    id: 'general',
    label: 'Chat',
    desc: 'Ask, plan or implement within your access settings',
    scope: 'general',
    tone: 'neutral',
  },
  {
    id: 'discuss',
    label: 'Discuss',
    desc: 'Idea ping-pong, trade-offs & clarifying questions (read-only on code)',
    scope: 'ping-pong',
    tone: 'purple',
  },
  {
    id: 'architect',
    label: 'Plan',
    desc: 'Grounded codebase plan & tasks (read-only on code)',
    scope: 'blueprint',
    tone: 'accent',
  },
  {
    id: 'build',
    label: 'Build',
    desc: 'Direct inline implementation, tests & edits per Access Mode',
    scope: 'inline exec',
    tone: 'success',
  },
] as const;

const LEGACY_CHAT_AGENT_IDS: ReadonlySet<string> = new Set([
  'canvas',
  'dispatch',
  'agent',
  'plan',
  'queue',
  'explore',
  'reviewer',
  'researcher',
]);

export const CANVAS_CHAT_AGENT_ICONS: Readonly<Record<string, string>> = {
  general: 'i-mdi-chat-outline',
  discuss: 'i-mdi-chat-processing-outline',
  architect: 'i-mdi-file-document-edit-outline',
  build: 'i-mdi-hammer-wrench',
};

export function canvasChatAgentIcon(id: string): string {
  return CANVAS_CHAT_AGENT_ICONS[id] ?? 'i-mdi-chat-processing-outline';
}

export function isCanvasChatAgentId(value: string): value is CanvasChatAgentId {
  if (CANVAS_CHAT_AGENTS.some((entry) => entry.id === value)) {
    return true;
  }
  return LEGACY_CHAT_AGENT_IDS.has(value);
}

export function normalizeCanvasChatAgent(value: string | null | undefined): CanvasChatAgentId {
  const clean = (value ?? '').trim().toLowerCase();
  if (clean === 'discuss' || clean === 'architect' || clean === 'build') {
    return clean;
  }
  if (clean === 'dispatch' || clean === 'queue') {
    return 'build';
  }
  if (clean === 'canvas' || clean === 'explore' || clean === 'reviewer' || clean === 'researcher') {
    return 'discuss';
  }
  if (clean === 'plan') {
    return 'architect';
  }
  return 'general';
}

export type CanvasAccessMode = 'full' | 'auto' | 'ask' | 'read-only';

export interface CanvasAccessModeOption {
  readonly id: CanvasAccessMode;
  readonly label: string;
  readonly desc: string;
  readonly icon: string;
  readonly tone: 'success' | 'accent' | 'warning' | 'neutral';
}

export const CANVAS_ACCESS_MODES: readonly CanvasAccessModeOption[] = [
  {
    id: 'read-only',
    label: 'Read-only',
    desc: 'Agents can read the repo; edits and commands are blocked.',
    icon: 'i-mdi-lock-outline',
    tone: 'neutral',
  },
  {
    id: 'ask',
    label: 'Ask',
    desc: 'Agents ask before editing files or running commands.',
    icon: 'i-mdi-pencil-outline',
    tone: 'warning',
  },
  {
    id: 'auto',
    label: 'Auto',
    desc: 'Supported providers approve routine actions; others still ask.',
    icon: 'i-mdi-shield-check-outline',
    tone: 'accent',
  },
  {
    id: 'full',
    label: 'Full access',
    desc: 'Agents edit files and run commands without asking.',
    icon: 'i-mdi-shield-off-outline',
    tone: 'success',
  },
] as const;

export function isCanvasAccessMode(value: string): value is CanvasAccessMode {
  return value === 'full' || value === 'auto' || value === 'ask' || value === 'read-only';
}

export function normalizeCanvasAccessMode(value: string | null | undefined): CanvasAccessMode {
  const clean = (value ?? '').trim().toLowerCase();
  if (clean === 'readonly') {
    return 'read-only';
  }
  if (isCanvasAccessMode(clean)) {
    return clean;
  }
  return 'full';
}

/**
 * Capability-driven Ask support: when provider discovery info is present, Ask
 * mode needs `interactive_ask`. A missing capabilities object means an older
 * backend â€” preserve the legacy behavior and allow Ask.
 */
export function providerAskSupported(
  capabilities: ProviderCapabilities | null | undefined,
): boolean {
  if (capabilities === null || capabilities === undefined) {
    return true;
  }
  return capabilities.interactive_ask;
}

/** Ask support for one discovery card (back-compat: missing capabilities allow Ask). */
export function discoveryAskSupported(
  discovery: CanvasACPDiscoveryModel | null | undefined,
): boolean {
  if (discovery === null || discovery === undefined) {
    return true;
  }
  const caps = (discovery as { capabilities?: ProviderCapabilities | null }).capabilities;
  return providerAskSupported(caps ?? undefined);
}
