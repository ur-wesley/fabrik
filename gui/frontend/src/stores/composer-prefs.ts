/**
 * Reactive preferences for the chat composer. Persisted through the local GUI
 * state cache (not settings.toml), so the value stays per-machine.
 */

import { createRoot, createSignal } from 'solid-js';
import { z } from 'zod';
import { STORAGE_COMPOSER_PREFS_KEY } from '../core/constants';
import { onExternalSettingsReload } from '../core/gui-persistence';
import {
  loadZodPersistedOrLegacy,
  saveZodPersisted,
  type PersistenceConfig,
} from '../lib/decision-machine';

export type FollowUpBehavior = 'queue' | 'steer';

export interface ComposerPrefs {
  /** Styles markdown markers in the draft and continues lists on Shift+Enter / Tab. */
  readonly markdown: boolean;
  /** What Enter does while a turn is running: queue behind it, or steer into it. */
  readonly followUpBehavior: FollowUpBehavior;
}

export const DEFAULT_COMPOSER_PREFS: ComposerPrefs = {
  markdown: true,
  followUpBehavior: 'queue',
};

const ComposerPrefsSchema = z.object({
  markdown: z.boolean(),
  followUpBehavior: z.enum(['queue', 'steer']).default('queue'),
});

const COMPOSER_PREFS_CONFIG: PersistenceConfig<'ready', ComposerPrefs> = {
  storageKey: STORAGE_COMPOSER_PREFS_KEY,
  version: 1,
  statusSchema: z.literal('ready'),
  contextSchema: ComposerPrefsSchema,
};

export interface ComposerPrefsStore {
  readonly prefs: () => ComposerPrefs;
  readonly setMarkdown: (markdown: boolean) => void;
  readonly setFollowUpBehavior: (followUpBehavior: FollowUpBehavior) => void;
}

function loadInitialComposerPrefs(): ComposerPrefs {
  return loadZodPersistedOrLegacy({
    config: COMPOSER_PREFS_CONFIG,
    fallback: () => DEFAULT_COMPOSER_PREFS,
    parseLegacy: () => null,
  });
}

function createComposerPrefsStore(): ComposerPrefsStore {
  const [prefs, setPrefs] = createSignal<ComposerPrefs>(loadInitialComposerPrefs());
  onExternalSettingsReload(() => {
    setPrefs(loadInitialComposerPrefs());
  });
  return {
    prefs,
    setMarkdown: (markdown) => {
      const next: ComposerPrefs = { ...prefs(), markdown };
      setPrefs(next);
      saveZodPersisted(COMPOSER_PREFS_CONFIG, next);
    },
    setFollowUpBehavior: (followUpBehavior) => {
      const next: ComposerPrefs = { ...prefs(), followUpBehavior };
      setPrefs(next);
      saveZodPersisted(COMPOSER_PREFS_CONFIG, next);
    },
  };
}

let cachedStore: ComposerPrefsStore | null = null;

export function getComposerPrefsStore(): ComposerPrefsStore {
  if (cachedStore === null) {
    cachedStore = createRoot(() => createComposerPrefsStore());
  }
  return cachedStore;
}

export function resetComposerPrefsStoreForTest(): void {
  cachedStore = null;
}
