import { describe, expect, test } from 'bun:test';
import {
  isClosedIssueStatus,
  loadTasksViewMode,
  saveTasksViewMode,
  taskLaneOf,
} from './task-model';

describe('isClosedIssueStatus', () => {
  test('treats done, closed, verified, and cancelled as closed', () => {
    expect(isClosedIssueStatus('done')).toBe(true);
    expect(isClosedIssueStatus('closed')).toBe(true);
    expect(isClosedIssueStatus('verified')).toBe(true);
    expect(isClosedIssueStatus('cancelled')).toBe(true);
    expect(isClosedIssueStatus('DONE')).toBe(true);
  });

  test('open and in-flight statuses are not closed', () => {
    expect(isClosedIssueStatus('backlog')).toBe(false);
    expect(isClosedIssueStatus('open')).toBe(false);
    expect(isClosedIssueStatus('active')).toBe(false);
    expect(isClosedIssueStatus('in_review')).toBe(false);
    expect(isClosedIssueStatus('needs_testing')).toBe(false);
    expect(isClosedIssueStatus('blocked')).toBe(false);
    expect(isClosedIssueStatus('in_progress')).toBe(false);
  });
});

describe('taskLaneOf', () => {
  test('maps all 7 workflow lanes accurately', () => {
    expect(taskLaneOf('backlog', undefined, false, false)).toBe('backlog');
    expect(taskLaneOf('open', undefined, false, false)).toBe('backlog');
    expect(taskLaneOf('open', undefined, false, true)).toBe('ready');
    expect(taskLaneOf('active', 'builder', false, false)).toBe('progress');
    expect(taskLaneOf('open', undefined, true, false)).toBe('progress');
    expect(taskLaneOf('in_review', 'builder', false, false)).toBe('review');
    expect(taskLaneOf('needs_testing', 'builder', false, false)).toBe('testing');
    expect(taskLaneOf('blocked', undefined, false, false)).toBe('blocked');
    expect(taskLaneOf('done', undefined, false, false)).toBe('done');
    expect(taskLaneOf('closed', undefined, false, false)).toBe('done');
    expect(taskLaneOf('cancelled', undefined, false, false)).toBe('done');
  });

  test('persists and restores tasks view mode', () => {
    localStorage.clear();
    expect(loadTasksViewMode()).toBe('table');
    saveTasksViewMode('board');
    expect(loadTasksViewMode()).toBe('board');
    saveTasksViewMode('table');
    expect(loadTasksViewMode()).toBe('table');
  });
});
