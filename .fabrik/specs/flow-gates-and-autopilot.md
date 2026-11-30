# Spec: Flow Gates & Autopilot (skippable stages, decided by the decision model)

Status: IMPLEMENTED (2026-11-29) with the recommended defaults (Guided; builds ask in Guided; Type-2 ≥ 70; policy per thread; Type-1 verify skip needs confirm). Builds on `chat-first-build-workflow.md`.
Implementation notes: workflow defaults live in a frontend prefs store (Settings → Decision → Workflow), not CanvasConfig; gate notes live in `flow_json` (last 20) and the stage-bar history, not the transcript; undo = cancel during countdown + "Go back here".

## Next action

1. Answer the open questions in §9. The recommended defaults are marked.
2. Build Phase 1: the gate model plus the clickable stage bar, with no decision model yet.

---

## 1. Problem

The stage bar is a fixed track: Shape › Plan › Approve › Build › Verify › Ship. Today:

- **You can't skip or go back.** The pills are only labels. The one button always shows "the next" step.
- **Every stage looks the same.** Shape, Plan and Approve all show ✓ in the screenshot, but Approve never happened: the agent wrote the plan straight to the board. A skipped stage is shown as done.
- **There is no judgement.** A one-line copy fix and a database migration go through the same gates. The decision model (`canvasdecide`) already knows which is risky, but the flow never asks it.
- **There is no autopilot.** Even trivial, reversible work needs a click at every step.

**Goal:** every stage is a **gate** with a policy. Gates advance on their own when it is safe, ask you when it matters, and can always be skipped or overridden. The decision model makes the call, shows its reasons, and you can undo it.

## 2. Core model: stages become gates

Each stage has three things:

| | What it is | Example |
|---|---|---|
| **Checks** | Hard facts, computed deterministically | "plan has ≥1 task", "all build jobs done", "verify passed" |
| **Verdict** | The decision model's judgement on top of the checks | `auto` (safe, go) · `ask` (your call) · `block` (not ready) |
| **Policy** | What you allow for this gate | `auto` · `ask` · `skip` |

**How a gate resolves:**

```
checks fail                    → BLOCK (show the reason + a fix action; still skippable by you)
policy = skip                  → SKIPPED (shown as ↷, never as ✓)
policy = ask                   → ASK (button, never automatic)
policy = auto + verdict auto   → AUTO (runs after a 5 s countdown with Cancel/Undo)
policy = auto + verdict ask    → ASK (the model overrules autopilot for risky work)
```

**Rule:** the model can only make a gate *more* careful than your policy, never less. Your `ask` is always respected. Your `skip` is always respected, but a model warning shows when skipping looks risky.

## 3. The gates (checks, decision, defaults)

| Gate | Checks (deterministic) | Decision model input | Default policy |
|---|---|---|---|
| **Shape → Plan** | the thread has a goal (≥1 user message) | none | `auto`: advance when a plan card appears or you type `/plan` |
| **Plan → Approve** | feature root exists · ≥1 task · every task linked (`leads_to`/`blocks`) · no `blocks` cycle · each task has acceptance criteria (warn only) | none | `auto` |
| **Approve → Build** | pending proposals applied · plan structure valid | **reversibility of the root** (Type-1/Type-2 + confidence, graph-grounded) · task count | `auto` for **Type-2 ≥ 70 % confidence**; `ask` for Type-1 |
| **Build start** | repo linked (not a virtual project) · board not paused · no active run for this root · ≥1 buildable task | blast radius (graph impact, communities touched) · task count | `ask` (costs tokens). `auto` only in Autopilot mode **and** for Type-2 with ≤ 3 tasks |
| **Build → Verify** | every build job finished · no failed job (fail → Retry) | none | `auto` (the trailing verify job is already enqueued) |
| **Verify → Ship** | verify job done and passed | reversibility of the root | `auto` for Type-2 when verify passed; `ask` for Type-1 |
| **Ship** | verify passed, or verify was skipped by you (warning) | none | `ask` (it closes issues and archives; restore is possible) |

**Skip semantics** (what "skip" does per stage, so nothing becomes inconsistent):

| Skip | Effect |
|---|---|
| Shape | Go straight to Plan (just a label; nothing to do) |
| Plan | Build the root itself. If the root is not a task, create one `task` from it automatically (one-card plan) |
| Approve | Accept every pending proposal now (= Accept plan) |
| Build | "Already built": mark the stage done manually (no jobs) |
| Verify | Go to Ship without a verify run. Ship then shows "unverified" |
| Ship | Done without archiving or closing issues |

## 4. Modes (one switch, full control below it)

A **mode** chip in the stage bar sets the policy for all gates at once. You can still set each gate individually.

| Mode | Meaning | Gates |
|---|---|---|
| **Manual** | Every step needs a click | all `ask` |
| **Guided** *(default)* | The decision model decides; risky work asks | the defaults from §3 |
| **Autopilot** | Run end to end; stop only for Type-1, failures or blocks | all `auto` except Ship (`ask`) |

Per-gate overrides live in each pill's menu (§6) and show a small dot on the pill.

## 5. Decision model usage

Reuse `canvasdecide` and add no new model:

- **`EvaluateThought`** on the plan **root** gives `reversibility` (type1/type2), `confidence`, `reasons` and graph signals. It already respects `DecisionConfig.DefaultModel` (local / jev / gemini) and `AutoFallbackToLocal`.
- **Cache** the result per `(root id, root updated_at, task count)` so the model runs once per plan change, not on every render.
- **New: `EvaluateGate(ctx, boardID, rootID, gate) GateVerdict`** in a new `cli/internal/canvasflow` package. It combines the deterministic checks with the classification:
  ```go
  type GateVerdict struct {
      Gate       string   // shape|plan|approve|build|verify|ship
      Checks     []Check  // {id, ok, severity: block|warn, message, fix_action}
      Verdict    string   // auto|ask|block
      Reversibility string // type1|type2|""
      Confidence int
      Reasons    []string // human-readable, shown in the UI
      Model      string   // local|jev|gemini-decision-1
  }
  ```
- **Exposed** via the Wails RPC `CanvasFlowEvaluateGate`, and via an MCP tool `flow_gate` so agents can check "can we advance?" before offering a chip.
- **Agents ask, the app decides.** The agent never advances a gate itself. It offers the chip; the app evaluates the gate.

## 6. UX

**Stage bar:**

```
[Guided ▾]  Shape ✓ › Plan ✓ › Approve ↷ › Build ● › Verify › Ship        [Build it]  ⓘ
```

- Pill icons: ✓ passed · ↷ skipped · ● current · ⚠ needs you · ⛔ blocked · ⚡ will auto-advance.
- **Click a pill** to open its menu:
  - jump here (go back), mark done or skip this stage;
  - policy for this gate: Auto / Ask / Skip;
  - "Why?" shows the verdict reasons and model name.
- **Auto-advance** shows an inline countdown: `⚡ Building in 5s — Type-2 (reversible), 86 % · Cancel`. Afterwards it shows **Undo** for 30 s where undo is possible (accept plan → restore; build → cancel run).
- **Every automatic decision leaves a gate note** in the chat transcript: one quiet line with the reasons. This is the audit trail.
- **Blocked** shows the failing check plus its fix action, e.g. `⛔ No repo linked · Link repo`.

**Settings → Workflow:** default mode, per-gate default policies, the Type-2 confidence threshold (default 70), the auto-build task limit (default 3), and the countdown seconds (default 5).

## 7. Data & state

| What | Where | Why |
|---|---|---|
| Thread mode + per-gate overrides + skipped/done marks | **New column** `canvas_acp_sessions.flow_json` (migration `0xx_session_flow.sql`), default `'{}'` | Belongs to the thread, survives reloads, shared by Chats and the Canvas side panel |
| Global defaults | `CanvasConfig.Flow` (`mode`, `gates{}`, `type2_threshold`, `auto_build_max_tasks`, `countdown_sec`) | Same config file as the decision model settings |
| Verdict cache | In memory (frontend store) + `GateVerdict` recomputed on board change | Cheap and always fresh |
| Gate notes (audit) | Stored as chat activity events (`kind: "gate"`) | Already rendered and persisted with the transcript |

`deriveThreadBuildState` becomes `deriveFlow(state, flowJson, verdicts)`. It is a pure function that returns per-gate `{status, policy, verdict}`, the current gate, and the next action. The stage bar, the autopilot and the slash commands all read it.

## 8. Phases

**Phase 1: Gates without the model (frontend + migration).**
- `flow_json` migration with Wails get/set RPCs.
- `deriveFlow` with per-gate status, including **skipped ↷ vs done ✓**. This fixes the screenshot, where Approve was implied, not done.
- Clickable pills with jump / skip / mark done / policy menu, and the mode chip. Manual and Guided both behave like `ask` for now.

**Phase 2: Decision model gates (Go).**
- The `canvasflow` package: deterministic checks + `EvaluateGate` using `EvaluateThought`, with a cache.
- The `CanvasFlowEvaluateGate` RPC and the `flow_gate` MCP tool, with tests per gate (Type-1 → ask, Type-2 high confidence → auto, failing checks → block).

**Phase 3: Autopilot engine (frontend).**
- `useFlowAutopilot`: when a gate resolves to `auto`, show the countdown, run the step and write the gate note. Undo where possible.
- Respects mode, overrides, `sending`, and a single in-flight step.
- The Settings → Workflow page.

**Phase 4: Agent integration.**
- Templates: call `flow_gate` before offering a step chip; explain blocks with their fix action.
- Slash commands: `/skip [stage]`, `/mode manual|guided|autopilot`, `/why`.

## 9. Open questions (recommended defaults marked)

1. **Default mode:** Guided *(recommended)*, or Manual for the first week?
2. **Auto-start builds in Guided** for small Type-2 plans? Recommended: **no**. Builds cost tokens, so Build start stays `ask` in Guided and is `auto` only in Autopilot.
3. **Type-2 threshold:** 70 % *(recommended, matches `FastPathConfidenceThreshold`)*, or reuse that config value directly?
4. **Where policy lives:** per thread (`flow_json`) *(recommended)*, or per plan root (card meta) so it follows the feature across threads?
5. **Skipping Verify on Type-1:** allow with a confirm *(recommended)*, or forbid?

## 10. Verification

- Go: `go test ./internal/canvasflow/... ./internal/canvasdecide/... ./canvasapi/...`, with table tests per gate × reversibility × policy.
- Frontend: `deriveFlow` table tests (skip/done/jump/override/mode). Autopilot tests with fake timers (countdown, cancel, undo, never while sending).
- Manual end-to-end:
  - (a) a Type-2 copy change in Autopilot runs idea → ship with only the Ship click;
  - (b) a schema migration in Guided stops at Approve with Type-1 reasons;
  - (c) skipping Plan builds a one-card plan;
  - (d) going back from Build to Plan and revising works.
