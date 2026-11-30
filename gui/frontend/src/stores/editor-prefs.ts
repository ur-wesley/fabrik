import { createRoot, createSignal } from 'solid-js';
import { z } from 'zod';
import { STORAGE_EDITOR_PREFS_KEY } from '../core/constants';
import { onExternalSettingsReload } from '../core/gui-persistence';
import {
  loadZodPersistedOrLegacy,
  saveZodPersisted,
  type PersistenceConfig,
} from '../lib/decision-machine';

export type EditorPresetId =
  | 'auto'
  | 'cursor'
  | 'vscode'
  | 'zed'
  | 'windsurf'
  | 'system'
  | 'custom';

export interface EditorPrefs {
  readonly preset: EditorPresetId;
  readonly customCommand: string;
}

const PRESET_LABELS: Record<EditorPresetId, string> = {
  auto: 'Auto',
  cursor: 'Cursor',
  vscode: 'VS Code',
  zed: 'Zed',
  windsurf: 'Windsurf',
  system: 'System default',
  custom: 'Custom command',
};

const EditorPrefsSchema = z.object({
  preset: z.enum(['auto', 'cursor', 'vscode', 'zed', 'windsurf', 'system', 'custom']),
  customCommand: z.string(),
});

const LegacyEditorPrefsSchema = z.object({
  preset: z.unknown().optional(),
  customCommand: z.unknown().optional(),
});

const EDITOR_PREFS_CONFIG: PersistenceConfig<'ready', EditorPrefs> = {
  storageKey: STORAGE_EDITOR_PREFS_KEY,
  version: 1,
  statusSchema: z.literal('ready'),
  contextSchema: EditorPrefsSchema,
};

export function defaultEditorPrefs(): EditorPrefs {
  return { preset: 'auto', customCommand: '' };
}

function normalizePreset(raw: string): EditorPresetId {
  const v = raw.trim().toLowerCase();
  const parsed = EditorPrefsSchema.shape.preset.safeParse(v);
  return parsed.success ? parsed.data : 'auto';
}

export function normalizeEditorPrefs(raw: unknown): EditorPrefs {
  const parsed = LegacyEditorPrefsSchema.safeParse(raw);
  if (!parsed.success) {
    return defaultEditorPrefs();
  }
  return {
    preset: normalizePreset(typeof parsed.data.preset === 'string' ? parsed.data.preset : 'auto'),
    customCommand: typeof parsed.data.customCommand === 'string' ? parsed.data.customCommand : '',
  };
}

export function editorDisplayLabel(preset: EditorPresetId): string {
  return PRESET_LABELS[preset] ?? PRESET_LABELS.auto;
}

export interface EditorPrefsStore {
  readonly prefs: () => EditorPrefs;
  readonly setPreset: (preset: EditorPresetId) => void;
  readonly setCustomCommand: (command: string) => void;
}

function loadInitialEditorPrefs(): EditorPrefs {
  return loadZodPersistedOrLegacy({
    config: EDITOR_PREFS_CONFIG,
    fallback: defaultEditorPrefs,
    parseLegacy: (rawJson) => {
      const parsed = LegacyEditorPrefsSchema.safeParse(rawJson);
      return parsed.success ? normalizeEditorPrefs(parsed.data) : null;
    },
  });
}

export function useEditorPrefs(): EditorPrefsStore {
  const [prefs, setPrefs] = createSignal<EditorPrefs>(loadInitialEditorPrefs());
  onExternalSettingsReload(() => {
    setPrefs(loadInitialEditorPrefs());
  });
  const persist = (next: EditorPrefs): void => {
    setPrefs(next);
    saveZodPersisted(EDITOR_PREFS_CONFIG, next);
  };
  return {
    prefs,
    setPreset: (preset) => {
      persist({ ...prefs(), preset });
    },
    setCustomCommand: (customCommand) => {
      persist({ ...prefs(), customCommand });
    },
  };
}

let cachedStore: EditorPrefsStore | null = null;

export function getEditorPrefsStore(): EditorPrefsStore {
  if (cachedStore === null) {
    cachedStore = createRoot(() => useEditorPrefs());
  }
  return cachedStore;
}
