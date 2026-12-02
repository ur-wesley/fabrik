import { describe, expect, test } from 'bun:test';
import { createRoot, createSignal } from 'solid-js';
import type { TerminalSessionInfo, TerminalTab } from '../../types/terminal';
import { normalizeTerminalRepoKey } from '../terminal-prefs';
import { createAdoptionController } from './adoption-controller';

const REPO = 'C:\\Arbeit\\hold-repo';
const KEY = normalizeTerminalRepoKey(REPO);

function session(id: string): TerminalSessionInfo {
  return {
    id,
    repo_path: REPO,
    shell_id: 'pwsh',
    shell_label: 'PowerShell 7',
    title: 'PowerShell 7',
    pid: 1,
    cols: 80,
    rows: 24,
    status: 'running',
    running_task: false,
    created_at: '2026-12-02T10:00:00Z',
  };
}

function ownTab(): TerminalTab {
  return {
    id: 'ttab-own',
    repoPath: KEY,
    title: 'Own',
    customTitle: true,
    panes: ['term-own'],
    splitDirection: 'horizontal',
    focusedSessionId: 'term-own',
    unread: false,
  };
}

/** A create call that stays pending until open() is called. */
function gate(): { readonly create: () => Promise<void>; readonly open: () => void } {
  const latch = { open: (): void => {} };
  return {
    create: () =>
      new Promise<void>((resolve) => {
        latch.open = resolve;
      }),
    open: () => latch.open(),
  };
}

function setup(holdTimeoutMs?: number) {
  return createRoot(() => {
    // A saved own tab makes the repo shown, so unknown sessions in it are adopted.
    const [tabsByRepo, setTabsByRepo] = createSignal<
      Readonly<Record<string, readonly TerminalTab[]>>
    >({ [KEY]: [ownTab()] });
    const [_active, setActive] = createSignal<Readonly<Record<string, string>>>({});
    let seq = 0;
    const controller = createAdoptionController({
      initialMarks: { owned: [], dismissed: [] },
      tabsByRepo,
      setTabsByRepo,
      setActiveTabIdByRepo: setActive,
      upsertSession: () => {},
      ensureInitialized: async () => {},
      nextTabId: () => {
        seq += 1;
        return `adopted-${seq}`;
      },
      holdTimeoutMs,
    });
    return { controller, tabsByRepo };
  });
}

function adoptedPanes(
  tabsByRepo: () => Readonly<Record<string, readonly TerminalTab[]>>,
): string[] {
  return (tabsByRepo()[KEY] ?? []).filter((t) => t.adopted === true).flatMap((t) => [...t.panes]);
}

describe('own-create holds', () => {
  test('a state event during an own create is held and adopted once the create settles', async () => {
    const { controller, tabsByRepo } = setup();
    const first = gate();
    const pending = controller.runOwnCreate(first.create);
    controller.onSessionState(session('term-held'));
    expect(adoptedPanes(tabsByRepo)).toEqual([]);

    first.open();
    await pending;
    expect(adoptedPanes(tabsByRepo)).toEqual(['term-held']);
  });

  test('with two creates in flight, events stay held until both have settled', async () => {
    const { controller, tabsByRepo } = setup();
    const gateA = gate();
    const gateB = gate();
    const a = controller.runOwnCreate(gateA.create);
    const b = controller.runOwnCreate(gateB.create);
    controller.onSessionState(session('term-both'));

    gateA.open();
    await a;
    expect(adoptedPanes(tabsByRepo)).toEqual([]);

    gateB.open();
    await b;
    expect(adoptedPanes(tabsByRepo)).toEqual(['term-both']);
  });

  test('a create that never settles releases its hold after the timeout', async () => {
    const { controller, tabsByRepo } = setup(20);
    void controller.runOwnCreate(() => new Promise<void>(() => {}));
    controller.onSessionState(session('term-timeout'));
    expect(adoptedPanes(tabsByRepo)).toEqual([]);

    await new Promise((resolve) => setTimeout(resolve, 60));
    expect(adoptedPanes(tabsByRepo)).toEqual(['term-timeout']);
  });
});
