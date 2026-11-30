import { describe, expect, test } from 'bun:test';
import { createRoot } from 'solid-js';
import {
  activeTabScope,
  createTabHotkeys,
  hasActiveTabScope,
  isDeepestTabScope,
  slotToIndex,
  stepIndex,
} from './tab-hotkeys';

function pressCombo(
  keys: readonly {
    readonly key: string;
    readonly ctrlKey?: boolean;
    readonly shiftKey?: boolean;
    readonly altKey?: boolean;
    readonly metaKey?: boolean;
  }[],
): KeyboardEvent | null {
  let lastEvent: KeyboardEvent | null = null;
  for (const spec of keys) {
    const ev = new KeyboardEvent('keydown', {
      key: spec.key,
      ctrlKey: spec.ctrlKey ?? false,
      shiftKey: spec.shiftKey ?? false,
      altKey: spec.altKey ?? false,
      metaKey: spec.metaKey ?? false,
      bubbles: true,
      cancelable: true,
    });
    window.dispatchEvent(ev);
    lastEvent = ev;
  }
  for (let i = keys.length - 1; i >= 0; i--) {
    const spec = keys[i];
    if (spec !== undefined) {
      window.dispatchEvent(
        new KeyboardEvent('keyup', {
          key: spec.key,
          bubbles: true,
          cancelable: true,
        }),
      );
    }
  }
  return lastEvent;
}

describe('tab-hotkeys', () => {
  test('stepIndex wraps around and slotToIndex clamps slot 8 to last', () => {
    expect(stepIndex(0, 3, 1)).toBe(1);
    expect(stepIndex(2, 3, 1)).toBe(0);
    expect(stepIndex(0, 3, -1)).toBe(2);
    expect(stepIndex(-1, 3, -1)).toBe(2);
    expect(stepIndex(0, 0, 1)).toBe(-1);

    expect(slotToIndex(1, 4)).toBe(0);
    expect(slotToIndex(4, 4)).toBe(3);
    expect(slotToIndex(5, 4)).toBe(-1);
    expect(slotToIndex(8, 4)).toBe(3);
    expect(slotToIndex(8, 12)).toBe(11);
    expect(slotToIndex(1, 0)).toBe(-1);
  });

  test('resolves deepest nested data-tab-scope and blocks non-modal scopes behind dialogs', () => {
    const sidebar = document.createElement('div');
    sidebar.setAttribute('data-tab-scope', 'right-workbench');
    sidebar.tabIndex = -1;

    const terminal = document.createElement('div');
    terminal.setAttribute('data-tab-scope', 'terminal');
    terminal.tabIndex = -1;

    sidebar.appendChild(terminal);
    document.body.appendChild(sidebar);

    try {
      sidebar.focus();
      expect(activeTabScope()).toBe('right-workbench');
      expect(isDeepestTabScope('right-workbench')).toBe(true);
      expect(isDeepestTabScope('terminal')).toBe(false);
      expect(hasActiveTabScope()).toBe(true);

      terminal.focus();
      expect(activeTabScope()).toBe('terminal');
      expect(isDeepestTabScope('terminal')).toBe(true);
      expect(isDeepestTabScope('right-workbench')).toBe(false);

      const dialog = document.createElement('div');
      dialog.setAttribute('role', 'dialog');
      const modalTabs = document.createElement('div');
      modalTabs.setAttribute('data-tab-scope', 'ticket-editor');
      modalTabs.tabIndex = -1;
      dialog.appendChild(modalTabs);
      document.body.appendChild(dialog);

      try {
        modalTabs.focus();
        expect(isDeepestTabScope('ticket-editor')).toBe(false);
        expect(isDeepestTabScope('ticket-editor', null, { allowInDialog: true })).toBe(true);
      } finally {
        dialog.remove();
      }
    } finally {
      sidebar.remove();
    }
  });

  test('routes terminal-emulator hotkeys vs browser hotkeys without leaking bare Ctrl+W', () => {
    const sidebar = document.createElement('div');
    sidebar.setAttribute('data-tab-scope', 'right-workbench');
    sidebar.tabIndex = -1;

    const terminal = document.createElement('div');
    terminal.setAttribute('data-tab-scope', 'terminal');
    terminal.tabIndex = -1;

    sidebar.appendChild(terminal);
    document.body.appendChild(sidebar);

    const events: string[] = [];
    const dispose = createRoot((d) => {
      createTabHotkeys({
        mode: 'terminal',
        isEnabled: () => isDeepestTabScope('terminal'),
        onNewTab: () => events.push('term:new'),
        onCloseTab: () => events.push('term:close'),
        onStepTab: (delta) => events.push(`term:step:${delta}`),
        onSelectSlot: (slot) => events.push(`term:slot:${slot}`),
      });
      createTabHotkeys({
        mode: 'browser',
        isEnabled: () => isDeepestTabScope('right-workbench'),
        onCloseTab: () => events.push('rws:close'),
        onStepTab: (delta) => events.push(`rws:step:${delta}`),
        onSelectSlot: (slot) => events.push(`rws:slot:${slot}`),
      });
      createTabHotkeys({
        mode: 'browser',
        isEnabled: () => !hasActiveTabScope(),
        onCloseTab: () => events.push('proj:close'),
        onStepTab: (delta) => events.push(`proj:step:${delta}`),
      });
      return d;
    });

    try {
      terminal.focus();
      pressCombo([
        { key: 'Control', ctrlKey: true },
        { key: 'Shift', ctrlKey: true, shiftKey: true },
        { key: 'T', ctrlKey: true, shiftKey: true },
      ]);
      pressCombo([
        { key: 'Control', ctrlKey: true },
        { key: 'Shift', ctrlKey: true, shiftKey: true },
        { key: 'W', ctrlKey: true, shiftKey: true },
      ]);
      pressCombo([
        { key: 'Control', ctrlKey: true },
        { key: 'Tab', ctrlKey: true },
      ]);
      pressCombo([
        { key: 'Alt', altKey: true },
        { key: '2', altKey: true },
      ]);
      // Bare Ctrl+W while terminal is focused must NOT trigger rws:close or proj:close.
      const bareCtrlW = pressCombo([
        { key: 'Control', ctrlKey: true },
        { key: 'w', ctrlKey: true },
      ]);
      expect(bareCtrlW?.defaultPrevented).toBe(false);
      expect(events).toEqual(['term:new', 'term:close', 'term:step:1', 'term:slot:2']);

      events.length = 0;
      sidebar.focus();
      pressCombo([
        { key: 'Control', ctrlKey: true },
        { key: 'Tab', ctrlKey: true },
      ]);
      pressCombo([
        { key: 'Control', ctrlKey: true },
        { key: '3', ctrlKey: true },
      ]);
      pressCombo([
        { key: 'Control', ctrlKey: true },
        { key: 'w', ctrlKey: true },
      ]);
      expect(events).toEqual(['rws:step:1', 'rws:slot:3', 'rws:close']);

      events.length = 0;
      sidebar.blur();
      document.body.focus();
      pressCombo([
        { key: 'Control', ctrlKey: true },
        { key: 'w', ctrlKey: true },
      ]);
      expect(events).toEqual(['proj:close']);
    } finally {
      dispose();
      sidebar.remove();
    }
  });
});
