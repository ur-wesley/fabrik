import { describe, expect, spyOn, test } from 'bun:test';
import { okAsync } from '@ur-wesley/ts-prelude/result';
import { For, createSignal } from 'solid-js';
import { render } from 'solid-js/web';
import { api } from '../../lib/api';
import { installNativeContextMenuSuppression } from '../../lib/native-context-menu';
import type { CanvasEdge, CanvasPosition, CanvasThought } from '../../types/canvas';
import { DEFAULT_GRAPH_PREFS } from './graph-background';
import { GraphCard } from './graph-card';
import { computeSelectionCapabilities, type CanvasInteractionMode } from './graph-selection';
import { GraphSelectionBar } from './graph-selection-bar';
import { createNodeGeometryStore } from './node-geometry-store';
import { useGraphCrudActions } from './use-graph-crud-actions';
import { useGraphViewport } from './use-graph-viewport';

function makeThought(id: string, kind: string, issueId: string | null = null): CanvasThought {
  return {
    id,
    board_id: 'b-1',
    kind,
    title: `${kind} ${id}`,
    body: '',
    file_refs_json: '[]',
    meta_json: '{}',
    issue_id: issueId,
    created_at: '',
    updated_at: '',
  };
}

function makeEdge(from: string, to: string): CanvasEdge {
  return {
    id: `edge-${from}-${to}`,
    board_id: 'b-1',
    from_id: from,
    to_id: to,
    kind: 'leads_to',
    created_at: '',
    confidence: 1,
    auto_linked: false,
  };
}

async function waitForSelector(selector: string, timeoutMs = 3000): Promise<Element> {
  const started = Date.now();
  for (;;) {
    const match = document.body.querySelector(selector);
    if (match !== null) {
      return match;
    }
    if (Date.now() - started > timeoutMs) {
      throw new Error(`Timed out waiting for ${selector}`);
    }
    await new Promise((resolve) => setTimeout(resolve, 10));
  }
}

function menuItemByLabel(label: string): Element {
  const item = Array.from(document.body.querySelectorAll('[role="menuitem"]')).find((candidate) =>
    (candidate.textContent ?? '').includes(label),
  );
  if (item === undefined) {
    throw new Error(`Menu item not found: ${label}`);
  }
  return item;
}

function activateMenuItem(item: Element): void {
  item.dispatchEvent(new PointerEvent('pointerdown', { bubbles: true, button: 0 }));
  item.dispatchEvent(new PointerEvent('pointerup', { bubbles: true, button: 0 }));
  item.dispatchEvent(new MouseEvent('click', { bubbles: true, button: 0 }));
}

function cleanupDom(host: HTMLElement, dispose: () => void, uninstall?: () => void): void {
  dispose();
  host.remove();
  for (const portal of Array.from(document.body.querySelectorAll('[role="menu"]'))) {
    portal.remove();
  }
  uninstall?.();
}

describe('graph multi-select and bulk actions', () => {
  test('Shift+Click on card title toggles once without double-toggling and closes details on 2+ nodes', () => {
    const t1 = makeThought('th-1', 'idea');
    const t2 = makeThought('th-2', 'task');
    const host = document.createElement('div');
    document.body.appendChild(host);
    let getSelectedId: (() => string | null) | undefined;
    let getSelectedIds: (() => ReadonlySet<string>) | undefined;
    let cleanupViewport: (() => void) | undefined;

    const dispose = render(() => {
      const [thoughts, setThoughts] = createSignal<readonly CanvasThought[]>([t1, t2]);
      const [edges, setEdges] = createSignal<readonly CanvasEdge[]>([]);
      const [selectedId, setSelectedId] = createSignal<string | null>(null);
      const [selectedIds, setSelectedIds] = createSignal<ReadonlySet<string>>(new Set());
      const [selectedEdgeId, setSelectedEdgeId] = createSignal<string | null>(null);
      const [connectMode, setConnectMode] = createSignal(false);
      const [connectFromId, setConnectFromId] = createSignal<string | null>(null);
      const [splitOpen, setSplitOpen] = createSignal(false);
      const nodeGeo = createNodeGeometryStore();
      nodeGeo.setPos('th-1', { x: 0, y: 0 });
      nodeGeo.setPos('th-2', { x: 300, y: 0 });
      getSelectedId = selectedId;
      getSelectedIds = selectedIds;

      const crud = useGraphCrudActions({
        activeBoard: () => 'b-1',
        currentRepo: () => '',
        thoughts,
        visibleThoughts: thoughts,
        setThoughts,
        edges,
        setEdges,
        selectedId,
        setSelectedId,
        selectedIds,
        setSelectedIds,
        selectedEdgeId,
        setSelectedEdgeId,
        connectMode,
        setConnectMode,
        connectFromId,
        setConnectFromId,
        setActivePanelTab: () => {},
        setSplitOpen,
        nodeGeo,
        nodePosFor: (id) => nodeGeo.getPos(id) ?? { x: 0, y: 0 },
        refreshBoard: async () => {},
      });

      const viewport = useGraphViewport({
        prefs: () => DEFAULT_GRAPH_PREFS,
        nodeGeo,
        visibleThoughtIds: () => new Set(['th-1', 'th-2']),
        visibleThoughts: thoughts,
        selectedIds,
        interactionMode: () => 'pan',
        nodePosFor: (id) => nodeGeo.getPos(id) ?? { x: 0, y: 0 },
        setSelectedId,
        selectSingle: crud.selectSingle,
        selectMultiple: crud.selectMultiple,
        clearSelection: crud.clearSelection,
        toggleSelect: crud.toggleSelect,
        setNewRootPos: () => {},
        setRootOpen: () => {},
      });
      cleanupViewport = viewport.cleanupViewport;

      return (
        <div data-split-open={splitOpen()}>
          <For each={[t1, t2]}>
            {(thought) => (
              <div
                onPointerDown={(event: PointerEvent) => {
                  if (event.button !== 2) {
                    viewport.startNodeDrag(thought.id, event);
                  }
                }}
              >
                <GraphCard
                  thought={thought}
                  selected={selectedId() === thought.id}
                  multiSelected={selectedIds().has(thought.id)}
                  onSelect={crud.selectSingle}
                  onToggleSelect={crud.toggleSelect}
                />
              </div>
            )}
          </For>
        </div>
      );
    }, host);

    try {
      const title1 = host.querySelector(
        '[data-thought-id="th-1"] button[aria-label^="Select"]',
      ) as HTMLElement;
      const title2 = host.querySelector(
        '[data-thought-id="th-2"] button[aria-label^="Select"]',
      ) as HTMLElement;
      expect(title1).not.toBeNull();
      expect(title2).not.toBeNull();

      // Plain click on card 1 opens details (single selection).
      title1.dispatchEvent(new PointerEvent('pointerdown', { bubbles: true, button: 0 }));
      title1.dispatchEvent(new PointerEvent('pointerup', { bubbles: true, button: 0 }));
      title1.dispatchEvent(new MouseEvent('click', { bubbles: true, button: 0 }));
      expect(getSelectedId?.()).toBe('th-1');
      expect([...(getSelectedIds?.() ?? [])]).toEqual(['th-1']);

      // Shift+Click on card 2's title button adds th-2 ONCE (no double-toggle) and closes details.
      title2.dispatchEvent(
        new PointerEvent('pointerdown', { bubbles: true, button: 0, shiftKey: true }),
      );
      title2.dispatchEvent(
        new PointerEvent('pointerup', { bubbles: true, button: 0, shiftKey: true }),
      );
      title2.dispatchEvent(new MouseEvent('click', { bubbles: true, button: 0, shiftKey: true }));
      expect(getSelectedId?.()).toBeNull();
      expect([...(getSelectedIds?.() ?? [])].toSorted()).toEqual(['th-1', 'th-2']);

      // Shift+Click on card 2's title button again removes th-2 and restores single selection on th-1.
      title2.dispatchEvent(
        new PointerEvent('pointerdown', { bubbles: true, button: 0, shiftKey: true }),
      );
      title2.dispatchEvent(
        new PointerEvent('pointerup', { bubbles: true, button: 0, shiftKey: true }),
      );
      title2.dispatchEvent(new MouseEvent('click', { bubbles: true, button: 0, shiftKey: true }));
      expect(getSelectedId?.()).toBe('th-1');
      expect([...(getSelectedIds?.() ?? [])]).toEqual(['th-1']);
    } finally {
      cleanupViewport?.();
      cleanupDom(host, dispose);
    }
  });

  test('Shift+Drag and Select-mode marquee select intersecting nodes without opening details, and empty click clears', () => {
    const t1 = makeThought('th-1', 'idea');
    const t2 = makeThought('th-2', 'task');
    const t3 = makeThought('th-3', 'note');
    const host = document.createElement('div');
    document.body.appendChild(host);
    let getSelectedId: (() => string | null) | undefined;
    let getSelectedIds: (() => ReadonlySet<string>) | undefined;
    let setMode: ((m: CanvasInteractionMode) => void) | undefined;
    let cleanupViewport: (() => void) | undefined;

    const dispose = render(() => {
      const [thoughts, setThoughts] = createSignal<readonly CanvasThought[]>([t1, t2, t3]);
      const [edges, setEdges] = createSignal<readonly CanvasEdge[]>([]);
      const [selectedId, setSelectedId] = createSignal<string | null>(null);
      const [selectedIds, setSelectedIds] = createSignal<ReadonlySet<string>>(new Set());
      const [selectedEdgeId, setSelectedEdgeId] = createSignal<string | null>(null);
      const [connectMode, setConnectMode] = createSignal(false);
      const [connectFromId, setConnectFromId] = createSignal<string | null>(null);
      const [mode, setInteractionMode] = createSignal<CanvasInteractionMode>('pan');
      const [splitOpen, setSplitOpen] = createSignal(false);
      const nodeGeo = createNodeGeometryStore();
      nodeGeo.setPos('th-1', { x: 40, y: 40 });
      nodeGeo.setPos('th-2', { x: 320, y: 40 });
      nodeGeo.setPos('th-3', { x: 900, y: 600 });
      getSelectedId = selectedId;
      getSelectedIds = selectedIds;
      setMode = setInteractionMode;

      const crud = useGraphCrudActions({
        activeBoard: () => 'b-1',
        currentRepo: () => '',
        thoughts,
        visibleThoughts: thoughts,
        setThoughts,
        edges,
        setEdges,
        selectedId,
        setSelectedId,
        selectedIds,
        setSelectedIds,
        selectedEdgeId,
        setSelectedEdgeId,
        connectMode,
        setConnectMode,
        connectFromId,
        setConnectFromId,
        setActivePanelTab: () => {},
        setSplitOpen,
        nodeGeo,
        nodePosFor: (id) => nodeGeo.getPos(id) ?? { x: 0, y: 0 },
        refreshBoard: async () => {},
      });

      const viewport = useGraphViewport({
        prefs: () => DEFAULT_GRAPH_PREFS,
        nodeGeo,
        visibleThoughtIds: () => new Set(['th-1', 'th-2', 'th-3']),
        visibleThoughts: thoughts,
        selectedIds,
        interactionMode: mode,
        nodePosFor: (id) => nodeGeo.getPos(id) ?? { x: 0, y: 0 },
        setSelectedId,
        selectSingle: crud.selectSingle,
        selectMultiple: crud.selectMultiple,
        clearSelection: crud.clearSelection,
        toggleSelect: crud.toggleSelect,
        setNewRootPos: () => {},
        setRootOpen: () => {},
      });
      cleanupViewport = viewport.cleanupViewport;

      return (
        <div
          data-testid="vp"
          data-split-open={splitOpen()}
          ref={viewport.bindViewportElement}
          onPointerDown={viewport.handleViewportPointerDown}
          onPointerMove={viewport.handleViewportPointerMove}
          onPointerUp={viewport.handleViewportPointerUp}
        />
      );
    }, host);

    try {
      const vp = host.querySelector('[data-testid="vp"]') as HTMLElement;
      Object.defineProperty(vp, 'getBoundingClientRect', {
        value: () => ({ left: 0, top: 0, width: 1000, height: 800, right: 1000, bottom: 800 }),
      });

      // Shift+Drag in Pan mode selects th-1 and th-2, keeps selectedId null.
      vp.dispatchEvent(
        new PointerEvent('pointerdown', {
          bubbles: true,
          button: 0,
          clientX: 20,
          clientY: 20,
          shiftKey: true,
        }),
      );
      vp.dispatchEvent(
        new PointerEvent('pointermove', {
          bubbles: true,
          clientX: 400,
          clientY: 160,
          shiftKey: true,
        }),
      );
      vp.dispatchEvent(new PointerEvent('pointerup', { bubbles: true, button: 0 }));

      expect(getSelectedId?.()).toBeNull();
      expect([...(getSelectedIds?.() ?? [])].toSorted()).toEqual(['th-1', 'th-2']);

      // Plain click on empty canvas clears selection.
      vp.dispatchEvent(
        new PointerEvent('pointerdown', { bubbles: true, button: 0, clientX: 600, clientY: 500 }),
      );
      vp.dispatchEvent(
        new PointerEvent('pointerup', { bubbles: true, button: 0, clientX: 600, clientY: 500 }),
      );
      expect([...(getSelectedIds?.() ?? [])]).toEqual([]);

      // Switch to Select mode: plain left-drag without Shift also box-selects.
      setMode?.('select');
      vp.dispatchEvent(
        new PointerEvent('pointerdown', { bubbles: true, button: 0, clientX: 20, clientY: 20 }),
      );
      vp.dispatchEvent(
        new PointerEvent('pointermove', { bubbles: true, clientX: 380, clientY: 140 }),
      );
      vp.dispatchEvent(new PointerEvent('pointerup', { bubbles: true, button: 0 }));

      expect(getSelectedId?.()).toBeNull();
      expect([...(getSelectedIds?.() ?? [])].toSorted()).toEqual(['th-1', 'th-2']);
    } finally {
      cleanupViewport?.();
      cleanupDom(host, dispose);
    }
  });

  test('dragging one selected node moves all selected nodes and persists batch positions', () => {
    const savedBatches: Array<readonly CanvasPosition[]> = [];
    const spy = spyOn(api, 'canvasSetPositions').mockImplementation(((
      positions: readonly CanvasPosition[],
    ) => {
      savedBatches.push(positions);
      return okAsync(positions) as never;
    }) as never);

    const t1 = makeThought('th-1', 'idea');
    const t2 = makeThought('th-2', 'task');
    const nodeGeo = createNodeGeometryStore();
    nodeGeo.setPos('th-1', { x: 100, y: 100 });
    nodeGeo.setPos('th-2', { x: 400, y: 150 });
    const selectedIdCalls: Array<string | null> = [];
    let cleanupViewport: (() => void) | undefined;
    const host = document.createElement('div');
    document.body.appendChild(host);

    const dispose = render(() => {
      const viewport = useGraphViewport({
        prefs: () => ({ ...DEFAULT_GRAPH_PREFS, snapToGrid: false }),
        nodeGeo,
        visibleThoughtIds: () => new Set(['th-1', 'th-2']),
        visibleThoughts: () => [t1, t2],
        selectedIds: () => new Set(['th-1', 'th-2']),
        interactionMode: () => 'pan',
        nodePosFor: (id) => nodeGeo.getPos(id) ?? { x: 0, y: 0 },
        setSelectedId: (id) => selectedIdCalls.push(id),
        selectSingle: () => {},
        toggleSelect: () => {},
        setNewRootPos: () => {},
        setRootOpen: () => {},
      });
      cleanupViewport = viewport.cleanupViewport;
      return (
        <div
          data-testid="card-wrap"
          onPointerDown={(event: PointerEvent) => viewport.startNodeDrag('th-1', event)}
        >
          <GraphCard thought={t1} multiSelected />
        </div>
      );
    }, host);

    try {
      const card = host.querySelector('[data-thought-id="th-1"]') as HTMLElement;
      card.dispatchEvent(
        new PointerEvent('pointerdown', { bubbles: true, button: 0, clientX: 100, clientY: 100 }),
      );
      window.dispatchEvent(
        new PointerEvent('pointermove', { bubbles: true, clientX: 150, clientY: 130 }),
      );
      window.dispatchEvent(
        new PointerEvent('pointerup', { bubbles: true, button: 0, clientX: 150, clientY: 130 }),
      );

      expect(selectedIdCalls).toEqual([]);
      expect(nodeGeo.getPos('th-1')).toEqual({ x: 150, y: 130 });
      expect(nodeGeo.getPos('th-2')).toEqual({ x: 450, y: 180 });
      expect(savedBatches.length).toBe(1);
      expect(savedBatches[0]).toEqual([
        { thought_id: 'th-1', x: 150, y: 130 },
        { thought_id: 'th-2', x: 450, y: 180 },
      ]);
    } finally {
      spy.mockRestore();
      cleanupViewport?.();
      cleanupDom(host, dispose);
    }
  });

  test('GraphSelectionBar and multi-select GraphCard context menu run bulk actions without opening details', async () => {
    const t1 = makeThought('th-1', 'idea');
    const t2 = makeThought('th-2', 'task', 'FAB-2');
    const t3 = makeThought('th-3', 'note');
    const thoughts = [t1, t2, t3];
    const edges = [makeEdge('th-1', 'th-2')];
    const selectedIds = new Set(['th-1', 'th-2']);
    const capabilities = computeSelectionCapabilities({
      ids: [...selectedIds],
      thoughtsById: new Map(thoughts.map((t) => [t.id, t] as const)),
      thoughts,
      edges,
      collapsedRootIds: new Set(),
    });

    const calls: string[] = [];
    const selections: Array<string | null> = [];
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <div>
          <GraphCard
            thought={t1}
            multiSelected
            onSelect={(id) => selections.push(id)}
            multiMenu={{
              selectedIds,
              capabilities,
              onOpenChat: (ids) => calls.push(`menu-chat:${ids.join(',')}`),
              onConvertKind: (ids, kind) => calls.push(`menu-kind:${kind}:${ids.join(',')}`),
              onBuild: (ids) => calls.push(`menu-build:${ids.join(',')}`),
              onVerify: (ids) => calls.push(`menu-verify:${ids.join(',')}`),
              onFold: (ids, fold) => calls.push(`menu-fold:${String(fold)}:${ids.join(',')}`),
              onArchive: (ids) => calls.push(`menu-archive:${ids.join(',')}`),
              onDelete: (ids) => calls.push(`menu-delete:${ids.join(',')}`),
            }}
          />
          <GraphCard
            thought={t3}
            onSelect={(id) => selections.push(id)}
            onSplit={(id) => calls.push(`single-split:${id}`)}
          />
          <GraphSelectionBar
            selectedIds={selectedIds}
            capabilities={capabilities}
            onOpenChat={(ids) => calls.push(`bar-chat:${ids.join(',')}`)}
            onConvertKind={(ids, kind) => calls.push(`bar-kind:${kind}:${ids.join(',')}`)}
            onMaterialize={(ids) => calls.push(`bar-mat:${ids.join(',')}`)}
            onBuild={(ids) => calls.push(`bar-build:${ids.join(',')}`)}
            onVerify={(ids) => calls.push(`bar-verify:${ids.join(',')}`)}
            onFold={(ids, fold) => calls.push(`bar-fold:${String(fold)}:${ids.join(',')}`)}
            onShip={(ids) => calls.push(`bar-ship:${ids.join(',')}`)}
            onArchive={(ids) => calls.push(`bar-archive:${ids.join(',')}`)}
            onDelete={(ids) => calls.push(`bar-delete:${ids.join(',')}`)}
            onClear={() => calls.push('bar-clear')}
          />
        </div>
      ),
      host,
    );
    const uninstallSuppression = installNativeContextMenuSuppression();

    try {
      // Bar direct actions.
      const bar = host.querySelector('[data-selection-bar="true"]') as HTMLElement;
      expect(bar.textContent).toContain('2 selected');
      const chatBtn = Array.from(bar.querySelectorAll('button')).find((b) =>
        b.textContent?.includes('Chat'),
      ) as HTMLElement;
      chatBtn.click();
      const archiveBtn = Array.from(bar.querySelectorAll('button')).find((b) =>
        b.textContent?.includes('Archive'),
      ) as HTMLElement;
      archiveBtn.click();
      const deleteBtn = Array.from(bar.querySelectorAll('button')).find((b) =>
        b.textContent?.includes('Delete'),
      ) as HTMLElement;
      deleteBtn.click();

      expect(calls).toEqual([
        'bar-chat:th-1,th-2',
        'bar-archive:th-1,th-2',
        'bar-delete:th-1,th-2',
      ]);

      // Multi-selected card right-click opens pluralized menu and runs bulk action.
      const card1 = host.querySelector('[data-thought-id="th-1"]') as HTMLElement;
      card1.dispatchEvent(
        new MouseEvent('contextmenu', {
          bubbles: true,
          cancelable: true,
          clientX: 50,
          clientY: 50,
        }),
      );
      await waitForSelector('[role="menuitem"]');
      activateMenuItem(menuItemByLabel('Form Feature (1)'));
      await new Promise((resolve) => setTimeout(resolve, 30));

      expect(calls).toContain('menu-kind:feature:th-1');
      expect(selections).toEqual([]);
    } finally {
      cleanupDom(host, dispose, uninstallSuppression);
    }
  });
});
