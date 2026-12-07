import { afterEach, describe, expect, test } from 'bun:test';
import { resetTeamMockForTest, TEAM_MOCK_HANDLERS } from '../../lib/api/mock/mock-team';
import {
  availabilityBadge,
  isArchived,
  normalizeTeamTab,
  slugifyName,
  workloadBadge,
  TEAM_AGENT_ROLES,
  TEAM_HANDOFF_MODES,
  TEAM_PROVIDERS,
} from './team-model';

afterEach(() => {
  resetTeamMockForTest();
});

describe('team-model helpers', () => {
  test('normalizeTeamTab falls back to agents', () => {
    expect(normalizeTeamTab('squads')).toBe('squads');
    expect(normalizeTeamTab('skills')).toBe('skills');
    expect(normalizeTeamTab('agents')).toBe('agents');
    expect(normalizeTeamTab('nope')).toBe('agents');
    expect(normalizeTeamTab(null)).toBe('agents');
  });

  test('workloadBadge reflects working, queued, and idle', () => {
    const base = { agent_id: 'a', slug: 'builder', online: true, workload: 'idle' };
    expect(workloadBadge({ ...base, active_jobs: 2, queued_jobs: 1 }).label).toContain('working');
    expect(workloadBadge({ ...base, active_jobs: 1, queued_jobs: 0 }).label).toBe('working');
    expect(workloadBadge({ ...base, active_jobs: 0, queued_jobs: 3 }).label).toBe('queued');
    expect(workloadBadge({ ...base, active_jobs: 0, queued_jobs: 0 }).label).toBe('idle');
  });

  test('availabilityBadge marks online and offline', () => {
    expect(availabilityBadge(true).label).toBe('online');
    expect(availabilityBadge(true).tone).toBe('success');
    expect(availabilityBadge(false).label).toBe('offline');
  });

  test('slugifyName sanitizes and falls back', () => {
    expect(slugifyName('Delivery Squad!', 'fallback')).toBe('delivery-squad');
    expect(slugifyName('  ', 'fallback')).toBe('fallback');
    expect(slugifyName('Lead@Builder 2', 'fallback')).toBe('lead-builder-2');
  });

  test('isArchived reads archived_at', () => {
    expect(isArchived('')).toBe(false);
    expect(isArchived(undefined)).toBe(false);
    expect(isArchived('2026-01-01')).toBe(true);
  });

  test('provider and role tables cover the five providers', () => {
    expect(TEAM_PROVIDERS.map((p) => p.value).toSorted()).toEqual(
      ['acp', 'antigravity', 'claude', 'cursor', 'opencode'].toSorted(),
    );
    expect(TEAM_AGENT_ROLES.map((r) => r.value)).toContain('lead');
    expect(TEAM_HANDOFF_MODES.map((m) => m.value).toSorted()).toEqual(['direct', 'leader']);
  });
});

describe('team mock handlers', () => {
  test('agent CRUD round-trips', () => {
    const created = TEAM_MOCK_HANDLERS.CreateAgent([
      { Slug: 'scout', Name: 'Scout', Provider: 'cursor' },
    ]);
    expect(created.slug).toBe('scout');
    expect(TEAM_MOCK_HANDLERS.ListAgents([false]).some((a) => a.slug === 'scout')).toBe(true);

    const updated = TEAM_MOCK_HANDLERS.UpdateAgent([created.id, { Name: 'Scout II' }]);
    expect(updated.name).toBe('Scout II');

    const dupe = TEAM_MOCK_HANDLERS.DuplicateAgent([created.id, 'Scout Copy', 'scout-copy']);
    expect(dupe.slug).toBe('scout-copy');

    const archived = TEAM_MOCK_HANDLERS.ArchiveAgent([created.id]);
    expect(archived.archived_at).not.toBe('');
    expect(TEAM_MOCK_HANDLERS.ListAgents([false]).some((a) => a.slug === 'scout')).toBe(false);
    expect(TEAM_MOCK_HANDLERS.ListAgents([true]).some((a) => a.slug === 'scout')).toBe(true);

    const restored = TEAM_MOCK_HANDLERS.RestoreAgent([created.id]);
    expect(restored.archived_at).toBe('');
  });

  test('seeded agents include a lead and workloads', () => {
    const agents = TEAM_MOCK_HANDLERS.ListAgents([false]);
    expect(agents.some((a) => a.role === 'lead')).toBe(true);
    const workloads = TEAM_MOCK_HANDLERS.ListAgentWorkloads();
    expect(workloads.length).toBeGreaterThan(0);
    expect(workloads.every((w) => typeof w.workload === 'string')).toBe(true);
  });

  test('squad CRUD, members, and briefs', () => {
    const created = TEAM_MOCK_HANDLERS.CreateSquad([
      { Slug: 'alpha', Name: 'Alpha', LeaderID: 'cag-mock-lead' },
    ]);
    expect(created.slug).toBe('alpha');
    const led = TEAM_MOCK_HANDLERS.SetSquadLeader([created.id, 'cag-mock-builder']);
    expect(led.leader_id).toBe('cag-mock-builder');

    const member = TEAM_MOCK_HANDLERS.AddSquadMember([
      created.id,
      'agent',
      'cag-mock-tester',
      'tests',
    ]);
    expect(member.member_id).toBe('cag-mock-tester');
    expect(TEAM_MOCK_HANDLERS.ListSquadMembers([created.id]).length).toBeGreaterThan(0);

    const preview = TEAM_MOCK_HANDLERS.PreviewSquadBriefs([created.id]);
    expect(preview.leader_brief).not.toBe('');

    const archived = TEAM_MOCK_HANDLERS.ArchiveSquad([created.id]);
    expect(archived.archived_at).not.toBe('');
  });

  test('skill CRUD, files, and bindings', () => {
    const created = TEAM_MOCK_HANDLERS.CreateSkill([
      { Slug: 'tdd-2', Name: 'TDD 2', Content: '# TDD\n' },
    ]);
    expect(created.slug).toBe('tdd-2');
    const file = TEAM_MOCK_HANDLERS.UpsertSkillFile([created.id, 'refs.md', '# refs']);
    expect(file.rel_path).toBe('refs.md');
    expect(TEAM_MOCK_HANDLERS.ListSkillFiles([created.id]).length).toBeGreaterThan(0);

    TEAM_MOCK_HANDLERS.SetAgentSkillEnabled(['cag-mock-builder', created.id, true]);
    expect(
      TEAM_MOCK_HANDLERS.ListAgentSkills(['cag-mock-builder']).some(
        (b) => b.skill_id === created.id,
      ),
    ).toBe(true);
    expect(
      TEAM_MOCK_HANDLERS.ListSkillAgents([created.id]).every((b) => b.skill_id === created.id),
    ).toBe(true);

    const refreshed = TEAM_MOCK_HANDLERS.RefreshSkillFromSource([created.id]);
    expect(refreshed.id).toBe(created.id);
    TEAM_MOCK_HANDLERS.DeleteSkillFile([created.id, 'refs.md']);
    TEAM_MOCK_HANDLERS.DeleteSkill([created.id]);
    expect(TEAM_MOCK_HANDLERS.ListSkills().some((s) => s.slug === 'tdd-2')).toBe(false);
  });

  test('draft and import helpers', () => {
    const draft = TEAM_MOCK_HANDLERS.DraftAgentWithAI(['a careful reviewer']);
    expect(draft.slug).not.toBe('');
    expect(draft.description).toContain('careful reviewer');

    const fromDir = TEAM_MOCK_HANDLERS.ImportLocalSkillDir(['/tmp/some-skill']);
    expect(fromDir.slug).toBe('some-skill');
    const scanned = TEAM_MOCK_HANDLERS.ScanLocalRuntimeSkills();
    expect(Array.isArray(scanned)).toBe(true);
  });
});
