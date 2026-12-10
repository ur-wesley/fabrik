# Chat Bulletproofing Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Nothing ends a chat turn early. Anything the user asks for in chat happens from chat. "Use subagents" sends the work to another provider automatically.

**Architecture:** Three layers. (1) A *never-stop core* in `cli/canvasapi`: keepalive, forwarded child prompts, typed turn errors, provider failover, a fallback when the host is offline. (2) *Host-side subagent routing*: a configured cross-provider pool picks the target on the server, so routing does not depend on the model following prompt text. (3) *Prompt contract cleanup*: remove the "ask once" stops and block the native subagent tool when the pool is active.

**Tech Stack:** Go (`cli/canvasapi`, `cli/internal/canvasacp`, `cli/internal/mcpserver`, `cli/internal/canvasstore`), SolidJS frontend (`gui/frontend/src/features/chats`), Wails events.

**Spec:** This file (Findings section below) + `.fabrik/specs/chat-first-control-plane.md` (E1, E9, E12, E13).

## Global Constraints

- Gates before closing any task: `cd cli && go test ./... && go vet ./... && go build ./cmd/fabrik`; for frontend tasks also `cd gui/frontend && bun run test && bun run typecheck`.
- New RPCs need `remote_access_overrides.go` entries plus regenerated pathargs (spec E16).
- New Wails events need scoping in `remote_access_resolve.go`.
- Never fall back silently: every automatic reroute (provider failover, subagent pool retry, host-offline fallback) emits one visible activity event that names the old target, the new target and the reason.
- Escalating from read-only to write access is a security boundary. It still needs explicit user consent and is the only confirmation that remains.
- Track tasks in `bd`, not markdown TODOs.

---

## Findings (smell check, verified against code 2026-12-10)

### P0: things that stop the chat today

| # | Finding | Where |
|---|---|---|
| F1 | **Long subagent kills the parent turn.** A sync `subagent_run` blocks the parent's MCP tool call. Child steps reach the chat through `emitSynthetic`, but that never resets the provider adapter's idle timer, so the parent is cancelled with `errAgentIdleTimeout` after 10 minutes without activity while the child is still working. | `canvasapi/acp_chat.go:208`, `canvasacp/send_timeout.go:14`, `canvasacp/claude.go:283` |
| F2 | **A question from a subagent fails the subagent.** `streamSubagentReplyWithEvents` calls `handleHeadlessQueueControlEvent(..., QueueJob{})`. With no `OriginSessionID`, `replyHeadlessQuestion` rejects the question and returns `"interactive question not supported in headless queue"`. | `canvasapi/workflows.go:588`, `canvasapi/scheduler_executor.go:541-568` |
| F3 | **No provider failover.** Rate limits, exhausted quota, auth failures and CLI crashes fail the turn and pause the queue. The only automatic retry is the stale-session replay (E12). | `canvasapi/acp_chat_stream.go:261-301`, `:409`, `:967` |
| F4 | **Host offline is a dead end.** `thread_delegate`, `canvas_queue process`, `thread_worktree` and `git_ship` return `hostOfflineError` when no GUI or headless host is running. Spec E1 promised an in-process fallback that was never built. Each call also has a 60s cap. | `mcpserver/thread_tools.go:20-60`, `mcpserver/canvas_think.go:268` |
| F5 | **The circuit-breaker message points to a missing button.** After 3 auto-turns the backend posts "press Resume". No frontend code listens for `canvas-chat-continuation`, and the Resume chip only appears when the *queue* is paused, which it is not here. | `canvasapi/continuation.go:144-157`, `features/chats/chat-queue-chips.tsx:109` |
| F6 | **Confirmation stops written into the prompts.** The delegation rules say "overrides … after one confirmation". `session_switch_agent` says "Ask the user once, then switch". Non-code agents (canvas/discuss/architect/dispatch) refuse code work instead of switching. | `canvasacp/subagent_contract.go:16`, `mcpserver/register.go:243` |

### P0: subagent routing (the main ask)

| # | Finding | Where |
|---|---|---|
| F7 | **"Use subagents" stays on the same provider.** The contract says "Same-provider subagents: use your native subagent tool". When no target is given, `resolveSubagentProviderModelFor` falls back to `parentProvider`. No cross-provider default or pool exists. | `canvasacp/subagent_contract.go:10`, `canvasapi/subagent_run.go:395` |
| F8 | **The native subagent tool is never blocked**, so even with cross-provider overrides configured, the model can pick Claude `Task`/`Agent` or OpenCode `task`. Prompt text is the only guard. | `canvasacp/claude_args.go:28` |
| F9 | **Agent names are strict.** `general`, `general-purpose`, `research`, `review` and similar names fail with `unknown subagent` and no suggestions. Only *targets* get did-you-mean help. | `canvasapi/subagent_run.go:609` |
| F10 | **Target health only checks for a binary on PATH.** Auth state and quota are ignored, so a "healthy" target can fail at runtime, and nothing retries the next target. | `canvasapi/subagent_targets.go:101-113` |

### P1/P2: code smells

| # | Finding | Where |
|---|---|---|
| S1 | Agent templates exist in **4 directories in 2 variants** (`cli/internal/tmpl` = `install/templates`; `cli/internal/plugin/fabrik` = `plugins/fabrik`). They will drift. | agents/*.md |
| S2 | Agent behaviour is defined in **two parallel `switch` blocks** (`agentTurnDirective` and the suffix in `buildOpenCodePrompt`) plus the md files, so there are three places to keep in sync. | `canvasacp/opencode_prompt.go:216-326` |
| S3 | Errors are classified by **matching message strings**: `isStaleProviderSessionError` in Go, and the frontend `isTurnInFlightMessage` matches the backend error text. | `acp_chat_stream.go:336`, `chat-busy-send.ts:7` |
| S4 | **280 files / +13k −6.5k uncommitted on `main`.** One bad edit could lose a lot of work. | git |
| S5 | Child events that arrive after the parent turn ends are dropped silently (`emitSynthetic` turn mismatch). Progress from late or background children is lost. | `acp_chat.go:222` |
| S6 | Process-wide singletons (`defaultActiveTurns`, `defaultChatStore`, `defaultPromptBridge`) make the scenario tests below order-sensitive. Reset them in `TestMain`/`t.Cleanup`. | `acp_chat.go` |

## Review Focus

1. **A subagent running over 10 minutes with no parent output**: the parent turn must survive (T1, test `TestParentTurnSurvivesLongSubagent`).
2. **The user says "use subagents" with a pool configured and the parent on Claude**: the run goes to a non-Claude pool target, and native `Task` is unavailable (T8+T10, `TestSubagentRunNoTargetPicksCrossProviderPool`, `TestClaudeArgsDisallowNativeTaskWhenPoolActive`).
3. **Provider returns 429/quota mid-chat before any output**: the turn finishes on the next provider in the chain, and the switch is visible (T4, `TestStreamChatFailsOverOnRateLimit`).
4. **A child question while the user is away**: it reaches the parent chat card, times out after 10 minutes, then is auto-answered with "use your best judgment", and the child continues (T2, `TestSubagentQuestionForwardedThenDefaulted`).
5. **GUI closed while the agent calls `thread_delegate`**: it degrades to a sync in-process `subagent_run` with a notice instead of an error (T5, `TestThreadDelegateFallsBackWhenHostOffline`).

---

## Phase 0: Safety net

### Task 0: Bank the WIP and get the gates green

- [ ] **Step 1:** `git switch -c chat-bulletproof` and commit the current 280-file working tree in logical commits (ask the user first: conservative profile).
- [ ] **Step 2:** Run `cd cli && go test ./... && go vet ./...` and `cd gui/frontend && bun run test`. Expected: all PASS. File one `bd` bug per failure, and fix them before Task 1.

---

## Phase 1: Never-stop core

### Task 1: Keep the parent turn alive during child work (F1)

**Files:**
- Modify: `cli/internal/canvasacp/provider.go` (new optional interface)
- Modify: `cli/internal/canvasacp/claude.go`, `opencode.go`, `acp_stdio.go`, `antigravity.go`, `cursor.go`, `exec_adapter.go` (implement it)
- Modify: `cli/canvasapi/acp_chat.go` (`emitSynthetic` touches the turn)
- Modify: `cli/canvasapi/subagent_run.go` (heartbeat ticker)
- Test: `cli/canvasapi/acp_chat_keepalive_test.go`, `cli/internal/canvasacp/send_timeout_test.go`

**Interfaces:**
- Produces: `type TurnToucher interface { TouchTurn(h SessionHandle) }` in `canvasacp`; each adapter calls `resetIdleFunc` on the active turn for `h`.
- Produces: `func (s *activeTurnStore) touch(sessionID string)`. It looks up `defaultChatStore.get(sid)` and calls `TouchTurn` when the provider implements it.
- Produces: `const subagentHeartbeatInterval = 60 * time.Second` in `subagent_run.go`.

- [ ] **Step 1: Failing test** `TestParentTurnSurvivesLongSubagent`: a fake provider with idle timeout `200ms` whose stream stays silent for `600ms`. `emitSynthetic` is called every `100ms`. Assert the turn ends without an error event whose `Detail` contains `"idle timeout"`.
- [ ] **Step 2:** Run `go test ./canvasapi -run TestParentTurnSurvivesLongSubagent`. Expected: FAIL (idle timeout).
- [ ] **Step 3:** Implement `TurnToucher` on all adapters, and call `s.touch(id)` inside `emitSynthetic` after a successful delivery.
- [ ] **Step 4:** In `RunSubagent`, start a ticker that sends `PatchEvent{Kind: EventKindSession, Status: "heartbeat", Agent: agent}` straight to `in.OnEvent`, bypassing the forwarder's noise filter. Session events are ephemeral (`acp_chat_stream.go:870`), so they are never persisted. Add `TestSubagentHeartbeatNotPersisted`, which asserts that `activityJSON` has no `heartbeat`.
- [ ] **Step 5:** Run `go test ./canvasapi ./internal/canvasacp`. Expected: PASS.
- [ ] **Step 6:** Commit `fix(chat): keep parent turn alive while subagents run`.

### Task 2: Forward subagent questions to the parent chat (F2)

**Files:**
- Modify: `cli/internal/hostipc/server.go` (route `POST /v1/subagent/prompt`)
- Modify: `cli/canvasapi/host_dispatch.go` (handler → `defaultPromptBridge.ForwardQuestion` with `SourceKind: "subagent"`)
- Modify: `cli/canvasapi/workflows.go:588` (subagent path uses a new handler instead of `handleHeadlessQueueControlEvent`)
- Create: `cli/canvasapi/subagent_prompt.go`
- Test: `cli/canvasapi/subagent_prompt_test.go`

**Interfaces:**
- Produces: `func replySubagentChildQuestion(ctx context.Context, interactive canvasacp.InteractiveProvider, handle canvasacp.SessionHandle, q *canvasacp.QuestionRequest, forward subagentPromptForwarder) error`
- Produces: `type subagentPromptForwarder func(ctx context.Context, q *canvasacp.QuestionRequest) (QuestionReply, error)`. The production version POSTs to `/v1/subagent/prompt` with `FABRIK_HOST_TOKEN`/`FABRIK_SESSION_ID`.
- Produces: `func defaultQuestionAnswer(q *canvasacp.QuestionRequest) QuestionReply`. It picks the option marked recommended, else the first option, else the free text `"No answer from the user; proceed with your best judgment and state the assumption."`

- [ ] **Step 1: Failing tests:**
  - `TestSubagentQuestionForwardedThenDefaulted`: the forwarder returns a `context.DeadlineExceeded`-wrapped error. Assert `ReplyQuestion` was called with `defaultQuestionAnswer(q)`, the function returned `nil`, and `RejectQuestion` was never called.
  - `TestSubagentQuestionForwardedAnswer`: the forwarder returns `{"answer":"B"}`. Assert `ReplyQuestion` received it.
  - `TestSubagentQuestionHostOffline`: the forwarder returns a host-offline error. Assert the default answer is used and an activity event `Title: "Subagent question auto-answered"` is emitted.
- [ ] **Step 2:** Run them. Expected: FAIL (undefined).
- [ ] **Step 3:** Implement. Queue jobs keep `replyHeadlessQuestion`, but swap their final `RejectQuestion` + error for `defaultQuestionAnswer` too. Add `TestHeadlessQueueQuestionWithoutOriginDefaults`.
- [ ] **Step 4:** Run `go test ./canvasapi ./internal/hostipc`. Expected: PASS.
- [ ] **Step 5:** Commit `feat(subagent): forward child questions to parent chat, default on timeout`.

### Task 3: Typed turn-error classes (S3, prerequisite for T4)

**Files:**
- Create: `cli/canvasapi/turn_errors.go`
- Modify: `cli/canvasapi/acp_chat_stream.go` (`isStaleProviderSessionError` → `classifyTurnError(err) == TurnErrStale`)
- Modify: `cli/canvasapi/acp_chat.go` (`TurnError` gains `Code string`)
- Modify: `gui/frontend/src/features/chats/chat-busy-send.ts` (match the code prefix)
- Test: `cli/canvasapi/turn_errors_test.go`

**Interfaces:**
- Produces: `type TurnErrClass string` with constants `TurnErrStale="stale_session"`, `TurnErrRateLimited="rate_limited"`, `TurnErrQuota="quota_exhausted"`, `TurnErrAuth="auth_failed"`, `TurnErrProviderDown="provider_unavailable"`, `TurnErrInFlight="turn_in_flight"`, `TurnErrUnknown="unknown"`.
- Produces: `func classifyTurnError(err error) TurnErrClass`, plus `func (c TurnErrClass) Failoverable() bool` (true for rate_limited, quota_exhausted, auth_failed, provider_unavailable).
- Produces: `TurnError.Error()` renders as `"[<code>] <msg>"`. `ErrTurnInFlight`'s message becomes `"[turn_in_flight] fabrik: session already has an active turn"`.

- [ ] **Step 1: Failing test** `TestClassifyTurnError`, table-driven:
  - `"429 Too Many Requests"`, `"rate_limit_error"`, `"overloaded_error"` → rate_limited
  - `"usage limit reached"`, `"insufficient_quota"`, `"credit balance is too low"` → quota_exhausted
  - `"invalid api key"`, `"not logged in"`, `"please run /login"`, `"401"` → auth_failed
  - `"executable file not found"`, `"exit status 1"` with no output, `"connection refused"`, `"ECONNRESET"` → provider_unavailable
  - existing stale patterns → stale_session; `ErrTurnInFlight` → turn_in_flight
- [ ] **Step 2:** Run. Expected: FAIL.
- [ ] **Step 3:** Implement with `errors.Is` first, then lowercase pattern tables, kept in one file next to the stale patterns.
- [ ] **Step 4:** Frontend: `isTurnInFlightMessage` checks `message.includes('[turn_in_flight]') || <old text>`. Update `chat-busy-send.test.ts`.
- [ ] **Step 5:** Run Go and frontend tests. Expected: PASS. Commit `refactor(chat): typed turn error classes`.

### Task 4: Provider failover chain (F3)

**Files:**
- Modify: `cli/internal/canvasstore/config.go` (`ACPConfig`)
- Modify: `cli/canvasapi/acp_chat_stream.go` (`chatTurnAttempts.run`)
- Create: `cli/canvasapi/turn_failover.go`
- Modify: `gui/frontend/src/features/settings/...` (chain editor; follow the existing provider settings pane)
- Test: `cli/canvasapi/turn_failover_test.go`

**Interfaces:**
- Consumes: `classifyTurnError`, `Failoverable()` (T3); `SetChatProvider(sessionID, provider, model string) (ACPSession, error)` (`acp_chat_rewind.go:409`, already sets `ReplayPending`).
- Produces: `ACPConfig.FailoverChain []string \`json:"failover_chain,omitempty"\`` (targets `"<provider-or-instance>[:<model>]"`) and `ACPConfig.AutoFailover bool \`json:"auto_failover"\`` (default `true` in the defaults constructor).
- Produces: `func nextFailoverTarget(ctx context.Context, cfg canvasstore.CanvasConfig, current string, tried map[string]bool) (provider, model string, ok bool)`. It skips disabled targets, unhealthy targets (`SubagentTargets` health) and targets already tried.

- [ ] **Step 1: Failing tests:**
  - `TestStreamChatFailsOverOnRateLimit`: fake provider A emits an error `"429 rate_limit_error"` with no output, and B replies `"ok"`. Assert the reply is `"ok"`, `sess.Provider == B`, and exactly one activity event has `Title` starting `"Switched to B"` with `Detail` containing `"rate_limited"`.
  - `TestStreamChatNoFailoverAfterOutput`: A streams text, then a 429. Assert no switch, and the error event carries `SuggestedActions` labelled `"Retry"` and `"Retry on B"`.
  - `TestStreamChatFailoverExhausted`: every target fails. Assert one final error lists every target tried, and the queue is paused (current behaviour).
  - `TestStreamChatFailoverDisabled`: `AutoFailover=false` keeps the current behaviour.
- [ ] **Step 2:** Run. Expected: FAIL.
- [ ] **Step 3:** In `run`, after the stale branch: if `classifyTurnError(err).Failoverable() && !hasNonErrorSubstantiveOutput(events) && cfg.ACP.AutoFailover`, call `SetChatProvider`, drop the `defaultChatStore` entry, emit the switch activity, and `continue`. Retries are capped at `len(FailoverChain)`.
- [ ] **Step 4:** Run `go test ./canvasapi`. Expected: PASS.
- [ ] **Step 5:** Settings UI: an ordered list editor for `failover_chain` plus an `auto_failover` toggle. Add a frontend test for persistence.
- [ ] **Step 6:** Commit `feat(chat): automatic provider failover chain`.

### Task 5: Host-offline fallbacks (F4)

**Files:**
- Modify: `cli/internal/mcpserver/thread_tools.go`, `canvas_think.go`
- Test: `cli/internal/mcpserver/host_fallback_test.go`

**Interfaces:**
- Consumes: `canvasapi.RunSubagent(ctx, SubagentRunInput)`.
- Produces: `func isHostOffline(err error) bool` (wraps a sentinel `errHostOffline` that `hostOfflineError` now wraps with `%w`).
- Behaviour per tool when `isHostOffline`:
  - `thread_delegate` → sync `RunSubagent` with the same agent/prompt/target. The result is prefixed `"Host offline: ran synchronously instead of as a background thread."`
  - `thread_worktree` / `git_ship` → run the existing canvasapi git functions in-process (they do not need the scheduler).
  - `canvas_queue process` → enqueue only, and return `{"queued":true,"starts_when":"host_online"}`. The agent tells the user, and the turn continues.

- [ ] **Step 1: Failing tests** `TestThreadDelegateFallsBackWhenHostOffline` (no `host.json`; assert `RunSubagent` seam called, result not `IsError`), `TestWorktreeCreateHostOffline`, `TestQueueProcessHostOfflineEnqueues`.
- [ ] **Step 2:** Run. Expected: FAIL with `hostOfflineError`.
- [ ] **Step 3:** Implement. Raise the per-call cap from `60*time.Second` to `5*time.Minute` for `/v1/ship` and `/v1/worktree` (git on Windows can be slow).
- [ ] **Step 4:** Run `go test ./internal/mcpserver`. Expected: PASS. Commit `feat(mcp): degrade host controls when host is offline`.

### Task 6: A circuit breaker you can resume from chat (F5)

**Files:**
- Modify: `cli/canvasapi/continuation.go` (`MaxAutoContinueTurns` → config `ACPConfig.MaxAutoContinue int \`json:"max_auto_continue,omitempty"\``, default 3, 0 = unlimited)
- Create: `cli/canvasapi/continuation_resume.go`: `func ResumeAutoContinue(boardID, sessionID string) (ACPSession, error)` resets the count and triggers a drain with `"Continue."`
- Modify: `gui/rpc_chat_control.go` (+ `remote_access_overrides.go` `CapChat`, regenerate)
- Modify: `gui/frontend/src/features/chats/chat-cockpit-strip.tsx` (subscribe to `CANVAS_EVENT_CHAT_CONTINUATION`; when `paused_reason === 'circuit_breaker'`, render a strip with a **Continue** button → `canvasChatResumeAutoContinue`)
- Test: `cli/canvasapi/continuation_resume_test.go`, `chat-cockpit-strip.test.tsx`

- [ ] **Step 1: Failing tests:** `TestResumeAutoContinueResetsAndDrains` (count reset to 0, drain called once) and `TestMaxAutoContinueFromConfig` (config 5 → pause at 5). In the frontend, the test fires an event with `paused_reason`, expects the Continue button, clicks it, and expects the API call.
- [ ] **Step 2:** Run. Expected: FAIL.
- [ ] **Step 3:** Implement, and change the notice text to `"…Send a message or press Continue."`.
- [ ] **Step 4:** Run gates. Commit `fix(chat): resumable auto-continue circuit breaker`.

### Task 7: Remove the confirmation stops from the prompts (F6)

**Files:**
- Modify: `cli/internal/canvasacp/subagent_contract.go` (`delegationRulesBlock`)
- Modify: `cli/internal/mcpserver/register.go:241-244` (`session_switch_agent` description)
- Modify: `cli/internal/tmpl/agents/canvas*.md`, `plan.md`, `discuss` agent md ("never edit code" → "switch to general via `session_switch_agent` with `continue_prompt`, then proceed")
- Test: `cli/internal/canvasacp/subagent_contract_test.go`, `cli/internal/mcpserver/register_test.go`

- [ ] **Step 1: Failing tests:** `TestDelegationRulesNoConfirmation` asserts `delegationRulesBlock` does not contain `"confirmation"`. `TestSessionSwitchAgentDescriptionNoAsk` asserts the description does not contain `"Ask the user"`.
- [ ] **Step 2:** Run. Expected: FAIL.
- [ ] **Step 3:** New rules text, exactly:
  - `"- An explicit user request for subagents, parallel agents or specific targets is the approval: act on it immediately."`
  - `"- If the user's request needs a different primary agent (e.g. code edits in a non-code agent), call session_switch_agent with continue_prompt and announce the switch in one line. Ask first only when it would raise access from read-only to write."`
- [ ] **Step 4:** Run gates. Commit `fix(prompts): drop confirmation stops from delegation and agent switch`.

---

## Phase 2: Subagent routing ("use subagents" → another provider)

### Task 8: Cross-provider subagent pool (F7)

**Files:**
- Modify: `cli/internal/canvasstore/config.go` (`BuildOrchestrationConfig`)
- Modify: `cli/canvasapi/subagent_run.go` (`resolveSubagentRunTarget`)
- Create: `cli/canvasapi/subagent_pool.go`
- Modify: settings UI next to the existing subagent model overrides
- Test: `cli/canvasapi/subagent_pool_test.go`

**Interfaces:**
- Produces: `BuildOrchestrationConfig.SubagentPool []string \`json:"subagent_pool,omitempty"\`` (ordered `"<id>[:<model>]"` targets) and `BuildOrchestrationConfig.PreferCrossProvider bool \`json:"prefer_cross_provider"\`` (default `true`).
- Produces: `func pickPoolTarget(ctx context.Context, cfg canvasstore.CanvasConfig, parentProvider string, exclude map[string]bool) (target string, ok bool)`. It goes round-robin over healthy pool entries (process-wide `atomic.Uint64` cursor, so parallel `subagent_run` calls spread across targets) and skips entries whose driver equals `parentProvider` when `PreferCrossProvider`.
- Precedence in `resolveSubagentRunTarget`: explicit `Target` > explicit provider/model > per-agent `SubagentModels` override > **pool** > parent provider.
- `SubagentRunOut` gains `Routed string \`json:"routed,omitempty"\``, set to `"pool"` when the pool picked the target.

- [ ] **Step 1: Failing tests:**
  - `TestSubagentRunNoTargetPicksCrossProviderPool`: pool `["claude:sonnet","opencode:x","vibe"]`, parent `claude` → first pick `opencode:x`, second pick `vibe` (round-robin), never `claude`.
  - `TestSubagentPoolSkipsUnhealthy`: `subagentBinaryInstalled` seam marks opencode as missing → `vibe`.
  - `TestSubagentPoolEmptyFallsBackToParent`: the current behaviour is kept.
  - `TestSubagentExplicitTargetBeatsPool`.
- [ ] **Step 2:** Run. Expected: FAIL.
- [ ] **Step 3:** Implement `pickPoolTarget`, and wire it in before the parent fallback.
- [ ] **Step 4:** Emit `emitSubagentStart` with `Title: "<provider> · <model> (pool)"` so the routing shows in chat.
- [ ] **Step 5:** Run gates. Commit `feat(subagent): cross-provider pool routing`.

### Task 9: Retry on the next healthy target (F10)

**Files:**
- Modify: `cli/canvasapi/subagent_run.go` (`RunSubagent`)
- Modify: `cli/canvasapi/subagent_targets.go` (health includes auth + quota)
- Test: `cli/canvasapi/subagent_pool_test.go`

**Interfaces:**
- Consumes: `classifyTurnError` (T3), `pickPoolTarget` (T8), `CheckProviderAuth(ctx, false)` (`provider_auth.go:198`, cached).
- Produces: `SubagentTarget.Reason string \`json:"reason,omitempty"\`` explains why a target is unhealthy (`"binary missing"`, `"not logged in"`, `"quota critical"`).
- Rule: a run whose target came from the **pool** retries on the next pool target when start fails, or when the stream fails with a `Failoverable()` class before any reply text, up to `len(pool)` attempts. A run on a target the **user named** does not reroute itself. It returns the typed error plus `Suggestions` (healthy pool targets), and the contract (T10) tells the parent to tell the user and retry on a suggestion.

- [ ] **Step 1: Failing tests:** `TestSubagentPoolRetriesNextOnRateLimit` (asserts `out.Provider` is the second target and an activity event `"retrying on"` is emitted), `TestSubagentExplicitTargetNoReroute`, `TestSubagentTargetsUnhealthyWhenNotLoggedIn`.
- [ ] **Step 2–4:** Fail, implement, pass. Commit `feat(subagent): pool retry and auth-aware health`.

### Task 10: Contract + native-tool enforcement (F7, F8)

**Files:**
- Modify: `cli/internal/canvasacp/subagent_contract.go`
- Modify: `cli/internal/canvasacp/claude_args.go` (disallow native subagent tools)
- Modify: `cli/internal/canvasacp/opencode_prompt.go` / OpenCode agent tool config (`task: false`)
- Modify: `cli/internal/canvasacp/provider.go` (`SessionHandle.NativeSubagentsBlocked bool`)
- Modify: `cli/canvasapi/acp_chat_stream.go` `hydrateHandle` (set the flag when `len(cfg.Build.SubagentPool) > 0 && cfg.Build.PreferCrossProvider`)
- Test: `cli/internal/canvasacp/claude_args_test.go`, `subagent_contract_test.go`

**Interfaces:**
- Produces: `var claudeNativeSubagentTools = []string{"Task", "Agent"}`, appended through `claudeDisallowFlag` when `h.NativeSubagentsBlocked`.
- New `delegationRulesBlock` when `h.NativeSubagentsBlocked`. Exact first lines:
  - `"- Delegation always goes through Fabrik MCP subagent_run; native subagent tools are disabled in this session."`
  - `"- When the user asks for subagents, parallel agents, a second opinion or delegation without naming a target, call subagent_run WITHOUT target: Fabrik routes it to the cross-provider pool. Run independent subtasks as parallel subagent_run calls."`
  - `"- If a user-named target fails, say so in one line and retry on one of the returned suggestions; never retry silently."`
- When the pool is empty, keep the current same-provider rule.

- [ ] **Step 1: Failing tests:** `TestClaudeArgsDisallowNativeTaskWhenPoolActive` (args contain `--disallowedTools` with `Task` and `Agent`), `TestClaudeArgsKeepTaskWhenNoPool`, `TestDelegationRulesPoolMode` (asserts the exact lines above), `TestOpenCodeAgentTaskDisabledWhenPoolActive`.
- [ ] **Step 2–4:** Fail, implement, pass. Check that `subagent_run` stays enabled while the Fabrik MCP is enabled (`fabrikMCPDisabled`). If the Fabrik MCP is disabled, **do not** block native tools.
- [ ] **Step 5:** Commit `feat(subagent): route all delegation through pool when configured`.

### Task 11: Lenient subagent agent names (F9)

**Files:**
- Modify: `cli/canvasapi/subagent_run.go` (`isRecognizedSubagent` → `normalizeSubagentAgent`)
- Test: `cli/canvasapi/subagent_run_test.go`

**Interfaces:**
- Produces: `func normalizeSubagentAgent(name string) (canonical string, serr *SubagentError)`. Aliases: `general`, `general-purpose`, `agent`, `default` → `explore` (the caller passes `builder` explicitly for edits); `research` → `researcher`, `review`/`code-review` → `reviewer`, `test`/`tests` → `tester`, `build`/`implement`/`coder` → `builder`, `explorer`/`search` → `explore`, `plan` → `planner`, `sec` → `security`. An unknown name returns `SubagentErrorNotFound` with up to 3 suggestions within `subagentSuggestDistance`.

- [ ] **Step 1: Failing test** `TestNormalizeSubagentAgent`, table-driven over the aliases above plus `"reviwer"` → NotFound with `Suggestions[0]=="reviewer"`.
- [ ] **Step 2–4:** Fail, implement, pass. Commit `feat(subagent): accept common agent aliases`.

---

## Phase 3: Smell cleanup

### Task 12: One source of truth for agent templates (S1)

- Make `cli/internal/tmpl/agents` and `cli/internal/plugin/fabrik/agents` canonical, and generate `install/templates/agents` and `plugins/fabrik/agents` from them via `go generate ./internal/tmpl` (new `cmd/gen-agent-copies`).
- Test `TestAgentTemplateCopiesInSync`: byte-compare every generated copy with its source and fail with `"run go generate ./internal/tmpl"`.
- Commit `chore(agents): generate template copies`.

### Task 13: One agent prompt table (S2)

- Replace `agentTurnDirective`'s switch and the `buildOpenCodePrompt` suffix switch with `var agentPromptSpecs = map[string]struct{ Directive, Suffix string }{...}` in `canvasacp/agent_prompts.go`. The text stays byte-identical.
- Test `TestAgentPromptSpecsCoverAllAgents` (every `canvasstore` agent constant has an entry), plus the existing golden prompt tests unchanged.
- Commit `refactor(prompts): single agent prompt table`.

### Task 14: Deliver late child events (S5)

- In `host_dispatch.go:189`, when `emitSynthetic` returns false, persist the event as a `system` chat message (`"Subagent <agent>: <title>"`, only for `Kind` error or activity status done/failed) instead of dropping it.
- Test `TestLateSubagentEventPersisted`.
- Commit `fix(chat): keep subagent results that arrive after the turn`.

---

## Phase 4: End-to-end chat scenarios (regression net)

### Task 15: Scripted chat-flow scenario suite

**Files:**
- Modify: `cli/internal/canvasacp/fake.go` (scriptable steps: `FakeStep{Text, Error, Sleep, ToolCall, Question}` per send)
- Create: `cli/canvasapi/chat_scenarios_test.go`

Each scenario runs `StreamChatWithAttachments` end to end against fake providers and asserts the persisted transcript:
- `TestScenarioUseSubagentsRoutesCrossProvider`: the parent fake calls `subagent_run` with no target, and the persisted activity shows the pool target.
- `TestScenarioRateLimitFailover`: equivalent to Review Focus #3.
- `TestScenarioChildQuestionAnswered`: the answer is supplied via the bridge, and the child completes.
- `TestScenarioHostOfflineDelegate`
- `TestScenarioLongSubagentNoIdleKill`
- `TestScenarioQueueKeepsDrainingAfterFailover`: queued messages still run after a recovered failover (the queue is not paused).

- [ ] Write all six (they FAIL until Phases 1–2 land), make them pass, commit `test(chat): end-to-end bulletproof scenarios`.

---

## Execution order and sizing

`T0 → T3 → (T1, T2, T5, T6, T7 in parallel) → T4 → T8 → T9 → T10 → T11 → T15 → (T12, T13, T14)`

T3 comes first because T4 and T9 depend on its error classes. T8 must land before T9 and T10. T15 is written at the end but can be drafted early as failing specs.
