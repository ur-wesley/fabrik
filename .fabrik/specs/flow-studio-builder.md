# Spec: Interactive Flow Studio Builder & Live Runner

## Problem

Flow Studio (`gui/frontend/src/features/flows/`) is currently a read-only viewer:
- `flows-view.tsx` auto-loads `workflows()[0]` with no workflow switcher, New, Save, or Delete controls.
- `flow-palette-drawer.tsx` renders static `<li>` items for Agents and Skills (omitting `native_tools`) with no click-to-add or drag-and-drop.
- `flow-card.tsx` and `flow-edge-layer.tsx` have no node dragging, port handles, edge creation, or edge/node deletion.
- `flow-inspector-drawer.tsx` only displays `node.title` and `node.kind` with no editable fields or run output display.
- `CanvasStartWorkflowRun` in `cli/canvasapi/workflows.go` leaves `WorkflowEngine.Emit` nil, so no `canvas-workflow-step-stream` events reach the UI, and `topoSort` in `cli/internal/scheduler/workflow.go` rejects `tdd-auto-heal`'s retry loop as a cycle.

## Scope

1. **Wave 1 — Store & Toolbar**: Workflow switcher (`Select`), New/Save/Delete/Sync actions, dirty tracking, and live `canvas-workflow-step-stream` listener in `flow-store.ts` + `flows-view.tsx`.
2. **Wave 2 — Interactive Palette**: Show `NativeTools`, `Agents`, and `Skills`; click-to-add and drag-and-drop onto canvas; skill toggle on selected node.
3. **Wave 3 — Interactive Canvas**: Pointer-drag node repositioning, explicit input/output ports (`out`/`in`, `pass`/`fail`, `approve`/`review`), wire-drawing to create edges, clickable edge selection + deletion, `Delete`/`Backspace` shortcuts.
4. **Wave 4 — Editable Inspector & Live Run**: Edit node `title`, `provider`, `skills`, and kind-specific `config`; display live `StepOutput` and Human CTA (`Approve`/`Review`/`Stop` via `CanvasResumeWorkflowRun`); wire `WorkflowEngine.Emit` in `cli/canvasapi/workflows.go` and support bounded retry back-edges in `cli/internal/scheduler/workflow.go`.
