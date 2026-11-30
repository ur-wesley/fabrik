# Inline Assistant Steps & Unified Interleaved Turn Layout

## Goal

Match modern AI coding/chat apps (Claude Desktop/Code, Cursor Agent, OpenCode/OpenChamber, T3 Code, `assistant-ui`) where an assistant turn renders **one** unified response with interleaved prose, thinking, and tool steps **inline**—instead of repeating `Assistant · model · time` headers and boxing every intermediate step group in separate cards.

## Research Findings (How Other Apps Handle This)

1. **Unified Assistant Turn (`assistant-ui`, Claude, OpenChamber, T3 Code)**:
   - One turn container per assistant response with a single `Assistant · model · timestamp` header at the top and a single copy/action footer at the bottom.
   - Interleaved `thinking` → `prose` → `tool` → `prose` chunks flow sequentially inside that single turn without splitting into multiple `Assistant` cards.
2. **Borderless Inline Step Disclosures (Claude Code, Cursor, OpenCode)**:
   - Step groups render as lightweight, borderless `text-xs` inline disclosure rows (`▸ shell  rg -n "wiki" cli/` or `▸ Thought · Analyzing…  ~46 tok` or `▸ 3 steps · shell ×2, read ×1`), expanding only a thin `border-l border-line` timeline rail on click (or while actively running).
   - Single-step groups show the tool + inline target directly in the trigger instead of a generic `"1 step · shell ×1"` wrapper.
3. **Flat Prose on App Canvas (`DESIGN.md` & Claude/ChatGPT/Cursor)**:
   - Assistant prose sits cleanly on `bg-base` without heavy `bg-card` bubble borders wrapping the entire response, letting user bubbles (`bg-accent/10`), inline tool disclosures, and markdown typography create clear visual hierarchy.

## Proposed Changes

1. **`gui/frontend/src/components/agent-stream/stream-coalescer.ts` & `stream-coalescer.test.ts`**:
   - Add `AssistantTurn` type (`kind: 'assistant_turn'`, `id`, `parts: readonly StreamDisplayItem[]`, `timestamp`, `isLive`, `copyText`) and `groupAssistantTurns(items: readonly StreamDisplayItem[]): readonly TurnDisplayItem[]` helper.
   - Improve `buildSummaryHeadline` when a `StreamStepGroup` has 1 tool/subagent step so it displays the tool + inline `inputSummary` (e.g. `shell · rg -n "wiki" cli/`) instead of `1 step · shell ×1`.
   - Add unit tests for `groupAssistantTurns` and single-tool summary headlines.
2. **`gui/frontend/src/components/agent-stream/stream-step-group.tsx`**:
   - Add `readonly inline?: boolean;` prop to `StreamStepGroupView`.
   - When `inline` is true, render as a borderless `text-xs` inline disclosure (`hover:bg-panel/50 rounded-md px-1.5 py-1`) with a thin `ml-2 border-l border-line pl-2.5` expanded timeline—zero outer card border/fill.
   - For single-step groups (`steps.length === 1` and `tool` or `thinking`), avoid redundant `toolCounts` chips in the trigger since the headline already states the step and target.
3. **`gui/frontend/src/components/agent-stream/agent-stream-console.tsx`**:
   - In `centeredLayout` mode, pass `displayItems()` through `groupAssistantTurns(...)` so each assistant response renders under **one** `Assistant · model · time` header with flat prose and `inline={true}` `StreamStepGroupView` blocks flowing seamlessly inline, a single `CopyMessageButton`, and `SuggestedActionChips` at the bottom of the turn.

## Verification
- `cd gui/frontend && bun run fmt && bun run check && bun run guard && bun test && bun run build`
