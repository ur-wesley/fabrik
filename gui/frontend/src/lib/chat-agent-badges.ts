import {
  AGENT_GLYPH_NAMES,
  agentGlyphName,
  type AgentGlyphName,
} from '../components/ui/agent-glyph';
import { CANVAS_CHAT_AGENTS } from '../types/canvas';
import { SLASH_AGENT, agentForSlashId, matchSlashCommandsInText } from './slash-commands';

export interface UsedChatAgentBadge {
  readonly id: string;
  readonly label: string;
  readonly kind: 'agent' | 'subagent';
  readonly tone: 'accent' | 'purple' | 'success' | 'neutral';
  readonly glyph: AgentGlyphName | null;
  readonly fallbackIcon: string;
  readonly via: string;
  readonly desc: string;
}

const FALLBACK_ICON = 'i-mdi-robot-outline';

const KNOWN_GLYPHS: ReadonlySet<string> = new Set<string>(AGENT_GLYPH_NAMES);

const GLYPH_TONES: Readonly<Record<AgentGlyphName, UsedChatAgentBadge['tone']>> = {
  general: 'accent',
  canvas: 'accent',
  discuss: 'purple',
  architect: 'neutral',
  dispatch: 'success',
  build: 'success',
  explore: 'accent',
  researcher: 'accent',
  planner: 'accent',
  briefer: 'neutral',
  builder: 'success',
  tester: 'success',
  reviewer: 'purple',
  'style-smells': 'purple',
  security: 'purple',
};

const CANVAS_SUBAGENT_GLYPHS: Readonly<Record<string, AgentGlyphName>> = {
  'canvas-planner': 'planner',
  'canvas-context': 'explore',
  'canvas-writer': 'canvas',
  'canvas-tasks': 'dispatch',
  'canvas-queue': 'dispatch',
  visualize: 'canvas',
};

const CANVAS_SUBAGENT_ROLES: Readonly<Record<string, string>> = {
  'canvas-planner': 'Blueprint & Task Card planner',
  'canvas-tasks': 'Fabrik issue promoter & decision bridge',
  'canvas-writer': 'Canvas graph & layout writer',
  'canvas-context': 'Project scope, file & graph scout',
  'canvas-queue': 'Execution packet & Build Queue dispatcher',
  visualize: 'Inline visuals, diagrams & interactive MCP Apps',
};

const SUBAGENT_DESCS: Readonly<Record<string, string>> = {
  explore: 'Project explorer & file scout',
  researcher: 'Research & docs synthesis',
  planner: 'Plan & task breakdown',
  briefer: 'Brief & summary writer',
  builder: 'Build & implementation',
  tester: 'Test & verification',
  reviewer: 'Code review & feedback',
  'style-smells': 'Style & code smell check',
  security: 'Security review',
};

const MENTION_PATTERN = /(^|[\s(])@([a-z0-9-]+)(?=$|[\s,;!?):]|\.(?!\w))/giu;

function humanizeHandle(id: string): string {
  return id
    .split('-')
    .map((part) => (part === '' ? part : part.slice(0, 1).toUpperCase() + part.slice(1)))
    .join(' ');
}

function mainAgentBadge(agentId: string, via: string): UsedChatAgentBadge | null {
  const option = CANVAS_CHAT_AGENTS.find((entry) => entry.id === agentId) ?? null;
  if (option === null) {
    return null;
  }
  const glyph = agentGlyphName(option.id);
  let safeGlyph: AgentGlyphName | null = null;
  if (glyph !== null && KNOWN_GLYPHS.has(glyph)) {
    safeGlyph = glyph;
  } else if (KNOWN_GLYPHS.has(option.id)) {
    safeGlyph = option.id;
  }
  return {
    id: option.id,
    label: option.label,
    kind: 'agent',
    tone: option.tone,
    glyph: safeGlyph,
    fallbackIcon: FALLBACK_ICON,
    via,
    desc: option.desc,
  };
}

function mentionBadge(handle: string, via: string): UsedChatAgentBadge | null {
  const key = handle.toLowerCase();
  if (key === '') {
    return null;
  }
  const main = CANVAS_CHAT_AGENTS.find((entry) => entry.id === key) ?? null;
  if (main !== null) {
    return mainAgentBadge(main.id, via);
  }
  const subGlyph = CANVAS_SUBAGENT_GLYPHS[key];
  if (subGlyph !== undefined) {
    const tone = GLYPH_TONES[subGlyph];
    const role = CANVAS_SUBAGENT_ROLES[key] ?? `${humanizeHandle(key)} subagent`;
    return {
      id: key,
      label: humanizeHandle(key),
      kind: 'subagent',
      tone,
      glyph: subGlyph,
      fallbackIcon: FALLBACK_ICON,
      via,
      desc: role,
    };
  }
  const glyph = agentGlyphName(key);
  if (glyph !== null && KNOWN_GLYPHS.has(glyph)) {
    const mainForGlyph = CANVAS_CHAT_AGENTS.find((entry) => entry.id === glyph) ?? null;
    if (mainForGlyph !== null && (key === glyph || key === `canvas-${glyph}`)) {
      return {
        id: key,
        label: humanizeHandle(key),
        kind: 'agent',
        tone: mainForGlyph.tone,
        glyph,
        fallbackIcon: FALLBACK_ICON,
        via,
        desc: mainForGlyph.desc,
      };
    }
    const desc = SUBAGENT_DESCS[key] ?? `${humanizeHandle(key)} subagent`;
    return {
      id: key,
      label: humanizeHandle(key),
      kind: 'subagent',
      tone: GLYPH_TONES[glyph],
      glyph,
      fallbackIcon: FALLBACK_ICON,
      via,
      desc,
    };
  }
  return null;
}

function eventBadge(handle: string): UsedChatAgentBadge | null {
  const key = handle.trim().replace(/^@/u, '').toLowerCase();
  if (key === '') {
    return null;
  }
  const main = mainAgentBadge(key, 'event');
  if (main !== null) {
    return main;
  }
  const viaMention = mentionBadge(key, 'event');
  if (viaMention !== null) {
    return viaMention;
  }
  const slashAgent = Object.prototype.hasOwnProperty.call(SLASH_AGENT, key)
    ? (SLASH_AGENT[key] ?? null)
    : null;
  const resolved = slashAgent ?? agentForSlashId(key);
  if (resolved !== null) {
    return mainAgentBadge(resolved, 'event');
  }
  return null;
}

/**
 * Badges for agents used in a chat message: recognized `/commands` first,
 * then `@mentions`, then the optional `eventAgent`. Deduplicated by
 * lowercase id, preserving first-seen order.
 */
export function extractUsedAgentsFromMessage(
  text: string,
  eventAgent?: string,
): readonly UsedChatAgentBadge[] {
  const out: UsedChatAgentBadge[] = [];
  const seen = new Set<string>();
  const slashAgentIds = new Set<string>();

  const source = text ?? '';
  const slashMatches = matchSlashCommandsInText(source);
  for (const match of slashMatches) {
    const viaSlash = Object.prototype.hasOwnProperty.call(SLASH_AGENT, match.id)
      ? (SLASH_AGENT[match.id] ?? null)
      : null;
    const agentId = agentForSlashId(match.id);
    if (agentId === null || viaSlash === null || viaSlash !== agentId) {
      continue;
    }
    slashAgentIds.add(agentId.toLowerCase());
    if (seen.has(agentId.toLowerCase())) {
      continue;
    }
    const badge = mainAgentBadge(agentId, `/${match.id}`);
    if (badge === null) {
      continue;
    }
    seen.add(badge.id.toLowerCase());
    out.push(badge);
  }

  MENTION_PATTERN.lastIndex = 0;
  let m: RegExpExecArray | null;
  while ((m = MENTION_PATTERN.exec(source)) !== null) {
    const raw = m[2] ?? '';
    if (raw === '') {
      continue;
    }
    const key = raw.toLowerCase();
    if (seen.has(key)) {
      continue;
    }
    const badge = mentionBadge(key, `@${key}`);
    if (badge === null) {
      continue;
    }
    const badgeKey = badge.id.toLowerCase();
    if (seen.has(badgeKey)) {
      continue;
    }
    seen.add(badgeKey);
    out.push(badge);
  }

  const cleanEvent = (eventAgent ?? '').trim().replace(/^@/u, '').toLowerCase();
  if (cleanEvent !== '' && !seen.has(cleanEvent) && !slashAgentIds.has(cleanEvent)) {
    const badge = eventBadge(cleanEvent);
    if (badge !== null && !seen.has(badge.id.toLowerCase())) {
      seen.add(badge.id.toLowerCase());
      out.push(badge);
    }
  }

  return out;
}
