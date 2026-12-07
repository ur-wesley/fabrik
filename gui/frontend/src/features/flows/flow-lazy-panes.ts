import { lazy } from 'solid-js';

// The editor, runs, and dispatch surfaces are loaded on first use so opening `/flows` only
// pulls the header plus the `FlowEnabledView` shell. `FlowYamlEditor` alone pulls
// `markdown-shiki`, and the canvas stage pulls the graph/dnd stack.
export const LazyFlowCanvasStage = lazy(() =>
  import('./flow-canvas-stage').then((m) => ({ default: m.FlowCanvasStage })),
);
export const LazyFlowPaletteDrawer = lazy(() =>
  import('./flow-palette-drawer').then((m) => ({ default: m.FlowPaletteDrawer })),
);
export const LazyFlowInspectorDrawer = lazy(() =>
  import('./flow-inspector-drawer').then((m) => ({ default: m.FlowInspectorDrawer })),
);
export const LazyFlowYamlEditor = lazy(() =>
  import('./flow-yaml-editor').then((m) => ({ default: m.FlowYamlEditor })),
);
export const LazyFlowRunsView = lazy(() =>
  import('./flow-runs-view').then((m) => ({ default: m.FlowRunsView })),
);
export const LazyFlowDispatchDialog = lazy(() =>
  import('./flow-dispatch-dialog').then((m) => ({ default: m.FlowDispatchDialog })),
);
