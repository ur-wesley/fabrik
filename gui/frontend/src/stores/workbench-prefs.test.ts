import { describe, expect, test } from 'bun:test';
import { getWorkbenchScreenPolicy } from './workbench-prefs';
import type { TerminalDockPlacement } from '../types/terminal';

/** Mirrors the mount guards: bottom dock renders only on 'bottom', right sidebar only on 'right'. */
function terminalMounts(placement: TerminalDockPlacement): {
  readonly bottomDock: boolean;
  readonly rightSidebar: boolean;
  readonly chatWorkbench: boolean;
} {
  const effective = placement ?? 'bottom';
  return {
    bottomDock: effective === 'bottom',
    rightSidebar: effective === 'right',
    chatWorkbench: effective === 'chat',
  };
}

describe('workbench single-mount policy', () => {
  test('right workbench sidebar stays disabled on the chats screen', () => {
    expect(getWorkbenchScreenPolicy('chats').enabled).toBe(false);
    expect(getWorkbenchScreenPolicy('chats').allowedTabs).toEqual([]);
  });

  test("'chat' terminal placement mounts exactly one surface (the chat workbench)", () => {
    expect(terminalMounts('chat')).toEqual({
      bottomDock: false,
      rightSidebar: false,
      chatWorkbench: true,
    });
    expect(terminalMounts('bottom').bottomDock).toBe(true);
    expect(terminalMounts('right').rightSidebar).toBe(true);
    for (const placement of ['bottom', 'right', 'chat'] as const) {
      const mounts = terminalMounts(placement);
      const active = [mounts.bottomDock, mounts.rightSidebar, mounts.chatWorkbench].filter(
        Boolean,
      ).length;
      expect(active).toBe(1);
    }
  });
});
