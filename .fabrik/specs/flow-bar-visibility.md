# Flow bar visibility: show the build flow only when a thread needs it

## Problem

`FlowStageBar` (mode chip · Shape › Plan › Approve › Build › Verify › Ship · next action · Canvas /
Tracker / History icons) renders for **every** chat with a session
(`chat-center-pane.tsx:293`, `when={sessionId !== null && compact !== true}`).

So a brand-new chat, or a plain Q&A chat, shows:

- a 6-step pipeline the user never started,
- a primary **Draft plan** button, pushing a build flow nobody asked for,
- **Show on Canvas**: always visible, but `open_canvas` with no root only toasts "No plan node yet"
  (`build-flow-actions.ts:108`),
- **Open Tracker**: always visible, even with zero jobs,
- **Stage history**: always visible, even with zero notes.

## Goal

The bar shows up when the thread actually has a build flow, and each control shows only when it
can do something. The flow logic stays as it is (`deriveFlow`, autopilot, auto-anchor, stage-agent
handoff). Only the **presentation** changes.

## Design

### 1. Visibility tiers (pure function)

New `build-flow/flow-visibility.ts`:

```ts
export type FlowBarTier = 'hidden' | 'suggest' | 'full' | 'done';

export interface FlowVisibilityInput {
  readonly sessionId: string | null;
  readonly compact: boolean;
  readonly turnCount: number;
  readonly facts: FlowFacts;            // build state + pendingPatchCount
  readonly prefs: ThreadFlowPrefs;      // incl. new `bar` override
  readonly view: FlowView;
  readonly autopilotPending: boolean;
  readonly globalDefault: FlowBarDefault; // 'auto' | 'always' | 'never'
  readonly signals: FlowIntentSignals;  // see below
}

export function flowBarTier(input: FlowVisibilityInput): FlowBarTier;
```

Rules, checked in this order:

| # | Condition | Tier |
|---|-----------|------|
| 1 | no session, or compact pane | `hidden` |
| 2 | **Safety:** autopilot countdown pending, or current gate `resolution === 'block'` | `full` (always wins over "hide") |
| 3 | thread override `prefs.bar === 'hidden'`, or global `never` | `hidden` |
| 4 | thread override `prefs.bar === 'shown'`, or global `always` | `full` |
| 5 | stage `done` (root archived) | `done` (slim "Shipped ✓ · Start next idea" strip, or hidden) |
| 6 | **Engaged:** `rootId !== null` ‖ `pendingPatchCount > 0` ‖ `jobs.length > 0` ‖ any `prefs.marks` / `prefs.pin` / `prefs.mode` / `prefs.notes` | `full` |
| 7 | **Intent signal** (thread has turns and looks build-ish, see below) | `suggest` |
| 8 | otherwise (new chat, Q&A chat) | `hidden` |

**Intent signals** (deterministic, no LLM call), any one is enough:

- user ran a flow slash command (`/plan`, `/visualize`, `/discuss`)
- current agent is `architect` or `dispatch`
- the thread called a canvas write tool (`auto-anchor.ts` already computes `wroteCanvas`)

### 2. `suggest` tier: one chip, not the pipeline

No stepper. One ghost chip on the right side of `ChatCenterHeader`:
`⚡ Start build flow`. Clicking it sets `prefs.bar = 'shown'` and runs `draft_plan` (Architect
handoff, as today). A small ✕ sets `prefs.bar = 'hidden'` for this thread.

### 3. Controls only when they can act

In `FlowStageBar` (new props `hasRoot`, `hasRuns`):

| Control | Visible when |
|---------|--------------|
| Show on Canvas | `rootId !== null` |
| Open Tracker | `jobs.length > 0` (or `latestRunId !== null`) |
| Stage history | `notes.length > 0` |
| Next-action button | `view.next !== null` (unchanged) |
| Mode chip | always in `full` (it is the "how automatic" control) |

Optional declutter: fold **Mode** + **History** + **Hide build flow** into one `⋯` menu at the
end of the bar, so only the gate pills, the next action and the context icons stay visible.

### 4. Manual override (per thread + global)

- `ThreadFlowPrefs` gets `bar: 'auto' | 'shown' | 'hidden'` (default `'auto'`), added to
  `parseThreadFlow` / `serializeThreadFlow`. `flow_json` is an opaque JSON object on the Go side
  (`acpsessions_flow.go` only checks that it is an object), so **no backend change**.
- Thread actions menu (`chat-center-header.tsx`): **Show build flow** / **Hide build flow**.
- Slash command `/flow` toggles it (`/flow on|off|auto`).
- Workflow settings (`workflow-gates-card.tsx` + `stores/workflow-prefs`): global
  "Build flow bar: Auto / Always / Never", default Auto.

### 5. Transitions

- hidden → full: short height/opacity transition so the chat doesn't jump; first time per
  thread, a toast "Build flow started · Shape › Plan…" says where the bar came from.
- full → hidden happens only through a manual hide (data never goes backwards on its own), so no
  surprise disappearance.

## Implementation steps

1. **Model.** Add `bar` to `ThreadFlowPrefs` with parse/serialize and tests in `flow-gates.test.ts`.
2. **Tier function.** `flow-visibility.ts` + `flow-visibility.test.ts`: table tests for every row
   above, including "hide override loses to autopilot countdown / block".
3. **Signals.** Expose `wroteCanvas`, `usedFlowSlash` and `agent` from the pane state; add
   `visibility` memo + `setBar(mode)` to `useChatFlow` (`use-chat-flow.ts`).
4. **Pane.** `chat-center-pane.tsx:293`: render `FlowStageBar` for `full`, the done strip for
   `done`, nothing for `hidden`/`suggest`.
5. **Bar controls.** `flow-stage-bar.tsx`: conditional Canvas / Tracker / History; optional `⋯`
   menu. Update `flow-stage-bar.test.tsx`.
6. **Header.** `chat-center-header.tsx`: suggest chip + Show/Hide build flow menu item.
7. **Slash.** `/flow` in `slash-commands`, routed through `onFlowCommand`.
8. **Settings.** Global default in workflow prefs + settings card (+ test).
9. **Verify.** `vitest` for build-flow + chats; manual check: new chat (no bar), Q&A chat (no
   bar), `/plan` chat (chip → bar), anchored thread (bar), autopilot countdown with hide override
   (bar forced), shipped thread (done strip).

## Decisions to confirm

1. **Suggest chip:** keep it, or go straight hidden → full? *Recommend keeping it:* it's the
   only way to start a flow from a plain chat without typing `/plan`.
2. **Done stage:** slim "Shipped ✓" strip, or hide the bar? *Recommend the strip* (one line,
   links to the next idea), hidden after the next reload.
3. **`⋯` menu fold:** do it now or later? *Recommend now:* it's cheap and fixes the icon row.
