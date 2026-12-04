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
  {
    id: 'visualize',
    handle: '@visualize',
    role: 'Inline visuals, diagrams & interactive MCP Apps',
    tools: 'mermaid · fabrik-widget · mcp_*',
  },
];

export function activeMentionQuery(draft: string): string | null {
  const match = /(?:^|\s)@([a-z0-9_.:/\\-]*)$/iu.exec(draft);
  if (match === null) {
    return null;
  }
  return (match[1] ?? '').toLowerCase();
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
      !raw.toLowerCase().startsWith('mcp:') &&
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

  const matchingFiles: ComposerMentionOption[] = (
    q === '' ? files : files.filter((file) => file.path.toLowerCase().includes(q))
  )
    .slice(0, 20)
    .map((file) => ({
      kind: 'file',
      file,
      handle: `@${file.path}`,
    }));

  return [...matchingAgents, ...matchingMCPs, ...matchingFiles];
}
