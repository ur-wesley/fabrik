import { describe, expect, test } from 'bun:test';
import {
  defaultNotificationPrefs,
  normalizeNotificationPrefs,
  useNotificationPrefs,
} from './notification-prefs';

describe('notification-prefs', () => {
  test('returns safe defaults when stored payload is missing or corrupt', () => {
    const defaults = defaultNotificationPrefs();
    expect(normalizeNotificationPrefs(null)).toEqual(defaults);
    expect(normalizeNotificationPrefs('bad')).toEqual(defaults);
    expect(
      normalizeNotificationPrefs({ volume: 99, events: { chatReady: { preset: 'bad' } } }),
    ).toEqual({
      ...defaults,
      volume: 1,
    });
  });

  test('preserves valid partial overrides while filling missing fields', () => {
    const normalized = normalizeNotificationPrefs({
      soundsEnabled: false,
      onlyWhenUnfocusedOS: false,
      volume: 0.25,
      events: {
        inputRequired: { sound: true, os: false, preset: 'whisper-chord' },
      },
    });

    expect(normalized.soundsEnabled).toBe(false);
    expect(normalized.onlyWhenUnfocusedOS).toBe(false);
    expect(normalized.volume).toBe(0.25);
    expect(normalized.events.inputRequired).toEqual({
      sound: true,
      os: false,
      preset: 'whisper-chord',
    });
    expect(normalized.events.jobReady.preset).toBe('warm-marimba');
  });

  test('store updates reactively and resets to defaults', () => {
    const store = useNotificationPrefs();
    store.resetDefaults();
    expect(store.prefs().soundsEnabled).toBe(true);

    store.toggleSounds();
    expect(store.prefs().soundsEnabled).toBe(false);

    store.updateEvent('errorAlert', { sound: true, preset: 'dewdrop' });
    expect(store.prefs().events.errorAlert).toEqual({
      sound: true,
      os: false,
      preset: 'dewdrop',
    });

    store.resetDefaults();
    expect(store.prefs()).toEqual(defaultNotificationPrefs());
  });
});
