import { afterEach, describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import { hotkeyCapGroups, hotkeyModifierLabel } from '../../../lib/hotkey-display';
import { isMacPlatform } from '../../../lib/hotkey-format';
import { getHotkeyPrefsStore, resetHotkeyPrefsStoreForTest } from '../../../stores/hotkey-prefs';
import { Kbd } from './kbd';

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

describe('hotkey-format cap groups', () => {
  test('splits a chord into modifier and key tokens with platform glyphs', () => {
    expect(hotkeyCapGroups('Mod+Shift+P', { mac: false })).toEqual([['Ctrl', 'Shift', 'P']]);
    expect(hotkeyCapGroups('Mod+Shift+P', { mac: true })).toEqual([['⌘', '⇧', 'P']]);
  });

  test('renders arrows as glyphs and sequences as two groups', () => {
    expect(hotkeyCapGroups('Alt+ArrowLeft', { mac: false })).toEqual([['Alt', '←']]);
    expect(hotkeyCapGroups('g c')).toEqual([['g'], ['c']]);
  });

  test('keeps unparseable text as one raw cap', () => {
    expect(hotkeyCapGroups('Esc')).toEqual([['Esc']]);
    expect(hotkeyModifierLabel({ mac: true })).toBe('Cmd');
  });
});

describe('Kbd', () => {
  test('cap variant renders one kbd per key', () => {
    const { host, dispose } = mount(() => <Kbd combo="Mod+Shift+P" />);
    try {
      expect(caps(host)).toEqual([mod(), shift(), 'P']);
      expect(host.querySelector('kbd')?.className).toContain('rounded-control');
    } finally {
      dispose();
    }
  });

  test('sequence combos show a "then" separator', () => {
    const { host, dispose } = mount(() => <Kbd combo="g c" />);
    try {
      expect(caps(host)).toEqual(['g', 'c']);
      expect(host.textContent).toContain('then');
    } finally {
      dispose();
    }
  });

  test('inline variant renders a single kbd with the formatted label', () => {
    const { host, dispose } = mount(() => <Kbd combo="Mod+P" variant="inline" />);
    try {
      const kbds = host.querySelectorAll('kbd');
      expect(kbds.length).toBe(1);
      expect(kbds[0]?.textContent).toBe(isMacPlatform() ? 'Cmd+P' : 'Ctrl+P');
    } finally {
      dispose();
    }
  });

  test('inline variant falls back to raw text for non-combo labels', () => {
    const { host, dispose } = mount(() => <Kbd combo="Esc" variant="inline" />);
    try {
      expect(host.querySelector('kbd')?.textContent).toBe('Esc');
    } finally {
      dispose();
    }
  });

  test('hotkey prop resolves the default and the user override', () => {
    const store = getHotkeyPrefsStore();
    const { host, dispose } = mount(() => <Kbd hotkey="workspace.projectPicker" />);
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
    const { host, dispose } = mount(() => <Kbd hotkey="workspace.projectPicker" />);
    try {
      expect(host.querySelectorAll('kbd').length).toBe(0);
    } finally {
      dispose();
    }
  });
});
