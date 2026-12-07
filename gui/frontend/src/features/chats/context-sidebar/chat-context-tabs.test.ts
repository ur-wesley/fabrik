import { afterEach, describe, expect, test } from 'bun:test';
import { STORAGE_CHAT_CONTEXT_TAB_KEY } from '../../../core/constants';
import {
  CONTEXT_TAB_BY_ID,
  CONTEXT_TABS,
  formatContextBadgeCount,
  loadContextTab,
  saveContextTab,
  type ContextTab,
  type ContextTabGroup,
} from './chat-context-tabs';

const EXPECTED_IDS: readonly ContextTab[] = [
  'canvas',
  'builds',
  'diff',
  'files',
  'terminal',
  'context',
  'plan',
  'outline',
];

function writeStored(raw: string): void {
  localStorage.setItem(STORAGE_CHAT_CONTEXT_TAB_KEY, raw);
}

function writeEnvelope(context: unknown): void {
  writeStored(JSON.stringify({ version: 1, status: 'ready', context, savedAt: 1 }));
}

afterEach(() => {
  localStorage.removeItem(STORAGE_CHAT_CONTEXT_TAB_KEY);
});

describe('CONTEXT_TABS', () => {
  test('keeps eight unique tabs in shortcut order', () => {
    expect(CONTEXT_TABS).toHaveLength(8);
    expect(CONTEXT_TABS.map((entry) => entry.id)).toEqual([...EXPECTED_IDS]);
    expect(new Set(CONTEXT_TABS.map((entry) => entry.id)).size).toBe(8);
  });

  test('gives every tab an MDI icon class', () => {
    for (const entry of CONTEXT_TABS) {
      expect(entry.icon.startsWith('i-mdi-')).toBe(true);
      expect(entry.icon.length).toBeGreaterThan('i-mdi-'.length);
    }
  });

  test('splits five workbench tabs from three thread tabs', () => {
    const groups = CONTEXT_TABS.map((entry) => entry.group);
    const workbench: readonly ContextTabGroup[] = groups.slice(0, 5);
    const thread: readonly ContextTabGroup[] = groups.slice(5);
    expect(workbench.every((group) => group === 'workbench')).toBe(true);
    expect(thread.every((group) => group === 'thread')).toBe(true);
    expect(thread).toHaveLength(3);
  });
});

describe('CONTEXT_TAB_BY_ID', () => {
  test('mirrors every CONTEXT_TABS entry', () => {
    for (const entry of CONTEXT_TABS) {
      expect(CONTEXT_TAB_BY_ID[entry.id]).toEqual(entry);
    }
  });

  test('has no stray keys beyond the eight tabs', () => {
    expect(Object.keys(CONTEXT_TAB_BY_ID).toSorted()).toEqual(EXPECTED_IDS.toSorted());
  });
});

describe('formatContextBadgeCount', () => {
  test('prints counts up to two digits as-is', () => {
    expect(formatContextBadgeCount(0)).toBe('0');
    expect(formatContextBadgeCount(1)).toBe('1');
    expect(formatContextBadgeCount(99)).toBe('99');
  });

  test('caps counts above two digits', () => {
    expect(formatContextBadgeCount(100)).toBe('99+');
    expect(formatContextBadgeCount(250)).toBe('99+');
  });
});

describe('context tab persistence', () => {
  test('round-trips every valid tab', () => {
    for (const tab of EXPECTED_IDS) {
      saveContextTab(tab);
      expect(loadContextTab()).toBe(tab);
    }
  });

  test('falls back to context when nothing is stored', () => {
    localStorage.removeItem(STORAGE_CHAT_CONTEXT_TAB_KEY);
    expect(loadContextTab()).toBe('context');
  });

  test('falls back to context for an unknown tab id', () => {
    writeEnvelope('bogus');
    expect(loadContextTab()).toBe('context');
  });

  test('falls back to context when the envelope context is not a string', () => {
    writeEnvelope({ tab: 'files' });
    expect(loadContextTab()).toBe('context');
  });

  test('falls back to context on corrupt JSON', () => {
    writeStored('{not json');
    expect(loadContextTab()).toBe('context');
  });

  test('falls back to context on an unusable envelope version', () => {
    writeStored(JSON.stringify({ version: 99, status: 'ready', context: 'plan', savedAt: 1 }));
    expect(loadContextTab()).toBe('context');
  });

  test('still reads the legacy bare id payload', () => {
    writeStored(JSON.stringify('plan'));
    expect(loadContextTab()).toBe('plan');
  });
});
