import type {
  IssueWakeup,
  IssueWakeupRun,
  NextAlert,
  UsageAndErrorAnalytics,
} from '../../../../bindings/github.com/ur-wesley/fabrik/cli/canvasapi/models';
import { boolArg, strArg } from './helpers';

function nowIso(): string {
  return new Date().toISOString();
}

let wakeupSeq = 10;
let runSeq = 40;

const wakeupsByIssue = new Map<string, IssueWakeup[]>();
const runsByWakeup = new Map<string, IssueWakeupRun[]>();
const snoozedKeys = new Map<string, string>();

function issueKey(repo: string, issue: string): string {
  return `${repo}::${issue}`;
}

function seedWakeup(repo: string, issue: string, wakeup: IssueWakeup): void {
  const key = issueKey(repo, issue);
  const list = wakeupsByIssue.get(key) ?? [];
  list.push(wakeup);
  wakeupsByIssue.set(key, list);
}

function seedRun(wakeupID: string, run: IssueWakeupRun): void {
  const list = runsByWakeup.get(wakeupID) ?? [];
  list.push(run);
  runsByWakeup.set(wakeupID, list);
}

function findWakeup(wakeupID: string): IssueWakeup | undefined {
  for (const list of wakeupsByIssue.values()) {
    const found = list.find((entry) => entry.id === wakeupID);
    if (found !== undefined) return found;
  }
  return undefined;
}

function mockWakeup(repo: string, issue: string, overrides?: Partial<IssueWakeup>): IssueWakeup {
  wakeupSeq += 1;
  return {
    id: overrides?.id ?? `wk-mock-${wakeupSeq}`,
    repo_path: repo,
    issue_id: issue,
    agent_id: overrides?.agent_id ?? 'builder',
    squad_id: overrides?.squad_id ?? '',
    kind: overrides?.kind ?? 'until_status',
    trigger_config_json: overrides?.trigger_config_json ?? '{"status":"in_review"}',
    instruction: overrides?.instruction ?? 'Wake me when the stage completes.',
    system_rule: overrides?.system_rule ?? false,
    enabled: overrides?.enabled ?? true,
    status: overrides?.status ?? 'active',
    fire_count: overrides?.fire_count ?? 1,
    max_fires: overrides?.max_fires ?? 5,
    next_fire_at: overrides?.next_fire_at ?? nowIso(),
    expires_at: overrides?.expires_at ?? '',
    on_timeout: overrides?.on_timeout ?? 'wake',
    workflow_step: overrides?.workflow_step ?? '',
    created_by: overrides?.created_by ?? 'mock-user',
    last_fired_at: overrides?.last_fired_at ?? nowIso(),
    created_at: overrides?.created_at ?? nowIso(),
    updated_at: overrides?.updated_at ?? nowIso(),
  };
}

function mockRun(wakeupID: string, outcome: string, note: string): IssueWakeupRun {
  runSeq += 1;
  return {
    id: `wkr-mock-${runSeq}`,
    wakeup_id: wakeupID,
    job_id: `cq-mock-${runSeq}`,
    outcome,
    note,
    created_at: nowIso(),
  };
}

function seedDefaults(repo: string, issue: string): void {
  const key = issueKey(repo, issue);
  if (wakeupsByIssue.has(key)) return;
  const stage = mockWakeup(repo, issue, {
    id: 'wk-mock-stage',
    agent_id: 'builder',
    kind: 'until_children_done',
    trigger_config_json: '{"stage":1}',
    instruction: 'Wake the assignee when stage 1 subtasks close.',
    system_rule: true,
    status: 'active',
  });
  const retry = mockWakeup(repo, issue, {
    id: 'wk-mock-retry',
    agent_id: '',
    squad_id: 'delivery-squad',
    kind: 'every',
    trigger_config_json: '{"interval":"1h"}',
    instruction: 'Nudge the squad hourly until unblocked.',
    system_rule: false,
    enabled: false,
    status: 'paused',
    fire_count: 3,
  });
  seedWakeup(repo, issue, stage);
  seedWakeup(repo, issue, retry);
  seedRun('wk-mock-stage', mockRun('wk-mock-stage', 'fired', 'Woke builder after stage 1 closed.'));
  seedRun('wk-mock-stage', mockRun('wk-mock-stage', 'silent', ''));
  seedRun('wk-mock-stage', mockRun('wk-mock-stage', 'silent', ''));
  seedRun('wk-mock-retry', mockRun('wk-mock-retry', 'fired', 'Hourly squad nudge.'));
}

function mockAnalytics(): UsageAndErrorAnalytics {
  return {
    totals: {
      tokens_in: 184_000,
      tokens_out: 46_000,
      cache_read: 92_000,
      cache_write: 12_000,
      cost_usd: 1.84,
      cache_hit_rate: 0.5,
      duration_ms: 3_600_000,
      finished_runs: 24,
      failed_runs: 3,
      failure_rate: 0.125,
    },
    daily: [
      {
        day: '2026-12-01',
        provider: 'opencode',
        tokens_in: 40_000,
        tokens_out: 10_000,
        cache_read: 20_000,
        cache_write: 2_000,
        cost_usd: 0.4,
      },
      {
        day: '2026-12-02',
        provider: 'opencode',
        tokens_in: 60_000,
        tokens_out: 15_000,
        cache_read: 30_000,
        cache_write: 4_000,
        cost_usd: 0.6,
      },
    ],
    by_agent: [
      { agent_id: 'builder', tokens_in: 120_000, tokens_out: 30_000, cost_usd: 1.2, events: 18 },
      { agent_id: 'reviewer', tokens_in: 64_000, tokens_out: 16_000, cost_usd: 0.64, events: 9 },
    ],
    by_squad: [
      {
        squad_id: 'delivery-squad',
        tokens_in: 150_000,
        tokens_out: 38_000,
        cost_usd: 1.5,
        events: 21,
        members: [
          {
            agent_id: 'builder',
            is_leader: false,
            tokens_in: 100_000,
            tokens_out: 25_000,
            cost_usd: 1.0,
            events: 14,
          },
          {
            agent_id: 'lead',
            is_leader: true,
            tokens_in: 50_000,
            tokens_out: 13_000,
            cost_usd: 0.5,
            events: 7,
          },
        ],
      },
    ],
    errors: {
      daily_by_class: [
        { day: '2026-12-01', class: 'timeout', count: 1 },
        { day: '2026-12-01', class: 'provider', count: 1 },
        { day: '2026-12-02', class: 'auth', count: 1 },
      ],
      mix_by_class: [
        { key: 'timeout', count: 1 },
        { key: 'provider', count: 1 },
        { key: 'auth', count: 1 },
      ],
      mix_by_code: [
        { key: 'agent_error.agent_timeout', count: 1 },
        { key: 'agent_error.provider_network', count: 1 },
        { key: 'agent_error.provider_auth_or_access', count: 1 },
      ],
      by_agent: [
        { key: 'builder', count: 2 },
        { key: 'reviewer', count: 1 },
      ],
      by_squad: [{ key: 'delivery-squad', count: 2 }],
    },
  };
}

function mockAlerts(repo: string): NextAlert[] {
  return [
    {
      kind: 'failed_run',
      key: 'alert-mock-failed-1',
      title: 'Builder run failed: agent timeout',
      repo_path: repo,
      issue_id: 'f-mock1',
      job_id: 'cq-mock-failed-1',
      failure_code: 'agent_error.agent_timeout',
      failure_class: 'timeout',
      created_at: nowIso(),
    },
    {
      kind: 'escalation',
      key: 'alert-mock-escalation-1',
      title: 'Squad escalated to Lead: 3 handoff rounds',
      repo_path: repo,
      issue_id: 'f-mock2',
      job_id: '',
      failure_code: 'squad.escalated',
      failure_class: 'agent',
      created_at: nowIso(),
    },
  ].filter((alert) => {
    const snoozedUntil = snoozedKeys.get(alert.key) ?? '';
    return snoozedUntil === '' || Date.parse(snoozedUntil) <= Date.now();
  });
}

export const PHASE4_MOCK_HANDLERS = {
  ListWakeups(args: readonly unknown[]): IssueWakeup[] {
    const repo = strArg(args, 0, '/mock/repo');
    const issue = strArg(args, 1, 'f-mock');
    seedDefaults(repo, issue);
    const list = wakeupsByIssue.get(issueKey(repo, issue)) ?? [];
    return structuredClone(list);
  },
  CreateWakeup(args: readonly unknown[]): IssueWakeup {
    const repo = strArg(args, 0, '/mock/repo');
    const issue = strArg(args, 1, 'f-mock');
    const next = mockWakeup(repo, issue, {
      kind: strArg(args, 2, 'every'),
      trigger_config_json: strArg(args, 3, '{}'),
      instruction: strArg(args, 4, ''),
      agent_id: strArg(args, 5, ''),
      squad_id: strArg(args, 6, ''),
      status: 'active',
      enabled: true,
      fire_count: 0,
    });
    seedWakeup(repo, issue, next);
    return structuredClone(next);
  },
  ToggleWakeup(args: readonly unknown[]): IssueWakeup {
    const wakeupID = strArg(args, 1, 'wk-mock-stage');
    const enabled = boolArg(args, 2);
    const found = findWakeup(wakeupID);
    const next: IssueWakeup =
      found !== undefined
        ? { ...found, enabled, status: enabled ? 'active' : 'paused', updated_at: nowIso() }
        : mockWakeup('/mock/repo', 'f-mock', {
            id: wakeupID,
            enabled,
            status: enabled ? 'active' : 'paused',
          });
    if (found !== undefined) {
      for (const list of wakeupsByIssue.values()) {
        const index = list.findIndex((entry) => entry.id === wakeupID);
        if (index >= 0) list[index] = next;
      }
    } else {
      seedWakeup('/mock/repo', 'f-mock', next);
    }
    return structuredClone(next);
  },
  TriggerWakeupNow(args: readonly unknown[]): void {
    const wakeupID = strArg(args, 1, 'wk-mock-stage');
    seedRun(wakeupID, mockRun(wakeupID, 'fired', strArg(args, 2, 'Manual wake.')));
    const found = findWakeup(wakeupID);
    if (found !== undefined) {
      found.fire_count += 1;
      found.last_fired_at = nowIso();
    }
  },
  DeleteWakeup(args: readonly unknown[]): void {
    const wakeupID = strArg(args, 1);
    for (const [key, list] of wakeupsByIssue) {
      wakeupsByIssue.set(
        key,
        list.filter((entry) => entry.id !== wakeupID),
      );
    }
    runsByWakeup.delete(wakeupID);
  },
  ListWakeupRuns(args: readonly unknown[]): IssueWakeupRun[] {
    const wakeupID = strArg(args, 1, 'wk-mock-stage');
    const list = runsByWakeup.get(wakeupID) ?? [];
    return structuredClone(list);
  },
  TriggerColumnHandoff(args: readonly unknown[]): Record<string, string> {
    return { repo: strArg(args, 0), issue: strArg(args, 1), status: strArg(args, 2) };
  },
  UsageAndErrorAnalytics(_args: readonly unknown[]): UsageAndErrorAnalytics {
    return structuredClone(mockAnalytics());
  },
  ListNextAlerts(args: readonly unknown[]): NextAlert[] {
    return structuredClone(mockAlerts(strArg(args, 0, '/mock/repo')));
  },
  SnoozeTriageItem(args: readonly unknown[]): void {
    snoozedKeys.set(
      strArg(args, 1, 'alert-mock-failed-1'),
      strArg(args, 2, new Date(Date.now() + 3_600_000).toISOString()),
    );
  },
  UnsnoozeTriageItem(args: readonly unknown[]): void {
    snoozedKeys.delete(strArg(args, 1));
  },
};

export function resetPhase4MockForTest(): void {
  wakeupsByIssue.clear();
  runsByWakeup.clear();
  snoozedKeys.clear();
  wakeupSeq = 10;
  runSeq = 40;
}
