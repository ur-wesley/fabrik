import { z } from 'zod';
import type { UserSettings } from '../lib/api';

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
  appearance: z.object({
    theme: z.string(),
    accent: z.string().default('cobalt'),
    dither: z.string().default('off'),
    dither_strength: z.number().default(0.35),
    reduce_transparency: z.boolean().default(false),
    reduce_motion: z.string().default('system'),
    ligatures: z.boolean().default(true),
    density: z.string().default('default'),
  }),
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
  sync: z.object({
    global: z
      .object({
        enabled: z.boolean(),
        dir: z.string(),
        remote: z.string(),
        branch: z.string(),
        include: z.array(z.string()),
        auto_sync: z.boolean(),
      })
      .default({
        enabled: false,
        dir: '',
        remote: '',
        branch: 'main',
        include: ['memory', 'canvas', 'flows'],
        auto_sync: false,
      }),
  }),
  chat_engine: z
    .object({
      base_dir: z.string().default(''),
      binary_path: z.string().default(''),
    })
    .default({ base_dir: '', binary_path: '' }),
});

export function parseUserSettingsPayload(raw: unknown): UserSettings | null {
  const parsed = UserSettingsSchema.safeParse(raw);
  return parsed.success ? parsed.data : null;
}
