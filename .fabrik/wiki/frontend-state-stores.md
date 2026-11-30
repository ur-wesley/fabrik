---
wiki_schema: 2
slug: frontend-state-stores
title: Frontend State Stores
kind: subsystem
generated_at: "2026-11-27T17:51:48Z"
version: v2.1.0
git_branch: main
git_commit: 5e3fb5406fe0c8ae31d5114973dcc0efb458a739
git_dirty: true
fabrik_version: 2.1.0
generator: acp:opencode/commandcode/meta/muse-spark-1.3-contributor
source_files:
    - gui/frontend/src/stores/chat-activity-store.ts
    - gui/frontend/src/stores/cli-status-store.ts
    - gui/frontend/src/stores/diff-prefs.ts
    - gui/frontend/src/stores/drop-store.ts
    - gui/frontend/src/stores/editor-prefs.ts
    - gui/frontend/src/stores/flow-store-blueprints.ts
    - gui/frontend/src/stores/flow-store-helpers.ts
    - gui/frontend/src/stores/flow-store.ts
---

> **Fabrik Wiki** · Version `v2.1.0` · Git `main@5e3fb54 (dirty)` · Generated `2026-11-27T17:51:48Z` · Generator `acp:opencode/commandcode/meta/muse-spark-1.3-contributor` · [llms.txt](llms.txt)

# Frontend State Stores

This page explains the GUI state layer in `gui/frontend/src/stores/`: which store owns flow blueprints, chat activity, drop scratchpad, CLI health, and editor/diff preferences, and how pure helpers and persisted signals keep them consistent. For the wider map of all stores and their selection rules, see [Store Landscape](store-landscape.md). For the retry, loading, and persistence primitives these stores build on, see [Async Decision Machines](async-decision-machines.md). For the backend operations they call, see [MCP Server Tools](mcp-server.md) and [CLI Command Surface](cli-entry.md).

## Overview

For the user, these stores are the memory of the desktop GUI. When a flow canvas keeps its unsaved `dirty` dot after adding a node, when a chat tab shows working/spinner state and then clears on done or error, when the drop scratchpad drawer stays open across views, when a banner says the helper CLI needs attention with Install / Select / Dismiss actions, and when the diff viewer remembers `unified` versus `split` or the external-editor picker remembers `auto` versus a custom command — that is this layer.

There are no new terminal commands or MCP tools defined in these eight files; they are GUI-only callers of an already-existing `api` boundary (`api.checkCLI()`, `api.installOrUpdateCLI()`, `api.selectCLIBinary()`, `api.clearCustomCLIPath()`, `api.getAppVersion()`, `api.canvasCreateDropItem()`, `api.canvasGetFlowCatalog()`, `api.canvasListWorkflows()`, `api.canvasGetWorkflow()`, `api.canvasSaveWorkflow()`, `api.canvasStartWorkflowRun()`, `api.canvasResumeWorkflowRun()`, and related workflow/drop calls). The user meets them through Flow Studio canvas and run controls, the Workbench Checks entry mentioned in starter-flow text, the chat activity indicators, the drop scratchpad with unsorted-item filtering and triage suggestions, the CLI status banner, the diff viewer toolbar (mode, wrap, whitespace, intra-line granularity, file tree), and the editor-preferences picker. Shared configuration lives under two storage keys consumed through versioned persistence configs: `STORAGE_DIFF_PREFS_KEY` and `STORAGE_EDITOR_PREFS_KEY`.

| Store | Location | Responsibility |
|---|---|---|
| Flow blueprint + run state | `gui/frontend/src/stores/flow-store.ts` | Catalogs, active `FlowDefinition`, `dirty`/`saving`, runs, step states, graph mutations |
| Flow blueprint constructors | `gui/frontend/src/stores/flow-store-blueprints.ts` | Starter, new-node, edge-append, clone, import builders |
| Flow decoding, validation, layout | `gui/frontend/src/stores/flow-store-helpers.ts` | JSON parsing, validation report, ELK layout, run-to-map, payload builders |
| Chat activity | `gui/frontend/src/stores/chat-activity-store.ts` | Per-session working/patch/done/error reduction from Wails events |
| Drop scratchpad + triage | `gui/frontend/src/stores/drop-store.ts` | Unsorted thoughts CRUD, loading/error/open, shared triage suggestions, `fabrik:drop-changed` |
| CLI health | `gui/frontend/src/stores/cli-status-store.ts` | `check` vs `action` machines, `needsAttention`, version, dismiss |
| Diff viewer prefs | `gui/frontend/src/stores/diff-prefs.ts` | `mode`, `wrap`, `ignoreWhitespace`, `lineDiffType`, `showFileTree` with Zod persistence |
| External editor prefs | `gui/frontend/src/stores/editor-prefs.ts` | `preset` + `customCommand` with Zod persistence and singleton accessor |

Sources: [gui/frontend/src/stores/flow-store.ts:L41-L57](gui/frontend/src/stores/flow-store.ts#L41-L57), [gui/frontend/src/stores/drop-store.ts:L1-L17](gui/frontend/src/stores/drop-store.ts#L1-L17), [gui/frontend/src/stores/diff-prefs.ts:L14-L28](gui/frontend/src/stores/diff-prefs.ts#L14-L28), [gui/frontend/src/stores/editor-prefs.ts:L19-L32](gui/frontend/src/stores/editor-prefs.ts#L19-L32)

## How it works

The architecture splits mutable SolidJS signals from pure derivation. `flow-store.ts`, `chat-activity-store.ts`, `drop-store.ts`, `cli-status-store.ts`, `diff-prefs.ts`, and `editor-prefs.ts` own signals and async side effects; `flow-store-blueprints.ts` and `flow-store-helpers.ts` export pure functions that take a `FlowDefinition` and return a new one, so canvas mutations stay testable without the event bus or network. Async fetches go through `createAsyncDecisionPreset` machines (`cli-status-check`, `cli-status-action`, `drop-store:fetch`) with `LOAD` then `tryWaitFor(not busy)`, while live updates arrive over `@wailsio/runtime` `Events.On(...)` subscriptions guarded for non-Wails dev runtimes.

```mermaid
flowchart TB
  subgraph signals["signal owners"]
    FS["useFlowStore<br/>gui/frontend/src/stores/flow-store.ts"]
    CA["useChatActivityStore<br/>chat-activity-store.ts"]
    DS["createDropStore<br/>drop-store.ts"]
    CLI["useCliStatusStore<br/>cli-status-store.ts"]
    DP["getDiffPrefsStore<br/>diff-prefs.ts"]
    EP["getEditorPrefsStore<br/>editor-prefs.ts"]
  end
  subgraph pure["pure derivation"]
    BP["buildNewFlowNode<br/>appendFlowEdge<br/>buildClonedFlowDefinition"]
    HL["parseFlowDefinitionJson<br/>validateFlowDefinition<br/>computeFlowAutoLayoutPositions<br/>stepRunsToStateMap"]
    RD["reduceChatPatch<br/>reduceChatDone<br/>reduceChatError<br/>reduceMarkWorking"]
  end
  subgraph effects["effects & persistence"]
    M["createAsyncDecisionPreset"]
    EV["Events.On CANVAS_EVENT_CHAT_PATCH<br/>FLOW_EVENT_STEP_STREAM"]
    PZ["loadZodPersistedOrLegacy<br/>saveZodPersisted<br/>PersistenceConfig"]
  end
  FS --> BP
  FS --> HL
  CA --> RD
  CA --> EV
  FS --> EV
  DS --> M
  CLI --> M
  DP --> PZ
  EP --> PZ
```

A flow edit flows `addNode() -> buildNewFlowNode() -> updateDefinition() -> setDefinition() + setDirty(true)`; a save flows `buildWorkflowSavePayload() -> api.canvasSaveWorkflow() -> parseFlowDefinitionJson(saved.definition_json) -> setDirty(false)`. A chat patch flows `Events.On(CANVAS_EVENT_CHAT_PATCH) -> reduceChatPatch() -> setActivity()`, with a second `reduceMarkWorking(prev, sid, true)` when `kind` is `question` or `permission` and `status` is `pending`. A preference change flows `update(patch) -> normalizePrefs() -> setPrefs() -> saveZodPersisted(DIFF_PREFS_CONFIG, next)`. Design decisions recur: trim and reject empty `session_id` values before touching chat state, deduplicate edges on `(from, from_port, to, to_port)`, default unknown step statuses to `passed`, and keep module-level signals for CLI/catalog versus `createRoot` singletons for chat/diff/editor so every component reads the same reactive source.

Sources: [gui/frontend/src/stores/flow-store.ts:L428-L454](gui/frontend/src/stores/flow-store.ts#L428-L454), [gui/frontend/src/stores/flow-store-helpers.ts:L141-L165](gui/frontend/src/stores/flow-store-helpers.ts#L141-L165), [gui/frontend/src/stores/chat-activity-store.ts:L64-L86](gui/frontend/src/stores/chat-activity-store.ts#L64-L86), [gui/frontend/src/stores/cli-status-store.ts:L13-L47](gui/frontend/src/stores/cli-status-store.ts#L13-L47), [gui/frontend/src/stores/diff-prefs.ts:L102-L118](gui/frontend/src/stores/diff-prefs.ts#L102-L118)

## Flow blueprints and run state

`flow-store.ts` is the owner of flow versus everything else: it holds catalog signals (`catalogAgents`, `catalogSkills`, `catalogNativeTools`, `catalogPresets`), library signals (`workflows`, `activeSlug`, `activeWorkflow`, `definition`, `dirty`, `saving`, `loadError`), and live-run signals (`activeRunId`, `runStatus`, `stepStates`, `recentRuns`, `selectedRunId`). Loaders fill them without inventing shapes: `loadCatalog()` calls `api.canvasGetFlowCatalog(repoPath)`, `loadWorkflows()` calls `api.canvasListWorkflows(projectId)`, `loadWorkflowBySlug()` parses `w.definition_json` with `parseFlowDefinitionJson()` and then clears `stepStates` and run pointers before `loadWorkflowRuns(w.id)`, and `loadRunSteps(run)` converts persisted step rows with `stepRunsToStateMap(run, steps)` so history and live streams share the `Record<node_id, WorkflowEventPayload>` shape.

Blueprint construction lives in `flow-store-blueprints.ts` and stays immutable. `buildStarterFlowDefinition(title, slug, description)` always emits one `trigger.manual` node at `{ x: 80, y: 180 }` with id `n_trigger`; `buildNewFlowNode(prev, input)` derives `n_<base36time>_<idx>` ids and grid fallback positions `100 + (n % 4) * 260` by `100 + floor(n / 4) * 140`; `appendFlowEdge()` returns the input unchanged if the same four-tuple already exists and otherwise defaults ports to `out`/`in`; `updateFlowDefinitionNode()`, `removeFlowDefinitionNode()`, and `disconnectFlowNode()` copy nodes/edges rather than mutating; `buildClonedFlowDefinition()` rewrites `-custom` and `-copy-<base36>` suffixes and deep-copies `position`, `config`, and `skills`; `buildImportedFlowDefinition()` rejects blueprints with zero nodes. `disconnectNode()` keeps the node but drops its edges, while `removeNode()` drops both, and `duplicateNode()` offsets the copy by `+32,+32` and appends ` (Copy)` to the title.

Validation and layout live in `flow-store-helpers.ts`. `decodeFlowNode()` and `decodeFlowEdge()` coerce unknown backend JSON with `recordString`/`recordNumber` defaults (`0,0` position, `out`/`in` ports) and strip empty descriptions; `validateFlowDefinition()` returns `{ valid, errors, warnings }` with codes such as `missing_slug`, `missing_title`, `empty_nodes`, `duplicate_node_id`, `double_subagent_prefix`, `missing_command`, `missing_mcp_target`, `missing_url`, `missing_repo_path`, `missing_sandbox_command`, `self_loop_edge`, `dangling_edge`, `invalid_from_port`, `cycle`, plus warnings `no_trigger` and `disconnected_node`. Cycle detection runs Kahn topological removal over forward edges only, explicitly ignoring `fail` and `review` ports so retry branches do not count as cycles. `computeFlowAutoLayoutPositions()` delegates to `computeElkLayout()` with fixed `224×96` nodes, `direction: RIGHT`, `gridSize: 16`, then remaps `thought_id -> { x, y }` for `applyFlowAutoLayoutPositions()`. Run control wraps the API with local optimism: `startRun()` clears `stepStates`, sets `running`, and on success sets `activeRunId`/`selectedRunId`/`runStatus`; `resumeRun()` takes only `approve | review | stop`; `cancelRun()` sets `cancelled`; `subscribeFlowEvents()` installs `FLOW_EVENT_STEP_STREAM` and `FLOW_EVENT_UPDATED` once via an `eventsSubscribed` guard and `untrack()` so event writes do not re-trigger subscriptions.

Sources: [gui/frontend/src/stores/flow-store.ts:L214-L249](gui/frontend/src/stores/flow-store.ts#L214-L249), [gui/frontend/src/stores/flow-store-blueprints.ts:L4-L28](gui/frontend/src/stores/flow-store-blueprints.ts#L4-L28), [gui/frontend/src/stores/flow-store-blueprints.ts:L59-L96](gui/frontend/src/stores/flow-store-blueprints.ts#L59-L96), [gui/frontend/src/stores/flow-store-helpers.ts:L293-L313](gui/frontend/src/stores/flow-store-helpers.ts#L293-L313), [gui/frontend/src/stores/flow-store-helpers.ts:L374-L428](gui/frontend/src/stores/flow-store-helpers.ts#L374-L428)

## Chat activity, drop scratchpad, and CLI status

Chat state answers "which session is doing what right now." `useChatActivityStoreRoot()` holds a single `createSignal<ChatActivityState>` seeded by `emptyChatActivityState()` inside a module-level `createRoot`, exposing only `activity()` and `markWorking(sessionId, active)`; the public hook deliberately does not expose `setActivity` to components. `mountChatActivityCoordinator()` is the only writer besides `markWorking`, subscribing to `CANVAS_EVENT_CHAT_PATCH`, `CANVAS_EVENT_CHAT_DONE`, and `CANVAS_EVENT_CHAT_ERROR`, validating each payload with `isPatchEnvelope`/`isDoneEnvelope`/`isErrorEnvelope` (`'event' in raw` versus `'session_id' in raw`), trimming `session_id`, and dropping empty ids. Reducers do the transition: `reduceChatPatch(prev, sid, data.event)`, `reduceChatDone(prev, sid)`, `reduceChatError(prev, sid, error)`, `reduceMarkWorking(prev, sid, active)`. The extra pending-question rule means an incoming `question`/`permission` event with `pending` status also marks the session working, so the UI spinner survives until the user answers.

Drop state answers "what unsorted thoughts are waiting, and is triage ready." `createStoreInner(initialOpen, deps)` holds `items`, `mutationError`, and `open`, fronted by `DropStoreState` (`items`, `loading`, `error`, `open`) and `DropStoreActions` (`setOpen`, `refresh`, `refreshByBoard`, `create`, `update`, `remove`). Fetching uses a `createAsyncDecisionPreset<DropFetchTarget, readonly CanvasDropItem[]>` keyed by `{ kind: 'project' | 'board', id }`, where `onTransition` writes `setItems(data)` only on `$OK` and clears `mutationError` on `LOAD`/`RESET`; `loading()` is `loading || revalidating` and `error()` prefers `mutationError` over machine error. `refreshByBoard('')` resets to empty instead of fetching, mutations optimistically patch the local array (`[...prev, value]`, `map` on update, `filter` on delete) and only set `mutationError` on `isErr()`, and `unsortedItems()` filters `status === 'unsorted'` for the badge count. Cross-component triage sharing bypasses the machine: module signals `sharedTriage` plus `setSharedTriageSuggestions(boardId, suggestions)`, `sharedTriageSuggestionsForBoard(boardId)` (returns `[]` when board ids mismatch), and `removeSharedTriageSuggestion(dropItemId)`, with `FABRIK_DROP_CHANGED` (`fabrik:drop-changed`) dispatched on `window` via `emitDropChanged()` for listeners outside Solid reactivity. `DropStoreDeps` (`loadByProject`, `loadByBoard`) defaults to `fetchDropItems`/`fetchDropItemsByBoard` but allows tests to inject fakes through `createDropStore(initialOpen, deps)`.

CLI state answers "can the GUI drive the helper binary." Module signals hold `appVersion` (seeded from `package.json`), `dismissed`, and a test-only `statusOverride`; two machines separate read from write: `checkMachine: createAsyncDecisionPreset<void, CLIStatus>` wrapping `api.checkCLI()`, and `actionMachine: createAsyncDecisionPreset<CliActionKind, CLIStatus>` wrapping `install | select | clear` dispatch to `api.installOrUpdateCLI()`, `api.selectCLIBinary()`, `api.clearCustomCLIPath()`. `currentStatus()` prefers `statusOverride ?? action.data ?? check.data`, so a just-completed install wins over a stale check without an extra round trip. `checking()` and `updating()` both test `loading || revalidating`, `error()` prefers action error over check error, `needsAttention()` is `status !== null && status.status !== 'ok'`, and `runAction()` clears the override, sends `LOAD`, waits for idle, then clears `dismissed` and adopts `gui_version` when non-empty. `loadAppVersion()` falls back to the current signal when `api.getAppVersion()` is empty or errors, and `resetCliStatusStoreForTest()` / `setCliStatusForTest()` give tests deterministic control without touching the machines' `run` functions.

Sources: [gui/frontend/src/stores/chat-activity-store.ts:L38-L62](gui/frontend/src/stores/chat-activity-store.ts#L38-L62), [gui/frontend/src/stores/drop-store.ts:L29-L56](gui/frontend/src/stores/drop-store.ts#L29-L56), [gui/frontend/src/stores/drop-store.ts:L88-L132](gui/frontend/src/stores/drop-store.ts#L88-L132), [gui/frontend/src/stores/cli-status-store.ts:L45-L65](gui/frontend/src/stores/cli-status-store.ts#L45-L65), [gui/frontend/src/stores/cli-status-store.ts:L84-L124](gui/frontend/src/stores/cli-status-store.ts#L84-L124)

## Preferences: persistence, normalization, and sharing

Diff and editor preferences answer "remember how I like to read and open code." Both use the same versioned Zod envelope: a `PersistenceConfig<'ready', T>` with `storageKey`, `version: 1`, `statusSchema: z.literal('ready')`, and a strict `contextSchema`, loaded with `loadZodPersistedOrLegacy({ config, fallback, parseLegacy })` and saved with `saveZodPersisted(config, next)`. `DiffPrefs` is `{ mode: 'unified' | 'split', wrap: boolean, ignoreWhitespace: boolean, lineDiffType: 'word-alt' | 'word' | 'char' | 'none', showFileTree: boolean }` defaulting to `{ mode: 'unified', wrap: false, ignoreWhitespace: false, lineDiffType: 'word-alt', showFileTree: true }`; `EditorPrefs` is `{ preset: 'auto' | 'cursor' | 'vscode' | 'zed' | 'windsurf' | 'system' | 'custom', customCommand: string }` defaulting to `{ preset: 'auto', customCommand: '' }`. Strict schemas reject unknown enum values, while legacy schemas accept `z.unknown().optional()` per field and then normalize: diff mode collapses anything not `split` to `unified`, booleans fall back per-field to defaults, and `lineDiffType` allow-lists the four literals; editor preset lowercases and trims before `safeParse`, falling back to `auto`, and coerces non-string `customCommand` to `''`.

| Preference | Values / defaults | Storage behavior |
|---|---|---|
| `DiffPrefs.mode` | `unified` (default), `split` | Strict enum; legacy unknown collapses to `unified` |
| `DiffPrefs.lineDiffType` | `word-alt` (default), `word`, `char`, `none` | Allow-listed; invalid values reset to `word-alt` |
| `DiffPrefs.wrap`, `ignoreWhitespace`, `showFileTree` | `false`, `false`, `true` | Non-boolean legacy input replaced by defaults |
| `EditorPrefs.preset` | `auto` (default) plus six named presets | Trimmed, lowercased, schema-checked; invalid becomes `auto` |
| `EditorPrefs.customCommand` | `''` (default) | Only strings kept; used when preset is `custom` |

Sharing is by singleton accessor, not prop drilling. `getDiffPrefsStore()` lazily creates one `createRoot` holding `createSignal(loadDiffPrefs())` and exposes `prefs()` plus `update(patch: Partial<DiffPrefs>)`, which merges, normalizes the whole object, sets the signal, and persists in one step so partial writes cannot leave a half-valid record. `useEditorPrefs()` loads once per root and persists on every `setPreset()` / `setCustomCommand()` via a shared `persist(next)` helper, while `getEditorPrefsStore()` caches that root in `cachedStore` for app-wide reuse. Because normalization runs on both load and update, hand-edited `localStorage` entries, older schema versions, and forward-unknown enum members all converge to a render-safe value instead of crashing the diff viewer or editor launcher; `PRESET_LABELS` and `editorDisplayLabel()` then map the normalized id to its display string with an `auto` fallback.

Sources: [gui/frontend/src/stores/diff-prefs.ts:L46-L95](gui/frontend/src/stores/diff-prefs.ts#L46-L95), [gui/frontend/src/stores/diff-prefs.ts:L102-L118](gui/frontend/src/stores/diff-prefs.ts#L102-L118), [gui/frontend/src/stores/editor-prefs.ts:L44-L70](gui/frontend/src/stores/editor-prefs.ts#L44-L70), [gui/frontend/src/stores/editor-prefs.ts:L82-L114](gui/frontend/src/stores/editor-prefs.ts#L82-L114), [gui/frontend/src/stores/flow-store-helpers.ts:L202-L258](gui/frontend/src/stores/flow-store-helpers.ts#L202-L258)
