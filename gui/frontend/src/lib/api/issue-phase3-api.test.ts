import { describe, expect, test } from 'bun:test';
import {
  deliveryOptionsForTarget,
  EMPTY_ASSIGNEE,
  extractMentionTargets,
  formatRunTokens,
  formatSpend,
  isActiveRunStatus,
  mentionMarkdown,
  summarizeRuns,
} from './issue-phase3-api';
import { assigneeDisplayLabel } from '../../components/issues/assignee-picker';
import { triggerStateKey } from '../../components/issues/issue-trigger-preview';

describe('mentionMarkdown', () => {
  test('builds exact router tokens for agents, squads, and humans', () => {
    expect(mentionMarkdown('agent', 'builder', 'Builder')).toBe(
      '[@Builder](mention://agent/builder)',
    );
    expect(mentionMarkdown('squad', 'delivery-squad', 'Delivery Squad')).toBe(
      '[@Delivery Squad](mention://squad/delivery-squad)',
    );
    expect(mentionMarkdown('human', 'me', 'Ada')).toBe('[@Ada](mention://human/me)');
  });
});

describe('extractMentionTargets', () => {
  test('finds all mention tokens in a comment body', () => {
    const targets = extractMentionTargets(
      'Please help [@Builder](mention://agent/builder) and [@Crew](mention://squad/crew)!',
    );
    expect(targets).toEqual([
      { kind: 'agent', slug: 'builder' },
      { kind: 'squad', slug: 'crew' },
    ]);
  });

  test('returns empty for plain text', () => {
    expect(extractMentionTargets('Just a note, no wake.')).toEqual([]);
  });
});

describe('deliveryOptionsForTarget', () => {
  test('offers live steer only when the target supports it', () => {
    const live = deliveryOptionsForTarget({
      kind: 'agent',
      id: 'a1',
      slug: 'builder',
      reason: 'mention',
      available: true,
      active_job_id: 'job-1',
      supports_live_steer: true,
    });
    expect(live.map((o) => o.value)).toEqual(['live', 'queued', 'restart', 'skip']);
  });

  test('hides live steer for one-shot providers', () => {
    const options = deliveryOptionsForTarget({
      kind: 'agent',
      id: 'a2',
      slug: 'reviewer',
      reason: 'mention',
      available: true,
      active_job_id: 'job-2',
      supports_live_steer: false,
    });
    expect(options.map((o) => o.value)).toEqual(['queued', 'restart', 'skip']);
  });
});

describe('run formatting', () => {
  test('formatSpend renders dollars compactly', () => {
    expect(formatSpend(0)).toBe('$0.00');
    expect(formatSpend(0.004)).toBe('<$0.01');
    expect(formatSpend(1.236)).toBe('$1.24');
  });

  test('formatRunTokens compacts thousands', () => {
    expect(formatRunTokens(128, 256)).toBe('384 tok');
    expect(formatRunTokens(4000, 2000)).toBe('6.0k tok');
  });

  test('isActiveRunStatus matches queued and running only', () => {
    expect(isActiveRunStatus('running')).toBe(true);
    expect(isActiveRunStatus('queued')).toBe(true);
    expect(isActiveRunStatus('done')).toBe(false);
    expect(isActiveRunStatus('failed')).toBe(false);
  });

  test('summarizeRuns totals spend, tokens, and state', () => {
    const totals = summarizeRuns([
      { id: 'a', status: 'running', tokens_in: 100, tokens_out: 200, cost_usd: 0.5 } as never,
      { id: 'b', status: 'done', tokens_in: 50, tokens_out: 50, cost_usd: 0.25 } as never,
    ]);
    expect(totals).toEqual({ active: 1, finished: 1, spend: 0.75, tokens: 400 });
  });
});

describe('assigneeDisplayLabel', () => {
  test('labels every assignee kind', () => {
    expect(assigneeDisplayLabel(EMPTY_ASSIGNEE)).toBe('Unassigned');
    expect(assigneeDisplayLabel({ type: 'human', id: 'me', label: 'Human' })).toBe('Human');
    expect(assigneeDisplayLabel({ type: 'agent', id: 'builder', label: 'Builder' })).toBe(
      'Builder',
    );
    expect(
      assigneeDisplayLabel({ type: 'project_lead', id: 'project_lead', label: 'Delivery Squad' }),
    ).toBe('Project Lead · Delivery Squad');
  });
});

describe('triggerStateKey', () => {
  test('prefers stable ids over slugs', () => {
    expect(triggerStateKey('agent', 'cag-1', 'builder')).toBe('agent:cag-1');
    expect(triggerStateKey('agent', '', 'builder')).toBe('agent:builder');
  });
});
