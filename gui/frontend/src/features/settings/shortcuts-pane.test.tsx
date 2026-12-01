import { afterEach, describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import { isMacPlatform } from '../../lib/hotkey-format';
import { isHotkeyRecording, setHotkeyRecording } from '../../lib/hotkeys';
import { resetHotkeyPrefsStoreForTest, useHotkeyPrefs } from '../../stores/hotkey-prefs';
import { ShortcutsPane } from './shortcuts-pane';

function dispatchKey(init: Partial<KeyboardEvent> & { readonly key: string }): void {
  const ev = new KeyboardEvent('keydown', {
    key: init.key,
    code: init.code ?? '',
    ctrlKey: init.ctrlKey ?? false,
    metaKey: init.metaKey ?? false,
    altKey: init.altKey ?? false,
    shiftKey: init.shiftKey ?? false,
    bubbles: true,
    cancelable: true,
  });
  window.dispatchEvent(ev);
  window.dispatchEvent(
    new KeyboardEvent('keyup', {
      key: init.key,
      code: init.code ?? '',
      bubbles: true,
      cancelable: true,
    }),
  );
  window.dispatchEvent(new window.Event('blur'));
}

describe('ShortcutsPane interactive recorder', () => {
  afterEach(() => {
    setHotkeyRecording(false);
    resetHotkeyPrefsStoreForTest();
    window.dispatchEvent(new window.Event('blur'));
  });

  test('filters, records chords and sequences, warns and resolves conflicts, clears, and resets', async () => {
    const store = useHotkeyPrefs();
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <ShortcutsPane />, host);

    try {
      expect(host.querySelector('[data-testid="settings-shortcuts"]')).not.toBeNull();

      // 1. Filter by action label
      const filterInput = host.querySelector<HTMLInputElement>(
        'input[aria-label="Filter shortcuts"]',
      );
      expect(filterInput).not.toBeNull();
      if (filterInput === null) return;

      filterInput.value = 'Command Palette';
      filterInput.dispatchEvent(new window.Event('input', { bubbles: true }));
      expect(
        host.querySelector('[data-testid="hotkey-record-workspace.commandPalette"]'),
      ).not.toBeNull();
      expect(host.querySelector('[data-testid="hotkey-record-workspace.dropDrawer"]')).toBeNull();

      // Clear filter
      filterInput.value = '';
      filterInput.dispatchEvent(new window.Event('input', { bubbles: true }));

      // 2. Live held-key preview & recording a custom chord for Command Palette
      const paletteBtn = host.querySelector<HTMLButtonElement>(
        '[data-testid="hotkey-record-workspace.commandPalette"]',
      );
      expect(paletteBtn).not.toBeNull();
      paletteBtn?.click();
      expect(isHotkeyRecording()).toBe(true);
      expect(paletteBtn?.textContent).toContain('Press keys…');

      // Hold Control -> live preview shows Ctrl+…
      window.dispatchEvent(
        new KeyboardEvent('keydown', { key: 'Control', ctrlKey: true, bubbles: true }),
      );
      await Promise.resolve();
      expect(paletteBtn?.textContent).toContain('Ctrl+…');

      // Also hold Shift -> live preview shows Ctrl+Shift+…
      window.dispatchEvent(
        new KeyboardEvent('keydown', {
          key: 'Shift',
          ctrlKey: true,
          shiftKey: true,
          bubbles: true,
        }),
      );
      await Promise.resolve();
      expect(paletteBtn?.textContent).toContain('Ctrl+Shift+…');

      // Release Shift -> reverts to Ctrl+…
      window.dispatchEvent(new KeyboardEvent('keyup', { key: 'Shift', bubbles: true }));
      await Promise.resolve();
      expect(paletteBtn?.textContent).toContain('Ctrl+…');

      // Release Control -> reverts to Press keys…
      window.dispatchEvent(new KeyboardEvent('keyup', { key: 'Control', bubbles: true }));
      await Promise.resolve();
      expect(paletteBtn?.textContent).toContain('Press keys…');

      dispatchKey({ key: 'k', code: 'KeyK', ctrlKey: true, altKey: true });
      await Promise.resolve();

      expect(isHotkeyRecording()).toBe(false);
      expect(store.bindingFor('workspace.commandPalette')).toBe('Ctrl+Alt+K');
      expect(paletteBtn?.textContent).toContain('Ctrl+Alt+K');
      expect(host.textContent).toContain('1 custom');

      // 3. Record a 2-key sequence (`g` then `z`) for nav.settings
      const settingsNavBtn = host.querySelector<HTMLButtonElement>(
        '[data-testid="hotkey-record-nav.settings"]',
      );
      settingsNavBtn?.click();
      dispatchKey({ key: 'g', code: 'KeyG' });
      await Promise.resolve();
      expect(settingsNavBtn?.textContent).toContain('g then …');

      dispatchKey({ key: 'z', code: 'KeyZ' });
      await Promise.resolve();
      expect(store.bindingFor('nav.settings')).toBe('g z');
      expect(settingsNavBtn?.textContent).toContain('g then z');

      // Verify fixed 3-slot grid controls prevent horizontal shifting across default, custom, and unbound rows
      const pickerControls = host.querySelector(
        '[data-testid="hotkey-controls-workspace.projectPicker"]',
      );
      const dropControls = host.querySelector(
        '[data-testid="hotkey-controls-workspace.dropDrawer"]',
      );
      expect(pickerControls?.children.length).toBe(3);
      expect(dropControls?.children.length).toBe(3);

      // 4. Trigger conflict by binding Drop drawer to Mod+P (conflicts with Toggle project picker)
      const dropBtn = host.querySelector<HTMLButtonElement>(
        '[data-testid="hotkey-record-workspace.dropDrawer"]',
      );
      dropBtn?.click();
      dispatchKey({
        key: 'p',
        code: 'KeyP',
        metaKey: isMacPlatform(),
        ctrlKey: !isMacPlatform(),
      });
      await Promise.resolve();

      expect(store.bindingFor('workspace.dropDrawer')).toBe('Mod+P');
      expect(host.textContent).toContain('Overlaps with Toggle project picker');
      expect(host.textContent).toContain('Overlap');
      expect(dropBtn?.className).toContain('border-warning');

      // Header overlap toggle button appears and filters to overlapping rows
      const overlapFilterBtn = host.querySelector<HTMLButtonElement>(
        '[data-testid="hotkey-filter-overlaps"]',
      );
      expect(overlapFilterBtn?.textContent).toContain('2 overlaps');
      overlapFilterBtn?.click();
      await Promise.resolve();
      expect(
        host.querySelector('[data-testid="hotkey-record-workspace.commandPalette"]'),
      ).toBeNull();
      expect(
        host.querySelector('[data-testid="hotkey-record-workspace.dropDrawer"]'),
      ).not.toBeNull();
      overlapFilterBtn?.click();
      await Promise.resolve();

      // Resolve conflict via "Unbind other" on Drop drawer's row
      const unbindOtherBtn = host.querySelector<HTMLButtonElement>(
        '[data-testid="hotkey-resolve-workspace.dropDrawer"]',
      );
      expect(unbindOtherBtn).not.toBeNull();
      unbindOtherBtn?.click();
      await Promise.resolve();

      expect(store.bindingFor('workspace.projectPicker')).toBe('');
      expect(
        host.querySelector('[data-testid="hotkey-record-workspace.projectPicker"]')?.textContent,
      ).toContain('Unbound');
      expect(pickerControls?.children.length).toBe(3);
      expect(host.querySelector('[data-testid="hotkey-filter-overlaps"]')).toBeNull();

      // 4b. Built-in overlap (binding Drop drawer to Ctrl+R overlaps built-in Reload app)
      dropBtn?.click();
      dispatchKey({ key: 'r', code: 'KeyR', ctrlKey: true });
      await Promise.resolve();
      expect(host.textContent).toContain('Overlaps built-in: Reload app');
      expect(host.querySelector('[data-testid="hotkey-filter-overlaps"]')?.textContent).toContain(
        '1 overlap',
      );

      // 5. Reset single action
      const resetPaletteBtn = host.querySelector<HTMLButtonElement>(
        'button[aria-label="Reset Toggle Command Palette"]',
      );
      resetPaletteBtn?.click();
      await Promise.resolve();
      expect(store.bindingFor('workspace.commandPalette')).toBe('Mod+K');

      // 6. Reset all
      const resetAllBtn = Array.from(host.querySelectorAll('button')).find(
        (b) => b.textContent?.trim() === 'Reset all',
      );
      expect(resetAllBtn).toBeDefined();
      resetAllBtn?.click();
      await Promise.resolve();
      expect(store.customizedCount()).toBe(0);
      expect(store.bindingFor('workspace.projectPicker')).toBe('Mod+P');
      expect(store.bindingFor('nav.settings')).toBe('g s');
    } finally {
      dispose();
      host.remove();
    }
  });
});
