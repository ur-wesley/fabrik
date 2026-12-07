import type { ResultAsync } from '@ur-wesley/ts-prelude/result';
import { TeamService } from './services.gen';
import type {
  TeamAgent,
  TeamAgentInput,
  TeamSkill,
  TeamSkillBinding,
  TeamSkillFile,
  TeamSkillInput,
  TeamSquad,
  TeamSquadActivity,
  TeamSquadBriefPreview,
  TeamSquadInput,
  TeamSquadMember,
} from '../../../bindings/github.com/ur-wesley/fabrik/cli/canvasapi/models';
import type { AgentWorkload } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import { TEAM_MOCK_HANDLERS } from './mock/mock-team';
import { callResult, requireNonNull } from './runtime';

export type {
  AgentWorkload,
  TeamAgent,
  TeamAgentInput,
  TeamSkill,
  TeamSkillBinding,
  TeamSkillFile,
  TeamSkillInput,
  TeamSquad,
  TeamSquadActivity,
  TeamSquadBriefPreview,
  TeamSquadInput,
  TeamSquadMember,
};

export const TEAM_UPDATED_EVENT = 'fabrik-team-updated';

/** Team registry API: agents, squads, and skills over the TeamService binding. */
export const teamApi = {
  listAgents(includeArchived = false): ResultAsync<readonly TeamAgent[], Error> {
    return callResult<readonly TeamAgent[]>(
      async () => (await TeamService.ListAgents(includeArchived)) ?? [],
      'TeamListAgents',
      () => TEAM_MOCK_HANDLERS.ListAgents([includeArchived]),
    );
  },

  getAgent(idOrSlug: string): ResultAsync<TeamAgent, Error> {
    return callResult<TeamAgent>(
      async () => requireNonNull(await TeamService.GetAgent(idOrSlug), 'TeamGetAgent'),
      'TeamGetAgent',
      () => TEAM_MOCK_HANDLERS.GetAgent([idOrSlug]),
    );
  },

  createAgent(input: TeamAgentInput): ResultAsync<TeamAgent, Error> {
    return callResult<TeamAgent>(
      async () => requireNonNull(await TeamService.CreateAgent(input), 'TeamCreateAgent'),
      'TeamCreateAgent',
      () => TEAM_MOCK_HANDLERS.CreateAgent([input]),
    );
  },

  updateAgent(id: string, input: TeamAgentInput): ResultAsync<TeamAgent, Error> {
    return callResult<TeamAgent>(
      async () => requireNonNull(await TeamService.UpdateAgent(id, input), 'TeamUpdateAgent'),
      'TeamUpdateAgent',
      () => TEAM_MOCK_HANDLERS.UpdateAgent([id, input]),
    );
  },

  duplicateAgent(id: string, newName: string, newSlug: string): ResultAsync<TeamAgent, Error> {
    return callResult<TeamAgent>(
      async () =>
        requireNonNull(
          await TeamService.DuplicateAgent(id, newName, newSlug),
          'TeamDuplicateAgent',
        ),
      'TeamDuplicateAgent',
      () => TEAM_MOCK_HANDLERS.DuplicateAgent([id, newName, newSlug]),
    );
  },

  archiveAgent(id: string): ResultAsync<TeamAgent, Error> {
    return callResult<TeamAgent>(
      async () => requireNonNull(await TeamService.ArchiveAgent(id), 'TeamArchiveAgent'),
      'TeamArchiveAgent',
      () => TEAM_MOCK_HANDLERS.ArchiveAgent([id]),
    );
  },

  restoreAgent(id: string): ResultAsync<TeamAgent, Error> {
    return callResult<TeamAgent>(
      async () => requireNonNull(await TeamService.RestoreAgent(id), 'TeamRestoreAgent'),
      'TeamRestoreAgent',
      () => TEAM_MOCK_HANDLERS.RestoreAgent([id]),
    );
  },

  listAgentWorkloads(): ResultAsync<readonly AgentWorkload[], Error> {
    return callResult<readonly AgentWorkload[]>(
      async () => (await TeamService.ListAgentWorkloads()) ?? [],
      'TeamListAgentWorkloads',
      () => TEAM_MOCK_HANDLERS.ListAgentWorkloads(),
    );
  },

  draftAgentWithAI(description: string): ResultAsync<TeamAgent, Error> {
    return callResult<TeamAgent>(
      async () =>
        requireNonNull(await TeamService.DraftAgentWithAI(description), 'TeamDraftAgentWithAI'),
      'TeamDraftAgentWithAI',
      () => TEAM_MOCK_HANDLERS.DraftAgentWithAI([description]),
    );
  },

  listSquads(includeArchived = false): ResultAsync<readonly TeamSquad[], Error> {
    return callResult<readonly TeamSquad[]>(
      async () => (await TeamService.ListSquads(includeArchived)) ?? [],
      'TeamListSquads',
      () => TEAM_MOCK_HANDLERS.ListSquads([includeArchived]),
    );
  },

  getSquad(idOrSlug: string): ResultAsync<TeamSquad, Error> {
    return callResult<TeamSquad>(
      async () => requireNonNull(await TeamService.GetSquad(idOrSlug), 'TeamGetSquad'),
      'TeamGetSquad',
      () => TEAM_MOCK_HANDLERS.GetSquad([idOrSlug]),
    );
  },

  createSquad(input: TeamSquadInput): ResultAsync<TeamSquad, Error> {
    return callResult<TeamSquad>(
      async () => requireNonNull(await TeamService.CreateSquad(input), 'TeamCreateSquad'),
      'TeamCreateSquad',
      () => TEAM_MOCK_HANDLERS.CreateSquad([input]),
    );
  },

  updateSquad(id: string, input: TeamSquadInput): ResultAsync<TeamSquad, Error> {
    return callResult<TeamSquad>(
      async () => requireNonNull(await TeamService.UpdateSquad(id, input), 'TeamUpdateSquad'),
      'TeamUpdateSquad',
      () => TEAM_MOCK_HANDLERS.UpdateSquad([id, input]),
    );
  },

  setSquadLeader(squadID: string, leaderID: string): ResultAsync<TeamSquad, Error> {
    return callResult<TeamSquad>(
      async () =>
        requireNonNull(await TeamService.SetSquadLeader(squadID, leaderID), 'TeamSetSquadLeader'),
      'TeamSetSquadLeader',
      () => TEAM_MOCK_HANDLERS.SetSquadLeader([squadID, leaderID]),
    );
  },

  archiveSquad(squadID: string): ResultAsync<TeamSquad, Error> {
    return callResult<TeamSquad>(
      async () => requireNonNull(await TeamService.ArchiveSquad(squadID), 'TeamArchiveSquad'),
      'TeamArchiveSquad',
      () => TEAM_MOCK_HANDLERS.ArchiveSquad([squadID]),
    );
  },

  addSquadMember(
    squadID: string,
    memberType: string,
    memberID: string,
    role: string,
  ): ResultAsync<TeamSquadMember, Error> {
    return callResult<TeamSquadMember>(
      async () =>
        requireNonNull(
          await TeamService.AddSquadMember(squadID, memberType, memberID, role),
          'TeamAddSquadMember',
        ),
      'TeamAddSquadMember',
      () => TEAM_MOCK_HANDLERS.AddSquadMember([squadID, memberType, memberID, role]),
    );
  },

  removeSquadMember(
    squadID: string,
    memberType: string,
    memberID: string,
  ): ResultAsync<void, Error> {
    return callResult<void>(
      () => TeamService.RemoveSquadMember(squadID, memberType, memberID),
      'TeamRemoveSquadMember',
      () => TEAM_MOCK_HANDLERS.RemoveSquadMember([squadID, memberType, memberID]),
    );
  },

  listSquadMembers(squadID: string): ResultAsync<readonly TeamSquadMember[], Error> {
    return callResult<readonly TeamSquadMember[]>(
      async () => (await TeamService.ListSquadMembers(squadID)) ?? [],
      'TeamListSquadMembers',
      () => TEAM_MOCK_HANDLERS.ListSquadMembers([squadID]),
    );
  },

  previewSquadBriefs(squadID: string): ResultAsync<TeamSquadBriefPreview, Error> {
    return callResult<TeamSquadBriefPreview>(
      async () =>
        requireNonNull(await TeamService.PreviewSquadBriefs(squadID), 'TeamPreviewSquadBriefs'),
      'TeamPreviewSquadBriefs',
      () => TEAM_MOCK_HANDLERS.PreviewSquadBriefs([squadID]),
    );
  },

  listSquadActivity(
    squadID: string,
    repoPath = '',
    issueID = '',
    limit = 50,
  ): ResultAsync<readonly TeamSquadActivity[], Error> {
    return callResult<readonly TeamSquadActivity[]>(
      async () => (await TeamService.ListSquadActivity(squadID, repoPath, issueID, limit)) ?? [],
      'TeamListSquadActivity',
      () => TEAM_MOCK_HANDLERS.ListSquadActivity([squadID, repoPath, issueID, limit]),
    );
  },

  listSkills(): ResultAsync<readonly TeamSkill[], Error> {
    return callResult<readonly TeamSkill[]>(
      async () => (await TeamService.ListSkills()) ?? [],
      'TeamListSkills',
      () => TEAM_MOCK_HANDLERS.ListSkills(),
    );
  },

  getSkill(idOrSlug: string): ResultAsync<TeamSkill, Error> {
    return callResult<TeamSkill>(
      async () => requireNonNull(await TeamService.GetSkill(idOrSlug), 'TeamGetSkill'),
      'TeamGetSkill',
      () => TEAM_MOCK_HANDLERS.GetSkill([idOrSlug]),
    );
  },

  createSkill(input: TeamSkillInput): ResultAsync<TeamSkill, Error> {
    return callResult<TeamSkill>(
      async () => requireNonNull(await TeamService.CreateSkill(input), 'TeamCreateSkill'),
      'TeamCreateSkill',
      () => TEAM_MOCK_HANDLERS.CreateSkill([input]),
    );
  },

  updateSkill(id: string, input: TeamSkillInput): ResultAsync<TeamSkill, Error> {
    return callResult<TeamSkill>(
      async () => requireNonNull(await TeamService.UpdateSkill(id, input), 'TeamUpdateSkill'),
      'TeamUpdateSkill',
      () => TEAM_MOCK_HANDLERS.UpdateSkill([id, input]),
    );
  },

  deleteSkill(id: string): ResultAsync<void, Error> {
    return callResult<void>(
      () => TeamService.DeleteSkill(id),
      'TeamDeleteSkill',
      () => TEAM_MOCK_HANDLERS.DeleteSkill([id]),
    );
  },

  listSkillFiles(skillID: string): ResultAsync<readonly TeamSkillFile[], Error> {
    return callResult<readonly TeamSkillFile[]>(
      async () => (await TeamService.ListSkillFiles(skillID)) ?? [],
      'TeamListSkillFiles',
      () => TEAM_MOCK_HANDLERS.ListSkillFiles([skillID]),
    );
  },

  upsertSkillFile(
    skillID: string,
    relPath: string,
    content: string,
  ): ResultAsync<TeamSkillFile, Error> {
    return callResult<TeamSkillFile>(
      async () =>
        requireNonNull(
          await TeamService.UpsertSkillFile(skillID, relPath, content),
          'TeamUpsertSkillFile',
        ),
      'TeamUpsertSkillFile',
      () => TEAM_MOCK_HANDLERS.UpsertSkillFile([skillID, relPath, content]),
    );
  },

  deleteSkillFile(skillID: string, relPath: string): ResultAsync<void, Error> {
    return callResult<void>(
      () => TeamService.DeleteSkillFile(skillID, relPath),
      'TeamDeleteSkillFile',
      () => TEAM_MOCK_HANDLERS.DeleteSkillFile([skillID, relPath]),
    );
  },

  setAgentSkillEnabled(
    agentID: string,
    skillID: string,
    enabled: boolean,
  ): ResultAsync<void, Error> {
    return callResult<void>(
      () => TeamService.SetAgentSkillEnabled(agentID, skillID, enabled),
      'TeamSetAgentSkillEnabled',
      () => TEAM_MOCK_HANDLERS.SetAgentSkillEnabled([agentID, skillID, enabled]),
    );
  },

  listAgentSkills(agentID: string): ResultAsync<readonly TeamSkillBinding[], Error> {
    return callResult<readonly TeamSkillBinding[]>(
      async () => (await TeamService.ListAgentSkills(agentID)) ?? [],
      'TeamListAgentSkills',
      () => TEAM_MOCK_HANDLERS.ListAgentSkills([agentID]),
    );
  },

  listSkillAgents(skillID: string): ResultAsync<readonly TeamSkillBinding[], Error> {
    return callResult<readonly TeamSkillBinding[]>(
      async () => (await TeamService.ListSkillAgents(skillID)) ?? [],
      'TeamListSkillAgents',
      () => TEAM_MOCK_HANDLERS.ListSkillAgents([skillID]),
    );
  },

  importLocalSkillDir(dir: string): ResultAsync<TeamSkill, Error> {
    return callResult<TeamSkill>(
      async () => requireNonNull(await TeamService.ImportLocalSkillDir(dir), 'TeamImportSkillDir'),
      'TeamImportSkillDir',
      () => TEAM_MOCK_HANDLERS.ImportLocalSkillDir([dir]),
    );
  },

  importSkillURL(url: string): ResultAsync<TeamSkill, Error> {
    return callResult<TeamSkill>(
      async () => requireNonNull(await TeamService.ImportSkillURL(url), 'TeamImportSkillURL'),
      'TeamImportSkillURL',
      () => TEAM_MOCK_HANDLERS.ImportSkillURL([url]),
    );
  },

  refreshSkillFromSource(skillID: string): ResultAsync<TeamSkill, Error> {
    return callResult<TeamSkill>(
      async () =>
        requireNonNull(await TeamService.RefreshSkillFromSource(skillID), 'TeamRefreshSkill'),
      'TeamRefreshSkill',
      () => TEAM_MOCK_HANDLERS.RefreshSkillFromSource([skillID]),
    );
  },

  scanLocalRuntimeSkills(): ResultAsync<readonly string[], Error> {
    return callResult<readonly string[]>(
      async () => (await TeamService.ScanLocalRuntimeSkills()) ?? [],
      'TeamScanLocalRuntimeSkills',
      () => TEAM_MOCK_HANDLERS.ScanLocalRuntimeSkills(),
    );
  },
};
