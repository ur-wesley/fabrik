import type { ResultAsync } from '@ur-wesley/ts-prelude/result';
import { GuiStateService } from './services.gen';
import type { UserSettings } from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/settingsfile/models.js';
import type {
  GuiBootstrapPayload,
  LegacyImportPayload,
} from '../../../bindings/github.com/ur-wesley/fabrik/gui/models.js';
import { callResult, requireNonNull, voidMock } from './runtime';

export type { GuiBootstrapPayload, LegacyImportPayload, UserSettings };

export const GUI_EVENT_SETTINGS_CHANGED = 'gui:settings-changed' as const;

export function createDefaultUserSettings(): UserSettings {
  return {
    appearance: {
      theme: 'system',
      accent: 'cobalt',
      dither: 'off',
      dither_strength: 0.35,
      reduce_transparency: false,
      reduce_motion: 'system',
      ligatures: true,
      density: 'default',
    },
    editor: { preset: 'auto', custom_command: '' },
    path_display: { style: 'unix' },
    notifications: {
      sounds_enabled: true,
      os_notifications_enabled: true,
      only_when_unfocused_sounds: false,
      only_when_unfocused_os: true,
      volume: 0.45,
      events: {
        inputRequired: { sound: true, os: true, preset: 'gentle-bell' },
        chatReady: { sound: true, os: true, preset: 'soft-chime' },
        jobReady: { sound: true, os: true, preset: 'warm-marimba' },
        errorAlert: { sound: false, os: false, preset: 'singing-bowl' },
      },
    },
    hotkeys: { overrides: {} },
    workflow: {
      default_mode: 'guided',
      type2_threshold: 70,
      auto_build_max_tasks: 3,
      countdown_sec: 5,
    },
    terminal: {
      font_size: 13,
      cursor_style: 'bar',
      cursor_blink: true,
      copy_on_select: false,
      scrollback: 10000,
      default_shell_id: '',
    },
    diff: {
      mode: 'unified',
      wrap: false,
      ignore_whitespace: false,
      line_diff_type: 'word-alt',
      show_file_tree: true,
    },
    git: {
      auto_commit_message: true,
    },
    models: {
      favorites: [],
      recents: [],
      thinking_map: {},
      build_queue: { provider: '', model: '' },
      wiki: { provider: 'opencode', model: '' },
      git_commit: { provider: 'opencode', model: '' },
    },
    graph: {
      background: 'dots',
      spacing: 24,
      intensity: 'medium',
      edge_style: 'curved',
      layout_direction: 'RIGHT',
      snap_to_grid: true,
      show_minimap: true,
      minimap_minimized: false,
      show_auto_links: true,
    },
    sync: {
      global: {
        enabled: false,
        dir: '',
        remote: '',
        branch: 'main',
        include: ['memory', 'canvas', 'flows'],
        auto_sync: false,
      },
    },
    chat_engine: {
      base_dir: '',
      binary_path: '',
    },
  };
}

const mockStateEntries = new Map<string, string>();
let mockSettings: UserSettings = createDefaultUserSettings();
let mockInitialized = false;

function mockBootstrapPayload(): GuiBootstrapPayload {
  return {
    settings: structuredClone(mockSettings),
    settings_path: 'AppData/io.w4y.fabrik/settings.toml',
    data_dir: 'AppData/io.w4y.fabrik',
    state_entries: Object.fromEntries(mockStateEntries.entries()),
    initialized: mockInitialized,
  };
}

export const guiStateApi = {
  guiBootstrap(): ResultAsync<GuiBootstrapPayload, Error> {
    return callResult<GuiBootstrapPayload>(
      async () => {
        const res = requireNonNull(await GuiStateService.Bootstrap(), 'Bootstrap');
        return {
          ...res,
          state_entries: res.state_entries ?? {},
        };
      },
      'GuiBootstrap',
      mockBootstrapPayload,
    );
  },

  guiGetSettings(): ResultAsync<UserSettings, Error> {
    return callResult<UserSettings>(
      async () => requireNonNull(await GuiStateService.GetSettings(), 'GetSettings'),
      'GuiGetSettings',
      () => structuredClone(mockSettings),
    );
  },

  guiSaveSettings(settings: UserSettings): ResultAsync<UserSettings, Error> {
    return callResult<UserSettings>(
      async () => requireNonNull(await GuiStateService.SaveSettings(settings), 'SaveSettings'),
      'GuiSaveSettings',
      () => {
        mockSettings = structuredClone(settings);
        mockInitialized = true;
        return structuredClone(mockSettings);
      },
    );
  },

  guiOpenSettingsFile(): ResultAsync<void, Error> {
    return callResult<void>(
      () => GuiStateService.OpenSettingsFile(),
      'GuiOpenSettingsFile',
      voidMock,
    );
  },

  guiRevealDataDir(): ResultAsync<void, Error> {
    return callResult<void>(() => GuiStateService.RevealDataDir(), 'GuiRevealDataDir', voidMock);
  },

  guiSetStateEntries(entries: Readonly<Record<string, string>>): ResultAsync<void, Error> {
    return callResult<void>(
      () => GuiStateService.SetStateEntries({ ...entries }),
      'GuiSetStateEntries',
      () => {
        for (const [k, v] of Object.entries(entries)) {
          mockStateEntries.set(k, v);
        }
        mockInitialized = true;
      },
    );
  },

  guiDeleteStateKeys(keys: readonly string[]): ResultAsync<void, Error> {
    return callResult<void>(
      () => GuiStateService.DeleteStateKeys([...keys]),
      'GuiDeleteStateKeys',
      () => {
        for (const k of keys) {
          mockStateEntries.delete(k);
        }
      },
    );
  },

  guiImportLegacy(payload: LegacyImportPayload): ResultAsync<GuiBootstrapPayload, Error> {
    return callResult<GuiBootstrapPayload>(
      async () => {
        const res = requireNonNull(
          await GuiStateService.ImportLegacyLocalStorage(payload),
          'ImportLegacyLocalStorage',
        );
        return {
          ...res,
          state_entries: res.state_entries ?? {},
        };
      },
      'GuiImportLegacy',
      () => {
        if (!mockInitialized) {
          if (payload.settings !== undefined && payload.settings !== null) {
            mockSettings = structuredClone(payload.settings);
          }
          for (const [k, v] of Object.entries(payload.state_entries ?? {})) {
            if (typeof v === 'string') {
              mockStateEntries.set(k, v);
            }
          }
          mockInitialized = true;
        }
        return mockBootstrapPayload();
      },
    );
  },
};
