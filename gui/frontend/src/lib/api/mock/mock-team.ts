import type {
  TeamAgent,
  TeamAgentInput,
  TeamSkill,
  TeamSkillBinding,
  TeamSkillFile,
  TeamSquad,
  TeamSquadActivity,
  TeamSquadBriefPreview,
  TeamSquadMember,
} from '../../../../bindings/github.com/ur-wesley/fabrik/cli/canvasapi/models';
import type { AgentWorkload } from '../../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import { boolArg, objArg, strArg, strArrayProp, strProp } from './helpers';

export const TEAM_UPDATED_EVENT = 'fabrik-team-updated';

let agentSeq = 100;
let squadSeq = 100;
let skillSeq = 100;

function nowIso(): string {
  return new Date().toISOString();
}

function mockAgent(slug: string, name: string, provider = 'opencode'): TeamAgent {
  return {
    id: `cag-mock-${slug}`,
    slug,
    name,
    avatar: '',
    description: `${name} mock teammate`,
    instructions: `Mock instructions for ${name}.`,
    conversation_starters: [`Ask ${name} for a plan`],
    role: 'teammate',
    builtin_template: slug,
    provider,
    model: '',
    thinking_level: 'auto',
    access_mode: 'full',
    max_concurrent_runs: 1,
    archived_at: '',
    created_at: nowIso(),
    updated_at: nowIso(),
  };
}

function mockSquad(slug: string, name: string, leaderID: string): TeamSquad {
  return {
    id: `csq-mock-${slug}`,
    slug,
    name,
    description: `${name} mock squad`,
    leader_id: leaderID,
    instructions: '',
    handoff_mode: 'leader',
    archived_at: '',
    created_at: nowIso(),
    updated_at: nowIso(),
  };
}

function mockSkill(slug: string, name: string): TeamSkill {
  return {
    id: `csk-mock-${slug}`,
    slug,
    name,
    description: `${name} mock skill`,
    content: `# ${name}\n\nMock skill content.`,
    source_kind: 'manual',
    source_url: '',
    revision: '1',
    created_at: nowIso(),
    updated_at: nowIso(),
  };
}

const agents = new Map<string, TeamAgent>([
  ['lead', { ...mockAgent('lead', 'Lead'), id: 'cag-mock-lead', role: 'lead' }],
  ['builder', mockAgent('builder', 'Builder')],
  ['tester', mockAgent('tester', 'Tester')],
  ['reviewer', mockAgent('reviewer', 'Reviewer')],
]);

const squads = new Map<string, TeamSquad>([
  ['delivery-squad', mockSquad('delivery-squad', 'Delivery Squad', 'cag-mock-lead')],
]);

const skills = new Map<string, TeamSkill>([
  ['code-review', mockSkill('code-review', 'Code Review')],
  ['tdd', mockSkill('tdd', 'TDD')],
]);

const seedBindings = (): TeamSkillBinding[] => [
  { agent_id: 'cag-mock-builder', skill_id: 'csk-mock-tdd', enabled: true },
  { agent_id: 'cag-mock-reviewer', skill_id: 'csk-mock-code-review', enabled: true },
];

let bindings: TeamSkillBinding[] = seedBindings();

function agentList(includeArchived: boolean): TeamAgent[] {
  const out = [...agents.values()];
  return includeArchived ? out : out.filter((a) => (a.archived_at ?? '') === '');
}

function squadList(includeArchived: boolean): TeamSquad[] {
  const out = [...squads.values()];
  return includeArchived ? out : out.filter((s) => (s.archived_at ?? '') === '');
}

function agentInputOf(args: readonly unknown[], index: number): TeamAgentInput {
  const input = objArg(args, index);
  return {
    Slug: strProp(input, 'Slug'),
    Name: strProp(input, 'Name'),
    Avatar: strProp(input, 'Avatar'),
    Description: strProp(input, 'Description'),
    Instructions: strProp(input, 'Instructions'),
    ConversationStarters: strArrayProp(input, 'ConversationStarters'),
    Role: strProp(input, 'Role', 'teammate'),
    BuiltinTemplate: strProp(input, 'BuiltinTemplate'),
    Provider: strProp(input, 'Provider', 'opencode'),
    Model: strProp(input, 'Model'),
    ThinkingLevel: strProp(input, 'ThinkingLevel', 'auto'),
    AccessMode: strProp(input, 'AccessMode', 'full'),
    MaxConcurrentRuns: 1,
    CustomEnv: null,
    ExtraArgs: null,
    MCPOverrides: null,
    DisabledLocalSkills: null,
  };
}

function applyAgentInput(id: string, slug: string, raw: TeamAgentInput): TeamAgent {
  const prev = agents.get(slug);
  agentSeq += 1;
  const next: TeamAgent = {
    id: prev?.id ?? id,
    slug,
    name: raw.Name !== '' ? raw.Name : (prev?.name ?? slug),
    avatar: raw.Avatar,
    description: raw.Description,
    instructions: raw.Instructions,
    conversation_starters: raw.ConversationStarters ?? [],
    role: raw.Role !== '' ? raw.Role : 'teammate',
    builtin_template: raw.BuiltinTemplate,
    provider: raw.Provider !== '' ? raw.Provider : 'opencode',
    model: raw.Model,
    thinking_level: raw.ThinkingLevel !== '' ? raw.ThinkingLevel : 'auto',
    access_mode: raw.AccessMode !== '' ? raw.AccessMode : 'full',
    max_concurrent_runs: 1,
    archived_at: prev?.archived_at ?? '',
    created_at: prev?.created_at ?? nowIso(),
    updated_at: nowIso(),
  };
  agents.set(slug, next);
  return structuredClone(next);
}

export const TEAM_MOCK_HANDLERS = {
  ListAgents(args: readonly unknown[]): TeamAgent[] {
    return structuredClone(agentList(boolArg(args, 0)));
  },
  GetAgent(args: readonly unknown[]): TeamAgent {
    const key = strArg(args, 0);
    const found =
      [...agents.values()].find((a) => a.id === key || a.slug === key) ??
      mockAgent(key === '' ? 'draft' : key, key === '' ? 'Draft' : key);
    return structuredClone(found);
  },
  CreateAgent(args: readonly unknown[]): TeamAgent {
    const raw = agentInputOf(args, 0);
    const slug = raw.Slug !== '' ? raw.Slug : `agent-${agentSeq}`;
    return applyAgentInput(`cag-mock-${slug}`, slug, raw);
  },
  UpdateAgent(args: readonly unknown[]): TeamAgent {
    const id = strArg(args, 0);
    const raw = agentInputOf(args, 1);
    const prev = [...agents.values()].find((a) => a.id === id);
    const slug = (prev?.slug ?? raw.Slug !== '') ? (prev?.slug ?? raw.Slug) : id;
    return applyAgentInput(id, slug, raw);
  },
  DuplicateAgent(args: readonly unknown[]): TeamAgent {
    const id = strArg(args, 0);
    const name = strArg(args, 1);
    const slug = strArg(args, 2, `${id}-copy`);
    const src = [...agents.values()].find((a) => a.id === id);
    const raw = agentInputOf([], 0);
    return applyAgentInput(`cag-mock-${slug}`, slug, {
      ...raw,
      Slug: slug,
      Name: name !== '' ? name : (src?.name ?? slug),
      Description: src?.description ?? '',
      Instructions: src?.instructions ?? '',
      Role: src?.role ?? 'teammate',
      Provider: src?.provider ?? 'opencode',
    });
  },
  ArchiveAgent(args: readonly unknown[]): TeamAgent {
    const next = TEAM_MOCK_HANDLERS.GetAgent(args);
    next.archived_at = nowIso();
    const bySlug = agents.get(next.slug);
    if (bySlug !== undefined) {
      bySlug.archived_at = next.archived_at;
    }
    return structuredClone(next);
  },
  RestoreAgent(args: readonly unknown[]): TeamAgent {
    const next = TEAM_MOCK_HANDLERS.GetAgent(args);
    next.archived_at = '';
    const bySlug = agents.get(next.slug);
    if (bySlug !== undefined) {
      bySlug.archived_at = '';
    }
    return structuredClone(next);
  },
  ListAgentWorkloads(): AgentWorkload[] {
    return agentList(true).map((a) => ({
      agent_id: a.id,
      slug: a.slug,
      online: true,
      workload: 'idle' as string,
      active_jobs: 0,
      queued_jobs: 0,
    }));
  },
  DraftAgentWithAI(args: readonly unknown[]): TeamAgent {
    const description = strArg(args, 0, 'Draft teammate');
    const slug = `draft-${skillSeq}`;
    return {
      ...mockAgent(slug, description.slice(0, 48)),
      description,
      instructions: `Draft from request: ${description}`,
    };
  },
  ListSquads(args: readonly unknown[]): TeamSquad[] {
    return structuredClone(squadList(boolArg(args, 0)));
  },
  GetSquad(args: readonly unknown[]): TeamSquad {
    const key = strArg(args, 0);
    const found =
      [...squads.values()].find((s) => s.id === key || s.slug === key) ??
      mockSquad(key === '' ? 'squad' : key, key === '' ? 'Squad' : key, 'cag-mock-lead');
    return structuredClone(found);
  },
  CreateSquad(args: readonly unknown[]): TeamSquad {
    const input = objArg(args, 0);
    squadSeq += 1;
    const slug = strProp(input, 'Slug', `squad-${squadSeq}`);
    const next = mockSquad(slug, strProp(input, 'Name', slug), strProp(input, 'LeaderID'));
    next.description = strProp(input, 'Description');
    next.instructions = strProp(input, 'Instructions');
    next.handoff_mode = strProp(input, 'HandoffMode', 'leader');
    squads.set(slug, next);
    return structuredClone(next);
  },
  UpdateSquad(args: readonly unknown[]): TeamSquad {
    const next = TEAM_MOCK_HANDLERS.GetSquad(args);
    const input = objArg(args, 1);
    const name = strProp(input, 'Name');
    if (name !== '') {
      next.name = name;
    }
    const instructions = strProp(input, 'Instructions');
    if (instructions !== '') {
      next.instructions = instructions;
    }
    next.updated_at = nowIso();
    return structuredClone(next);
  },
  SetSquadLeader(args: readonly unknown[]): TeamSquad {
    const next = TEAM_MOCK_HANDLERS.GetSquad([strArg(args, 0)]);
    next.leader_id = strArg(args, 1, next.leader_id);
    next.updated_at = nowIso();
    return structuredClone(next);
  },
  ArchiveSquad(args: readonly unknown[]): TeamSquad {
    const next = TEAM_MOCK_HANDLERS.GetSquad(args);
    next.archived_at = nowIso();
    return structuredClone(next);
  },
  AddSquadMember(args: readonly unknown[]): TeamSquadMember {
    return {
      id: `csm-mock-${squadSeq}`,
      squad_id: strArg(args, 0),
      member_type: strArg(args, 1, 'agent'),
      member_id: strArg(args, 2),
      role: strArg(args, 3),
    };
  },
  RemoveSquadMember(_args: readonly unknown[]): void {
    return undefined;
  },
  ListSquadMembers(args: readonly unknown[]): TeamSquadMember[] {
    const squadID = strArg(args, 0);
    return [
      {
        id: 'csm-mock-leader',
        squad_id: squadID,
        member_type: 'agent',
        member_id: 'cag-mock-lead',
        role: 'lead',
      },
      {
        id: 'csm-mock-builder',
        squad_id: squadID,
        member_type: 'agent',
        member_id: 'cag-mock-builder',
        role: 'implements',
      },
    ];
  },
  PreviewSquadBriefs(args: readonly unknown[]): TeamSquadBriefPreview {
    const squad = TEAM_MOCK_HANDLERS.GetSquad(args);
    return {
      squad,
      leader_brief: `# Squad Operating Protocol (mock)\n\nLead ${squad.name}.`,
      member_briefs: [],
      owns_status: true,
      issue: { IssueID: '', RepoPath: '', Title: '', Status: '' },
    };
  },
  ListSquadActivity(_args: readonly unknown[]): TeamSquadActivity[] {
    return [];
  },
  ListSkills(): TeamSkill[] {
    return structuredClone([...skills.values()]);
  },
  GetSkill(args: readonly unknown[]): TeamSkill {
    const key = strArg(args, 0);
    const found =
      [...skills.values()].find((s) => s.id === key || s.slug === key) ??
      mockSkill(key === '' ? 'skill' : key, key === '' ? 'Skill' : key);
    return structuredClone(found);
  },
  CreateSkill(args: readonly unknown[]): TeamSkill {
    const input = objArg(args, 0);
    skillSeq += 1;
    const slug = strProp(input, 'Slug', `skill-${skillSeq}`);
    const next = mockSkill(slug, strProp(input, 'Name', slug));
    next.description = strProp(input, 'Description');
    next.content = strProp(input, 'Content', next.content);
    skills.set(slug, next);
    return structuredClone(next);
  },
  UpdateSkill(args: readonly unknown[]): TeamSkill {
    const next = TEAM_MOCK_HANDLERS.GetSkill(args);
    const input = objArg(args, 1);
    const content = strProp(input, 'Content');
    if (content !== '') {
      next.content = content;
    }
    next.updated_at = nowIso();
    return structuredClone(next);
  },
  DeleteSkill(args: readonly unknown[]): void {
    const key = strArg(args, 0);
    for (const [slug, skill] of skills) {
      if (skill.id === key || skill.slug === key) {
        skills.delete(slug);
      }
    }
  },
  ListSkillFiles(args: readonly unknown[]): TeamSkillFile[] {
    return [
      {
        id: 'csf-mock-1',
        skill_id: strArg(args, 0),
        rel_path: 'SKILL.md',
        content: '# Mock skill\n',
        sha256: 'mock',
        updated_at: nowIso(),
      },
    ];
  },
  UpsertSkillFile(args: readonly unknown[]): TeamSkillFile {
    return {
      id: 'csf-mock-1',
      skill_id: strArg(args, 0),
      rel_path: strArg(args, 1, 'SKILL.md'),
      content: strArg(args, 2),
      sha256: 'mock',
      updated_at: nowIso(),
    };
  },
  DeleteSkillFile(_args: readonly unknown[]): void {
    return undefined;
  },
  SetAgentSkillEnabled(args: readonly unknown[]): void {
    const agentID = strArg(args, 0);
    const skillID = strArg(args, 1);
    const enabled = boolArg(args, 2);
    if (agentID === '' || skillID === '') {
      return;
    }
    const existing = bindings.find((b) => b.agent_id === agentID && b.skill_id === skillID);
    if (existing !== undefined) {
      existing.enabled = enabled;
      return;
    }
    bindings.push({ agent_id: agentID, skill_id: skillID, enabled });
  },
  ListAgentSkills(args: readonly unknown[]): TeamSkillBinding[] {
    return structuredClone(bindings.filter((b) => b.agent_id === strArg(args, 0)));
  },
  ListSkillAgents(args: readonly unknown[]): TeamSkillBinding[] {
    return structuredClone(bindings.filter((b) => b.skill_id === strArg(args, 0)));
  },
  ImportLocalSkillDir(args: readonly unknown[]): TeamSkill {
    const dir = strArg(args, 0, 'mock-skill');
    const slug = dir.split('/').pop() ?? 'mock-skill';
    return TEAM_MOCK_HANDLERS.CreateSkill([{ Slug: slug, Name: slug }]);
  },
  ImportSkillURL(_args: readonly unknown[]): TeamSkill {
    return TEAM_MOCK_HANDLERS.CreateSkill([{ Slug: 'url-skill', Name: 'URL Skill' }]);
  },
  RefreshSkillFromSource(args: readonly unknown[]): TeamSkill {
    return TEAM_MOCK_HANDLERS.GetSkill(args);
  },
  ScanLocalRuntimeSkills(): string[] {
    return [];
  },
};

export function resetTeamMockForTest(): void {
  agents.clear();
  agents.set('lead', { ...mockAgent('lead', 'Lead'), id: 'cag-mock-lead', role: 'lead' });
  agents.set('builder', mockAgent('builder', 'Builder'));
  agents.set('tester', mockAgent('tester', 'Tester'));
  agents.set('reviewer', mockAgent('reviewer', 'Reviewer'));
  squads.clear();
  squads.set('delivery-squad', mockSquad('delivery-squad', 'Delivery Squad', 'cag-mock-lead'));
  skills.clear();
  skills.set('code-review', mockSkill('code-review', 'Code Review'));
  skills.set('tdd', mockSkill('tdd', 'TDD'));
  bindings = seedBindings();
}
