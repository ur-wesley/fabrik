import { afterEach, describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import { isMacPlatform } from '../lib/hotkey-format';
import { getHotkeyPrefsStore, resetHotkeyPrefsStoreForTest } from '../stores/hotkey-prefs';
import { HotkeyKbd } from './hotkey-kbd';

const mod = (): string => (isMacPlatform() ? '⌘' : 'Ctrl');
const shift = (): string => (isMacPlatform() ? '⇧' : 'Shift');

function mount(view: () => unknown): { host: HTMLElement; dispose: () => void } {
  const host = document.createElement('div');
  document.body.appendChild(host);
  const dispose = render(view as () => never, host);
  return {
    host,
    dispose: () => {
      dispose();
      host.remove();
    },
  };
}

function caps(host: HTMLElement): string[] {
  return Array.from(host.querySelectorAll('kbd')).map((el) => el.textContent ?? '');
}

afterEach(() => {
  resetHotkeyPrefsStoreForTest();
});

describe('HotkeyKbd', () => {
  test('resolves the default and the user override from the hotkey store', () => {
    const store = getHotkeyPrefsStore();
    const { host, dispose } = mount(() => <HotkeyKbd hotkey="workspace.projectPicker" />);
    try {
      expect(caps(host)).toEqual([mod(), 'P']);
      store.setBinding('workspace.projectPicker', 'Mod+Shift+O');
      expect(caps(host)).toEqual([mod(), shift(), 'O']);
    } finally {
      dispose();
    }
  });

  test('renders nothing when the hotkey is unbound', () => {
    const store = getHotkeyPrefsStore();
    store.unbind('workspace.projectPicker');
    const { host, dispose } = mount(() => <HotkeyKbd hotkey="workspace.projectPicker" />);
    try {
      expect(host.querySelectorAll('kbd').length).toBe(0);
    } finally {
      dispose();
    }
  });
});
