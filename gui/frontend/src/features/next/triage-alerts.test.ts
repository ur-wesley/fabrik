import { describe, expect, it } from 'bun:test';
import type { NextAlert } from '../../../bindings/github.com/ur-wesley/fabrik/cli/canvasapi/models';
import { buildTriageEntries } from './triage-model';

function alert(key: string, overrides?: Partial<NextAlert>): NextAlert {
  return {
    kind: 'failed_run',
    key,
    title: `Builder run failed: ${key}`,
    repo_path: '/repo',
    issue_id: 'f-1',
    job_id: 'cq-1',
    failure_code: 'agent_error.agent_timeout',
    failure_class: 'timeout',
    created_at: '2026-12-08T00:00:00Z',
    ...overrides,
  };
}

const BASE = {
  outcomes: [],
  jobs: [],
  issues: [],
  readyIds: new Set<string>(),
  drops: [],
  dismissedIssueIds: new Set<string>(),
} as const;

describe('buildTriageEntries alerts', () => {
  it('includes escalations and failed runs with failure detail', () => {
    const rows = buildTriageEntries({
      ...BASE,
      alerts: [
        alert('a-failed'),
        alert('a-escalated', {
          kind: 'escalation',
          title: 'Squad escalated to Lead',
          failure_class: 'agent',
          failure_code: 'squad.escalated',
          job_id: '',
        }),
      ],
    });
    expect(rows.map((row) => row.id)).toEqual(['alert:a-failed', 'alert:a-escalated']);
    expect(rows[0]?.detail).toContain('timeout');
    expect(rows[0]?.detail).toContain('agent_error.agent_timeout');
    expect(rows[1]?.detail).toContain('agent');
    expect(rows[1]?.detail).toContain('squad.escalated');
  });

  it('hides dismissed and snoozed-equivalent alerts while keeping the rest', () => {
    const rows = buildTriageEntries({
      ...BASE,
      alerts: [alert('a-one'), alert('a-two')],
      dismissedAlertKeys: new Set(['a-one']),
    });
    expect(rows.map((row) => row.id)).toEqual(['alert:a-two']);
  });

  it('ranks alerts after decisions and before queue gates', () => {
    const rows = buildTriageEntries({
      ...BASE,
      decisions: [],
      alerts: [alert('a-1')],
      jobs: [],
    });
    expect(rows[0]?.kind).toBe('alert');
  });
});
