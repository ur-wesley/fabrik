# Tracker Scroll Stability & Failure Reason Visibility

Status: APPROVED

## Goal

Fix two UX issues in `/tracker`:
1. Stabilize scrolling in `TrackerStreamPane` (`AgentStreamConsole` in `terminal` mode) so virtualized content height no longer oscillates ("gets longer then shorter") or fights manual scroll.
2. Surface clear job failure reasons in `TrackerStreamPane`, `SequentialQueuePane`, `ParallelWorkersPane`, and `queue-store`.

## Scope & Files

### Part A — Virtualized Stream Scroll Stability
- `gui/frontend/src/components/agent-stream/agent-stream-virtual.ts`
- `gui/frontend/src/components/agent-stream/stream-display-rows.tsx`
- `gui/frontend/src/components/agent-stream/agent-stream-list-body.tsx`
- `gui/frontend/src/components/agent-stream/agent-stream-console.tsx`
- `gui/frontend/src/components/agent-stream/agent-stream-console.test.tsx`

### Part B — Failure Reason Visibility
- `gui/frontend/src/features/tracker/queue-progress.ts`
- `gui/frontend/src/features/tracker/queue-progress.test.ts`
- `gui/frontend/src/features/tracker/tracker-stream-pane.tsx`
- `gui/frontend/src/features/tracker/tracker-stream-pane.test.tsx`
- `gui/frontend/src/features/tracker/sequential-queue-pane.tsx`
- `gui/frontend/src/features/tracker/parallel-workers-pane.tsx`
- `gui/frontend/src/stores/queue-store.ts`
- `gui/frontend/src/stores/queue-store.test.ts`

## Verification

```powershell
cd gui/frontend
bun run guard
bun run check
bun test src/components/agent-stream src/features/tracker src/stores/queue-store.test.ts src/lib/virtual-list.test.ts
```
