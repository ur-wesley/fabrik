# Spec: Backend Smells & Modularization (`gui/` + `cli/`)

## Context & Goal
`gui/` now has 0 god files (`<= 344` lines per non-test Go file), leaving 4 minor local smells. The underlying `cli/` backend (including `cli/canvasapi/` run in-process by `gui`) contains 8 god files (`1,299–2,294` lines), functions up to `636` lines, structs up to `36` fields, up to `10`-parameter functions, and package-level mutable state.

This spec breaks every smell into 6 test-verified refactoring waves:
1. **Wave 1 (`gui/`):** Remove `nonNilStringSlice`, extract generic RPC pointer/slice helpers, propagate `context.Context` and check git `--numstat`/`--name-status` + terminal initial-command write errors, bound exited PTY session retention, and move internal CLI/git/memory clients to option structs.
2. **Wave 2 (`cli/internal/canvasstore/`):** Split `loop_factory.go` (`2,294L`) into `loop_factory_shared.go`, `drops.go`, `outcomes.go`, `queue_jobs.go`, `improve_items.go`; split `config.go` (`602L`); replace 6–7 param signatures and group bloated `QueueJob`/`QueueJobUpdate` structs.
3. **Wave 3 (`cli/internal/scheduler/` + `cli/canvasapi/scheduler.go`):** Split `gantt.go` (`1,491L`, decomposing 636L `buildFeatureGanttAt`), `queue.go` (`1,485L`, replacing 4 global coordinator maps with `Coordinator`), `loop_ops.go` (`805L`), and `cli/canvasapi/scheduler.go` (`751L`, splitting 244L `executeQueueJob` and removing global `sharedParallelPool`).
4. **Wave 4 (`cli/internal/canvasacp/` + `cli/canvasapi/acp.go`):** Split `stream.go` (`1,741L`, unifying OpenCode/generic decoders and decomposing `decodeStreamProtocolLine`), split `opencode*.go` (`924L`+`919L`, splitting 335L `handleOpenCodeSSEData` and 9–10 param send methods), and split `cli/canvasapi/acp.go` (`1,484L`) into discovery/models/context/chat/title modules.
5. **Wave 5 (`cli/canvasapi/usage.go` + `cli/internal/canvasdecide/`):** Split `usage.go` (`551L`) & 36-field `ProviderUsage` into embedded domain sub-structs + per-provider files; split `classifier.go` (`649L`) and convert 6–10 param decision helpers (`saveDecisionMemory`, `UpsertDecision`) into option structs.
6. **Wave 6 (`graph`, `mcpserver`, `issuestore`, `migrater`, `reseter`, `initer`, `cmd/fabrik`):** Split `mcpserver/canvas.go` (`1,619L`), `mcpserver/handlers.go` (`736L`), `migrater/import.go` (`1,444L`), `cmd/fabrik/canvas.go` (`1,299L`), `graph/fresh.go` (`990L`) + `graph/build.go` (`877L`), `reseter/reseter.go` (`920L`), `issuestore/store.go` (`794L`), `initer/initer.go` (`732L`); decompose 250L+ functions (`DB.Smart`, `DB.Context360`, `extractTS`); remove `cmd/fabrik/root.go` `init()` + global `flow.OpenLoopStore`.

## Verification Gates
- `cd cli && go vet ./... && go test -race ./... && go build ./cmd/fabrik`
- `cd gui && go vet ./... && go test -race ./internal/... && go test -count=1 -skip TestParityGraphV3ParsesRealRepo . ./internal/... && go build . ./internal/...`
- `cd gui && go run github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0 generate bindings -clean=true -ts -i`
- `cd gui/frontend && bun run guard && bun test && bun run build`
- Structural target after all waves: non-test `.go` files `<= 450` lines (0 files `> 600` lines), functions `<= 120` lines, params `<= 5`, `0` `init()` hooks.
