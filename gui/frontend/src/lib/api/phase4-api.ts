import type { ResultAsync } from '@ur-wesley/ts-prelude/result';
import type {
  IssueWakeup,
  IssueWakeupRun,
  NextAlert,
  UsageAndErrorAnalytics,
} from '../../../bindings/github.com/ur-wesley/fabrik/cli/canvasapi/models';
import type {
  ColumnHandoffRule,
  ProjectConfig,
} from '../../../bindings/github.com/ur-wesley/fabrik/cli/internal/store/models';
import { ChatService, IssueService, SchedulerService } from './services.gen';
import { PHASE4_MOCK_HANDLERS } from './mock/mock-phase4';
import { callResult, requireNonNull } from './runtime';

export type { ColumnHandoffRule, IssueWakeup, IssueWakeupRun, NextAlert, ProjectConfig };
export type { UsageAndErrorAnalytics };

export const WAKEUP_EVENT_FIRED = 'issue-wakeup-fired';

export const WAKEUP_KINDS = [
  'at',
  'every',
  'cron',
  'event',
  'until_status',
  'until_children_done',
  'until_blockers_cleared',
] as const;

export type WakeupKind = (typeof WAKEUP_KINDS)[number];

export const HANDLER_TYPES = ['none', 'agent', 'squad', 'project_lead', 'human'] as const;

export type HandoffHandlerType = (typeof HANDLER_TYPES)[number];

export const FAILURE_CLASSES = [
  'auth',
  'rate_limit',
  'timeout',
  'provider',
  'runtime',
  'agent',
  'other',
] as const;

export type FailureClass = (typeof FAILURE_CLASSES)[number];

export interface WakeupCreateInput {
  readonly kind: string;
  readonly config: Readonly<Record<string, string>>;
  readonly instruction: string;
  readonly agentID: string;
  readonly squadID: string;
}

/** Serializes a wakeup trigger config record to the configJSON the Go engine parses. */
export function buildWakeupConfig(config: Readonly<Record<string, string>>): string {
  return JSON.stringify({ ...config });
}

/** Parses a wakeup's trigger_config_json without throwing on bad payloads. */
export function parseWakeupConfig(
  wakeup: Pick<IssueWakeup, 'trigger_config_json'>,
): Record<string, string> {
  const raw = wakeup.trigger_config_json.trim();
  if (raw === '') return {};
  try {
    const parsed: unknown = JSON.parse(raw);
    if (typeof parsed !== 'object' || parsed === null || Array.isArray(parsed)) return {};
    const out: Record<string, string> = {};
    for (const [key, value] of Object.entries(parsed)) {
      out[key] = typeof value === 'string' ? value : String(value ?? '');
    }
    return out;
  } catch {
    return { raw };
  }
}

/** Human-readable wakeup target: agent slug, squad slug, or system. */
export function wakeupTargetLabel(wakeup: Pick<IssueWakeup, 'agent_id' | 'squad_id'>): string {
  if (wakeup.squad_id.trim() !== '') return `squad:${wakeup.squad_id.trim()}`;
  if (wakeup.agent_id.trim() !== '') return wakeup.agent_id.trim();
  return 'system';
}

/** True when a wakeup can still fire (enabled and not ended/paused). */
export function isWakeupActive(wakeup: Pick<IssueWakeup, 'enabled' | 'status'>): boolean {
  if (!wakeup.enabled) return false;
  const status = wakeup.status.trim().toLowerCase();
  return status === '' || status === 'active';
}

/** True when a wakeup is paused or ended (kept for history). */
export function isWakeupEnded(wakeup: Pick<IssueWakeup, 'enabled' | 'status'>): boolean {
  return !isWakeupActive(wakeup);
}

export interface WakeupRunGroup {
  readonly key: string;
  readonly runs: readonly IssueWakeupRun[];
  readonly silent: boolean;
  readonly count: number;
}

function isSilentRun(run: Pick<IssueWakeupRun, 'outcome' | 'note'>): boolean {
  const outcome = run.outcome.trim().toLowerCase();
  if (outcome === 'silent' || outcome === 'checkin' || outcome === 'no_action') return true;
  return outcome === '' && run.note.trim() === '';
}

/**
 * Collapses consecutive silent check-ins into one timeline row (spec: consecutive
 * silent check-ins collapse into a single row; loud runs always stand alone).
 */
export function collapseSilentCheckins(runs: readonly IssueWakeupRun[]): readonly WakeupRunGroup[] {
  const groups: WakeupRunGroup[] = [];
  let pending: IssueWakeupRun[] = [];
  const flush = (): void => {
    if (pending.length === 0) return;
    const first = pending[0];
    if (first === undefined) {
      pending = [];
      return;
    }
    groups.push({
      key: pending.length === 1 ? first.id : `silent-${first.id}-x${pending.length}`,
      runs: [...pending],
      silent: true,
      count: pending.length,
    });
    pending = [];
  };
  for (const run of runs) {
    if (isSilentRun(run)) {
      pending.push(run);
      continue;
    }
    flush();
    groups.push({ key: run.id, runs: [run], silent: false, count: 1 });
  }
  flush();
  return groups;
}

/** Handoff rule for a kanban status, if one is configured. */
export function getHandoffForStatus(
  handoffs: readonly ColumnHandoffRule[] | null | undefined,
  status: string,
): ColumnHandoffRule | null {
  const list = handoffs ?? [];
  const want = status.trim().toLowerCase();
  for (const rule of list) {
    if (rule.status.trim().toLowerCase() === want) return rule;
  }
  return null;
}

/** Inserts or replaces the rule for `status`, preserving lane order. */
export function upsertHandoffRule(
  handoffs: readonly ColumnHandoffRule[] | null | undefined,
  rule: ColumnHandoffRule,
): ColumnHandoffRule[] {
  const list = [...(handoffs ?? [])];
  const want = rule.status.trim().toLowerCase();
  const index = list.findIndex((entry) => entry.status.trim().toLowerCase() === want);
  if (index < 0) return [...list, rule];
  const next = [...list];
  next[index] = rule;
  return next;
}

/** Removes the rule for `status`. */
export function removeHandoffRule(
  handoffs: readonly ColumnHandoffRule[] | null | undefined,
  status: string,
): ColumnHandoffRule[] {
  const want = status.trim().toLowerCase();
  return (handoffs ?? []).filter((entry) => entry.status.trim().toLowerCase() !== want);
}

/** Short owner label for a column header badge. */
export function handoffLabel(rule: ColumnHandoffRule | null): string {
  if (rule === null || rule.handler_type.trim() === '' || rule.handler_type === 'none') {
    return 'Hand to…';
  }
  const id = (rule.handler_id ?? '').trim();
  switch (rule.handler_type) {
    case 'agent':
      return id !== '' ? `Hand to ${id}` : 'Hand to agent';
    case 'squad':
      return id !== '' ? `Hand to ${id}` : 'Hand to squad';
    case 'project_lead':
      return 'Hand to Lead';
    case 'human':
      return 'Hand to human';
    default:
      return 'Hand to…';
  }
}

/** Badge variant for a failure class in Next + Errors UI. */
export function failureClassVariant(
  failureClass: string,
): 'danger' | 'warning' | 'info' | 'neutral' | 'purple' {
  switch (failureClass.trim().toLowerCase()) {
    case 'auth':
      return 'danger';
    case 'rate_limit':
      return 'warning';
    case 'timeout':
    case 'provider':
      return 'info';
    case 'agent':
      return 'purple';
    default:
      return 'neutral';
  }
}

export interface SnoozePreset {
  readonly key: string;
  readonly label: string;
  readonly hint: string;
}

export const SNOOZE_PRESETS: readonly SnoozePreset[] = [
  { key: '1h', label: 'In 1 hour', hint: 'Snooze for one hour' },
  { key: 'tomorrow', label: 'Tomorrow 09:00', hint: 'Snooze until tomorrow morning' },
  { key: 'next-week', label: 'Next week', hint: 'Snooze for seven days' },
];

/** Computes the RFC3339 snoozed_until for a preset key. */
export function snoozeUntilForPreset(key: string, nowMs = Date.now()): string {
  if (key === 'tomorrow') {
    const next = new Date(nowMs + 24 * 3_600_000);
    next.setHours(9, 0, 0, 0);
    return next.toISOString();
  }
  if (key === 'next-week') {
    return new Date(nowMs + 7 * 24 * 3_600_000).toISOString();
  }
  return new Date(nowMs + 3_600_000).toISOString();
}

export type UsageAttribution = 'all' | 'standalone' | (string & { readonly attribution?: never });

export function normalizeAttribution(attribution: string): string {
  const value = attribution.trim();
  if (value === '' || value === 'all' || value === 'standalone')
    return value === '' ? 'all' : value;
  return value;
}

export const phase4Api = {
  listWakeups(repo: string, id: string): ResultAsync<readonly IssueWakeup[], Error> {
    return callResult<readonly IssueWakeup[]>(
      async () => (await IssueService.ListWakeups(repo, id)) ?? [],
      'IssueListWakeups',
      () => PHASE4_MOCK_HANDLERS.ListWakeups([repo, id]),
    );
  },

  createWakeup(
    repo: string,
    id: string,
    input: WakeupCreateInput,
  ): ResultAsync<IssueWakeup, Error> {
    return callResult<IssueWakeup>(
      async () =>
        requireNonNull(
          await IssueService.CreateWakeup(
            repo,
            id,
            input.kind,
            buildWakeupConfig(input.config),
            input.instruction,
            input.agentID,
            input.squadID,
          ),
          'IssueCreateWakeup',
        ),
      'IssueCreateWakeup',
      () =>
        PHASE4_MOCK_HANDLERS.CreateWakeup([
          repo,
          id,
          input.kind,
          buildWakeupConfig(input.config),
          input.instruction,
          input.agentID,
          input.squadID,
        ]),
    );
  },

  toggleWakeup(repo: string, wakeupID: string, enabled: boolean): ResultAsync<IssueWakeup, Error> {
    return callResult<IssueWakeup>(
      async () =>
        requireNonNull(
          await IssueService.ToggleWakeup(repo, wakeupID, enabled),
          'IssueToggleWakeup',
        ),
      'IssueToggleWakeup',
      () => PHASE4_MOCK_HANDLERS.ToggleWakeup([repo, wakeupID, enabled]),
    );
  },

  triggerWakeupNow(repo: string, wakeupID: string, note = ''): ResultAsync<void, Error> {
    return callResult<void>(
      () => IssueService.TriggerWakeupNow(repo, wakeupID, note),
      'IssueTriggerWakeupNow',
      () => PHASE4_MOCK_HANDLERS.TriggerWakeupNow([repo, wakeupID, note]),
    );
  },

  deleteWakeup(repo: string, wakeupID: string): ResultAsync<void, Error> {
    return callResult<void>(
      () => IssueService.DeleteWakeup(repo, wakeupID),
      'IssueDeleteWakeup',
      () => PHASE4_MOCK_HANDLERS.DeleteWakeup([repo, wakeupID]),
    );
  },

  listWakeupRuns(repo: string, wakeupID: string): ResultAsync<readonly IssueWakeupRun[], Error> {
    return callResult<readonly IssueWakeupRun[]>(
      async () => (await IssueService.ListWakeupRuns(repo, wakeupID)) ?? [],
      'IssueListWakeupRuns',
      () => PHASE4_MOCK_HANDLERS.ListWakeupRuns([repo, wakeupID]),
    );
  },

  triggerColumnHandoff(repo: string, id: string, status: string): ResultAsync<unknown, Error> {
    return callResult<unknown>(
      () => IssueService.TriggerColumnHandoff(repo, id, status),
      'IssueTriggerColumnHandoff',
      () => PHASE4_MOCK_HANDLERS.TriggerColumnHandoff([repo, id, status]),
    );
  },

  usageAndErrorAnalytics(
    repo: string,
    days: number,
    attribution: string,
    squadID: string,
  ): ResultAsync<UsageAndErrorAnalytics, Error> {
    return callResult<UsageAndErrorAnalytics>(
      async () =>
        requireNonNull(
          await ChatService.UsageAndErrorAnalytics(repo, days, attribution, squadID),
          'ChatUsageAndErrorAnalytics',
        ),
      'ChatUsageAndErrorAnalytics',
      () => PHASE4_MOCK_HANDLERS.UsageAndErrorAnalytics([repo, days, attribution, squadID]),
    );
  },

  listNextAlerts(repo: string): ResultAsync<readonly NextAlert[], Error> {
    return callResult<readonly NextAlert[]>(
      async () => (await SchedulerService.ListNextAlerts(repo)) ?? [],
      'SchedulerListNextAlerts',
      () => PHASE4_MOCK_HANDLERS.ListNextAlerts([repo]),
    );
  },

  snoozeTriageItem(repo: string, itemKey: string, snoozedUntil: string): ResultAsync<void, Error> {
    return callResult<void>(
      () => SchedulerService.SnoozeTriageItem(repo, itemKey, snoozedUntil),
      'SchedulerSnoozeTriageItem',
      () => PHASE4_MOCK_HANDLERS.SnoozeTriageItem([repo, itemKey, snoozedUntil]),
    );
  },

  unsnoozeTriageItem(repo: string, itemKey: string): ResultAsync<void, Error> {
    return callResult<void>(
      () => SchedulerService.UnsnoozeTriageItem(repo, itemKey),
      'SchedulerUnsnoozeTriageItem',
      () => PHASE4_MOCK_HANDLERS.UnsnoozeTriageItem([repo, itemKey]),
    );
  },
};
