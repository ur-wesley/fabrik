import type { CanvasChatAgentId } from '../types/canvas';

export interface SlashCommand {
  readonly id: string;
  readonly hint: string;
  readonly desc: string;
}

/** Ordered like the workflow: idea → discuss/visualize → plan → build → ship, then utilities. */
export const SLASH_COMMANDS: readonly SlashCommand[] = [
  { id: 'general', hint: '/general [question]', desc: 'General partner & auto-routing · General' },
  { id: 'idea', hint: '/idea [text]', desc: 'Capture an idea · Canvas' },
  { id: 'discuss', hint: '/discuss [topic]', desc: 'Explore trade-offs · Discuss' },
  { id: 'visualize', hint: '/visualize [what]', desc: 'Diagram the idea or plan · Canvas' },
  { id: 'plan', hint: '/plan [topic]', desc: 'Draft a buildable plan · Architect' },
  { id: 'accept', hint: '/accept', desc: 'Accept pending plan changes' },
  { id: 'build', hint: '/build [scope]', desc: 'Build the plan · Build' },
  { id: 'do', hint: '/do <edit>', desc: 'Direct edit instruction · Build' },
  { id: 'delegate', hint: '/delegate <agent> <task>', desc: 'Spawn a tracked subagent · Dispatch' },
  { id: 'worktree', hint: '/worktree [create|status|remove]', desc: 'Isolated git worktree' },
  {
    id: 'ship',
    hint: '/ship [commit|push|pr|merge]',
    desc: 'Commit, push, PR or merge · Dispatch',
  },
  { id: 'pause', hint: '/pause', desc: 'Pause the build queue' },
  { id: 'resume', hint: '/resume', desc: 'Resume the build queue' },
  { id: 'retry', hint: '/retry', desc: 'Retry the failed run' },
  { id: 'status', hint: '/status', desc: 'Build status · Dispatch' },
  { id: 'verify', hint: '/verify', desc: 'Queue a verify run · Dispatch' },
  { id: 'canvas', hint: '/canvas', desc: 'Show plan on Canvas' },
  { id: 'tracker', hint: '/tracker', desc: 'Open Tracker' },
  { id: 'skip', hint: '/skip [stage]', desc: 'Skip the current (or named) stage' },
  { id: 'mode', hint: '/mode manual|guided|autopilot', desc: 'Set this thread’s workflow mode' },
  { id: 'why', hint: '/why', desc: 'Why is the flow waiting?' },
  { id: 'flow', hint: '/flow on|off|auto', desc: 'Show or hide this thread’s build flow bar' },
  { id: 'spec', hint: '/spec [topic]', desc: 'Same as /plan' },
  { id: 'tangent', hint: '/tangent <topic>', desc: 'Spin off a Discuss tangent thread' },
  { id: 'rename', hint: '/rename <title>', desc: 'Rename this thread' },
  { id: 'copy', hint: '/copy', desc: 'Copy transcript' },
  { id: 'clear', hint: '/clear', desc: 'Clear draft' },
];

/** The primary agent each command hands the thread to. */
export const SLASH_AGENT: Readonly<Record<string, CanvasChatAgentId>> = {
  general: 'general',
  idea: 'canvas',
  discuss: 'discuss',
  visualize: 'canvas',
  plan: 'architect',
  spec: 'architect',
  accept: 'architect',
  build: 'dispatch',
  do: 'build',
  delegate: 'dispatch',
  status: 'dispatch',
  verify: 'dispatch',
  ship: 'dispatch',
};

function own<T>(map: Readonly<Record<string, T>>, key: string): T | null {
  return Object.prototype.hasOwnProperty.call(map, key) ? (map[key] ?? null) : null;
}

export function agentForSlashId(id: string): CanvasChatAgentId | null {
  return own(SLASH_AGENT, id);
}

/** Lowercase ids of every registered slash command. */
export const SLASH_COMMAND_IDS: ReadonlySet<string> = new Set(
  SLASH_COMMANDS.map((cmd) => cmd.id.toLowerCase()),
);

/** Slash command lookup by lowercase id. */
export const SLASH_COMMAND_BY_ID: ReadonlyMap<string, SlashCommand> = new Map(
  SLASH_COMMANDS.map((cmd) => [cmd.id.toLowerCase(), cmd]),
);

export interface SlashCommandMatch {
  readonly start: number;
  readonly end: number;
  readonly id: string;
}

const SLASH_IN_TEXT_PATTERN = /(^|[\s(])(\/[a-z]+)(?=$|[\s,;!?):]|\.(?!\w))/giu;
const LEADING_SLASH_PATTERN = /^(\s*)(\/[a-z]+)(?=$|\s)/iu;
const CODE_TOKEN_PATTERN = /^\/[a-z]+$/iu;

/**
 * Every recognized `/command` token inside free text.
 * Only ids in `SLASH_COMMAND_IDS` match; `start` is the index of `/`.
 */
export function matchSlashCommandsInText(text: string): readonly SlashCommandMatch[] {
  const out: SlashCommandMatch[] = [];
  SLASH_IN_TEXT_PATTERN.lastIndex = 0;
  let m: RegExpExecArray | null;
  while ((m = SLASH_IN_TEXT_PATTERN.exec(text)) !== null) {
    const prefix = m[1] ?? '';
    const token = m[2] ?? '';
    if (token === '') {
      continue;
    }
    const id = token.slice(1).toLowerCase();
    if (!SLASH_COMMAND_IDS.has(id)) {
      continue;
    }
    const start = (m.index ?? 0) + prefix.length;
    out.push({ start, end: start + token.length, id });
  }
  return out;
}

/**
 * Leading `/command` token of a composer draft, or null.
 * Only ids in `SLASH_COMMAND_IDS` match.
 */
export function matchLeadingSlashCommand(draft: string): SlashCommandMatch | null {
  const m = LEADING_SLASH_PATTERN.exec(draft);
  if (m === null) {
    return null;
  }
  const lead = m[1] ?? '';
  const token = m[2] ?? '';
  if (token === '') {
    return null;
  }
  const id = token.slice(1).toLowerCase();
  if (!SLASH_COMMAND_IDS.has(id)) {
    return null;
  }
  return { start: lead.length, end: lead.length + token.length, id };
}

/**
 * Lowercase slash id when `text` is exactly `/id` for a known command, else null.
 */
export function parseSlashCommandCodeToken(text: string): string | null {
  const trimmed = text.trim();
  if (!trimmed.startsWith('/')) {
    return null;
  }
  if (!CODE_TOKEN_PATTERN.test(trimmed)) {
    return null;
  }
  const id = trimmed.slice(1).toLowerCase();
  return SLASH_COMMAND_IDS.has(id) ? id : null;
}
