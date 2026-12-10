import { describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import { hotkeyCapGroups, hotkeyModifierLabel } from '../../../lib/hotkey-display';
import { isMacPlatform } from '../../../lib/hotkey-format';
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

/** Icon classes of the decorative spans inside each `kbd`, in DOM order. */
function capIcons(host: HTMLElement): string[] {
  return Array.from(host.querySelectorAll('kbd span')).flatMap((el) =>
    Array.from(el.classList).filter((token) => token.startsWith('i-mdi-')),
  );
}

function mountCaps(combo: string): { host: HTMLElement; dispose: () => void } {
  return mount(() => <Kbd combo={combo} />);
}

function mountInline(combo: string): { host: HTMLElement; dispose: () => void } {
  return mount(() => <Kbd combo={combo} variant="inline" />);
}

describe('hotkey-format cap groups', () => {
  test('splits a chord into modifier and key tokens with platform glyphs', () => {
    expect(hotkeyCapGroups('Mod+Shift+P', { mac: false })).toEqual([['Ctrl', 'Shift', 'P']]);
    expect(hotkeyCapGroups('Mod+Shift+P', { mac: true })).toEqual([['⌘', '⇧', 'P']]);
  });

  test('renders arrows as glyphs and sequences as two groups', () => {
    expect(hotkeyCapGroups('Alt+ArrowLeft', { mac: false })).toEqual([['Alt', '←']]);
    expect(hotkeyCapGroups('g c')).toEqual([['g'], ['c']]);
  });

  test('resolves standalone navigation and action keys to glyphs', () => {
    expect(hotkeyCapGroups('ArrowUp')).toEqual([['↑']]);
    expect(hotkeyCapGroups('ArrowDown')).toEqual([['↓']]);
    expect(hotkeyCapGroups('ArrowLeft')).toEqual([['←']]);
    expect(hotkeyCapGroups('ArrowRight')).toEqual([['→']]);
    expect(hotkeyCapGroups('Up')).toEqual([['↑']]);
    expect(hotkeyCapGroups('Down')).toEqual([['↓']]);
    expect(hotkeyCapGroups('Left')).toEqual([['←']]);
    expect(hotkeyCapGroups('Right')).toEqual([['→']]);
    expect(hotkeyCapGroups('Enter')).toEqual([['↵']]);
    expect(hotkeyCapGroups('Return')).toEqual([['↵']]);
    expect(hotkeyCapGroups('Backspace')).toEqual([['Backspace']]);
    expect(hotkeyCapGroups('Tab')).toEqual([['Tab']]);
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

  test('cap variant renders MDI icons for navigation keys', () => {
    const arrows: readonly (readonly [string, string])[] = [
      ['ArrowUp', 'i-mdi-arrow-up'],
      ['ArrowDown', 'i-mdi-arrow-down'],
      ['ArrowLeft', 'i-mdi-arrow-left'],
      ['ArrowRight', 'i-mdi-arrow-right'],
    ];
    for (const [combo, iconClass] of arrows) {
      const { host, dispose } = mountCaps(combo);
      try {
        expect(host.textContent).toBe('');
        expect(capIcons(host)).toEqual([iconClass]);
        expect(host.querySelector('kbd span')?.getAttribute('aria-hidden')).toBe('true');
      } finally {
        dispose();
      }
    }
  });

  test('cap variant renders MDI icons for Enter, Backspace and Tab with labels', () => {
    const actionKeys: readonly (readonly [string, string, string])[] = [
      ['Enter', 'i-mdi-keyboard-return', 'Enter'],
      ['Backspace', 'i-mdi-keyboard-backspace', 'Backspace'],
      ['Tab', 'i-mdi-keyboard-tab', 'Tab'],
    ];
    for (const [combo, iconClass, label] of actionKeys) {
      const { host, dispose } = mountCaps(combo);
      try {
        expect(capIcons(host)).toEqual([iconClass]);
        expect(host.querySelector('kbd')?.getAttribute('aria-label')).toBe(label);
      } finally {
        dispose();
      }
    }
  });

  test('cap variant icons a modified arrow chord and keeps the modifier as text', () => {
    const { host, dispose } = mount(() => <Kbd combo="Alt+ArrowLeft" />);
    try {
      expect(caps(host)).toEqual(['Alt', '']);
      expect(capIcons(host)).toEqual(['i-mdi-arrow-left']);
      expect(host.querySelectorAll('kbd')[1]?.getAttribute('aria-label')).toBe('Left');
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
    const { host, dispose } = mountInline('Mod+P');
    try {
      const kbds = host.querySelectorAll('kbd');
      expect(kbds.length).toBe(1);
      expect(kbds[0]?.textContent).toBe(isMacPlatform() ? 'Cmd+P' : 'Ctrl+P');
      expect(capIcons(host)).toEqual([]);
    } finally {
      dispose();
    }
  });

  test('inline variant falls back to raw text for non-combo labels', () => {
    const { host, dispose } = mountInline('Esc');
    try {
      expect(host.querySelector('kbd')?.textContent).toBe('Esc');
    } finally {
      dispose();
    }
  });

  test('inline variant icons arrow keys in chords and standalone', () => {
    const cases: readonly (readonly [string, readonly string[], string])[] = [
      ['Alt+ArrowLeft', ['i-mdi-arrow-left'], 'Alt+Left'],
      ['Alt+Left', ['i-mdi-arrow-left'], 'Alt+Left'],
      ['ArrowUp', ['i-mdi-arrow-up'], 'Up'],
      ['Enter', ['i-mdi-keyboard-return'], 'Enter'],
      ['Shift+Enter', ['i-mdi-keyboard-return'], 'Shift+Enter'],
      ['Backspace', ['i-mdi-keyboard-backspace'], 'Backspace'],
    ];
    for (const [combo, iconClasses, label] of cases) {
      const { host, dispose } = mountInline(combo);
      try {
        const kbd = host.querySelector('kbd');
        expect(capIcons(host)).toEqual([...iconClasses]);
        expect(kbd?.getAttribute('aria-label')).toBe(label);
        expect(kbd?.className).toContain('inline-flex');
      } finally {
        dispose();
      }
    }
  });

  test('inline variant keeps plain text combos readable', () => {
    const { host, dispose } = mountInline('Shift+Enter');
    try {
      expect(host.textContent).toBe('Shift+');
    } finally {
      dispose();
    }
  });

  test('renders nothing for an empty combo', () => {
    const { host, dispose } = mount(() => <Kbd combo="" />);
    try {
      expect(host.querySelectorAll('kbd').length).toBe(0);
    } finally {
      dispose();
    }
  });
});
