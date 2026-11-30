# Canvas-First Overview & Iterative Idea-to-Task Ping-Pong Loop

## Goal

Make the spatial **Canvas** (`GraphView`) the primary overview of Fabrik GUI (`gui`), with **docked, tabbed chats** beside the graph and an end-to-end **iterate-until-satisfied workflow loop**:

1. **Canvas First (`HeaderBar`)**: `Canvas` (`graph`) is the first tab in `HeaderBar` and `LOOP_SCREENS`, matching `DEFAULT_SCREEN = 'graph'`.
2. **Docked Tabbed Side Panel (`CanvasSidePanel`)**: Upgrades `GraphInspectorDrawer` into a resizable right-side workbench hosting both the selected `Node` inspector (`NodeInspectorBody`) and multiple open node- or board-scoped `Chat` tabs (`canvas-chat-tabs.ts`) without leaving the Canvas.
3. **Interactive Idea Ping-Pong & Patch Application**:
   - `cli/canvasapi/acp.go` (`buildScopedContext`) + `cli/internal/canvasacp/opencode.go` (`SessionHandle.ScopeContext`) hydrate scoped thoughts, connected contexts/constraints, and rolled-up outcomes into every ACP turn.
   - `CanvasPatchProposalCard` in `AgentStreamConsole` surfaces streamed and persisted `PatchEvent`s (`create`, `split`, `update`, `link`, etc.) with one-click **Apply to Canvas** (`CanvasThinkApplyEvent`) and **Refine** loop actions.
   - `GraphView` listens to `canvas-board-changed` / `fabrik:graph-changed` and uses silent incremental refreshes (`refreshBoard(board, true)`) so the Canvas never flashes away mid-chat.
4. **Idea/Note → Feature → Buildable Tasks → Materialize & Build**:
   - `cli/internal/canvasthink/split.go` (`SuggestSplit`) supports both `PatchOpCreate` events and JSON/markdown text fallbacks, exposed via `cli/canvasapi/think.go` (`ThinkSuggestSplit`) and `FabrikService.CanvasThinkSuggestSplit`.
   - `TaskSplitPanel` inside the Node inspector lets users generate, edit, add/remove, or ping-pong refine task drafts in chat before committing child `task` nodes (`CanvasThinkSplit`).
   - `cli/internal/canvaspromote/materialize.go` (`MaterializeThought`), `cli/canvasapi/promote.go`, and `FabrikService.CanvasMaterializeThought` materialize a single `task` or a `feature`/`spec` + child `task` subtree into `.fabrik/issues.db` issues idempotently.

## Verification

- Go: `cd cli && go test ./... && go vet ./... && go build ./cmd/fabrik`
- Wails bindings & GUI binary: `cd gui && wails3 generate bindings -clean=true -ts -i && go build -o fabrik-gui.exe .`
- Frontend: `cd gui/frontend && bun run fmt && bun run guard && bun test && bun run build`
