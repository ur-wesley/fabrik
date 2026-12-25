import { afterEach, describe, expect, test } from 'bun:test';
import { resetEnvRuntimeForTest, setActiveEnvForTest } from '../api/env-runtime';
import { EMBED_CONFIG_KEY } from '../embed';
import {
  STORAGE_T3_CHAT_LAST_PROJECT_KEY,
  STORAGE_T3_CHAT_LAST_THREAD_KEY,
  STORAGE_T3_CHAT_MODE_KEY,
} from '../../core/constants';
import { removeKey } from '../../core/storage';
import {
  activeChatSurfaceMode,
  clearChatSurfacePrefForTest,
  dismissT3ChatDefaultHint,
  isT3ChatEligible,
  lastT3Project,
  lastT3Thread,
  reloadT3ChatSettingsForTest,
  rememberT3Project,
  rememberT3Thread,
  resolveChatSurfaceMode,
  setChatSurfacePref,
  setT3GateState,
  shouldShowT3ChatDefaultHint,
  t3ChatDefaultHintDismissed,
} from './settings';

const testWindow = globalThis as unknown as { window: Record<string, unknown> };

function setDesktop(desktop: boolean): void {
  if (desktop) {
    Reflect.set(testWindow.window, '_wails', { environment: {} });
  } else {
    Reflect.deleteProperty(testWindow.window, '_wails');
  }
}

function setEmbedded(embedded: boolean): void {
  if (embedded) {
    Reflect.set(testWindow.window, EMBED_CONFIG_KEY, {
      host: 't3',
      v: 1,
      parentOrigins: ['t3code://app'],
    });
  } else {
    Reflect.deleteProperty(testWindow.window, EMBED_CONFIG_KEY);
  }
}

afterEach(() => {
  setDesktop(false);
  setEmbedded(false);
  resetEnvRuntimeForTest();
  setT3GateState(null);
  clearChatSurfacePrefForTest();
  removeKey('fabrik.t3chat.hintDismissed.v1');
  removeKey(STORAGE_T3_CHAT_LAST_THREAD_KEY);
  removeKey(STORAGE_T3_CHAT_LAST_PROJECT_KEY);
  window.localStorage.removeItem(STORAGE_T3_CHAT_MODE_KEY);
  reloadT3ChatSettingsForTest();
});

describe('resolveChatSurfaceMode', () => {
  test('T3 chat is the default when eligible unless the gate reported no web build', () => {
    expect(resolveChatSurfaceMode({ pref: null, eligible: true, gateState: null })).toBe('t3');
    expect(resolveChatSurfaceMode({ pref: null, eligible: true, gateState: 'ready' })).toBe('t3');
    expect(resolveChatSurfaceMode({ pref: null, eligible: true, gateState: 't3-stopped' })).toBe(
      't3',
    );
    expect(resolveChatSurfaceMode({ pref: null, eligible: true, gateState: 'no-web-build' })).toBe(
      'classic',
    );
  });

  test('explicit choice wins except where chat surfaces are unavailable', () => {
    expect(resolveChatSurfaceMode({ pref: 't3', eligible: true, gateState: 'no-web-build' })).toBe(
      't3',
    );
    expect(resolveChatSurfaceMode({ pref: 'classic', eligible: true, gateState: 'ready' })).toBe(
      'classic',
    );
    expect(resolveChatSurfaceMode({ pref: 't3', eligible: false, gateState: 'ready' })).toBe(
      'classic',
    );
  });
});

describe('isT3ChatEligible and remote fallback', () => {
  test('requires local desktop, not embedded', () => {
    setDesktop(true);
    expect(isT3ChatEligible()).toBe(true);
    setEmbedded(true);
    expect(isT3ChatEligible()).toBe(false);
    setEmbedded(false);
    setDesktop(false);
    expect(isT3ChatEligible()).toBe(false);
  });

  test('a Fabrik window nested in a frame is never eligible (nested window guard)', () => {
    setDesktop(true);
    const descriptor = Object.getOwnPropertyDescriptor(testWindow.window, 'parent');
    try {
      Object.defineProperty(testWindow.window, 'parent', { value: {}, configurable: true });
      expect(isT3ChatEligible()).toBe(false);
    } finally {
      if (descriptor !== undefined) {
        Object.defineProperty(testWindow.window, 'parent', descriptor);
      } else {
        Reflect.deleteProperty(testWindow.window, 'parent');
      }
    }
    expect(isT3ChatEligible()).toBe(true);
  });

  test('remote environments always resolve to classic even with an explicit T3 preference', () => {
    setDesktop(true);
    setChatSurfacePref('t3');
    expect(activeChatSurfaceMode()).toBe('t3');
    setActiveEnvForTest('remote-box');
    expect(isT3ChatEligible()).toBe(false);
    expect(activeChatSurfaceMode()).toBe('classic');
    setActiveEnvForTest('local');
    expect(activeChatSurfaceMode()).toBe('t3');
  });

  test('preference persists through storage reload', () => {
    setDesktop(true);
    setChatSurfacePref('classic');
    reloadT3ChatSettingsForTest();
    expect(activeChatSurfaceMode()).toBe('classic');
  });
});

describe('default no-web-build hint', () => {
  test('shows once for the default fallback and stays dismissed', () => {
    setDesktop(true);
    setT3GateState('no-web-build');
    expect(shouldShowT3ChatDefaultHint()).toBe(true);
    dismissT3ChatDefaultHint();
    expect(shouldShowT3ChatDefaultHint()).toBe(false);
    expect(t3ChatDefaultHintDismissed()).toBe(true);
    reloadT3ChatSettingsForTest();
    setT3GateState('no-web-build');
    expect(t3ChatDefaultHintDismissed()).toBe(true);
    expect(shouldShowT3ChatDefaultHint()).toBe(false);
  });

  test('an explicit choice suppresses the default hint', () => {
    setDesktop(true);
    setT3GateState('no-web-build');
    setChatSurfacePref('classic');
    expect(shouldShowT3ChatDefaultHint()).toBe(false);
  });
});

describe('start state restore', () => {
  test('last thread and project persist in storage and restore on reload', () => {
    rememberT3Thread('thread-7');
    rememberT3Project('C:\\Proj\\Alpha');
    reloadT3ChatSettingsForTest();
    expect(lastT3Thread()).toBe('thread-7');
    expect(lastT3Project()).toBe('C:\\Proj\\Alpha');
    expect(window.localStorage.getItem(STORAGE_T3_CHAT_LAST_THREAD_KEY)).toBe('thread-7');
  });

  test('clearing removes the stored value', () => {
    rememberT3Thread('thread-7');
    rememberT3Thread(null);
    reloadT3ChatSettingsForTest();
    expect(lastT3Thread()).toBeNull();
  });
});
