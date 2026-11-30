import { describe, expect, test } from 'bun:test';
import {
  createIssueSchema,
  createMemorySchema,
  newRootSchema,
  rollupOutcomeSchema,
  splitDraftSchema,
  thoughtEditorSchema,
} from './forms';

describe('createIssueSchema', () => {
  test('rejects empty title', () => {
    const parsed = createIssueSchema.safeParse({
      title: '   ',
      kind: 'task',
      priority: 2,
      body: '',
      acceptance: '',
    });
    expect(parsed.success).toBe(false);
  });
});

describe('createMemorySchema', () => {
  test('accepts minimal valid memory', () => {
    const parsed = createMemorySchema.safeParse({
      title: 'Decision',
      kind: 'decision',
      body: 'Ship elk layout',
    });
    expect(parsed.success).toBe(true);
  });
});

describe('thoughtEditorSchema', () => {
  test('rejects oversized title', () => {
    const parsed = thoughtEditorSchema.safeParse({
      title: 'x'.repeat(201),
      kind: 'task',
      body: '',
    });
    expect(parsed.success).toBe(false);
  });
});

describe('rollupOutcomeSchema', () => {
  test('requires summary', () => {
    expect(rollupOutcomeSchema.safeParse({ summary: '', saveToMemory: true }).success).toBe(false);
  });
});

describe('newRootSchema', () => {
  test('accepts root and idea nodes', () => {
    expect(
      newRootSchema.safeParse({ title: 'Auth', kind: 'root', body: 'Refactor auth' }).success,
    ).toBe(true);
    expect(
      newRootSchema.safeParse({ title: '', kind: 'idea', body: 'Post with Ctrl+Enter' }).success,
    ).toBe(true);
  });

  test('rejects when both title and body are empty', () => {
    expect(newRootSchema.safeParse({ title: '   ', kind: 'idea', body: '  ' }).success).toBe(false);
  });
});

describe('splitDraftSchema', () => {
  test('requires task title', () => {
    expect(splitDraftSchema.safeParse({ kind: 'task', title: '', body: '' }).success).toBe(false);
  });
});
