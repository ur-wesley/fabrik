import { afterEach, beforeEach, describe, expect, spyOn, test } from 'bun:test';
import { render } from 'solid-js/web';
import { removeKey } from '../../core/storage';
import { resetEnvRuntimeForTest, setActiveEnvForTest } from '../../lib/api/env-runtime';
import { chatGateApi } from '../../lib/t3-chat/api';
import {
  clearChatSurfacePrefForTest,
  reloadT3ChatSettingsForTest,
  setT3GateState,
  t3ChatDefaultHintDismissed,
} from '../../lib/t3-chat/settings';
import { resetT3ChatStoreForTest, setT3GateStatusForTest } from '../../lib/t3-chat/store';
import { SettingsSearchProvider } from './settings-highlight';
import { T3ChatSettingsRows } from './t3-chat-settings-rows';
import { T3ChatDefaultHint } from '../t3-chat/t3-chat-default-hint';

const testWindow = globalThis as unknown as { window: Record<string, unknown> };
const flush = (): Promise<void> => new Promise((resolve) => setTimeout(resolve, 0));

function byTestId(host: ParentNode, id: string): HTMLElement | null {
  return host.querySelector<HTMLElement>(`[data-testid="${id}"]`);
}

function mountRows() {
  const host = document.createElement('div');
  document.body.appendChild(host);
  const dispose = render(
    () => (
      <SettingsSearchProvider>
        <T3ChatDefaultHint />
        <T3ChatSettingsRows />
      </SettingsSearchProvider>
    ),
    host,
  );
  return {
    host,
    dispose() {
      dispose();
      host.remove();
    },
  };
}

beforeEach(() => {
  Reflect.set(testWindow.window, '_wails', { environment: {} });
  clearChatSurfacePrefForTest();
  removeKey('fabrik.t3chat.hintDismissed.v1');
  reloadT3ChatSettingsForTest();
  resetT3ChatStoreForTest();
  setT3GateState(null);
});

afterEach(() => {
  Reflect.deleteProperty(testWindow.window, '_wails');
  resetEnvRuntimeForTest();
  clearChatSurfacePrefForTest();
  removeKey('fabrik.t3chat.hintDismissed.v1');
  reloadT3ChatSettingsForTest();
  resetT3ChatStoreForTest();
  setT3GateState(null);
});

describe('T3 chat settings rows', () => {
  test('no-web-build defaults to Classic and shows one dismissible app hint', async () => {
    const s = spyOn(chatGateApi, 'status').mockResolvedValue({
      state: 'no-web-build',
      message: '',
      t3Version: '',
      webVersion: '',
    });
    const h = mountRows();
    try {
      await flush();
      expect(byTestId(h.host, 't3-chat-default-classic-note')).not.toBeNull();
      expect(byTestId(h.host, 't3-chat-default-hint')).not.toBeNull();
      byTestId(h.host, 't3-chat-default-hint-dismiss')?.click();
      await flush();
      expect(byTestId(h.host, 't3-chat-default-hint')).toBeNull();
      expect(t3ChatDefaultHintDismissed()).toBe(true);
      // Reloaded settings keep the hint dismissed.
      reloadT3ChatSettingsForTest();
      setT3GateStatusForTest({
        state: 'no-web-build',
        message: '',
        t3Version: '',
        webVersion: '',
      });
      expect(byTestId(h.host, 't3-chat-default-hint')).toBeNull();
      expect(t3ChatDefaultHintDismissed()).toBe(true);
    } finally {
      s.mockRestore();
      h.dispose();
    }
  });

  test('remote environments show Classic as forced and no hint', async () => {
    setActiveEnvForTest('remote-box');
    setT3GateStatusForTest({ state: 'no-web-build', message: '', t3Version: '', webVersion: '' });
    const h = mountRows();
    try {
      await flush();
      expect(byTestId(h.host, 't3-chat-remote-note')?.textContent).toContain('Remote');
      expect(byTestId(h.host, 't3-chat-default-hint')).toBeNull();
    } finally {
      h.dispose();
    }
  });

  test('web build folder is saved for the Go gate and read back from its status', async () => {
    setT3GateStatusForTest({ state: 'ready', message: '', t3Version: '', webVersion: '' });
    const save = spyOn(chatGateApi, 'setWebDir').mockResolvedValue(true);
    const read = spyOn(chatGateApi, 'status').mockResolvedValue({
      state: 'ready',
      message: '',
      t3Version: '',
      webVersion: '',
      webDir: 'C:\\T3\\apps\\web\\dist',
    });
    const h = mountRows();
    try {
      await flush();
      const input = byTestId(h.host, 't3-chat-web-dir') as HTMLInputElement | null;
      expect(input).not.toBeNull();
      if (input === null) return;
      input.value = 'C:\\T3\\apps\\web\\dist';
      input.dispatchEvent(new Event('input', { bubbles: true }));
      await flush();
      byTestId(h.host, 't3-chat-web-dir-save')?.click();
      await flush();
      expect(save).toHaveBeenCalledWith('C:\\T3\\apps\\web\\dist');
      expect(input.value).toBe('C:\\T3\\apps\\web\\dist');
    } finally {
      save.mockRestore();
      read.mockRestore();
      h.dispose();
    }
  });
});
