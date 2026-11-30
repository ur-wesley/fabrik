import { describe, expect, test } from 'bun:test';
import {
  diffStatusTone,
  issueStatusTone,
  kindTone,
  priorityTone,
  runStatusTone,
  toneBadgeVariant,
  toneDotClass,
  toneTextClass,
  toneTintClass,
  type Tone,
} from './status-tone';

const ALL_TONES: readonly Tone[] = [
  'success',
  'warning',
  'danger',
  'info',
  'neutral',
  'purple',
  'accent',
];

describe('issueStatusTone', () => {
  test('maps board statuses, case-insensitively', () => {
    expect(issueStatusTone('blocked')).toBe('danger');
    expect(issueStatusTone('in_progress')).toBe('warning');
    expect(issueStatusTone('WIP')).toBe('warning');
    expect(issueStatusTone('ready')).toBe('success');
    expect(issueStatusTone('in_review')).toBe('purple');
    expect(issueStatusTone('needs_testing')).toBe('accent');
    expect(issueStatusTone('closed')).toBe('neutral');
    expect(issueStatusTone('verified')).toBe('neutral');
    expect(issueStatusTone('backlog')).toBe('neutral');
  });

  test('unknown statuses fall back to accent, including prototype keys', () => {
    expect(issueStatusTone('mystery')).toBe('accent');
    expect(issueStatusTone('constructor')).toBe('accent');
    expect(issueStatusTone('__proto__')).toBe('accent');
  });
});

describe('runStatusTone', () => {
  test('running, done and passed are success; queued and waiting are warning', () => {
    expect(runStatusTone('running')).toBe('success');
    expect(runStatusTone('done')).toBe('success');
    expect(runStatusTone('passed')).toBe('success');
    expect(runStatusTone('queued')).toBe('warning');
    expect(runStatusTone('waiting_human')).toBe('warning');
  });

  test('failures are danger; cancelled and pending are neutral', () => {
    expect(runStatusTone('failed')).toBe('danger');
    expect(runStatusTone('error')).toBe('danger');
    expect(runStatusTone('blocked_instant')).toBe('danger');
    expect(runStatusTone('cancelled')).toBe('neutral');
    expect(runStatusTone('planned')).toBe('neutral');
    expect(runStatusTone('pending')).toBe('neutral');
    expect(runStatusTone('constructor')).toBe('neutral');
  });
});

describe('priorityTone', () => {
  test('P0 danger, P1 warning, P2 accent, P3 and P4 neutral', () => {
    expect([0, 1, 2, 3, 4].map(priorityTone)).toEqual([
      'danger',
      'warning',
      'accent',
      'neutral',
      'neutral',
    ]);
  });
});

describe('kindTone', () => {
  test('groups thought kinds by family', () => {
    expect(kindTone('discuss')).toBe('purple');
    expect(kindTone('decision')).toBe('purple');
    expect(kindTone('task')).toBe('warning');
    expect(kindTone('todo-draft')).toBe('warning');
    expect(kindTone('spec')).toBe('success');
    expect(kindTone('feature')).toBe('success');
    expect(kindTone('note')).toBe('neutral');
    expect(kindTone('root')).toBe('accent');
    expect(kindTone('something-new')).toBe('accent');
  });
});

describe('diffStatusTone', () => {
  test('A and ? success, D danger, M and R warning, others neutral', () => {
    expect(diffStatusTone('A')).toBe('success');
    expect(diffStatusTone('?')).toBe('success');
    expect(diffStatusTone('D')).toBe('danger');
    expect(diffStatusTone('M')).toBe('warning');
    expect(diffStatusTone('R')).toBe('warning');
    expect(diffStatusTone('B')).toBe('neutral');
  });
});

describe('tone class helpers', () => {
  test('every tone has text, dot, tint and badge variant', () => {
    for (const tone of ALL_TONES) {
      expect(toneTextClass(tone)).toMatch(/^text-/);
      expect(toneDotClass(tone)).toMatch(/^bg-/);
      expect(toneTintClass(tone)).toMatch(/bg-/);
      expect(toneBadgeVariant(tone)).toBeString();
    }
  });

  test('accent badges use the info variant', () => {
    expect(toneBadgeVariant('accent')).toBe('info');
    expect(toneBadgeVariant('danger')).toBe('danger');
    expect(toneBadgeVariant('neutral')).toBe('neutral');
  });

  test('specific class strings', () => {
    expect(toneTextClass('neutral')).toBe('text-muted');
    expect(toneDotClass('neutral')).toBe('bg-muted');
    expect(toneDotClass('danger')).toBe('bg-danger');
    expect(toneTintClass('success')).toBe('bg-success-bg text-success');
  });
});
