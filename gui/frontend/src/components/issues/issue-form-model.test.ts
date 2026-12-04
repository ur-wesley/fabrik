import { describe, expect, test } from 'bun:test';
import {
  formatIssueStatusLabel,
  laneOfIssue,
  parseLabelsInput,
  tierOfKind,
} from './issue-form-model';

describe('laneOfIssue', () => {
  test('maps all 8 software ticket states to expected Kanban lanes', () => {
    expect(laneOfIssue('backlog', false)).toBe('backlog');
    expect(laneOfIssue('open', true)).toBe('ready');
    expect(laneOfIssue('open', false)).toBe('backlog');
    expect(laneOfIssue('active', false)).toBe('wip');
    expect(laneOfIssue('in_review', false)).toBe('review');
    expect(laneOfIssue('needs_testing', false)).toBe('testing');
    expect(laneOfIssue('blocked', false)).toBe('blocked');
    expect(laneOfIssue('done', false)).toBe('done');
    expect(laneOfIssue('cancelled', false)).toBe('done');
  });
});

describe('tierOfKind', () => {
  test('separates human product kinds from agent execution kinds', () => {
    expect(tierOfKind('epic')).toBe('human');
    expect(tierOfKind('feature')).toBe('human');
    expect(tierOfKind('bug')).toBe('human');
    expect(tierOfKind('task')).toBe('agent');
    expect(tierOfKind('chore')).toBe('agent');
  });
});

describe('formatIssueStatusLabel & parseLabelsInput', () => {
  test('formats human-friendly labels and deduplicates tags', () => {
    expect(formatIssueStatusLabel('in_review')).toBe('In Review');
    expect(formatIssueStatusLabel('needs_testing')).toBe('Needs Testing');
    expect(parseLabelsInput('Auth, ui, auth,  backend ')).toEqual(['auth', 'ui', 'backend']);
  });
});
