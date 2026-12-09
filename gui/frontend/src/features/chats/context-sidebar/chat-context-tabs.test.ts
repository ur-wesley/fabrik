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

const EXPECTED_IDS: readonly ContextTab[] = ['diff', 'files', 'terminal', 'canvas', 'info'];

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
  test('keeps five unique tabs in shortcut order', () => {
    expect(CONTEXT_TABS).toHaveLength(5);
    expect(CONTEXT_TABS.map((entry) => entry.id)).toEqual([...EXPECTED_IDS]);
    expect(new Set(CONTEXT_TABS.map((entry) => entry.id)).size).toBe(5);
  });

  test('gives every tab an MDI icon class', () => {
    for (const entry of CONTEXT_TABS) {
      expect(entry.icon.startsWith('i-mdi-')).toBe(true);
      expect(entry.icon.length).toBeGreaterThan('i-mdi-'.length);
    }
  });

  test('splits four workbench tabs from one thread tab', () => {
    const groups = CONTEXT_TABS.map((entry) => entry.group);
    const workbench: readonly ContextTabGroup[] = groups.slice(0, 4);
    const thread: readonly ContextTabGroup[] = groups.slice(4);
    expect(workbench.every((group) => group === 'workbench')).toBe(true);
    expect(thread.every((group) => group === 'thread')).toBe(true);
    expect(thread).toHaveLength(1);
  });
});

describe('CONTEXT_TAB_BY_ID', () => {
  test('mirrors every CONTEXT_TABS entry', () => {
    for (const entry of CONTEXT_TABS) {
      expect(CONTEXT_TAB_BY_ID[entry.id]).toEqual(entry);
    }
  });

  test('has no stray keys beyond the five tabs', () => {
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

  test('falls back to info when nothing is stored', () => {
    localStorage.removeItem(STORAGE_CHAT_CONTEXT_TAB_KEY);
    expect(loadContextTab()).toBe('info');
  });

  test('falls back to info for an unknown tab id', () => {
    writeEnvelope('bogus');
    expect(loadContextTab()).toBe('info');
  });

  test('falls back to info when the envelope context is not a string', () => {
    writeEnvelope({ tab: 'files' });
    expect(loadContextTab()).toBe('info');
  });

  test('falls back to info on corrupt JSON', () => {
    writeStored('{not json');
    expect(loadContextTab()).toBe('info');
  });

  test('falls back to info on an unusable envelope version', () => {
    writeStored(JSON.stringify({ version: 99, status: 'ready', context: 'plan', savedAt: 1 }));
    expect(loadContextTab()).toBe('info');
  });

  test('still reads the legacy bare id payload', () => {
    writeStored(JSON.stringify('files'));
    expect(loadContextTab()).toBe('files');
  });

  test('coerces legacy builds/context/plan/outline tabs', () => {
    writeEnvelope('builds');
    expect(loadContextTab()).toBe('diff');
    writeEnvelope('context');
    expect(loadContextTab()).toBe('info');
    writeEnvelope('plan');
    expect(loadContextTab()).toBe('info');
    writeEnvelope('outline');
    expect(loadContextTab()).toBe('info');
    writeStored(JSON.stringify('builds'));
    expect(loadContextTab()).toBe('diff');
  });
});
