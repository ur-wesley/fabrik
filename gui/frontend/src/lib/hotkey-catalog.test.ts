import { describe, expect, test } from 'bun:test';
import { LOOP_SCREENS, isScreen } from '../types/workspace';
import {
  DEFAULT_HOTKEYS,
  HOTKEY_DEFINITION_MAP,
  NAV_ACTION_FOR_SCREEN,
  SCREEN_FOR_NAV_ACTION,
} from './hotkey-catalog';

describe('ideas hotkeys', () => {
  test('registers nav.ideas as g d and maps the ideas screen', () => {
    const definition = HOTKEY_DEFINITION_MAP['nav.ideas'];
    expect(definition.defaultBinding).toBe('g d');
    expect(definition.label).toBe('Go to Ideas');
    expect(definition.group).toBe('Navigation');
    expect(definition.scope).toBe('global');
    expect(DEFAULT_HOTKEYS['nav.ideas']).toBe('g d');
    expect(NAV_ACTION_FOR_SCREEN.ideas).toBe('nav.ideas');
    expect(SCREEN_FOR_NAV_ACTION['nav.ideas']).toBe('ideas');
    expect(LOOP_SCREENS.includes('ideas')).toBe(true);
    expect(isScreen('ideas')).toBe(true);
  });

  test('registers ideas.togglePrivate as Mod+Shift+L', () => {
    const definition = HOTKEY_DEFINITION_MAP['ideas.togglePrivate'];
    expect(definition.defaultBinding).toBe('Mod+Shift+L');
    expect(definition.scope).toBe('global');
    expect(DEFAULT_HOTKEYS['ideas.togglePrivate']).toBe('Mod+Shift+L');
  });
});
