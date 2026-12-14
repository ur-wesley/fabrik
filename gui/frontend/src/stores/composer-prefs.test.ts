import { afterEach, describe, expect, test } from 'bun:test';
import { STORAGE_COMPOSER_PREFS_KEY } from '../core/constants';
import { readString, removeKey, writeString } from '../core/storage';
import {
  DEFAULT_COMPOSER_PREFS,
  getComposerPrefsStore,
  resetComposerPrefsStoreForTest,
} from './composer-prefs';

function writeV1Prefs(context: Record<string, unknown>): void {
  writeString(
    STORAGE_COMPOSER_PREFS_KEY,
    JSON.stringify({
      version: 1,
      status: 'ready',
      context,
      savedAt: 1000,
    }),
  );
}

function readPersistedContext(): Record<string, unknown> {
  const raw = readString(STORAGE_COMPOSER_PREFS_KEY, null);
  expect(raw).not.toBeNull();
  const parsed = JSON.parse(raw ?? '{}') as { context?: Record<string, unknown> };
  return parsed.context ?? {};
}

describe('composer-prefs store', () => {
  afterEach(() => {
    removeKey(STORAGE_COMPOSER_PREFS_KEY);
    resetComposerPrefsStoreForTest();
  });

  test('defaults to markdown on and queue follow-up behavior', () => {
    removeKey(STORAGE_COMPOSER_PREFS_KEY);
    resetComposerPrefsStoreForTest();

    expect(DEFAULT_COMPOSER_PREFS).toEqual({ markdown: true, followUpBehavior: 'queue' });
    const store = getComposerPrefsStore();
    expect(store.prefs()).toEqual({ markdown: true, followUpBehavior: 'queue' });
  });

  test('migrates v1 entries missing followUpBehavior without dropping markdown', () => {
    writeV1Prefs({ markdown: false });
    resetComposerPrefsStoreForTest();

    const store = getComposerPrefsStore();
    expect(store.prefs()).toEqual({ markdown: false, followUpBehavior: 'queue' });
  });

  test('setFollowUpBehavior updates reactively and persists through saveZodPersisted', () => {
    removeKey(STORAGE_COMPOSER_PREFS_KEY);
    resetComposerPrefsStoreForTest();

    const store = getComposerPrefsStore();
    store.setMarkdown(false);
    store.setFollowUpBehavior('steer');

    expect(store.prefs()).toEqual({ markdown: false, followUpBehavior: 'steer' });
    expect(readPersistedContext()).toEqual({ markdown: false, followUpBehavior: 'steer' });

    store.setFollowUpBehavior('queue');
    expect(store.prefs()).toEqual({ markdown: false, followUpBehavior: 'queue' });
    expect(readPersistedContext()).toEqual({ markdown: false, followUpBehavior: 'queue' });
  });

  test('keeps an explicitly persisted steer preference across reloads', () => {
    writeV1Prefs({ markdown: true, followUpBehavior: 'steer' });
    resetComposerPrefsStoreForTest();

    expect(getComposerPrefsStore().prefs()).toEqual({
      markdown: true,
      followUpBehavior: 'steer',
    });
  });
});
