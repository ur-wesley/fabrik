/**
 * Reactive preferences store for calm sounds and native desktop notifications.
 *
 * Persisted synchronously in `localStorage` via `src/core/storage.ts`.
 */

import { createRoot, createSignal } from 'solid-js';
import { z } from 'zod';
import { STORAGE_NOTIFICATION_PREFS_KEY } from '../core/constants';
import { onExternalSettingsReload } from '../core/gui-persistence';
import {
  loadZodPersistedOrLegacy,
  saveZodPersisted,
  type PersistenceConfig,
} from '../lib/decision-machine';
import { clampVolume, isCalmSoundId, type CalmSoundId } from '../lib/calm-sounds';

export type AlertEventKind = 'inputRequired' | 'chatReady' | 'jobReady' | 'errorAlert';

export const ALERT_EVENT_KINDS: readonly AlertEventKind[] = [
  'inputRequired',
  'chatReady',
  'jobReady',
  'errorAlert',
] as const;

export interface AlertEventConfig {
  readonly sound: boolean;
  readonly os: boolean;
  readonly preset: CalmSoundId;
}

export interface NotificationPrefs {
  readonly soundsEnabled: boolean;
  readonly osNotificationsEnabled: boolean;
  readonly onlyWhenUnfocusedSounds: boolean;
  readonly onlyWhenUnfocusedOS: boolean;
  readonly volume: number;
  readonly events: Readonly<Record<AlertEventKind, AlertEventConfig>>;
}

export interface AlertEventMeta {
  readonly kind: AlertEventKind;
  readonly label: string;
  readonly hint: string;
}

export const ALERT_EVENT_META: readonly AlertEventMeta[] = [
  {
    kind: 'inputRequired',
    label: 'Input required',
    hint: 'Permission prompts and interactive question cards in Chat',
  },
  {
    kind: 'chatReady',
    label: 'Chat reply ready',
    hint: 'ACP assistant turn finishes generating',
  },
  {
    kind: 'jobReady',
    label: 'Queue job finished',
    hint: 'Tracker build or verify job completes',
  },
  {
    kind: 'errorAlert',
    label: 'Errors & failed jobs',
    hint: 'Optional soft alert when a chat stream or queue job fails',
  },
] as const;

export function defaultNotificationPrefs(): NotificationPrefs {
  return {
    soundsEnabled: true,
    osNotificationsEnabled: true,
    onlyWhenUnfocusedSounds: false,
    onlyWhenUnfocusedOS: true,
    volume: 0.45,
    events: {
      inputRequired: { sound: true, os: true, preset: 'gentle-bell' },
      chatReady: { sound: true, os: true, preset: 'soft-chime' },
      jobReady: { sound: true, os: true, preset: 'warm-marimba' },
      errorAlert: { sound: false, os: false, preset: 'singing-bowl' },
    },
  };
}

const UnknownRecordSchema = z.record(z.string(), z.unknown());

function normalizeEventConfig(raw: unknown, fallback: AlertEventConfig): AlertEventConfig {
  const parsed = UnknownRecordSchema.safeParse(raw);
  if (!parsed.success) {
    return fallback;
  }
  const rec = parsed.data;
  return {
    sound: typeof rec['sound'] === 'boolean' ? rec['sound'] : fallback.sound,
    os: typeof rec['os'] === 'boolean' ? rec['os'] : fallback.os,
    preset: isCalmSoundId(rec['preset']) ? rec['preset'] : fallback.preset,
  };
}

export function normalizeNotificationPrefs(raw: unknown): NotificationPrefs {
  const defaults = defaultNotificationPrefs();
  const parsed = UnknownRecordSchema.safeParse(raw);
  if (!parsed.success) {
    return defaults;
  }
  const rec = parsed.data;
  const parsedEvents = UnknownRecordSchema.safeParse(rec['events']);
  const rawEvents = parsedEvents.success ? parsedEvents.data : {};

  return {
    soundsEnabled:
      typeof rec['soundsEnabled'] === 'boolean' ? rec['soundsEnabled'] : defaults.soundsEnabled,
    osNotificationsEnabled:
      typeof rec['osNotificationsEnabled'] === 'boolean'
        ? rec['osNotificationsEnabled']
        : defaults.osNotificationsEnabled,
    onlyWhenUnfocusedSounds:
      typeof rec['onlyWhenUnfocusedSounds'] === 'boolean'
        ? rec['onlyWhenUnfocusedSounds']
        : defaults.onlyWhenUnfocusedSounds,
    onlyWhenUnfocusedOS:
      typeof rec['onlyWhenUnfocusedOS'] === 'boolean'
        ? rec['onlyWhenUnfocusedOS']
        : defaults.onlyWhenUnfocusedOS,
    volume: typeof rec['volume'] === 'number' ? clampVolume(rec['volume']) : defaults.volume,
    events: {
      inputRequired: normalizeEventConfig(
        rawEvents['inputRequired'],
        defaults.events.inputRequired,
      ),
      chatReady: normalizeEventConfig(rawEvents['chatReady'], defaults.events.chatReady),
      jobReady: normalizeEventConfig(rawEvents['jobReady'], defaults.events.jobReady),
      errorAlert: normalizeEventConfig(rawEvents['errorAlert'], defaults.events.errorAlert),
    },
  };
}

export interface NotificationPrefsStore {
  readonly prefs: () => NotificationPrefs;
  readonly setSoundsEnabled: (value: boolean) => void;
  readonly toggleSounds: () => void;
  readonly setOsNotificationsEnabled: (value: boolean) => void;
  readonly setOnlyWhenUnfocusedSounds: (value: boolean) => void;
  readonly setOnlyWhenUnfocusedOS: (value: boolean) => void;
  readonly setVolume: (value: number) => void;
  readonly updateEvent: (kind: AlertEventKind, patch: Partial<AlertEventConfig>) => void;
  readonly resetDefaults: () => void;
}

const CalmSoundSchema = z.custom<CalmSoundId>((val) => isCalmSoundId(val));

const AlertEventConfigSchema = z.object({
  sound: z.boolean(),
  os: z.boolean(),
  preset: CalmSoundSchema,
});

const NotificationPrefsSchema = z.object({
  soundsEnabled: z.boolean(),
  osNotificationsEnabled: z.boolean(),
  onlyWhenUnfocusedSounds: z.boolean(),
  onlyWhenUnfocusedOS: z.boolean(),
  volume: z.number().finite().min(0).max(1),
  events: z.object({
    inputRequired: AlertEventConfigSchema,
    chatReady: AlertEventConfigSchema,
    jobReady: AlertEventConfigSchema,
    errorAlert: AlertEventConfigSchema,
  }),
});

const NOTIFICATION_PREFS_CONFIG: PersistenceConfig<'ready', NotificationPrefs> = {
  storageKey: STORAGE_NOTIFICATION_PREFS_KEY,
  version: 1,
  statusSchema: z.literal('ready'),
  contextSchema: NotificationPrefsSchema,
};

function loadInitialNotificationPrefs(): NotificationPrefs {
  return loadZodPersistedOrLegacy({
    config: NOTIFICATION_PREFS_CONFIG,
    fallback: defaultNotificationPrefs,
    parseLegacy: (raw) => normalizeNotificationPrefs(raw),
  });
}

function createPrefsStoreInner(): NotificationPrefsStore {
  const [prefs, setPrefsSignal] = createSignal<NotificationPrefs>(loadInitialNotificationPrefs());
  onExternalSettingsReload(() => {
    setPrefsSignal(loadInitialNotificationPrefs());
  });

  const commit = (updater: (prev: NotificationPrefs) => NotificationPrefs): void => {
    setPrefsSignal((prev) => {
      const next = normalizeNotificationPrefs(updater(prev));
      saveZodPersisted(NOTIFICATION_PREFS_CONFIG, next);
      return next;
    });
  };

  return {
    prefs,
    setSoundsEnabled(value: boolean) {
      commit((prev) => ({ ...prev, soundsEnabled: value }));
    },
    toggleSounds() {
      commit((prev) => ({ ...prev, soundsEnabled: !prev.soundsEnabled }));
    },
    setOsNotificationsEnabled(value: boolean) {
      commit((prev) => ({ ...prev, osNotificationsEnabled: value }));
    },
    setOnlyWhenUnfocusedSounds(value: boolean) {
      commit((prev) => ({ ...prev, onlyWhenUnfocusedSounds: value }));
    },
    setOnlyWhenUnfocusedOS(value: boolean) {
      commit((prev) => ({ ...prev, onlyWhenUnfocusedOS: value }));
    },
    setVolume(value: number) {
      commit((prev) => ({ ...prev, volume: clampVolume(value) }));
    },
    updateEvent(kind: AlertEventKind, patch: Partial<AlertEventConfig>) {
      commit((prev) => ({
        ...prev,
        events: {
          ...prev.events,
          [kind]: {
            ...prev.events[kind],
            ...patch,
          },
        },
      }));
    },
    resetDefaults() {
      const next = defaultNotificationPrefs();
      saveZodPersisted(NOTIFICATION_PREFS_CONFIG, next);
      setPrefsSignal(next);
    },
  };
}

let sharedStore: NotificationPrefsStore | null = null;

export function useNotificationPrefs(): NotificationPrefsStore {
  if (sharedStore === null) {
    sharedStore = createRoot(() => createPrefsStoreInner());
  }
  return sharedStore;
}
