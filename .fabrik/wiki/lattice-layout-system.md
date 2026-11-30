---
wiki_schema: 2
slug: lattice-layout-system
title: Lattice Layout System
kind: subsystem
generated_at: "2026-11-27T17:51:48Z"
version: v2.1.0
git_branch: main
git_commit: 5e3fb5406fe0c8ae31d5114973dcc0efb458a739
git_dirty: true
fabrik_version: 2.1.0
generator: acp:opencode/commandcode/meta/muse-spark-1.3-contributor
source_files:
    - gui/frontend/src/components/lattice/index.ts
    - gui/frontend/src/components/lattice/lattice-builders.ts
    - gui/frontend/src/components/lattice/lattice-camera-controller.ts
    - gui/frontend/src/components/lattice/lattice-camera.ts
    - gui/frontend/src/components/lattice/lattice-context.tsx
    - gui/frontend/src/components/lattice/lattice-dnd.ts
    - gui/frontend/src/components/lattice/lattice-drop-ops.ts
    - gui/frontend/src/components/lattice/lattice-drop-overlay.tsx
---

> **Fabrik Wiki** · Version `v2.1.0` · Git `main@5e3fb54 (dirty)` · Generated `2026-11-27T17:51:48Z` · Generator `acp:opencode/commandcode/meta/muse-spark-1.3-contributor` · [llms.txt](llms.txt)

# Lattice Layout System

This page explains how the dockable workspace grid renders panels, floating windows, zoom, and drag-and-drop. It covers the builders that create layout nodes, the context that owns workspace state, the camera that maps nodes to viewports, and the drop pipeline that previews and commits rearrangements. For the surrounding application window, persistence shell, and layout chrome, see [Desktop GUI Shell](desktop-gui-shell.md). For shared buttons, tooltips, dialogs, and styling tokens used inside panels, see [Reusable UI Kit](reusable-ui-kit.md).

## Overview

For the user, the lattice is the main workspace: a tiled grid of tabbed panels that can be split left, right, top, or bottom, torn off into floating windows, minimized, re-docked, hidden, restored, and zoomed. A typical session starts with a single root tab strip containing all views, for example created by auto-layout with id `tabs-root`. The user then drags a tab by its handle to another tab strip to reorder it, to the center of a panel to merge it, to an edge to split that panel, to the outer window edge to split the whole workspace, or to empty space while holding `Alt` to tear it off as a floating window. During any drag, four dashed edge zones appear along the window border plus a ghost preview of the pending split, and the dragged tab follows the pointer as a small pill with its title, icon, and an optional `Float` badge.

There is no command-line surface in this subsystem; all behavior is reached through GUI controls rendered by the workspace tree. The entry point is `LatticeProvider`, configured with `views`, `initialState` or `controlledState`, `zoomMode`, `hideSingleRootHeader`, `storageKey`, `persist`, `onStateChange`, and `onContextReady`. Inside the provider, `useLattice()` exposes `state`, `camera`, `zoomMode`, `zoomBreadcrumbs`, `activeZoomNodeId`, and `actions`, while `useLatticeRuntime()` exposes `getView`, `mountedViewIds`, `slotHosts`, `workspaceEl`, and `activeDrag`. The verified state keys handled here are `root`, `floating`, `zoomStack`, `focusedNodeId`, `hiddenViewIds`, `camera`, and `version: 1`. Zoom is controlled by wheel over a panel, breadcrumb clicks, and `Escape` to zoom out; pan is a normalized camera offset. Persistence, when enabled with a non-empty `storageKey` and `persist !== false`, round-trips the whole `LatticeWorkspaceState` through a Zod-backed store.

Sources: [gui/frontend/src/components/lattice/lattice-context.tsx:L124-L141](gui/frontend/src/components/lattice/lattice-context.tsx#L124-L141), [gui/frontend/src/components/lattice/lattice-builders.ts:L92-L108](gui/frontend/src/components/lattice/lattice-builders.ts#L92-L108), [gui/frontend/src/components/lattice/lattice-drop-overlay.tsx:L59-L103](gui/frontend/src/components/lattice/lattice-drop-overlay.tsx#L59-L103)

## How it works

The lattice separates three concerns: immutable tree construction, reactive state ownership, and viewport mapping. Builders produce plain `LatticeNode` values; the provider owns the current `LatticeWorkspaceState` signal and commits normalized copies; the camera maps node identity to a normalized `{ x, y, w, h }` frame in the unit square; and the drag pipeline resolves pointer position to a `LatticeDropTarget` and then to a new tree.

```mermaid
graph TD
  LatticeProvider --> LatticeWorkspaceState
  LatticeProvider --> createLatticeCameraController
  latticeTabs --> LatticeTabsNode
  latticeRow --> LatticeSplitNode
  latticeCol --> LatticeSplitNode
  latticeFloat --> LatticeFloatingWindow
  latticeLayout --> normalizeWorkspace
  createAutoLayout --> latticeTabs
  createLatticeCameraController --> LatticeCameraFrame
  createLatticeCameraController --> computeNodeBounds
  createLatticeCameraController --> interpolateCameraFrame
  resolveLatticeDropTarget --> LatticeDropTarget
  applyDropNode --> normalizeWorkspace
  moveViewToTarget --> applyDropNode
  moveNodeToTarget --> applyDropNode
  LatticeDropOverlay --> RootEdgeZone
  LatticeDropOverlay --> parseLatticeDragData
  LatticeProvider --> applyDrop
  applyDrop --> moveViewToTarget
  applyDrop --> moveNodeToTarget
```

A workspace is a `LatticeWorkspaceState` with a `root: LatticeNode` that is either `{ kind: 'tabs', tabs: string[], activeTab, pinnedTabs? }` or `{ kind: 'split', direction: 'row' | 'col', children: LatticeNode[], sizes: number[] }`, plus `floating: LatticeFloatingWindow[]` where each window wraps a subtree `node`, a pixel `rect`, a `zIndex`, and optional `title` and `minimized`. `normalizeWorkspace` is applied on every commit path except explicit `skipNormalize` fast paths such as `focusNode`, `moveFloatingWindow`, `focusFloatingWindow`, `toggleMinimizeFloat`, and camera-only zoom-stack commits, which keeps identity stable during high-frequency updates.

The render flow is: `LatticeProvider` creates `viewsById`, `state`, `camera`, `zoomBreadcrumbs`, and `activeZoomNodeId` memos, then provides `LatticeContextValue` and `LatticeRuntimeContextValue` to descendants. `slotHosts` maps each `tabsId` to its mounted `HTMLElement`, guarded by a per-tab `symbol` token so stale registrations cannot clobber a remounted host; `stagingHost` and `workspaceEl` anchor detached rendering and pointer-to-workspace coordinate math. `mountedViewIds` is derived with `collectMountedViewIds(state())` so hidden or closed views unmount. Actions such as `activateTab`, `reorderTab`, `togglePinTab`, `closeView`, `hideView`, `restoreView`, `insertViewIntoTabs`, `splitPanelWithView`, `resizeSplitPair`, `floatView`, `floatNode`, `dockFloatingWindow`, `moveFloatingWindow`, and `applyDrop` all follow the same pattern: read `state()`, call a pure tree operation, and pass the result to `commitState`, which normalizes, updates the internal signal when uncontrolled, persists via `saveZodPersisted(latticePersistenceConfig(storageKey), next)`, and emits `onStateChange`.

Sources: [gui/frontend/src/components/lattice/lattice-context.tsx:L206-L239](gui/frontend/src/components/lattice/lattice-context.tsx#L206-L239), [gui/frontend/src/components/lattice/lattice-drop-ops.ts:L26-L68](gui/frontend/src/components/lattice/lattice-drop-ops.ts#L26-L68), [gui/frontend/src/components/lattice/lattice-camera.ts:L35-L65](gui/frontend/src/components/lattice/lattice-camera.ts#L35-L65)

## Camera, Zoom, and Pan

The camera answers: how does the grid manage zoom and pan.

The camera model is deliberately simple: a `LatticeCameraFrame { x, y, w, h }` in normalized workspace coordinates where `ROOT_CAMERA_FRAME = { x: 0, y: 0, w: 1, h: 1 }` means fully zoomed out. `MIN_CAMERA_SPAN = 0.04` bounds how far the user can zoom in, `clampCameraFrame` clamps position to `[0, 1 - span]` and snaps near-root frames back to `ROOT_CAMERA_FRAME`, and `isRootCamera` reports root when `w >= 0.992 && h >= 0.992 && x <= 0.008 && y <= 0.008`. Node bounds are computed geometrically rather than read from the DOM: `computeNodeBounds(root, nodeId)` walks the split tree from `ROOT_CAMERA_FRAME` and subdivides each `LatticeSplitNode` by `normalizeSizes(sizes, children.length)` weights, so a `row` splits width proportionally and a `col` splits height. `findNodePathWithBounds` returns the full ancestor chain with bounds, which is the basis for both breadcrumbs and stepwise zoom.

| Operation | Function | Behavior and constants |
|---|---|---|
| Zoom into panel | `zoomInto(nodeId)` | Pushes onto `zoomStack` via `zoomIntoNode`, then animates to `computeNodeBounds(root, topId)` |
| Zoom out | `zoomOut()` | Pops via `zoomOutOneLevel`; if stack is empty but camera is off-root, derives parent from `findEnclosingZoomPath` |
| Jump to breadcrumb | `zoomToDepth(depthIndex)` | Uses `zoomToBreadcrumb` when stacked, otherwise looks up `findEnclosingZoomPath(...)[depthIndex]` |
| Reset | `resetZoomAction()` | Clears stack with `resetZoom` and animates to `ROOT_CAMERA_FRAME` |
| Pan | `panCamera(deltaNormX, deltaNormY)` | Applies `panCameraBy`, which subtracts `delta * span` and clamps |
| Wheel focus zoom | `zoomFocusAt(input)` | Discrete level steps via `stepDiscreteLevelAlongPath` |
| Wheel free zoom | `zoomFreeAt(input)` | Continuous interpolation via `stepCameraAlongPath` plus anchor zoom |

`createLatticeCameraController` owns animation and wheel ergonomics. `animateCameraTo` clamps the target, cancels any in-flight frame, and either snaps instantly when `shouldSnapCameraInstantly()` is true — test builds, `happy-dom` or `jsdom` user agents, `prefers-reduced-motion: reduce`, or missing `requestAnimationFrame` — or interpolates over `CAMERA_ANIMATION_MS = 300` with an ease-out quartic `1 - pow(1 - t, 4)` and a `virtualTargetCamera` so rapid wheel ticks chain from the intended target rather than a mid-flight frame. Focus mode accumulates `deltaY` until `WHEEL_SNAP_THRESHOLD = 24`, resets the accumulator after `WHEEL_ACCUM_IDLE_MS = 180` of silence, reverses cleanly on direction change, and throttles to one snap per `55 ms` for fast wheels (`abs(deltaY) >= 60`) or `105 ms` otherwise; a wheel-in on a panel steps one discrete level deeper along the path to `targetNodeId`, while a wheel-out over empty space calls `zoomOut()`. Free mode clamps each tick to `[-180, 180]`, converts it to `deltaProgress = (-clamped / 180) * 0.42` for path-following zoom or `exp(clamped * 0.0025)` anchor zoom via `zoomCameraAroundPoint`, and then schedules a settle pass after `FREE_SETTLE_DELAY_MS = 220` that snaps to `findFreeZoomSnapTarget` when within `14%` relative size on both axes, or back to root when `w >= 0.9 && h >= 0.9`. Both modes clear the zoom stack before entering free-camera math so explicit and free cameras never fight. Breadcrumbs prefer explicit `buildZoomBreadcrumbs(state, resolveTitle)` and fall back to `findEnclosingZoomPath(root, camera, resolveTitle)`, which includes a node when its bounds contain the camera center and cover the camera within `0.02` tolerance; `activeZoomNodeId` prefers the deepest still-mounted `zoomStack` entry and otherwise uses the last auto crumb. `Escape` zooms out whenever the stack is non-empty or the camera is off-root and no drag is active.

Sources: [gui/frontend/src/components/lattice/lattice-camera.ts:L67-L80](gui/frontend/src/components/lattice/lattice-camera.ts#L67-L80), [gui/frontend/src/components/lattice/lattice-camera-controller.ts:L85-L118](gui/frontend/src/components/lattice/lattice-camera-controller.ts#L85-L118), [gui/frontend/src/components/lattice/lattice-camera-controller.ts:L203-L253](gui/frontend/src/components/lattice/lattice-camera-controller.ts#L203-L253)

## Drag-and-Drop, Targets, and Preview

Drops answer: how are drops constructed and previewed.

Drags start from two payload shapes validated by `parseLatticeDragData`: `{ kind: 'tab', viewId, tabsId, fromFloatId }` for a single view and `{ kind: 'group', nodeId, label, fromFloatId }` for a whole panel or split. Sensors require a `5`-pixel pointer travel before activation plus keyboard dragging, which prevents tab clicks from becoming accidental tears. Droppables are validated by `parseLatticeDroppableData` into four shapes: `tab-slot { tabsId, viewId, index }` for insertion gaps, `tabbar { tabsId }` for appending, `panel-zone { nodeId, zone: 'center' | 'left' | 'right' | 'top' | 'bottom' }` for per-panel docking, and `root-edge { edge }` for workspace-level splits.

`resolveLatticeDropTarget({ drag, droppable, pointerX, pointerY, workspaceRect, altKey })` is the single decision function. It always precomputes a `float-new` rect via `buildFloatRectAroundPointer`, a `440×320` window offset by `width * 0.4` left and `18 px` top, clamped to `12 px` margins and shrunk to fit viewports as small as `220×160`. If `altKey` is held or the pointer is over no droppable, the target is `{ kind: 'float-new', rect }`. Otherwise a `tab-slot` becomes `{ kind: 'tab-insert', tabsId, index }` for tab drags and `{ kind: 'panel-zone', nodeId: tabsId, zone: 'center' }` for group drags; a `tabbar` becomes an append `{ kind: 'tab-insert', tabsId, index: MAX_SAFE_INTEGER }`; and panel and root zones pass through unchanged.

Commits go through `LatticeProvider.actions.applyDrop`, which routes tab drags to `moveViewToTarget` and group drags to `moveNodeToTarget`, both layered on `applyDropNode(state, inserted, target)`. The four target kinds behave as follows: `float-new` appends a `LatticeFloatingWindow` with `nextFloatZIndex` and focuses the inserted node; `root-edge` wraps the entire root with a new split using `directionForEdge` and `sideForEdge`, sizes `[32, 68]` or `[68, 32]`, or replaces an empty root outright; `tab-insert` splices `collectSubtreeViewIds(inserted)` at the clamped index and makes the first inserted view active; and `panel-zone` with `center` merges into the target's first tabs node while edge zones call `splitNodeWith` with a clamped `20–80` ratio defaulting to `50`. Moves are remove-then-insert: `moveViewToTarget` strips the view first and adjusts the insertion index down by one when moving forward within the same strip via `adjustTargetAfterRemoval`, while `moveNodeToTarget` prunes with `removeNodeFromTree` across root and all floating subtrees and refuses self-drops where the target lies inside the dragged subtree. If the original target node vanished during stripping, both paths fall back to the first available tabs node or a `root-edge: right` split so a drop never loses content. `splitPanelWithView`, `floatViewWithRect`, `floatNodeWithRect`, and `dockFloatingWindow` reuse the same primitives.

Preview is owned by `LatticeDropOverlay` and the runtime `activeDrag: { drag, target }`. While `activeDrag() !== null`, four `RootEdgeZone` components mount at `lattice-root-edge:left|right|top|bottom` with `EDGE_CLASSES` hit strips (`w-6` sides, `h-5` top and bottom) and, only when the zone `isDropTarget()`, a `lattice-pop` ghost using `EDGE_PREVIEW_CLASSES` (`w-1/4` or `h-1/4`) to show the resulting split area. The floating `DragOverlay` with `dropAnimation={null}` follows the pointer and renders the dragged tab title or group label, its icon, and a `Float` pill whenever `activeDrag()?.target?.kind === 'float-new'`, so the user sees the tear-off outcome before release.

Sources: [gui/frontend/src/components/lattice/lattice-dnd.ts:L97-L132](gui/frontend/src/components/lattice/lattice-dnd.ts#L97-L132), [gui/frontend/src/components/lattice/lattice-drop-ops.ts:L70-L147](gui/frontend/src/components/lattice/lattice-drop-ops.ts#L70-L147), [gui/frontend/src/components/lattice/lattice-drop-overlay.tsx:L22-L57](gui/frontend/src/components/lattice/lattice-drop-overlay.tsx#L22-L57)

## Builders, Workspace State, and Configuration

Builders answer: how do builders create lattice nodes.

| Builder | Signature | Node created |
|---|---|---|
| `latticeTabs` | `(tabs: string[], opts?: LatticeTabsOptions)` | `{ kind: 'tabs', id, tabs, activeTab, pinnedTabs? }` |
| `latticeRow` | `(children: LatticeNode[], sizes?: number[], id?: string)` | `{ kind: 'split', direction: 'row', children, sizes }` |
| `latticeCol` | `(children: LatticeNode[], sizes?: number[], id?: string)` | `{ kind: 'split', direction: 'col', children, sizes }` |
| `latticeFloat` | `(node: LatticeNode, rect?: LatticeRect, opts?: LatticeFloatOptions)` | `{ id, rect, zIndex: 21, node, title?, minimized? }` |
| `latticeLayout` | `(input: LatticeLayoutInput)` | `{ version: 1, root, floating: [], zoomStack: [], focusedNodeId: null, hiddenViewIds: [] }` |
| `createAutoLayout` | `(views: LatticeViewDefinition[])` | Single `latticeTabs(viewIds, { id: 'tabs-root' })` workspace |

`LatticeTabsOptions` accepts an explicit `id` defaulting to `createLatticeId('tabs')`, an `activeTab` defaulting to the first tab or `null` for empty strips, and `pinnedTabs` which is only stored when non-empty. `latticeRow` and `latticeCol` differ only in `direction` and both normalize `sizes` with `normalizeSizes(sizes, children.length)` so omitted or malformed weights still sum correctly. `latticeFloat` defaults to `DEFAULT_FLOAT_RECT = { x: 48, y: 48, width: 440, height: 320 }` and `zIndex: 21`, with optional `title` and `minimized` passed through only when defined. `LatticeLayoutInput` takes the required `root` plus optional `floating`, `focusedNodeId`, and `hiddenViewIds`, and `latticeLayout` always initializes `zoomStack: []` before `normalizeWorkspace` repairs invariants such as active tabs pointing at members and empty splits collapsing. `createAutoLayout` maps each `LatticeViewDefinition` to its `id` and wraps the list in a root tabs node, which is the fallback used by `LatticeProvider.loadInitial()` when neither `initialState` nor `controlledState` nor persisted data supplies a tree.

Configuration is intentionally narrow. `LatticeProviderProps.views` supplies the renderable view definitions resolved by `getView(viewId)`; `initialState` seeds an uncontrolled session; `controlledState` hands ownership to a parent store, in which case internal commits still compute `next` and emit `onStateChange` but do not overwrite the prop, and incoming prop changes resynchronize the camera via `syncCameraToState` unless they echo `lastCommittedState`. `zoomMode` selects `'focus'` discrete snapping or `'free'` continuous zoom, with `onZoomModeChange` notified on every `setZoomMode`. `hideSingleRootHeader` hides the tab strip only when the root is a lone `tabs` node with zero floating windows. `defaultFloatRect(workspaceEl)` centers new floats at `42%` of workspace width and `52%` of height, clamped to `260–480 px` wide and `200–360 px` tall with a `24 px` margin, which keeps torn-off panels visible on both small and large monitors. Edge cases worth knowing: empty `tabs` nodes are legal and used as removal placeholders; dropping the last view out of a strip collapses the strip; self-drops are ignored rather than duplicating content; and test or reduced-motion environments skip the `300 ms` camera animation and snap, keeping snapshot tests deterministic.

Sources: [gui/frontend/src/components/lattice/lattice-builders.ts:L12-L31](gui/frontend/src/components/lattice/lattice-builders.ts#L12-L31), [gui/frontend/src/components/lattice/lattice-builders.ts:L61-L83](gui/frontend/src/components/lattice/lattice-builders.ts#L61-L83), [gui/frontend/src/components/lattice/lattice-context.tsx:L152-L204](gui/frontend/src/components/lattice/lattice-context.tsx#L152-L204)
