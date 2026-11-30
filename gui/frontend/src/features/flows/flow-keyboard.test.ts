import { describe, expect, test } from 'bun:test';
import { claimFlowDuplicateShortcut } from './flow-keyboard';

function fakeKey(key: string, mods: { ctrlKey?: boolean; metaKey?: boolean } = {}) {
  const calls: string[] = [];
  return {
    calls,
    event: {
      key,
      ctrlKey: mods.ctrlKey ?? false,
      metaKey: mods.metaKey ?? false,
      preventDefault: () => calls.push('preventDefault'),
      stopImmediatePropagation: () => calls.push('stopImmediatePropagation'),
    },
  };
}

describe('claimFlowDuplicateShortcut', () => {
  test('claims Ctrl+D only when a flow node is selected', () => {
    const selected = fakeKey('d', { ctrlKey: true });
    expect(claimFlowDuplicateShortcut(selected.event, 'n_1')).toBe(true);
    expect(selected.calls).toEqual(['preventDefault', 'stopImmediatePropagation']);

    const none = fakeKey('d', { ctrlKey: true });
    expect(claimFlowDuplicateShortcut(none.event, null)).toBe(false);
    expect(none.calls).toEqual([]);
  });

  test('ignores other keys and modifier-free presses', () => {
    expect(claimFlowDuplicateShortcut(fakeKey('x', { ctrlKey: true }).event, 'n_1')).toBe(false);
    expect(claimFlowDuplicateShortcut(fakeKey('d').event, 'n_1')).toBe(false);
  });

  test('a claimed event stops the bubble-phase window listener (global Mod+D)', () => {
    const globalHandler = (): void => {
      seen.push('global');
    };
    const seen: string[] = [];
    const flowsHandler = (e: KeyboardEvent) => {
      if (claimFlowDuplicateShortcut(e, 'n_1')) seen.push('flows');
    };
    window.addEventListener('keydown', globalHandler);
    window.addEventListener('keydown', flowsHandler, true);
    try {
      document.body.dispatchEvent(
        new KeyboardEvent('keydown', { key: 'd', ctrlKey: true, bubbles: true, cancelable: true }),
      );
    } finally {
      window.removeEventListener('keydown', globalHandler);
      window.removeEventListener('keydown', flowsHandler, true);
    }
    expect(seen).toEqual(['flows']);
  });
});
