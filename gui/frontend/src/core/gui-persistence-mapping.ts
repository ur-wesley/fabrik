import { z } from 'zod';
import { createDefaultUserSettings, type UserSettings } from '../lib/api';
import {
  STORAGE_BUILD_QUEUE_PREFS_KEY,
  STORAGE_DIFF_PREFS_KEY,
  STORAGE_EDITOR_PREFS_KEY,
  STORAGE_GIT_AUTO_COMMIT_KEY,
  STORAGE_GIT_COMMIT_MODEL_PREFS_KEY,
  STORAGE_GRAPH_PREFS_KEY,
  STORAGE_HOTKEY_PREFS_KEY,
  STORAGE_MODEL_FAVORITES_KEY,
  STORAGE_MODEL_RECENTS_KEY,
  STORAGE_MODEL_THINKING_MAP_KEY,
  STORAGE_NOTIFICATION_PREFS_KEY,
  STORAGE_PATH_DISPLAY_PREFS_KEY,
  STORAGE_TERMINAL_PREFS_KEY,
  STORAGE_THEME_PREF_KEY,
  STORAGE_WIKI_MODEL_PREFS_KEY,
  STORAGE_WORKFLOW_PREFS_KEY,
} from './constants';

export const SETTINGS_KEYS: ReadonlySet<string> = new Set([
  STORAGE_THEME_PREF_KEY,
  STORAGE_EDITOR_PREFS_KEY,
  STORAGE_PATH_DISPLAY_PREFS_KEY,
  STORAGE_NOTIFICATION_PREFS_KEY,
  STORAGE_HOTKEY_PREFS_KEY,
  STORAGE_WORKFLOW_PREFS_KEY,
  STORAGE_TERMINAL_PREFS_KEY,
  STORAGE_DIFF_PREFS_KEY,
  STORAGE_GIT_AUTO_COMMIT_KEY,
  STORAGE_MODEL_FAVORITES_KEY,
  STORAGE_MODEL_RECENTS_KEY,
  STORAGE_MODEL_THINKING_MAP_KEY,
  STORAGE_BUILD_QUEUE_PREFS_KEY,
  STORAGE_WIKI_MODEL_PREFS_KEY,
  STORAGE_GIT_COMMIT_MODEL_PREFS_KEY,
  STORAGE_GRAPH_PREFS_KEY,
]);

const RecordSchema = z.record(z.string(), z.unknown());

function asRecord(value: unknown): Readonly<Record<string, unknown>> | null {
  const parsed = RecordSchema.safeParse(value);
  return parsed.success ? parsed.data : null;
}

function unwrapEnvelope(raw: string): unknown {
  try {
    const parsed: unknown = JSON.parse(raw);
    const rec = asRecord(parsed);
    if (rec !== null && 'version' in rec && 'context' in rec) {
      return rec['context'];
    }
    return parsed;
  } catch {
    return null;
  }
}

function wrapEnvelope(context: unknown, now = Date.now()): string {
  return JSON.stringify({
    version: 1,
    status: 'ready',
    context,
    savedAt: now,
  });
}

function strVal(v: unknown, fallback: string): string {
  return typeof v === 'string' ? v : fallback;
}

function boolVal(v: unknown, fallback: boolean): boolean {
  return typeof v === 'boolean' ? v : fallback;
}

function numVal(v: unknown, fallback: number): number {
  return typeof v === 'number' && Number.isFinite(v) ? v : fallback;
}

function strArr(v: unknown, fallback: readonly string[]): string[] {
  if (!Array.isArray(v)) {
    return [...fallback];
  }
  return v.filter((item): item is string => typeof item === 'string');
}

function strMap(
  v: unknown,
  fallback: Readonly<Record<string, string | undefined>> | null,
): Record<string, string> {
  const rec = asRecord(v);
  if (rec === null) {
    const out: Record<string, string> = {};
    for (const [k, val] of Object.entries(fallback ?? {})) {
      if (typeof val === 'string') {
        out[k] = val;
      }
    }
    return out;
  }
  const out: Record<string, string> = {};
  for (const [k, val] of Object.entries(rec)) {
    if (typeof val === 'string') {
      out[k] = val;
    }
  }
  return out;
}

function mergeNotificationSettings(
  cur: UserSettings['notifications'],
  rec: Readonly<Record<string, unknown>>,
): UserSettings['notifications'] {
  const eventsRec = asRecord(rec['events']);
  const mergedEvents = { ...cur.events };
  if (eventsRec !== null) {
    for (const kind of ['inputRequired', 'chatReady', 'jobReady', 'errorAlert']) {
      const evRec = asRecord(eventsRec[kind]);
      if (evRec === null) {
        continue;
      }
      const existing = mergedEvents[kind] ?? { sound: true, os: true, preset: 'soft-chime' };
      mergedEvents[kind] = {
        sound: boolVal(evRec['sound'], existing.sound),
        os: boolVal(evRec['os'], existing.os),
        preset: strVal(evRec['preset'], existing.preset),
      };
    }
  }
  return {
    sounds_enabled: boolVal(rec['soundsEnabled'], cur.sounds_enabled),
    os_notifications_enabled: boolVal(rec['osNotificationsEnabled'], cur.os_notifications_enabled),
    only_when_unfocused_sounds: boolVal(
      rec['onlyWhenUnfocusedSounds'],
      cur.only_when_unfocused_sounds,
    ),
    only_when_unfocused_os: boolVal(rec['onlyWhenUnfocusedOS'], cur.only_when_unfocused_os),
    volume: numVal(rec['volume'], cur.volume),
    events: mergedEvents,
  };
}

export function applyEntryToSettings(
  settings: UserSettings,
  key: string,
  raw: string,
): UserSettings {
  const next = structuredClone(settings);
  if (key === STORAGE_THEME_PREF_KEY) {
    next.appearance.theme = raw;
    return next;
  }
  if (key === STORAGE_GIT_AUTO_COMMIT_KEY) {
    next.git.auto_commit_message = raw !== 'false';
    return next;
  }
  const ctx = unwrapEnvelope(raw);
  const rec = asRecord(ctx);
  switch (key) {
    case STORAGE_EDITOR_PREFS_KEY:
      if (rec !== null) {
        next.editor = {
          preset: strVal(rec['preset'], next.editor.preset),
          custom_command: strVal(rec['customCommand'], next.editor.custom_command),
        };
      }
      return next;
    case STORAGE_PATH_DISPLAY_PREFS_KEY:
      if (rec !== null) {
        next.path_display = { style: strVal(rec['style'], next.path_display.style) };
      }
      return next;
    case STORAGE_NOTIFICATION_PREFS_KEY:
      if (rec !== null) {
        next.notifications = mergeNotificationSettings(next.notifications, rec);
      }
      return next;
    case STORAGE_HOTKEY_PREFS_KEY:
      if (rec !== null) {
        next.hotkeys = { overrides: strMap(rec['overrides'], next.hotkeys.overrides) };
      }
      return next;
    case STORAGE_WORKFLOW_PREFS_KEY:
      if (rec !== null) {
        next.workflow = {
          default_mode: strVal(rec['defaultMode'], next.workflow.default_mode),
          type2_threshold: numVal(rec['type2Threshold'], next.workflow.type2_threshold),
          auto_build_max_tasks: numVal(
            rec['autoBuildMaxTasks'],
            next.workflow.auto_build_max_tasks,
          ),
          countdown_sec: numVal(rec['countdownSec'], next.workflow.countdown_sec),
        };
      }
      return next;
    case STORAGE_TERMINAL_PREFS_KEY:
      if (rec !== null) {
        next.terminal = {
          font_size: numVal(rec['fontSize'], next.terminal.font_size),
          cursor_style: strVal(rec['cursorStyle'], next.terminal.cursor_style),
          cursor_blink: boolVal(rec['cursorBlink'], next.terminal.cursor_blink),
          copy_on_select: boolVal(rec['copyOnSelect'], next.terminal.copy_on_select),
          scrollback: numVal(rec['scrollback'], next.terminal.scrollback),
          default_shell_id: strVal(rec['defaultShellId'], next.terminal.default_shell_id),
        };
      }
      return next;
    case STORAGE_DIFF_PREFS_KEY:
      if (rec !== null) {
        next.diff = {
          mode: strVal(rec['mode'], next.diff.mode),
          wrap: boolVal(rec['wrap'], next.diff.wrap),
          ignore_whitespace: boolVal(rec['ignoreWhitespace'], next.diff.ignore_whitespace),
          line_diff_type: strVal(rec['lineDiffType'], next.diff.line_diff_type),
          show_file_tree: boolVal(rec['showFileTree'], next.diff.show_file_tree),
        };
      }
      return next;
    case STORAGE_MODEL_FAVORITES_KEY:
      next.models.favorites = strArr(ctx, next.models.favorites ?? []);
      return next;
    case STORAGE_MODEL_RECENTS_KEY:
      next.models.recents = strArr(ctx, next.models.recents ?? []);
      return next;
    case STORAGE_MODEL_THINKING_MAP_KEY:
      next.models.thinking_map = strMap(ctx, next.models.thinking_map);
      return next;
    case STORAGE_BUILD_QUEUE_PREFS_KEY:
      if (rec !== null) {
        next.models.build_queue = {
          provider: strVal(rec['provider'], next.models.build_queue.provider),
          model: strVal(rec['model'], next.models.build_queue.model),
        };
      }
      return next;
    case STORAGE_WIKI_MODEL_PREFS_KEY:
      if (rec !== null) {
        next.models.wiki = {
          provider: strVal(rec['provider'], next.models.wiki.provider),
          model: strVal(rec['model'], next.models.wiki.model),
        };
      }
      return next;
    case STORAGE_GIT_COMMIT_MODEL_PREFS_KEY:
      if (rec !== null) {
        next.models.git_commit = {
          provider: strVal(rec['provider'], next.models.git_commit.provider),
          model: strVal(rec['model'], next.models.git_commit.model),
        };
      }
      return next;
    case STORAGE_GRAPH_PREFS_KEY:
      if (rec !== null) {
        next.graph = {
          background: strVal(rec['background'], next.graph.background),
          spacing: numVal(rec['spacing'], next.graph.spacing),
          intensity: strVal(rec['intensity'], next.graph.intensity),
          edge_style: strVal(rec['edgeStyle'], next.graph.edge_style),
          layout_direction: strVal(rec['layoutDirection'], next.graph.layout_direction),
          snap_to_grid: boolVal(rec['snapToGrid'], next.graph.snap_to_grid),
          show_minimap: boolVal(rec['showMinimap'], next.graph.show_minimap),
          minimap_minimized: boolVal(rec['minimapMinimized'], next.graph.minimap_minimized),
          show_auto_links: boolVal(rec['showAutoLinks'], next.graph.show_auto_links),
        };
      }
      return next;
    default:
      return next;
  }
}

export function resetSettingKeyToDefault(settings: UserSettings, key: string): UserSettings {
  const def = createDefaultUserSettings();
  const next = structuredClone(settings);
  switch (key) {
    case STORAGE_THEME_PREF_KEY:
      next.appearance = def.appearance;
      break;
    case STORAGE_GIT_AUTO_COMMIT_KEY:
      next.git = def.git;
      break;
    case STORAGE_EDITOR_PREFS_KEY:
      next.editor = def.editor;
      break;
    case STORAGE_PATH_DISPLAY_PREFS_KEY:
      next.path_display = def.path_display;
      break;
    case STORAGE_NOTIFICATION_PREFS_KEY:
      next.notifications = def.notifications;
      break;
    case STORAGE_HOTKEY_PREFS_KEY:
      next.hotkeys = def.hotkeys;
      break;
    case STORAGE_WORKFLOW_PREFS_KEY:
      next.workflow = def.workflow;
      break;
    case STORAGE_TERMINAL_PREFS_KEY:
      next.terminal = def.terminal;
      break;
    case STORAGE_DIFF_PREFS_KEY:
      next.diff = def.diff;
      break;
    case STORAGE_MODEL_FAVORITES_KEY:
      next.models.favorites = def.models.favorites;
      break;
    case STORAGE_MODEL_RECENTS_KEY:
      next.models.recents = def.models.recents;
      break;
    case STORAGE_MODEL_THINKING_MAP_KEY:
      next.models.thinking_map = def.models.thinking_map;
      break;
    case STORAGE_BUILD_QUEUE_PREFS_KEY:
      next.models.build_queue = def.models.build_queue;
      break;
    case STORAGE_WIKI_MODEL_PREFS_KEY:
      next.models.wiki = def.models.wiki;
      break;
    case STORAGE_GIT_COMMIT_MODEL_PREFS_KEY:
      next.models.git_commit = def.models.git_commit;
      break;
    case STORAGE_GRAPH_PREFS_KEY:
      next.graph = def.graph;
      break;
  }
  return next;
}

export function populateCacheFromSettings(
  target: Map<string, string>,
  settings: UserSettings,
): void {
  const now = Date.now();
  target.set(STORAGE_THEME_PREF_KEY, settings.appearance.theme);
  target.set(STORAGE_GIT_AUTO_COMMIT_KEY, settings.git.auto_commit_message ? 'true' : 'false');
  target.set(
    STORAGE_EDITOR_PREFS_KEY,
    wrapEnvelope(
      { preset: settings.editor.preset, customCommand: settings.editor.custom_command },
      now,
    ),
  );
  target.set(
    STORAGE_PATH_DISPLAY_PREFS_KEY,
    wrapEnvelope({ style: settings.path_display.style }, now),
  );
  target.set(
    STORAGE_NOTIFICATION_PREFS_KEY,
    wrapEnvelope(
      {
        soundsEnabled: settings.notifications.sounds_enabled,
        osNotificationsEnabled: settings.notifications.os_notifications_enabled,
        onlyWhenUnfocusedSounds: settings.notifications.only_when_unfocused_sounds,
        onlyWhenUnfocusedOS: settings.notifications.only_when_unfocused_os,
        volume: settings.notifications.volume,
        events: settings.notifications.events ?? {},
      },
      now,
    ),
  );
  target.set(
    STORAGE_HOTKEY_PREFS_KEY,
    wrapEnvelope({ overrides: settings.hotkeys.overrides ?? {} }, now),
  );
  target.set(
    STORAGE_WORKFLOW_PREFS_KEY,
    wrapEnvelope(
      {
        defaultMode: settings.workflow.default_mode,
        type2Threshold: settings.workflow.type2_threshold,
        autoBuildMaxTasks: settings.workflow.auto_build_max_tasks,
        countdownSec: settings.workflow.countdown_sec,
      },
      now,
    ),
  );
  target.set(
    STORAGE_TERMINAL_PREFS_KEY,
    wrapEnvelope(
      {
        fontSize: settings.terminal.font_size,
        cursorStyle: settings.terminal.cursor_style,
        cursorBlink: settings.terminal.cursor_blink,
        copyOnSelect: settings.terminal.copy_on_select,
        scrollback: settings.terminal.scrollback,
        defaultShellId: settings.terminal.default_shell_id,
      },
      now,
    ),
  );
  target.set(
    STORAGE_DIFF_PREFS_KEY,
    wrapEnvelope(
      {
        mode: settings.diff.mode,
        wrap: settings.diff.wrap,
        ignoreWhitespace: settings.diff.ignore_whitespace,
        lineDiffType: settings.diff.line_diff_type,
        showFileTree: settings.diff.show_file_tree,
      },
      now,
    ),
  );
  target.set(STORAGE_MODEL_FAVORITES_KEY, wrapEnvelope(settings.models.favorites ?? [], now));
  target.set(STORAGE_MODEL_RECENTS_KEY, wrapEnvelope(settings.models.recents ?? [], now));
  target.set(STORAGE_MODEL_THINKING_MAP_KEY, wrapEnvelope(settings.models.thinking_map ?? {}, now));
  target.set(STORAGE_BUILD_QUEUE_PREFS_KEY, wrapEnvelope(settings.models.build_queue, now));
  target.set(STORAGE_WIKI_MODEL_PREFS_KEY, wrapEnvelope(settings.models.wiki, now));
  target.set(STORAGE_GIT_COMMIT_MODEL_PREFS_KEY, wrapEnvelope(settings.models.git_commit, now));
  target.set(
    STORAGE_GRAPH_PREFS_KEY,
    wrapEnvelope(
      {
        background: settings.graph.background,
        spacing: settings.graph.spacing,
        intensity: settings.graph.intensity,
        edgeStyle: settings.graph.edge_style,
        layoutDirection: settings.graph.layout_direction,
        snapToGrid: settings.graph.snap_to_grid,
        showMinimap: settings.graph.show_minimap,
        minimapMinimized: settings.graph.minimap_minimized,
        showAutoLinks: settings.graph.show_auto_links,
      },
      now,
    ),
  );
}

const AlertEventSchema = z.object({
  sound: z.boolean(),
  os: z.boolean(),
  preset: z.string(),
});

const ModelChoiceSchema = z.object({
  provider: z.string(),
  model: z.string(),
});

const UserSettingsSchema: z.ZodType<UserSettings> = z.object({
  appearance: z.object({ theme: z.string() }),
  editor: z.object({ preset: z.string(), custom_command: z.string() }),
  path_display: z.object({ style: z.string() }),
  notifications: z.object({
    sounds_enabled: z.boolean(),
    os_notifications_enabled: z.boolean(),
    only_when_unfocused_sounds: z.boolean(),
    only_when_unfocused_os: z.boolean(),
    volume: z.number(),
    events: z.record(z.string(), AlertEventSchema).nullable(),
  }),
  hotkeys: z.object({ overrides: z.record(z.string(), z.string()).nullable() }),
  workflow: z.object({
    default_mode: z.string(),
    type2_threshold: z.number(),
    auto_build_max_tasks: z.number(),
    countdown_sec: z.number(),
  }),
  terminal: z.object({
    font_size: z.number(),
    cursor_style: z.string(),
    cursor_blink: z.boolean(),
    copy_on_select: z.boolean(),
    scrollback: z.number(),
    default_shell_id: z.string(),
  }),
  diff: z.object({
    mode: z.string(),
    wrap: z.boolean(),
    ignore_whitespace: z.boolean(),
    line_diff_type: z.string(),
    show_file_tree: z.boolean(),
  }),
  git: z.object({ auto_commit_message: z.boolean() }),
  models: z.object({
    favorites: z.array(z.string()).nullable(),
    recents: z.array(z.string()).nullable(),
    thinking_map: z.record(z.string(), z.string()).nullable(),
    build_queue: ModelChoiceSchema,
    wiki: ModelChoiceSchema,
    git_commit: ModelChoiceSchema,
  }),
  graph: z.object({
    background: z.string(),
    spacing: z.number(),
    intensity: z.string(),
    edge_style: z.string(),
    layout_direction: z.string(),
    snap_to_grid: z.boolean(),
    show_minimap: z.boolean(),
    minimap_minimized: z.boolean(),
    show_auto_links: z.boolean(),
  }),
});

export function parseUserSettingsPayload(raw: unknown): UserSettings | null {
  const parsed = UserSettingsSchema.safeParse(raw);
  return parsed.success ? parsed.data : null;
}
