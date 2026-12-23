import type { CanvasProjectFile } from '../../types/canvas';

export interface AgentMentionOption {
  readonly id: string;
  readonly handle: string;
  readonly role: string;
  readonly tools: string;
}

export interface MCPServerMention {
  readonly name: string;
  readonly source: string;
  readonly transport: string;
  readonly enabled: boolean;
  readonly available?: boolean;
  readonly repoLocal?: boolean;
  readonly probeState?: string;
}

export type ComposerMentionOption =
  | {
      readonly kind: 'agent';
      readonly agent: AgentMentionOption;
    }
  | {
      readonly kind: 'mcp';
      readonly server: MCPServerMention;
      readonly handle: string;
    }
  | {
      readonly kind: 'file';
      readonly file: CanvasProjectFile;
      readonly handle: string;
    }
  | {
      readonly kind: 'hint';
      readonly hint: HintMentionOption;
      readonly handle: string;
    };

export const AGENT_MENTIONS: readonly AgentMentionOption[] = [
  {
    id: 'canvas-planner',
    handle: '@canvas-planner',
    role: 'Blueprint & Task Card planner',
    tools: 'canvas_state · canvas_patch · graph_*',
  },
  {
    id: 'canvas-tasks',
    handle: '@canvas-tasks',
    role: 'Fabrik issue promoter & decision bridge',
    tools: 'canvas_promote · canvas_decide · issue_* · mem_*',
  },
  {
    id: 'canvas-writer',
    handle: '@canvas-writer',
    role: 'Canvas graph & layout writer',
    tools: 'canvas_state · canvas_patch · canvas_think',
  },
  {
    id: 'canvas-context',
    handle: '@canvas-context',
    role: 'Project scope, file & graph scout',
    tools: 'graph_* · mem_* · canvas_autolink',
  },
  {
    id: 'canvas-queue',
    handle: '@canvas-queue',
    role: 'Execution packet & Build Queue dispatcher',
    tools: 'canvas_handoff · canvas_queue · issue_ready',
  },
];

export interface HintMentionOption {
  readonly id: string;
  readonly handle: string;
  readonly title: string;
  readonly desc: string;
  /** Extra query words that surface this hint (e.g. `ticket` for `@issue:`). */
  readonly aliases?: readonly string[];
}

/** Discoverable rich-context hints: type `@` to surface diff, issue, memory and symbol scopes. */
export const HINT_MENTIONS: readonly HintMentionOption[] = [
  {
    id: 'diff',
    handle: '@diff',
    title: 'Working diff',
    desc: 'Attach the current uncommitted diff as context',
  },
  {
    id: 'issue',
    handle: '@issue:',
    title: 'Fabrik issue',
    desc: 'Reference an issue or ticket by id, e.g. @issue:abc123',
    aliases: ['ticket', 'tickets'],
  },
  {
    id: 'memory',
    handle: '@memory:',
    title: 'Memory scope',
    desc: 'Reference an observation, e.g. @memory:o-123',
  },
  {
    id: 'symbol',
    handle: '@symbol:',
    title: 'Code symbol',
    desc: 'Reference a symbol, e.g. @symbol:ChatCenterPane',
  },
];

export function activeMentionQuery(draft: string, caretIndex?: number): string | null {
  const before =
    caretIndex !== undefined
      ? draft.slice(0, Math.max(0, Math.min(caretIndex, draft.length)))
      : draft;
  const match = /(?:^|\s)@([a-z0-9_.:/\\-]*)$/iu.exec(before);
  if (match === null) {
    return null;
  }
  return (match[1] ?? '').toLowerCase();
}

export function replaceActiveMention(
  draft: string,
  handle: string,
  caretIndex?: number,
): { readonly nextDraft: string; readonly nextCaret: number } {
  const caret =
    caretIndex !== undefined ? Math.max(0, Math.min(caretIndex, draft.length)) : draft.length;
  const before = draft.slice(0, caret);
  const after = draft.slice(caret);
  const needsSpace = after === '' || !/^\s/u.test(after);
  const match = /(?:^|\s)@([a-z0-9_.:/\\-]*)$/iu.exec(before);
  if (match === null) {
    const sep = before === '' || /\s$/u.test(before) ? '' : ' ';
    const nextDraft = needsSpace
      ? `${before}${sep}${handle} ${after}`
      : `${before}${sep}${handle}${after}`;
    const nextCaret = before.length + sep.length + handle.length + 1;
    return { nextDraft, nextCaret };
  }
  const queryLen = match[1]?.length ?? 0;
  const prefixLen = before.length - queryLen - 1;
  const prefix = before.slice(0, prefixLen);
  const nextDraft = needsSpace ? `${prefix}${handle} ${after}` : `${prefix}${handle}${after}`;
  const nextCaret = prefixLen + handle.length + 1;
  return { nextDraft, nextCaret };
}

export function extractMentionedAgents(draft: string): readonly AgentMentionOption[] {
  const lower = draft.toLowerCase();
  return AGENT_MENTIONS.filter((agent) => lower.includes(agent.handle.toLowerCase()));
}

export function extractMentionedMCPServers(draft: string): readonly string[] {
  const seen = new Set<string>();
  const out: string[] = [];
  const regex = /(?:^|\s)@mcp:([a-z0-9_.-]+)/giu;
  let match = regex.exec(draft);
  while (match !== null) {
    const name = (match[1] ?? '').trim();
    if (name !== '' && !seen.has(name.toLowerCase())) {
      seen.add(name.toLowerCase());
      out.push(name);
    }
    match = regex.exec(draft);
  }
  return out;
}

export function extractMentionedFiles(
  draft: string,
  knownPaths: ReadonlySet<string> = new Set(),
): readonly string[] {
  const agentHandles = new Set(AGENT_MENTIONS.map((agent) => agent.handle.toLowerCase()));
  const seen = new Set<string>();
  const out: string[] = [];
  const regex = /(?:^|\s)@([a-z0-9_.:/\\-]+)/giu;
  let match = regex.exec(draft);
  while (match !== null) {
    const raw = (match[1] ?? '')
      .trim()
      .replace(/\\/gu, '/')
      .replace(/[.,;:]+$/u, '');
    const handle = `@${raw.toLowerCase()}`;
    if (
      raw !== '' &&
      !/^(?:mcp|issue|ticket|symbol|memory|url|https?):/iu.test(raw) &&
      !agentHandles.has(handle) &&
      (raw.includes('/') || raw.includes('.') || knownPaths.has(raw))
    ) {
      if (!seen.has(raw)) {
        seen.add(raw);
        out.push(raw);
      }
    }
    match = regex.exec(draft);
  }
  return out;
}

export function filterMentionOptions(
  rawQuery: string,
  files: readonly CanvasProjectFile[],
  mcpServers: readonly MCPServerMention[] = [],
): readonly ComposerMentionOption[] {
  const q = rawQuery.trim().toLowerCase();
  const matchingAgents: ComposerMentionOption[] = (
    q === ''
      ? AGENT_MENTIONS
      : AGENT_MENTIONS.filter(
          (agent) =>
            agent.id.toLowerCase().includes(q) ||
            agent.handle.toLowerCase().includes(q) ||
            agent.role.toLowerCase().includes(q),
        )
  ).map((agent) => ({ kind: 'agent', agent }));

  const matchingMCPs: ComposerMentionOption[] = mcpServers
    .filter((server) => server.available !== undefined || server.enabled)
    .filter((server) => {
      if (q === '') {
        return true;
      }
      const handle = `mcp:${server.name}`.toLowerCase();
      return (
        handle.includes(q) ||
        server.name.toLowerCase().includes(q) ||
        server.source.toLowerCase().includes(q)
      );
    })
    .slice(0, 12)
    .map((server) => ({
      kind: 'mcp',
      server,
      handle: `@mcp:${server.name}`,
    }));

  const matchingHints: ComposerMentionOption[] = (
    q === ''
      ? HINT_MENTIONS
      : HINT_MENTIONS.filter((hint) => {
          // `@issue:abc` style queries match the `issue` head so the hint stays
          // visible while the user keeps typing the reference.
          const head = q.split(':')[0] ?? q;
          return (
            hint.id.toLowerCase().includes(head) ||
            hint.handle.toLowerCase().includes(head) ||
            hint.title.toLowerCase().includes(q) ||
            (hint.aliases ?? []).some(
              (alias) => alias.toLowerCase().includes(head) || head.includes(alias.toLowerCase()),
            )
          );
        })
  ).map((hint) => ({ kind: 'hint', hint, handle: hint.handle }));

  const matchingFiles: ComposerMentionOption[] = (
    q === '' ? files : files.filter((file) => file.path.toLowerCase().includes(q))
  )
    .slice(0, 20)
    .map((file) => ({
      kind: 'file',
      file,
      handle: `@${file.path}`,
    }));

  return [...matchingHints, ...matchingFiles, ...matchingAgents, ...matchingMCPs];
}
