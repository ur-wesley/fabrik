# Spec: Post-Build Node & Subtree Lifecycle Handling (Archive, Fold, Verify, Ship)

## Problem
Once a launched build finishes (`done` or `failed`) on a Canvas node (`root -> feature/spec -> task -> build`), `Canvas` only offers raw destructive `Delete` or `Enqueue Build`. There is no non-destructive archival for finished work trees (`canvas_thoughts` lacks `archived_at`), no tree-level operations (archive tree, fold subtree, cascade issue close), no one-click post-build next steps (`Verify`, `Ship & Archive`, `Retry / Debug Failed`), and no UI to browse/restore archived trees.

## Proposed Architecture
1. **SQL Migration & Store Archive Support (`cli/internal/sqlmigrate/sql/canvas/013_thought_archive.sql`, `canvasstore/types.go`, `thoughts.go`, `archive.go`):**
   - Add `archived_at TEXT NOT NULL DEFAULT ''` to `canvas_thoughts` (`ArchivedAt string \`json:"archived_at,omitempty"\`` on `Thought`).
   - Add pure `CollectSubtreeIDs(edges []Edge, rootID string) []string` walking outgoing hierarchical edges (`leads_to`, `implements`, `branch_of`, `rollup`, `context`).
   - Add `ArchiveThoughtSubtree(ctx, ArchiveInput{ ThoughtID, Archived, IncludeTree, CloseIssues, ArchiveChats, RepoPath }) -> ArchiveResult` inside a single SQLite transaction for canvas updates + best-effort separate `issuestore.CloseIssueBy` handle + `SetACPSessionArchived`.
2. **Service RPCs & Wails Bindings (`cli/canvasapi/graph.go`, `gui/service.go`, `gui/frontend/src/lib/api.ts`):**
   - Expose `CanvasArchiveThought(input)` returning updated thoughts / archived count; regenerate bindings with `wails3 generate bindings -clean=true -ts -i`.
3. **Frontend Subtree Graph Helper (`gui/frontend/src/features/graph/graph-tree-ops.ts` + `.test.ts`):**
   - Pure BFS tree collector `collectSubtreeThoughtIds`, fold visibility filter `filterFoldedThoughts`, and post-build summary counts (`foldStats`).
4. **Canvas UX (`graph-view.tsx`, `graph-card.tsx`, `graph-inspector-drawer.tsx`, `graph-toolbar.tsx`, `post-build-actions-modal.tsx`):**
   - Hide thoughts with `(t.archived_at ?? '') !== ''` and their incident edges from main canvas viewport (`visibleThoughts`, `visibleEdges`).
   - **Per-card & Multi-select Post-Build Controls (`GraphCard` + `NodeInspectorBody`):**
     - Contextual **Post-Build Bar** appearing when a node (or its tree) has a finished/failed build: `Archive`, `Archive Tree` / `Ship & Archive`, `Fold / Unfold Tree`, `Verify`, `Review Diff`, `+ Follow-up` (on done) or `Retry Build` / `Debug in Chat` (on failed).
   - **Archive / Ship Confirmation Popover:** Lightweight options to include downstream tree, close open linked Fabrik issues, archive linked chats, and optionally persist an Outcome/Memory summary (`Rollup`).
   - **`GraphToolbar -> Archived (N)` Popover:** Inspect archived roots/trees with 1-click **Restore Node**, **Restore Tree**, or **Delete Permanently**.
