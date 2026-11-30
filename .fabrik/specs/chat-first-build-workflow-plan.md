# Implementation Plan: Chat-First Build Workflow

Spec: `.fabrik/specs/chat-first-build-workflow.md` (the authority; this plan implements it).

## Global Constraints (bind every task)

- Frontend root: `gui/frontend/` (SolidJS + TypeScript, Bun). Tests use `bun:test` (`import { describe, expect, it } from 'bun:test'`), files named `*.test.ts` / `*.test.tsx` next to the source.
- Frontend gates (run from `gui/frontend`): `bun test <changed test files>`, then `bunx oxlint --deny-warnings <changed files>` and `bunx oxfmt <changed files>` (format the files you touched), then `bun scripts/class-guard.ts src` (must report 0 errors; warnings OK).
- Go gates (run from `cli`): `go test ./<pkg>/...`, `go vet ./<pkg>/...`, then `go build ./cmd/fabrik`.
- **Known pre-existing failures — not yours, do not fix:** `src/features/chats/model-picker-popover.tsx` TS errors in oxlint; `oxfmt --check` complaints on `model-picker-data.ts` / `model-picker-list.tsx`; flaky `OverviewView` / `OverviewWikiReader` tests; Go `TestFetchConsoleBillingMicroCents` in `cli/canvasapi`. **Never edit any `model-picker-*` file** (someone else is editing them).
- **Never run `git add`, `git commit`, `git stash`, `git checkout`, or `git reset`.** The controller snapshots your work.
- No `any`, `readonly` on interface fields and arrays, follow existing code style. Use `cn()` from `lib/utils` for classes, and the design tokens already used in the neighbouring files (`text-meta`, `text-muted`, `border-line`, `bg-panel`, `rounded-pill`, `text-accent`, etc.). No raw `text-sm`/`text-xs`; use `text-meta`, `text-body`, `text-label`, `text-code`.
- Use UI primitives from `src/components/ui/` (`Button`, `IconButton`, `Tabs`), never raw Kobalte imports.
- New feature code lives in `gui/frontend/src/features/chats/build-flow/`.
- Icons are UnoCSS classes like `i-mdi-graph-outline`.
- Shared type aliases: `CanvasQueueJob` from `../../../../bindings/github.com/ur-wesley/fabrik/gui/models` (adjust `../` depth), `CanvasThought`, `CanvasEdge`, `CanvasACPSession`, `CanvasSuggestedAction` from `src/types/canvas`.
- Relevant shapes (from bindings):
  - `CanvasThought`: `id, board_id, kind, title, body, issue_id?: string|null, meta_json: string, archived_at?: string, created_at, updated_at`.
  - `CanvasEdge`: `id, from_id, to_id, kind` (+ others).
  - `CanvasQueueJob`: `id, board_id, thought_id?: string|null, issue_id?: string|null, title, kind ('build'|'verify'|...), status ('queued'|'running'|'done'|'failed'|'cancelled'), tokens_in, tokens_out, error_text, started_at?, finished_at?, created_at, updated_at, run_id?: string`.
  - `CanvasACPSession`: `id, board_id, scope_json (JSON array of thought ids), title?, ...`.
- Buildable thought kinds (match the Go scheduler): `task`, `todo-draft`.

---

## Task 1: Pure build-flow model

Create `gui/frontend/src/features/chats/build-flow/build-flow-model.ts` and `build-flow-model.test.ts`.

Exports (exact names and signatures):

```ts
export type BuildStage = 'shape' | 'plan' | 'approve' | 'build' | 'verify' | 'ship' | 'done';
export const BUILD_STAGE_ORDER: readonly BuildStage[] = ['shape', 'plan', 'approve', 'build', 'verify', 'ship'];
export const BUILD_STAGE_LABEL: Readonly<Record<BuildStage, string>> = {
  shape: 'Shape', plan: 'Plan', approve: 'Approve', build: 'Build', verify: 'Verify', ship: 'Ship', done: 'Done',
};

export type BuildNextActionId =
  | 'draft_plan' | 'split_tasks' | 'accept_plan' | 'build_subtree'
  | 'open_tracker' | 'retry_run' | 'verify' | 'archive_tree' | 'none';

export interface BuildNextAction { readonly id: BuildNextActionId; readonly label: string; }

export interface ThreadBuildInput {
  readonly rootId: string | null;
  readonly thoughts: readonly CanvasThought[];
  readonly edges: readonly CanvasEdge[];
  readonly jobs: readonly CanvasQueueJob[];
  readonly pendingPatchCount: number;
}

export interface ThreadBuildState {
  readonly stage: BuildStage;
  readonly next: BuildNextAction;
  readonly rootId: string | null;
  readonly subtree: readonly CanvasThought[];   // root first, BFS order, archived EXCLUDED unless it is the root
  readonly taskCount: number;                    // buildable (task|todo-draft), non-archived, excluding root
  readonly jobs: readonly CanvasQueueJob[];      // threadJobs(...) result
  readonly latestRunId: string | null;
  readonly activeCount: number;                  // jobs with status queued|running
  readonly failedCount: number;                  // jobs in latest run with status failed|cancelled
}

export function resolveThreadRootId(scopeJson: string | null | undefined): string | null;
export function collectThreadSubtree(rootId: string | null, thoughts: readonly CanvasThought[], edges: readonly CanvasEdge[]): readonly CanvasThought[];
export function threadJobs(jobs: readonly CanvasQueueJob[], subtreeIds: ReadonlySet<string>): readonly CanvasQueueJob[];
export function latestRunId(jobs: readonly CanvasQueueJob[]): string | null;
export function deriveThreadBuildState(input: ThreadBuildInput): ThreadBuildState;
```

Rules:

- `resolveThreadRootId`: use `parseScopeIds` from `../chats-types` and return the first id or `null`.
- `collectThreadSubtree`: return `[]` if `rootId` is null or the root thought is missing. Use `collectSubtreeIds` from `../../graph/graph-tree-ops` (it already skips `rollup`/`context` edges). Map ids → thoughts and drop ids with no thought. Drop archived thoughts (`(t.archived_at ?? '') !== ''`), except keep the root even if it is archived.
- `threadJobs`: first take jobs whose `thought_id` is in `subtreeIds`. Then collect the non-empty `run_id`s of those jobs and also include any other job sharing one of those `run_id`s. No duplicates. Keep the input order.
- `latestRunId`: among jobs with a non-empty `run_id`, return the `run_id` of the job with the greatest `created_at` (string compare); `null` if none.
- `deriveThreadBuildState`. Compute `subtree`, `jobs`, `latestRunId`, `activeCount`, and `failedCount` (count only jobs in the latest run; if there is no run id, count over all thread jobs). Then decide the stage, **first match wins**:
  1. `pendingPatchCount > 0` → stage `approve`, next `{ id: 'accept_plan', label: 'Accept plan' }`.
  2. `rootId === null` or the root is not found → `shape`, next `{ id: 'draft_plan', label: 'Draft plan' }`.
  3. The root thought has `archived_at` non-empty → `done`, next `{ id: 'none', label: '' }`.
  4. `activeCount > 0` → `build`, next `{ id: 'open_tracker', label: 'Watch builds' }`.
  5. `taskCount === 0` and there are no thread jobs → `plan`, next `{ id: 'split_tasks', label: 'Split into tasks' }`.
  6. There are no thread jobs → `build`, next `{ id: 'build_subtree', label: 'Build it' }`.
  7. `failedCount > 0` → `verify`, next `{ id: 'retry_run', label: 'Retry failed' }`.
  8. The latest run has a job with `kind === 'verify'` and `status === 'done'` → `ship`, next `{ id: 'archive_tree', label: 'Ship & archive' }`.
  9. Otherwise → `verify`, next `{ id: 'verify', label: 'Verify' }`.

Tests (write first, cover each case): root resolution from `'["ct-1","ct-2"]'`, `''`, `'not json'`; subtree BFS order and archived filtering (root kept); `threadJobs` picking up a sibling job by shared `run_id`; `latestRunId`; one test per stage rule 1–9 above. Build fixtures with small factory functions like `features/graph/graph-tree-ops.test.ts` does (cast partial objects through a full literal; no `any`).

## Task 2: Typed build-flow actions

**Files:**
- Modify `gui/frontend/src/types/canvas/events.ts`: add `'action'` to `SuggestedActionKind` and add two optional fields to `CanvasSuggestedAction`: `readonly action?: string;` and `readonly target?: string;`.
- Modify `cli/internal/canvasacp/provider.go`: add `Action string \`json:"action,omitempty"\`` and `Target string \`json:"target,omitempty"\`` to the `SuggestedAction` struct (after `Kind`). Run `go build ./... && go test ./internal/canvasacp/...` from `cli`.
- Modify `gui/frontend/src/components/agent-stream/suggested-actions.ts`. `normalizeKind` must accept `'action'`. `normalizeAction` and `pushParsedEntry` must carry `action` and `target` through when they are non-empty strings, and must set `kind: 'action'` whenever `action` is one of the names in `BUILD_FLOW_ACTION_NAMES` (import from the new module). Add a test in `suggested-actions.test.ts`: a fenced ```` ```actions ```` block `[{"label":"Build it","action":"build_subtree","target":"ct-1"}]` parses to `{ label: 'Build it', prompt: 'Build it', kind: 'action', action: 'build_subtree', target: 'ct-1' }` (with some `id`).
- Create `gui/frontend/src/features/chats/build-flow/build-flow-actions.ts` + `build-flow-actions.test.ts`:

```ts
export const BUILD_FLOW_ACTION_NAMES = [
  'open_canvas', 'open_tracker', 'open_gantt', 'accept_plan', 'build_subtree',
  'verify', 'retry_run', 'archive_tree', 'split_tasks', 'draft_plan',
] as const;
export type BuildFlowActionName = (typeof BUILD_FLOW_ACTION_NAMES)[number];
export interface BuildFlowAction { readonly name: BuildFlowActionName; readonly target: string | null; }

export function isBuildFlowActionName(raw: string): raw is BuildFlowActionName;
export function buildFlowActionFromSuggested(action: CanvasSuggestedAction): BuildFlowAction | null; // kind==='action' && valid name; target = trimmed target or null

export interface BuildFlowDeps {
  readonly boardId: () => string | null;
  readonly repoPath: () => string | null;
  readonly rootId: () => string | null;              // thread root fallback when action.target is null
  readonly latestRunId: () => string | null;
  readonly openThought: (thoughtId: string) => void;  // navigates to Canvas
  readonly openTracker: (jobOrRunId: string | null) => void;
  readonly openGantt: (boardId: string, rootId: string) => void;
  readonly acceptPlan: () => Promise<void>;
  readonly sendPrompt: (prompt: string) => void;
  readonly enqueueSubtreeBuild: (boardId: string, rootId: string) => Promise<string | null>; // returns error message or null
  readonly enqueueVerify: (boardId: string, rootId: string) => Promise<string | null>;
  readonly retryRun: (boardId: string, runId: string) => Promise<string | null>;
  readonly archiveTree: (rootId: string) => Promise<string | null>;
  readonly notify: (kind: 'success' | 'error', message: string) => void;
}

export async function runBuildFlowAction(action: BuildFlowAction, deps: BuildFlowDeps): Promise<void>;
export const SPLIT_TASKS_PROMPT: string;  // 'Split the scoped feature into buildable task cards (kind "task") with dependencies, as canvas patches I can accept in one step.'
export const DRAFT_PLAN_PROMPT: string;   // 'Turn this conversation into a plan: one feature card plus buildable task cards (kind "task") with dependencies and acceptance criteria, as canvas patches I can accept in one step.'
```

`runBuildFlowAction` behaviour. Let `root = action.target ?? deps.rootId()` and `board = deps.boardId()`.
- `open_canvas`: if root, call `openThought(root)`; otherwise `notify('error','No plan node yet')`.
- `open_tracker`: call `openTracker(action.target ?? deps.latestRunId())`.
- `open_gantt`: needs board and root; call `openGantt(board, root)`. If either is missing, `notify('error', ...)`.
- `accept_plan`: `await acceptPlan()`.
- `split_tasks`: `sendPrompt(SPLIT_TASKS_PROMPT)`. `draft_plan`: `sendPrompt(DRAFT_PLAN_PROMPT)`.
- `build_subtree` / `verify` / `archive_tree`: need board and root. Call the matching dep. A non-null result → `notify('error', result)`. A null result → `notify('success', 'Build started' | 'Verify queued' | 'Archived')` respectively.
- `retry_run`: `runId = action.target ?? deps.latestRunId()`. It needs board and runId; call `retryRun`, then the success message is `'Retry queued'`.
- Missing board → `notify('error', 'No board selected')`. Missing root (where required) → `notify('error', 'No plan node yet')`.

Tests: `buildFlowActionFromSuggested` (valid, invalid name, wrong kind); and for `runBuildFlowAction`, one test per action using a fake deps object that records calls, including the missing-root and missing-board error paths.

## Task 3: `useThreadBuildFlow` hook

Create `gui/frontend/src/features/chats/build-flow/use-thread-build-flow.ts`. This is a SolidJS hook; no unit test is required, but keep all logic in Task 1's pure functions.

```ts
export interface UseThreadBuildFlowOptions {
  readonly boardId: () => string | null;
  readonly sessionId: () => string | null;
  readonly scopeJson?: () => string | null | undefined; // optional override; otherwise loaded via api.canvasGetACPSession
  readonly pendingPatchCount: () => number;
}
export interface ThreadBuildFlow {
  readonly state: () => ThreadBuildState;
  readonly thoughts: () => readonly CanvasThought[];
  readonly edges: () => readonly CanvasEdge[];
  readonly loading: () => boolean;
  readonly refresh: () => void;
}
export function useThreadBuildFlow(opts: UseThreadBuildFlowOptions): ThreadBuildFlow;
```

Behaviour:
- When `boardId` changes, load `api.canvasListThoughts(board)`, `api.canvasListEdges(board)`, and `api.canvasListQueueJobs(board)`. When `sessionId` is non-null (and there is no `scopeJson` override), also load `api.canvasGetACPSession(id)` to get `scope_json`. Each call returns a neverthrow `ResultAsync`; use `.isOk()`. Use a request sequence number so stale responses are ignored.
- Refresh (debounced 250 ms) on: `window` event `fabrik:graph-changed`; Wails events `CANVAS_EVENT_QUEUE_UPDATED` and `CANVAS_EVENT_CHAT_BOARD_CHANGED` (from `src/types/canvas`) via `Events.On` from `@wailsio/runtime`, wrapped in try/catch exactly like `features/chats/use-chats-threads.ts` does. Clean everything up with `onCleanup`.
- `state` is a `createMemo` over `deriveThreadBuildState({ rootId: resolveThreadRootId(scope), thoughts, edges, jobs, pendingPatchCount: opts.pendingPatchCount() })`.
- No board → an empty state (stage `shape`).

Verification: `bunx oxlint --deny-warnings` on the file, and `bun run build` from `gui/frontend` compiles.

## Task 4: Wire action chips into the chat

- `gui/frontend/src/components/agent-stream/suggested-action-chips.tsx`: in `actionIcon`, return `'i-mdi-lightning-bolt-outline'` for `action.kind === 'action'`. For action chips, hide the pencil "edit in composer" button (wrap it in `<Show when={action.kind !== 'action'}>`).
- Create `gui/frontend/src/features/chats/build-flow/build-flow-deps.ts` exporting `createBuildFlowDeps(input): BuildFlowDeps`. Inputs: `boardId`, `repoPath`, `rootId`, `latestRunId` accessors; `appActions` (the `actions` object from `useAppContext()`); `sendPrompt`; `acceptPlan`. Implement:
  - `openThought(id)` → `void appActions.openEntity({ kind: 'thought', id })`.
  - `openTracker(id)` → if `id` is non-null, `void appActions.openEntity({ kind: 'queue', id })`; otherwise `appActions.setScreen('tracker')`.
  - `openGantt(board, root)` → `appActions.setScreen('graph'); appActions.navigateCanvas({ sub: 'gantt', boardId: board, thoughtId: root })`.
  - `enqueueSubtreeBuild` → copy the body of `enqueueBuild` in `features/graph/use-graph-build-archive-actions.ts` (lines ~111–139: `readPreferredBuildModel`, `readPreferredBuildOrchestration`, `api.canvasSchedulerEnqueueSubtreeBuild`, then `void api.canvasSchedulerStartBoard(board)`). Return the error message or `null`, and dispatch `window.dispatchEvent(new CustomEvent('fabrik:graph-changed'))` on success.
  - `enqueueVerify` → copy `enqueueVerify` from the same file, with the title `Verify: <root title or id>` (fetch the title with `api.canvasGetThought(root)`, best effort).
  - `retryRun` → `api.canvasSchedulerRetryRun(board, runId)`, then `void api.canvasSchedulerStartBoard(board)`.
  - `archiveTree` → look at how `features/graph/use-graph-build-archive-actions.ts` calls `api.canvasArchiveThought` and use the same input with `IncludeTree: true` and `CloseIssues: true` (read the `canvasArchiveThought` signature in `lib/api/canvas-board.ts`).
  - `notify` → `toast.success` / `toast.error` from `solid-sonner`.
- `gui/frontend/src/features/chats/use-chat-pane-actions.ts`: add an optional option `runBuildFlow?: (action: BuildFlowAction) => void`. In `handleSuggestedAction`, before the existing logic: `const flow = buildFlowActionFromSuggested(action); if (flow !== null) { opts.runBuildFlow?.(flow); return; }`.
- `gui/frontend/src/features/chats/chat-center-pane.tsx`: create `const flow = useThreadBuildFlow({ boardId: () => local.boardId, sessionId: () => local.sessionId, pendingPatchCount: () => 0 })` (Task 9 replaces the `0`). Build deps with `createBuildFlowDeps` (`acceptPlan: async () => {}` for now; Task 9 replaces it; `sendPrompt: (p) => void stream.sendMessage(p)`). Pass `runBuildFlow: (a) => void runBuildFlowAction(a, deps)` to `useChatPaneActions`. Expose `flow` and `runFlow` locally for Tasks 6/8.

Verification: lint/format the touched files, `bun test src/components/agent-stream src/features/chats`, `bun run build`.

## Task 5: Start a chat without visiting Canvas (G1)

`gui/frontend/src/features/chats/use-chats-threads.ts`, `handleNewThread`. Today, if `effectiveBoardId()` is null it shows the toast `'No canvas board yet — open Graph once to create one'` and returns. Replace that with an async resolve:
1. Call `ensureProjectBoardForRepo(resolvedRepoPath() || opts.repoPath() || null, null)` from `../../lib/canvas-project`.
2. If that returns null (no repo), create a virtual project: `api.canvasCreateProject('Scratch', '')`. On success, `api.canvasCreateBoard(project.id, 'Main')`. Before creating, reuse an existing project titled `Scratch` with an empty `repo_path` from `api.canvasListProjects()` and its first board (`api.canvasListBoards`), so a second click does not create duplicates.
3. On success, `setSelectedBoardId(boardId)`, `setSelectedSessionId(null)`, and trigger the existing thread refetch (mark dirty or call the fetch function used by `markDirtyOrRefresh`).
4. If every step fails, `toast.error('Could not create a board for this chat')`.

Extract the pure decision into an exported helper in the same folder, `chat-board-bootstrap.ts`, with a test `chat-board-bootstrap.test.ts`: `pickScratchProject(projects): CanvasProject | undefined` returns the first project with `title === 'Scratch'` and an empty/blank `repo_path`.

## Task 6: Build-flow slash commands (G14)

`gui/frontend/src/features/chats/use-composer-controller.ts`:
- Append these entries to `SLASH_COMMANDS` (keep the existing ones first):
  `{ id: 'plan', hint: '/plan', desc: 'Draft a buildable plan' }`, `{ id: 'accept', hint: '/accept', desc: 'Accept pending plan changes' }`, `{ id: 'build', hint: '/build', desc: 'Build the plan' }`, `{ id: 'status', hint: '/status', desc: 'Show builds in Tracker' }`, `{ id: 'verify', hint: '/verify', desc: 'Queue a verify run' }`, `{ id: 'ship', hint: '/ship', desc: 'Ship & archive the plan' }`, `{ id: 'canvas', hint: '/canvas', desc: 'Show plan on Canvas' }`, `{ id: 'tracker', hint: '/tracker', desc: 'Open Tracker' }`.
- Export a pure map `SLASH_BUILD_FLOW: Readonly<Record<string, BuildFlowActionName>> = { plan: 'draft_plan', accept: 'accept_plan', build: 'build_subtree', status: 'open_tracker', verify: 'verify', ship: 'archive_tree', canvas: 'open_canvas', tracker: 'open_tracker' }`.
- Add the option `onBuildFlow?: (name: BuildFlowActionName) => void` to `UseComposerControllerOptions`. In `runSlash`, if `SLASH_BUILD_FLOW[id]` exists, call `opts.onBuildFlow?.(name)` (before the existing `if` chain, which then does nothing for these ids).
- Thread it through: `chat-composer.tsx` gets a new optional prop `onBuildFlow`, which it passes to `useComposerController`. `chat-center-pane.tsx` passes `onBuildFlow={(name) => runFlow({ name, target: null })}`.
- Also handle typed-and-sent slash text: the send path should not send `/build` etc. to the agent. Find where the composer send runs (`onSend`) and, if the trimmed draft exactly matches `/<id>` for an id in `SLASH_BUILD_FLOW`, run the flow, clear the draft, and do not send.
- Test in a new `use-composer-controller.test.ts` (or add to `chat-composer.test.ts` if it already tests `SLASH_COMMANDS`): every `SLASH_BUILD_FLOW` key exists in `SLASH_COMMANDS`, and every value is in `BUILD_FLOW_ACTION_NAMES`.

## Task 7: Plan and Builds tabs in the chat context sidebar (G8)

`gui/frontend/src/features/chats/context-sidebar/chat-context-sidebar.tsx` has `type ContextTab = 'context' | 'outline' | 'files' | 'diff'`, a zod enum, and `CONTEXT_TABS`. Add `'plan'` and `'builds'`: put `plan` after `context`, and `builds` after `plan` (labels `Plan`, `Builds`). Update the zod enum too.

- Inside the sidebar, call `useThreadBuildFlow({ boardId: () => local.boardId, sessionId: () => local.sessionId, pendingPatchCount: () => 0 })`.
- New component `context-sidebar/chat-context-plan.tsx`. Props: `state: ThreadBuildState`, `onOpenThought(id)`, `onOpenGantt()`. Render:
  - A header row with buttons `Show on Canvas` (icon `i-mdi-graph-outline`, calls `onOpenThought(rootId)`) and `Gantt` (icon `i-mdi-chart-gantt`), both disabled when `rootId === null`.
  - The subtree as a list (root first). Each row shows the kind icon (`thoughtKindIcon(kind)` from `../chats-types`), the title (truncate), an issue chip when `issue_id` is set (`text-code text-muted`), and a status dot from the thought's latest job (`running` → `bg-accent animate-pulse`, `failed` → `bg-danger`, `done` → `bg-success`, else none). Clicking a row calls `onOpenThought(id)`.
  - Empty state (`rootId === null`): `No plan yet. Type /plan or ask the agent to draft one.` in `text-meta text-muted`.
- New component `context-sidebar/chat-context-builds.tsx`. Props: `state: ThreadBuildState`, `onOpenJob(jobId)`, `onRetry()`. Render a summary line `<active> running · <failed> failed · <total> jobs`, then the thread jobs newest first (by `created_at`). Each row shows the title, kind, status, and tokens `tokens_in + tokens_out` formatted with `formatTokens` from `../chat-center-helpers` if it is exported there (otherwise plain numbers). Clicking a row calls `onOpenJob(id)`. When `failedCount > 0`, show a `Retry failed` button calling `onRetry()`. Empty state: `No builds yet.`
- Wire the callbacks: `onOpenThought` → the existing `handleOpenThought` in the sidebar; `onOpenGantt` → `actions.setScreen('graph'); actions.navigateCanvas({ sub: 'gantt', boardId, thoughtId: rootId })`; `onOpenJob` → `actions.openEntity({ kind: 'queue', id })`; `onRetry` → `api.canvasSchedulerRetryRun(boardId, latestRunId)` then `api.canvasSchedulerStartBoard(boardId)`, with toasts.
- Badge counts on the tabs (see how the existing outline badge works): `plan` shows `taskCount` when > 0; `builds` shows `activeCount` when > 0.
- Add a small render test `chat-context-plan.test.tsx`, following an existing `*.test.tsx` in `features/chats` for the render setup: the empty state text renders when `rootId` is null, and rows render for a 2-node subtree.

## Task 8: Stage bar in the chat (G9)

Create `gui/frontend/src/features/chats/build-flow/chat-build-stage-bar.tsx`:

```ts
export interface ChatBuildStageBarProps {
  readonly state: ThreadBuildState;
  readonly busy?: boolean;
  readonly onNext: (id: BuildNextActionId) => void;
  readonly onOpenCanvas: () => void;
  readonly onOpenTracker: () => void;
}
```

- One slim row (`flex items-center gap-2 border-b border-line px-3 py-1.5 text-meta`). It shows the stages from `BUILD_STAGE_ORDER` as small pills joined by `›`: the current stage gets `bg-accent/10 text-accent-text`, earlier stages get `text-muted` with an `i-mdi-check` icon, and later stages get `text-muted/60`. When the stage is `done`, render all stages as completed.
- On the right: a primary `Button size="sm"` with `state.next.label`, shown when `next.id !== 'none'` and disabled while `busy`, calling `onNext(next.id)`. Then two `IconButton`s: `i-mdi-graph-outline` "Show on Canvas" and `i-mdi-format-list-checks` "Open Tracker".
- When `activeCount > 0`, show `<n> building` with a pulsing dot next to the stage pills.
- Render it in `chat-center-pane.tsx` directly under `<ChatCenterHeader … />`, only when `local.sessionId !== null` and `local.compact !== true`. Map `onNext(id)` to `runFlow({ name: <map>, target: null })` using this map: `draft_plan→draft_plan, split_tasks→split_tasks, accept_plan→accept_plan, build_subtree→build_subtree, open_tracker→open_tracker, retry_run→retry_run, verify→verify, archive_tree→archive_tree`. Export it from `build-flow-model.ts` as `NEXT_ACTION_TO_FLOW: Readonly<Record<Exclude<BuildNextActionId,'none'>, BuildFlowActionName>>` (add it in this task, along with a test that every key is mapped).
- Render test `chat-build-stage-bar.test.tsx`: the current stage pill has `aria-current="step"`, and the next-action button label shows and fires `onNext`.

## Task 9: Accept plan in one click (G2)

- Create `gui/frontend/src/features/chats/build-flow/pending-patches.ts` + test:

```ts
export interface PendingPatch { readonly eventId: string; readonly rawPatchJSON: string; }
export function collectPendingPatches(events: readonly AgentStreamEvent[], applied: ReadonlySet<string>): readonly PendingPatch[];
// events with kind === 'patch' and non-empty rawPatchJSON, whose id is not in `applied`, in stream order; dedupe by id.
export function loadAppliedPatchIds(sessionId: string): ReadonlySet<string>;   // localStorage key `fabrik.chat.appliedPatches.<sessionId>`, JSON string[]; try/catch → empty set
export function saveAppliedPatchIds(sessionId: string, ids: ReadonlySet<string>): void; // try/catch, ignore errors
export function firstCreatedRootCandidate(createdIds: readonly string[]): string | null; // first non-empty id starting with 'ct-'
```

  Check `AgentStreamEvent` in `components/agent-stream/agent-stream-console.tsx` for the exact `id`, `kind`, and `rawPatchJSON` field names.
- `use-chat-center-state.ts`: when `sessionId` changes, seed `appliedPatchIds` from `loadAppliedPatchIds`. Whenever it changes and a session is set, persist it with `saveAppliedPatchIds`.
- `use-chat-pane-actions.ts`: add `handleAcceptPlan(): Promise<void>`. It applies every pending patch **sequentially** with the existing `handleApplyPatch` logic, but suppresses the per-patch toast. Refactor `handleApplyPatch` into an inner `applyOne(raw, eventId, { quiet })` so both paths share the code. It collects the created ids. If any apply fails, it stops and toasts `Accepted <n> of <m> changes: <error>`. Otherwise it toasts `Plan accepted (<m> changes)`. After success, if the session has no scope yet (read it with `api.canvasGetACPSession`, parse it with `parseScopeIds`) and `firstCreatedRootCandidate(created)` is non-null, call `api.canvasChatSetScope(sessionId, JSON.stringify([rootId]))`. Also write `origin_session_id` into that root thought's `meta_json`: read it with `api.canvasGetThought`, parse the JSON object (fall back to `{}`), and set `origin_session_id`. Then call `api.canvasUpdateThought(id, input)`; check the `CanvasThoughtInput` shape in `lib/api/canvas-board.ts` and pass the existing `BranchID`/`Kind`/`Title`/`Body`/`FileRefsJSON` unchanged. Finally dispatch `fabrik:graph-changed`.
- `chat-center-pane.tsx`: `pendingPatchCount: () => collectPendingPatches(state.events(), state.appliedPatchIds()).length` for `useThreadBuildFlow`, and `acceptPlan: actions.handleAcceptPlan` for the deps.
- Also render an "Accept plan (<n>)" pill in the stage bar area. Task 8's stage bar already shows `Accept plan` as the next action when there are pending patches, so no extra UI is needed beyond that.
- Tests: `pending-patches.test.ts` covers collection order, applied filtering, dedupe, `firstCreatedRootCandidate`, and the load/save round-trip (stub `globalThis.localStorage` with a Map-backed object in the test).

## Task 10: Build outcomes in the agent's next turn (G7, Go)

`cli/canvasapi/acp_context.go`. `buildScopedContext(ctx, boardID, scopeIDs)` builds the scoped context string. Add a section after the outcomes, written by a new function `writeScopedBuilds(ctx, sb, boardID, scopedSet map[string]bool)`:
- Load `canvasstore.ListQueueJobs(ctx, boardID)` and `canvasstore.ListThoughts` / `canvasstore.ListEdges`. Collect the subtree ids of each scoped thought with `canvasstore.CollectSubtreeThoughtIDs(edges, id)`.
- Select jobs whose `ThoughtID` (a `*string`; check the struct in `cli/internal/canvasstore`) is in the subtree set. Keep the 8 most recent by `CreatedAt` (string compare, descending).
- If there are none, write nothing. Otherwise write:

```
Recent builds for scoped work (newest first):
- [<status>] <kind> "<title>" job=<id> run=<run_id>
    error: <first line of ErrorText, max 160 chars>     (only when status is failed and ErrorText non-empty)
```

- Make the formatting a pure function `formatScopedBuilds(jobs []canvasstore.QueueJob, subtree map[string]bool, limit int) string` and unit test it in `acp_context_builds_test.go` (no DB needed): empty → `""`; ordering; limit; failed error line truncation to 160 chars; jobs outside the subtree excluded.
- Gates: `cd cli && go test ./canvasapi/ -run 'Scoped|Build' && go vet ./canvasapi/ && go build ./cmd/fabrik`.

## Task 11: Teach the canvas agent the action chips (Go template)

`cli/internal/tmpl/agents/canvas.md`, line 31, currently describes the fenced `actions` block with `{"label","prompt"}`. Replace that bullet with:

```
- When offering follow-up steps, emit a fenced `actions` block. Two entry shapes:
  - Prompt chip: `{"label": "...", "prompt": "..."}` (sends the prompt back to you).
  - App action chip (runs instantly in the app, no reply needed): `{"label": "...", "action": "<name>", "target": "<thought or run id, optional>"}` with `<name>` one of `open_canvas`, `open_tracker`, `open_gantt`, `accept_plan`, `build_subtree`, `verify`, `retry_run`, `archive_tree`.
  Prefer app action chips for navigation and for accept/build/verify/ship steps.
- Build flow for a thread: Shape (ask clarifying questions) → Plan (emit ONE feature card plus task cards as canvas patches; revise the same cards on later turns instead of re-creating) → user accepts → Build → Verify → Ship. Do not edit code or enqueue builds before the user accepts the plan.
```

Then check whether any Go test compares the template text (`grep -rn "fenced \`actions\`" cli`), and update it if so. Gates: `cd cli && go test ./internal/tmpl/... ./internal/canvasacp/... && go build ./cmd/fabrik`.

## Task 12: "Open chat" from Tracker jobs (G11/G12)

- Create `gui/frontend/src/features/chats/build-flow/origin-session.ts` + test:

```ts
export function findOriginSessionId(
  thoughtId: string,
  thoughts: readonly CanvasThought[],
  edges: readonly CanvasEdge[],
  sessions: readonly CanvasACPSession[],
): string | null;
```

  Rules:
  1. Walk up from `thoughtId` to its ancestors via reverse structural edges (edge `to_id === current` → `from_id`, skipping `rollup` and `context` edges; BFS, cycle-safe). The walk starts with `thoughtId` itself.
  2. For each visited thought in BFS order: if its `meta_json` parses to an object with a string `origin_session_id` that matches a session id in `sessions`, return it.
  3. Otherwise, return the id of the first session (most recent `last_message_at` first) whose `parseScopeIds(scope_json)` contains any visited thought id.
  4. Otherwise `null`.
- Tracker: find where a job row is rendered in `gui/frontend/src/features/tracker/` (`sequential-queue-pane.tsx` / `build-queue-preview.tsx`; look for per-job action buttons such as cancel/retry). Add an `IconButton` `i-mdi-chat-outline` labelled "Open chat", shown when the job has a `thought_id`. On click: load `api.canvasListThoughts(job.board_id)`, `api.canvasListEdges(job.board_id)`, and `api.canvasListACPSessions(job.board_id)`, then compute `findOriginSessionId`. If it finds one, `appActions.openEntity({ kind: 'chat', id })`; otherwise `toast.info('No chat linked to this job')`. Put the loader in a small helper `openOriginChatForJob(job, appActions)` in `origin-session.ts` (keep `findOriginSessionId` pure and tested).
- Tests: `origin-session.test.ts` covers meta-based match on an ancestor, scope-based match picking the most recent session, and null.
