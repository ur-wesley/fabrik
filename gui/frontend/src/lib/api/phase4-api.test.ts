import { beforeEach, describe, expect, test } from 'bun:test';
import {
  buildWakeupConfig,
  collapseSilentCheckins,
  failureClassVariant,
  getHandoffForStatus,
  handoffLabel,
  isWakeupActive,
  isWakeupEnded,
  normalizeAttribution,
  parseWakeupConfig,
  phase4Api,
  removeHandoffRule,
  snoozeUntilForPreset,
  upsertHandoffRule,
  wakeupTargetLabel,
  type ColumnHandoffRule,
  type IssueWakeup,
  type IssueWakeupRun,
} from './phase4-api';
import { resetPhase4MockForTest } from './mock/mock-phase4';

function wakeup(overrides: Partial<IssueWakeup>): IssueWakeup {
  return {
    id: 'wk-1',
    repo_path: '/repo',
    issue_id: 'f-1',
    agent_id: 'builder',
    squad_id: '',
    kind: 'every',
    trigger_config_json: '{"interval":"1h"}',
    instruction: 'nudge',
    system_rule: false,
    enabled: true,
    status: 'active',
    fire_count: 0,
    max_fires: 5,
    next_fire_at: '',
    expires_at: '',
    on_timeout: 'wake',
    workflow_step: '',
    created_by: '',
    last_fired_at: '',
    created_at: '',
    updated_at: '',
    ...overrides,
  };
}

function run(id: string, outcome: string, note: string): IssueWakeupRun {
  return {
    id,
    wakeup_id: 'wk-1',
    job_id: 'cq-1',
    outcome,
    note,
    created_at: '2026-12-08T00:00:00Z',
  };
}

describe('phase4 wakeup helpers', () => {
  test('buildWakeupConfig serializes and parseWakeupConfig recovers entries', () => {
    const json = buildWakeupConfig({ interval: '1h' });
    expect(JSON.parse(json)).toEqual({ interval: '1h' });
    expect(parseWakeupConfig(wakeup({ trigger_config_json: json }))).toEqual({ interval: '1h' });
  });

  test('parseWakeupConfig tolerates empty and broken payloads', () => {
    expect(parseWakeupConfig(wakeup({ trigger_config_json: '' }))).toEqual({});
    expect(parseWakeupConfig(wakeup({ trigger_config_json: '{"oops"' }))).toEqual({
      raw: '{"oops"',
    });
  });

  test('wakeupTargetLabel prefers squad, then agent, then system', () => {
    expect(wakeupTargetLabel(wakeup({ agent_id: 'builder', squad_id: 'crew' }))).toBe('squad:crew');
    expect(wakeupTargetLabel(wakeup({ agent_id: 'builder', squad_id: '' }))).toBe('builder');
    expect(wakeupTargetLabel(wakeup({ agent_id: '', squad_id: '' }))).toBe('system');
  });

  test('isWakeupActive matches enabled active rules only', () => {
    expect(isWakeupActive(wakeup({}))).toBe(true);
    expect(isWakeupActive(wakeup({ enabled: false }))).toBe(false);
    expect(isWakeupActive(wakeup({ status: 'paused' }))).toBe(false);
    expect(isWakeupEnded(wakeup({ status: 'ended' }))).toBe(true);
    expect(isWakeupEnded(wakeup({}))).toBe(false);
  });

  test('collapseSilentCheckins groups consecutive silent runs', () => {
    const groups = collapseSilentCheckins([
      run('r1', 'fired', 'woke lead'),
      run('r2', 'silent', ''),
      run('r3', 'checkin', ''),
      run('r4', 'fired', 'escalated'),
    ]);
    expect(groups).toHaveLength(3);
    expect(groups[0]?.silent).toBe(false);
    expect(groups[1]).toMatchObject({ silent: true, count: 2 });
    expect(groups[1]?.key).toBe('silent-r2-x2');
    expect(groups[2]?.silent).toBe(false);
  });
});

describe('phase4 column handoff helpers', () => {
  const rules: ColumnHandoffRule[] = [
    { status: 'in_review', handler_type: 'agent', handler_id: 'reviewer' },
  ];

  test('getHandoffForStatus matches case-insensitively', () => {
    expect(getHandoffForStatus(rules, 'In_Review')?.handler_id).toBe('reviewer');
    expect(getHandoffForStatus(rules, 'open')).toBeNull();
    expect(getHandoffForStatus(null, 'open')).toBeNull();
  });

  test('upsertHandoffRule inserts or replaces without duplicating', () => {
    const added = upsertHandoffRule(rules, {
      status: 'open',
      handler_type: 'squad',
      handler_id: 'crew',
    });
    expect(added).toHaveLength(2);
    const replaced = upsertHandoffRule(added, { status: 'OPEN', handler_type: 'human' });
    expect(replaced).toHaveLength(2);
    expect(replaced.find((entry) => entry.status === 'OPEN')?.handler_type).toBe('human');
  });

  test('removeHandoffRule drops the matching status', () => {
    expect(removeHandoffRule(rules, 'IN_REVIEW')).toEqual([]);
    expect(removeHandoffRule(rules, 'open')).toEqual(rules);
  });

  test('handoffLabel summarizes the owner', () => {
    expect(handoffLabel(null)).toBe('Hand to…');
    expect(handoffLabel({ status: 'open', handler_type: 'none' })).toBe('Hand to…');
    expect(handoffLabel({ status: 'open', handler_type: 'agent', handler_id: 'builder' })).toBe(
      'Hand to builder',
    );
    expect(handoffLabel({ status: 'open', handler_type: 'squad', handler_id: 'crew' })).toBe(
      'Hand to crew',
    );
    expect(handoffLabel({ status: 'open', handler_type: 'project_lead' })).toBe('Hand to Lead');
    expect(handoffLabel({ status: 'open', handler_type: 'human' })).toBe('Hand to human');
  });
});

describe('phase4 failure classes and snooze', () => {
  test('failureClassVariant maps every analytics class', () => {
    expect(failureClassVariant('auth')).toBe('danger');
    expect(failureClassVariant('rate_limit')).toBe('warning');
    expect(failureClassVariant('timeout')).toBe('info');
    expect(failureClassVariant('provider')).toBe('info');
    expect(failureClassVariant('agent')).toBe('purple');
    expect(failureClassVariant('other')).toBe('neutral');
    expect(failureClassVariant('mystery')).toBe('neutral');
  });

  test('snoozeUntilForPreset advances the clock per preset', () => {
    const now = new Date('2026-12-08T10:00:00Z').getTime();
    expect(snoozeUntilForPreset('1h', now)).toBe(new Date(now + 3_600_000).toISOString());
    expect(snoozeUntilForPreset('next-week', now)).toBe(
      new Date(now + 7 * 24 * 3_600_000).toISOString(),
    );
    const tomorrow = new Date(snoozeUntilForPreset('tomorrow', now));
    expect(tomorrow.getUTCHours()).toBe(9);
    expect(tomorrow.getTime()).toBeGreaterThan(now);
  });

  test('normalizeAttribution keeps known scopes and passes squad ids through', () => {
    expect(normalizeAttribution('')).toBe('all');
    expect(normalizeAttribution('standalone')).toBe('standalone');
    expect(normalizeAttribution('delivery-squad')).toBe('delivery-squad');
  });
});

describe('phase4 api mocks', () => {
  beforeEach(() => {
    resetPhase4MockForTest();
  });

  test('wakeup CRUD round-trips through the mock router', async () => {
    const listed = await phase4Api.listWakeups('/repo', 'f-mock');
    expect(listed.isOk()).toBe(true);
    const seedCount = listed.isOk() ? listed.value.length : -1;
    expect(seedCount).toBe(2);

    const created = await phase4Api.createWakeup('/repo', 'f-mock', {
      kind: 'every',
      config: { interval: '30m' },
      instruction: 'ping',
      agentID: 'tester',
      squadID: '',
    });
    expect(created.isOk()).toBe(true);
    const createdID = created.isOk() ? created.value.id : '';
    expect(createdID.startsWith('wk-mock-')).toBe(true);

    const toggled = await phase4Api.toggleWakeup('/repo', createdID, false);
    expect(toggled.isOk() && toggled.value.enabled).toBe(false);

    const fired = await phase4Api.triggerWakeupNow('/repo', createdID, 'manual');
    expect(fired.isOk()).toBe(true);

    const runs = await phase4Api.listWakeupRuns('/repo', createdID);
    expect(runs.isOk() && runs.value.length).toBe(1);

    const deleted = await phase4Api.deleteWakeup('/repo', createdID);
    expect(deleted.isOk()).toBe(true);
    const relisted = await phase4Api.listWakeups('/repo', 'f-mock');
    expect(relisted.isOk() && relisted.value.length).toBe(seedCount);
  });

  test('triggerColumnHandoff echoes the request', async () => {
    const res = await phase4Api.triggerColumnHandoff('/repo', 'f-1', 'in_review');
    expect(res.isOk()).toBe(true);
  });

  test('next alerts support snooze and unsnooze', async () => {
    const first = await phase4Api.listNextAlerts('/repo');
    expect(first.isOk() && first.value.length).toBe(2);
    const key = first.isOk() ? (first.value[0]?.key ?? '') : '';
    expect(key).not.toBe('');

    const snoozed = await phase4Api.snoozeTriageItem('/repo', key, snoozeUntilForPreset('1h'));
    expect(snoozed.isOk()).toBe(true);
    const hidden = await phase4Api.listNextAlerts('/repo');
    expect(hidden.isOk() && hidden.value.some((alert) => alert.key === key)).toBe(false);

    const restored = await phase4Api.unsnoozeTriageItem('/repo', key);
    expect(restored.isOk()).toBe(true);
    const visible = await phase4Api.listNextAlerts('/repo');
    expect(visible.isOk() && visible.value.some((alert) => alert.key === key)).toBe(true);
  });

  test('usage and error analytics returns totals, agents, squads, and errors', async () => {
    const res = await phase4Api.usageAndErrorAnalytics('/repo', 7, 'all', '');
    expect(res.isOk()).toBe(true);
    if (res.isErr()) return;
    expect(res.value.totals.failed_runs).toBe(3);
    expect(res.value.by_agent?.length).toBe(2);
    expect(res.value.by_squad?.[0]?.members?.some((member) => member.is_leader)).toBe(true);
    expect(res.value.errors.mix_by_class?.length).toBe(3);
  });
});
