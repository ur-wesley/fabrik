import type {
  CanvasACPDiscovery as CanvasACPDiscoveryModel,
  CanvasProviderCapabilities as ProviderCapabilities,
} from './bindings';

export type CanvasACPProvider = 'opencode' | 'cursor' | 'antigravity' | 'claude' | 'acp';

export const CANVAS_ACP_PROVIDERS: readonly CanvasACPProvider[] = [
  'opencode',
  'cursor',
  'antigravity',
  'claude',
  'acp',
];

export function isCanvasACPProvider(value: string): value is CanvasACPProvider {
  return (
    value === 'opencode' ||
    value === 'cursor' ||
    value === 'antigravity' ||
    value === 'claude' ||
    value === 'acp'
  );
}

export function normalizeCanvasACPProvider(value: string | null | undefined): CanvasACPProvider {
  const clean = (value ?? '').trim().toLowerCase();
  return isCanvasACPProvider(clean) ? clean : 'opencode';
}

export function acpProviderLabel(value: string): string {
  switch (normalizeCanvasACPProvider(value)) {
    case 'cursor':
      return 'Cursor';
    case 'antigravity':
      return 'Antigravity';
    case 'claude':
      return 'Claude Code';
    case 'acp':
      return 'ACP (Generic)';
    default:
      return 'OpenCode';
  }
}

export function acpProviderIcon(value: string): string {
  switch (normalizeCanvasACPProvider(value)) {
    case 'cursor':
      return 'i-simple-icons-cursor';
    case 'antigravity':
      return 'i-bxl-google-antigravity';
    case 'claude':
      return 'i-simple-icons-claude';
    case 'acp':
      return 'i-mdi-lan-connect';
    default:
      return 'i-simple-icons-opencode';
  }
}

/**
 * Brand text color for a provider icon. Uses Tailwind palette utilities because
 * class-guard forbids arbitrary hex values; nearest palette steps are used for
 * brands without an exact match (Claude, Antigravity).
 */
export function acpProviderIconColor(value: string): string {
  switch (normalizeCanvasACPProvider(value)) {
    case 'claude':
      return 'text-orange-500';
    case 'antigravity':
      return 'text-blue-500';
    case 'cursor':
      return 'text-fg';
    case 'acp':
      return 'text-accent';
    default:
      return 'text-emerald-500';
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
