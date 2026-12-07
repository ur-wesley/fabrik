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

export interface ComposerPrefs {
  /** Styles markdown markers in the draft and continues lists on Shift+Enter / Tab. */
  readonly markdown: boolean;
}

export const DEFAULT_COMPOSER_PREFS: ComposerPrefs = { markdown: true };

const ComposerPrefsSchema = z.object({
  markdown: z.boolean(),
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
  };
}

let cachedStore: ComposerPrefsStore | null = null;

export function getComposerPrefsStore(): ComposerPrefsStore {
  if (cachedStore === null) {
    cachedStore = createRoot(() => createComposerPrefsStore());
  }
  return cachedStore;
}
