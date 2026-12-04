import { describe, expect, spyOn, test } from 'bun:test';
import { errAsync, okAsync } from '@ur-wesley/ts-prelude/result';
import { createRoot, createSignal, type Accessor } from 'solid-js';
import { render } from 'solid-js/web';
import { ContextMenuRoot, ContextMenuTrigger } from '../../components/ui/context-menu';
import { api } from '../../lib/api';
import { installNativeContextMenuSuppression } from '../../lib/native-context-menu';
import type { CanvasEdge, CanvasThought } from '../../types/canvas';
import type { GraphNodeMenuMove } from './graph-node-context-menu';
import { GraphNodeContextMenu } from './graph-node-context-menu';
import { createNodeGeometryStore } from './node-geometry-store';
import { useGraphMoveActions } from './use-graph-move-actions';

const ROOT_ID = 'th-root';
const CHILD_ID = 'th-child';
const OUTSIDE_ID = 'th-outside';
const OPEN_BOARD_ID = 'cb-open';

function makeThought(id: string, title: string): CanvasThought {
  return {
    id,
    board_id: 'b-1',
    kind: 'feature',
    title,
    body: '',
    file_refs_json: '[]',
    meta_json: '{}',
    issue_id: null,
    created_at: '',
    updated_at: '',
  };
}

function makeEdge(from: string, to: string, kind: string): CanvasEdge {
  return {
    id: `edge-${from}-${to}-${kind}`,
    board_id: 'b-1',
    from_id: from,
    to_id: to,
    kind,
    created_at: '',
    confidence: 1,
    auto_linked: false,
  };
}

const THOUGHTS: readonly CanvasThought[] = [
  makeThought(ROOT_ID, 'Root feature'),
  makeThought(CHILD_ID, 'Child task'),
  makeThought(OUTSIDE_ID, 'Unrelated note'),
];

const EDGES: readonly CanvasEdge[] = [makeEdge(ROOT_ID, CHILD_ID, 'leads_to')];

const NOOP_SET_SELECTED_ID = (): string | null => null;
const NOOP_SET_SELECTED_IDS = (): ReadonlySet<string> => new Set<string>();

async function sleep(ms: number): Promise<void> {
  await new Promise((resolve) => setTimeout(resolve, ms));
}

async function waitUntil(check: () => boolean, message: string, timeoutMs = 3000): Promise<void> {
  const started = Date.now();
  for (;;) {
    if (check()) {
      return;
    }
    if (Date.now() - started > timeoutMs) {
      throw new Error(message);
    }
    await sleep(10);
  }
}

function fireContextMenu(target: EventTarget): MouseEvent {
  const event = new MouseEvent('contextmenu', {
    bubbles: true,
    cancelable: true,
    clientX: 60,
    clientY: 80,
  });
  target.dispatchEvent(event);
  return event;
}

function menuItemByLabel(label: string): HTMLElement {
  const matches = Array.from(
    document.body.querySelectorAll<HTMLElement>('[role="menuitem"]'),
  ).filter((candidate) => (candidate.textContent ?? '').includes(label));
  // Portals append newest menus last: the deepest (most recently opened) match wins.
  const item = matches[matches.length - 1];
  if (item === undefined) {
    throw new Error(`Menu item not found: ${label}`);
  }
  return item;
}

/** Kobalte commits a menu item on `pointerup` (button 0), not on `click`. */
function activateMenuItem(item: Element): void {
  item.dispatchEvent(new PointerEvent('pointerup', { bubbles: true, button: 0 }));
}

function menuCount(): number {
  return document.body.querySelectorAll('[role="menu"]').length;
}

async function openSubmenu(label: string): Promise<void> {
  const trigger = menuItemByLabel(label);
  const before = menuCount();
  trigger.focus();
  trigger.dispatchEvent(
    new KeyboardEvent('keydown', { key: 'ArrowRight', bubbles: true, cancelable: true }),
  );
  try {
    await waitUntil(() => menuCount() > before, `Submenu did not open: ${label}`, 400);
    return;
  } catch {
    // Fallback: Kobalte also opens submenus from pointer hover.
  }
  trigger.dispatchEvent(new PointerEvent('pointermove', { bubbles: true }));
  trigger.dispatchEvent(new PointerEvent('pointerenter', { bubbles: true }));
  await waitUntil(() => menuCount() > before, `Submenu did not open: ${label}`);
}

function cleanup(host: HTMLElement, dispose: () => void, uninstall: () => void): void {
  dispose();
  host.remove();
  for (const portal of Array.from(document.body.querySelectorAll('[role="menu"]'))) {
    portal.remove();
  }
  uninstall();
}

interface MoveCall {
  readonly ids: readonly string[];
  readonly boardId: string;
}

describe('graph node move menu', () => {
  test('move subtree lists other projects only and moves the subtree ids', async () => {
    const calls: MoveCall[] = [];
    spyOn(api, 'canvasGetBoard').mockImplementation(((id: string) =>
      okAsync({
        id,
        project_id: 'p-open',
        title: 'Open',
        created_at: '',
        updated_at: '',
      })) as never);
    spyOn(api, 'canvasListProjects').mockImplementation((() =>
      okAsync([
        { id: 'p-open', title: 'Open project' },
        { id: 'p-other', title: 'Other project' },
      ])) as never);
    spyOn(api, 'canvasListBoards').mockImplementation(((projectId: string) =>
      okAsync(
        projectId === 'p-other'
          ? [
              {
                id: 'cb-other',
                title: 'Other board',
                project_id: 'p-other',
                created_at: '',
                updated_at: '',
              },
            ]
          : [],
      )) as never);
    spyOn(api, 'canvasMoveThoughtsToBoard').mockImplementation(((
      ids: readonly string[],
      boardId: string,
    ) => {
      calls.push({ ids: [...ids], boardId });
      return okAsync(ids) as never;
    }) as never);

    let currentThoughts: Accessor<readonly CanvasThought[]> | null = null;
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => {
      const [thoughts, setThoughts] = createSignal<readonly CanvasThought[]>(THOUGHTS);
      const [edges, setEdges] = createSignal<readonly CanvasEdge[]>(EDGES);
      const move = useGraphMoveActions({
        activeBoard: () => OPEN_BOARD_ID,
        thoughts,
        edges,
        queueJobs: () => [],
        selectedIds: () => new Set<string>([ROOT_ID]),
        setThoughts,
        setEdges,
        setSelectedId: NOOP_SET_SELECTED_ID,
        setSelectedIds: NOOP_SET_SELECTED_IDS,
        nodeGeo: createNodeGeometryStore(),
      });
      currentThoughts = thoughts;
      const moveMenu = (id: string): GraphNodeMenuMove => move.menuFor(id);
      return (
        <ContextMenuRoot>
          <ContextMenuTrigger data-testid="move-target">Target</ContextMenuTrigger>
          <GraphNodeContextMenu kind="feature" callbacks={{}} move={moveMenu(ROOT_ID)} />
        </ContextMenuRoot>
      );
    }, host);
    const uninstallSuppression = installNativeContextMenuSuppression();
    try {
      const target = host.querySelector('[data-testid="move-target"]');
      expect(target).not.toBeNull();
      const event = fireContextMenu(target as Element);
      expect(event.defaultPrevented).toBe(true);

      await waitUntil(
        () => document.body.querySelector('[role="menuitem"]') !== null,
        'Menu did not open',
      );
      expect(menuItemByLabel('Move subtree to project').textContent).toContain(
        'Move subtree to project',
      );

      await openSubmenu('Move subtree to project');
      await waitUntil(
        () => (document.body.textContent ?? '').includes('Other project'),
        'Destination project list did not load',
      );

      expect(document.body.textContent).toContain('Other project');
      expect(document.body.textContent).not.toContain('Open project');

      await openSubmenu('Other project');
      await waitUntil(
        () => (document.body.textContent ?? '').includes('Other board'),
        'Destination board list did not load',
      );
      // The open board's own project is filtered out of the destination list.
      expect(
        Array.from(document.body.querySelectorAll('[role="menuitem"]')).some((item) =>
          (item.textContent ?? '').includes('Open project'),
        ),
      ).toBe(false);

      activateMenuItem(menuItemByLabel('Other board'));
      await waitUntil(() => calls.length > 0, 'Move API was not called');

      const call = calls[0];
      if (call === undefined) {
        throw new Error('Move API call missing');
      }
      expect([...call.ids].toSorted()).toEqual([CHILD_ID, ROOT_ID].toSorted());
      expect(call.ids.includes(OUTSIDE_ID)).toBe(false);
      expect(call.boardId).toBe('cb-other');

      const movedThoughts = (): readonly CanvasThought[] => currentThoughts?.() ?? [];
      await waitUntil(() => movedThoughts().length === 1, 'Moved thoughts were not removed');
      expect(movedThoughts().map((thought) => thought.id)).toEqual([OUTSIDE_ID]);
    } finally {
      cleanup(host, dispose, uninstallSuppression);
    }
  });

  test('move subtree creates a board from the root title when the destination project has none', async () => {
    const rootTitle = 'Move me root';
    const thoughtsOnBoard: readonly CanvasThought[] = [
      makeThought(ROOT_ID, rootTitle),
      makeThought(CHILD_ID, 'Child task'),
      makeThought(OUTSIDE_ID, 'Unrelated note'),
    ];
    const createCalls: { readonly projectId: string; readonly title: string }[] = [];
    const moveCalls: MoveCall[] = [];
    spyOn(api, 'canvasGetBoard').mockImplementation(((id: string) =>
      okAsync({
        id,
        project_id: 'p-open',
        title: 'Open',
        created_at: '',
        updated_at: '',
      })) as never);
    spyOn(api, 'canvasListProjects').mockImplementation((() =>
      okAsync([
        { id: 'p-open', title: 'Open project' },
        { id: 'p-other', title: 'Other project' },
      ])) as never);
    // The destination project has no boards at all.
    spyOn(api, 'canvasListBoards').mockImplementation((() => okAsync([])) as never);
    spyOn(api, 'canvasCreateBoard').mockImplementation(((projectId: string, title: string) => {
      createCalls.push({ projectId, title });
      return okAsync({
        id: 'cb-new',
        project_id: projectId,
        title,
        created_at: '',
        updated_at: '',
      }) as never;
    }) as never);
    spyOn(api, 'canvasMoveThoughtsToBoard').mockImplementation(((
      ids: readonly string[],
      boardId: string,
    ) => {
      moveCalls.push({ ids: [...ids], boardId });
      return okAsync(ids) as never;
    }) as never);

    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => {
      const [thoughts, setThoughts] = createSignal<readonly CanvasThought[]>(thoughtsOnBoard);
      const [edges, setEdges] = createSignal<readonly CanvasEdge[]>(EDGES);
      const move = useGraphMoveActions({
        activeBoard: () => OPEN_BOARD_ID,
        thoughts,
        edges,
        queueJobs: () => [],
        selectedIds: () => new Set<string>([ROOT_ID]),
        setThoughts,
        setEdges,
        setSelectedId: NOOP_SET_SELECTED_ID,
        setSelectedIds: NOOP_SET_SELECTED_IDS,
        nodeGeo: createNodeGeometryStore(),
      });
      const moveMenu = (id: string): GraphNodeMenuMove => move.menuFor(id);
      return (
        <ContextMenuRoot>
          <ContextMenuTrigger data-testid="move-target">Target</ContextMenuTrigger>
          <GraphNodeContextMenu kind="feature" callbacks={{}} move={moveMenu(ROOT_ID)} />
        </ContextMenuRoot>
      );
    }, host);
    const uninstallSuppression = installNativeContextMenuSuppression();
    try {
      const target = host.querySelector('[data-testid="move-target"]');
      expect(target).not.toBeNull();
      fireContextMenu(target as Element);
      await waitUntil(
        () => document.body.querySelector('[role="menuitem"]') !== null,
        'Menu did not open',
      );

      await openSubmenu('Move subtree to project');
      await waitUntil(
        () => (document.body.textContent ?? '').includes('Other project'),
        'Destination project list did not load',
      );

      await openSubmenu('Other project');
      await waitUntil(
        () => (document.body.textContent ?? '').includes('Create board'),
        'Create-board item did not appear for a boardless project',
      );

      const createItem = menuItemByLabel('Create board');
      expect(createItem.textContent ?? '').toContain(rootTitle);

      activateMenuItem(createItem);
      await waitUntil(() => createCalls.length > 0, 'Create board API was not called');
      await waitUntil(() => moveCalls.length > 0, 'Move API was not called');

      expect(createCalls).toEqual([{ projectId: 'p-other', title: rootTitle }]);

      const call = moveCalls[0];
      if (call === undefined) {
        throw new Error('Move API call missing');
      }
      expect([...call.ids].toSorted()).toEqual([CHILD_ID, ROOT_ID].toSorted());
      expect(call.ids.includes(OUTSIDE_ID)).toBe(false);
      expect(call.boardId).toBe('cb-new');
    } finally {
      cleanup(host, dispose, uninstallSuppression);
    }
  });

  test('move failure keeps the cards on the board', async () => {
    const moveCalls: MoveCall[] = [];
    spyOn(api, 'canvasMoveThoughtsToBoard').mockImplementation(((
      ids: readonly string[],
      boardId: string,
    ) => {
      moveCalls.push({ ids: [...ids], boardId });
      return errAsync(new Error('nope')) as never;
    }) as never);

    const built = createRoot((rootDispose) => {
      const [thoughts, setThoughts] = createSignal<readonly CanvasThought[]>(THOUGHTS);
      const [edges, setEdges] = createSignal<readonly CanvasEdge[]>(EDGES);
      const move = useGraphMoveActions({
        activeBoard: () => OPEN_BOARD_ID,
        thoughts,
        edges,
        queueJobs: () => [],
        selectedIds: () => new Set<string>([ROOT_ID]),
        setThoughts,
        setEdges,
        setSelectedId: NOOP_SET_SELECTED_ID,
        setSelectedIds: NOOP_SET_SELECTED_IDS,
        nodeGeo: createNodeGeometryStore(),
      });
      return { menu: move.menuFor(ROOT_ID), thoughts, dispose: rootDispose };
    });
    try {
      built.menu.onPick('subtree', 'p-other', 'cb-other');
      await waitUntil(() => moveCalls.length > 0, 'Move API was not called');
      expect(moveCalls[0]?.boardId).toBe('cb-other');
      // Let the rejected move settle fully before checking the local state.
      await sleep(20);
      expect(built.thoughts().map((thought) => thought.id)).toEqual(
        THOUGHTS.map((thought) => thought.id),
      );
    } finally {
      built.dispose();
    }
  });

  test('refusal is per scope: a linked descendant blocks only the subtree move', () => {
    const linked = THOUGHTS.map((thought) =>
      thought.id === CHILD_ID ? { ...thought, issue_id: 'f-c3f08540' } : thought,
    );
    const built = createRoot((rootDispose) => {
      const move = useGraphMoveActions({
        activeBoard: () => OPEN_BOARD_ID,
        thoughts: () => linked,
        edges: () => EDGES,
        queueJobs: () => [],
        selectedIds: () => new Set<string>([ROOT_ID]),
        setThoughts: () => linked,
        setEdges: () => EDGES,
        setSelectedId: NOOP_SET_SELECTED_ID,
        setSelectedIds: NOOP_SET_SELECTED_IDS,
        nodeGeo: createNodeGeometryStore(),
      });
      return { menu: move.menuFor(ROOT_ID), dispose: rootDispose };
    });
    try {
      expect(built.menu.disabledReasons.node).toBeNull();
      expect(built.menu.disabledReasons.subtree).toBe('Already linked to issue f-c3f08540');
    } finally {
      built.dispose();
    }
  });
});
