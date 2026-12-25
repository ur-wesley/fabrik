# Ideas Map Implementation Plan

> **For agentic workers:** implement only the task you were given. Read this file up to "Tasks", then your task.

**Goal:** A distraction-free sheet whose paragraphs become nodes of one mind map, with quiet background AI for tags, natural links and one open question.

**Architecture:** Pure rules in `cli/internal/ideas`, SQLite in `cli/internal/canvasstore/ideas*.go`, orchestration and AI runner in `cli/canvasapi/ideas*.go`, a desktop-only `IdeasService` in `gui/`, and a Solid feature in `gui/frontend/src/features/ideas/`. Contracts already exist on the branch; do not change them without saying so in your report.

**Tech stack:** Go 1.27, modernc SQLite, Wails v3, SolidJS, Tailwind 4, Kobalte, bun test.

**Spec:** `.fabrik/specs/ideas-map.md` (German, approved). It wins over this plan.

## Contracts already on the branch (read first)

- `cli/internal/ideas/types.go`: domain types and all limits/timings. Use the constants, never literals.
- `cli/internal/sqlmigrate/sql/canvas/041_ideas.sql`: tables.
- `cli/canvasapi/ideas.go`: facade signatures (stubs until Task 6).
- `gui/rpc_ideas.go`, `gui/frontend/src/lib/api/services.gen.ts` (`IdeasService`): RPC surface with bindings.
- `gui/frontend/src/types/ideas.ts`: frontend types.

## Global constraints

- Guidelines, mandatory, read before coding: `C:/arbeit/skills/skills/code-quality/SKILL.md` for everyone. Frontend tasks also `C:/arbeit/skills/skills/solidjs-ui/SKILL.md`, `C:/arbeit/skills/skills/ts-styleguide/SKILL.md` and `DESIGN.md`. Repo rules: `AGENTS.md`. On conflict the repo convention wins.
- Functional core, imperative shell. Guard clauses, no nested ternaries, files about 150-300 lines (hard lint limits apply), at most 4 parameters, no `utils`/`helpers` files, no silent `catch`.
- Test first: failing test, minimal code, passing test.
- No new dependencies. App copy is English. User text, prompts and AI answers never go into logs or error messages.
- User text is never changed by AI. Private and deleted ideas never appear in a prompt.
- Nothing may change text, caret, scroll or layout while the user writes.
- No single-click plus double-click on one element. Colour is never the only signal. Honour `prefers-reduced-motion`.
- Shared checkout: other agents edit other files right now. Touch **only your owned files**. No `git` command that writes (no add, commit, stash, checkout, reset, restore). No formatting of foreign files. No dev servers, no builds of the whole app.
- Run only your own package/test files plus the listed gates. A compile error in a file you do not own is not yours: report it.

## Review focus

1. Paragraphs edited, split, merged, moved in one save: ideas keep identity, nothing is lost.
2. AI answer arrives after the text changed, was deleted or became private: discarded.
3. Save fails or conflicts while typing continues: text stays, retries go on.
4. German umlauts in search, similarity and tags.
5. Typing on the map while a menu, dialog or input is focused: no sheet opens.

## Tasks

### Task 1: Store

**Own:** `cli/internal/canvasstore/ideas*.go` (split: `ideas.go`, `ideas_sheets.go`, `ideas_links.go`, `ideas_ai.go`) and tests; a new test `ideas_sync_exclusion_test.go`.

Use `ensureDB`/`releaseDB`, `beginWriteTx`/`commitWriteTx`, `execWrite`, `nowRFC3339`, `store.NewHashID("id-")` / `("is-")` as `drops.go` does. Tests isolate the DB like the existing canvasstore tests.

**Consumes** (Task 2 writes it in parallel; until it lands, create nothing in its package and test the rest first):
`ideas.Reconcile(stored []ideas.StoredParagraph, next []string) []string` returns one idea ID per next paragraph, `""` for new; `ideas.StoredParagraph{ID, Body string; Deleted bool}`; `ideas.NormalizeTag(string) string`; `ideas.VisibleTags(all map[string][]ideas.Tag) map[string][]ideas.Tag`.

**Produces** (all take `ctx context.Context` first):

- `ErrIdeaSheetConflict`, `ErrIdeaNotFound` sentinels
- `SaveIdeaSheet(ideas.SaveSheetInput) (ideas.Sheet, error)`: one transaction. Blank paragraphs are dropped. New sheet with no text: error, nothing stored. Wrong `BaseRevision`: conflict. Body change: `revision+1`, `ai_status='pending'`, attempts 0, question cleared, `suggested` links of that idea stay. Unchanged body: keep AI state. Removed paragraph: soft delete. A soft-deleted paragraph of the same sheet with exactly the same text is revived with its tags and links. `private` false→true does what `SetIdeaPrivate(true)` does.
- `GetIdeaSheet(id) (ideas.Sheet, error)`, `ListIdeas() (ideas.Snapshot, error)` (live ideas, tags through `VisibleTags`, no rejected links, no links to deleted ideas)
- `SetIdeaPositions([]ideas.Position) error`, `VisitIdea(id) error`
- `SetIdeaPrivate(id string, private bool) error`: true clears label, concepts, question, AI tags, suggested links; false sets `pending`
- `AddIdeaTag(id, tag string) error`, `RemoveIdeaTag(id, tag string) error` (keeps a `removed=1` row)
- `LinkIdeas(a, b string) error` upserts `own` and keeps relation/reason of a suggestion; `UnlinkIdeas(a, b string) error` sets `rejected`. IDs are ordered inside. Self-link is an error.
- `DeleteIdea(id) error`, `RestoreIdea(id) error`: both bump the sheet revision and keep positions dense; restore puts the idea back near its old position. `PurgeDeletedIdeas(before time.Time) (int, error)`
- `DismissIdeaQuestion(id) error`, `SetIdeaPromoted(id, kind, ref string) error` (kind `task` or `thought`)
- `PendingIdeas(now time.Time, limit int) ([]ideas.Idea, error)`: live, not private, `pending`, `ai_next_at` empty or due; `Concepts` filled
- `AIContextIdeas() ([]ideas.Idea, error)`: all live non-private ideas with raw tags and `Concepts`; `AILinks() ([]ideas.Link, error)`: all links including rejected
- `ApplyIdeaEnrichments([]ideas.Enrichment) ([]string, error)`: one transaction per batch, returns accepted IDs; an answer is skipped when revision differs, or idea is private/deleted. Sets label, concepts, question (not if dismissed before), adds AI tags (never over a removed row, max `MaxTagsPerIdea` AI tags, replaces older AI tags), replaces this idea's `suggested` links with the new ones, never touches `own`/`rejected`, enforces `MaxOpenLinksPerIdea` on both ends, skips private/deleted targets, sets `done`
- `AddLocalIdeaTags(id string, revision int, tags []string) error`: adds as `ai`, same guards
- `MarkIdeaAIFailure(ids []string, nextAt time.Time) error`: attempts+1, `failed` once `MaxAttempts` is reached; `ResetFailedIdeas() error`: failed → pending, attempts 0 (called at app start)
- `RecordIdeaAIRun(startedAt time.Time, count int, errMsg string) error`, `CountIdeaAIRuns(since time.Time) (int, error)`, `LastIdeaAIError() (string, error)` (empty if the newest run succeeded)
- `GetIdeaSettings() (ideas.Settings, error)`, `SaveIdeaSettings(ideas.Settings) (ideas.Settings, error)` (daily limit clamped to 0..1000)

**Tests must include:** each rule above; stale answer discarded; rejected pair not re-suggested; third open suggestion refused from either end; revive keeps ID, tags, links; `ExportSync`-side test that no `idea_` table or idea body appears in a sync snapshot.

**Gate:** `cd cli && go vet ./internal/canvasstore && go test ./internal/canvasstore -run Idea && golangci-lint run ./internal/canvasstore/...`

### Task 2: Pure rules

**Own:** `cli/internal/ideas/*.go` except `types.go`, and tests.

**Produces:**

- `type StoredParagraph struct{ ID, Body string; Deleted bool }`, `Reconcile(stored []StoredParagraph, next []string) []string`. Order of rules: (1) exact text match, live before deleted, each ID used once, moved paragraphs included; (2) remaining `next` between the same matched neighbours pair in order with remaining live `stored`; (3) rest `""`. Split: first part keeps the ID. Merge: first paragraph's ID. **Write this one first, Task 1 waits for it.**
- `NormalizeTag(string) string` (trim, strip leading `#`, collapse spaces, lower-case Unicode), `VisibleTags(map[string][]Tag) map[string][]Tag` (user tags always; an AI tag only if the same name is on at least 2 ideas)
- `Tokenize(string) []string` (Unicode letters/digits, lower-case, small German+English stopword list), `MatchKnownTags(body string, known []string) []string` (whole-word/phrase match, max `MaxTagsPerIdea`)
- `SelectContext(batch, all []Idea, links []Link) []Idea`: all when at most `MaxContext`; else 40 most similar (shared tokens and concepts, rarer terms weigh more), 20 most recent, 20 most linked, no duplicates, never the batch itself being dropped as target for each other, never private
- `EligibleForAI(Idea) bool` (at least `MinWordsForAI` words, not private)
- `BuildPrompt(PromptInput) string` with `PromptInput{Batch, Context []Idea; Links []Link; Tags []string}`. Idea text is embedded as JSON data and declared to be data, not instructions. Uses short aliases (`n1`, `c1`) instead of IDs. Says that no connection is the normal and most frequent answer; same word, tag or sheet is not enough; the three relations; prefer existing tags; label, tags, reason, question in the idea's language; at most one question and only if it would really move the idea forward; JSON only.
- `ParseAnswer(raw string, in PromptInput) ([]Enrichment, error)`: accepts a fenced or bare JSON object; malformed JSON or an answer without any known idea is an error; unknown aliases, unknown relations, empty reasons, self-links, duplicates and overflow are dropped; reasons/questions/labels are cut to the limits at a word boundary; already existing pairs (any state) are dropped.
- `RenderMarkdown(Sheet, titles map[string]string, links []Link) string` for the export: paragraphs, then per idea its tags and connections with reasons.

**Tests must include:** edit, split, merge, move, duplicate paragraphs, delete+undo, all at once; umlauts; 200 ideas context cap; prompt never contains a private body; a prompt-injection-like idea stays inside the JSON data; a German fixture set (`testdata/`) with unrelated ideas and same-word ideas for parser and context.

**Gate:** `cd cli && go vet ./internal/ideas && go test ./internal/ideas && golangci-lint run ./internal/ideas/...`

### Task 3: Map UI

**Own:** `gui/frontend/src/features/ideas/map/**`.

**Produces:**

- Pure: `placement.ts` (`placeNewIdeas(snapshot): readonly IdeaPosition[]` for ideas without x/y only: near a linked idea, else near ideas with the same first tag, else at the outer edge; deterministic, no overlaps, never returns already placed ideas), `islands.ts` (hull per first tag with at least 2 ideas: `ideaIslands(ideas)`), `map-model.ts` (`ideaTitle(idea)`: label, else first 6 words; neighbours; filter by tags; search over body and tags with case- and Unicode-insensitive match; `zoomLevel(scale): 'themes' | 'ideas'`), `rearrange.ts` (uses `features/lookup/graph-layout.worker.ts`; you may add an optional `fixed` boolean to its node input, keeping lookup behaviour identical).
- `idea-map.tsx`: `IdeaMap(props: IdeaMapProps)`:

```ts
interface IdeaMapProps {
  readonly snapshot: IdeaSnapshot;
  readonly selectedId: string | null;
  readonly activeTags: readonly string[];
  readonly query: string;
  readonly focusIds: readonly string[];            // centre on these when they change
  readonly onSelect: (id: string | null) => void;
  readonly onOpenSheet: (id: string) => void;      // Enter on the selected node
  readonly onMove: (positions: readonly IdeaPosition[]) => void;
  readonly onLink: (aId: string, bId: string) => void;
  readonly onUnlink: (aId: string, bId: string) => void;
  readonly onTogglePrivate: (id: string) => void;
  readonly onDelete: (id: string) => void;
}
```

- DOM nodes over an SVG edge layer. Pan, wheel zoom, node drag (sets `pinned: true`), a connect handle shown on hover/focus/selection that draws an own link, a keyboard way to connect (context menu "Connect to…", then pick a node), context menu with Open sheet, Connect, Private, Delete. Reuse pan/zoom pieces of `features/graph` where they are not tied to canvas boards.
- Own links solid, suggested dashed with a small mark. Click a link: popover with relation in words ("builds on", "same problem", "contradicts"), the reason, and "Keep" (calls `onLink`) or "Remove". `contradicts` has a visible icon on the line.
- Selected: neighbours stay strong, others dim but labels stay readable and lines never run through text. Private nodes show a lock.
- Zoomed out shows islands with tag and count. Node size grows slightly with link count; ideas not visited for 60 days are slightly paler, still at least AA contrast.
- Incoming snapshots never move an already placed node, and are held back while the user drags.
- 500 ideas and 800 links: cull off-screen nodes, no per-frame layout reads. Include a test for the culling function.

**Gate:** `cd gui/frontend && bun test src/features/ideas/map src/features/lookup && bunx oxlint --deny-warnings src/features/ideas/map && bunx oxfmt --check src/features/ideas/map && bun run guard`

### Task 4: Sheet UI

**Own:** `gui/frontend/src/features/ideas/sheet/**`.

**Produces:**

- `paragraphs.ts`: `splitParagraphs(text): readonly string[]` (blank line separates, single newline does not, blank ones dropped), `joinParagraphs(bodies): string`, `alignPrivacy(prev: readonly IdeaParagraph[], next: readonly string[]): readonly IdeaParagraph[]` (common prefix/suffix keep flags; in the changed middle, if any replaced paragraph was private then all replacements are private; a pure insertion inherits from the paragraph before it), `paragraphIndexAt(text, caret): number`.
- `sheet-session.ts`: framework-free state machine with injected `save: (input: SaveIdeaSheetInput) => Promise<IdeaSaveOutcome>`, clock/timers. `type IdeaSaveOutcome = { kind: 'saved'; sheet: IdeaSheet } | { kind: 'conflict' } | { kind: 'failed' }`. Autosave 500 ms after the last input, at the latest every 2 s while typing, `flush()` on demand. One save in flight; later text is saved afterwards with the new revision. Empty new sheet is never saved. `failed`: keep text, retry with backoff up to 10 s, forever. `conflict`: call injected `reload(sheetId)`, take its revision, save the local text on top; local text always wins. State is a discriminated union.
- `idea-sheet.tsx`: `IdeaSheet(props)`:

```ts
interface IdeaSheetProps {
  readonly sheet: IdeaSheetData | null;   // null = new sheet (IdeaSheetData = IdeaSheet from types/ideas)
  readonly initialText?: string;          // first typed character
  readonly focusIdeaId?: string | null;   // caret at the end of this paragraph
  readonly save: (input: SaveIdeaSheetInput) => Promise<IdeaSaveOutcome>;
  readonly reload: (sheetId: string) => Promise<IdeaSheetData | null>;
  readonly onClose: (ideaIds: readonly string[]) => void;  // after flush settles or 1 s
}
```

- One plain textarea, centred, about 65ch, comfortable reading size and line height from the design tokens, auto-growing, no visible chrome. `Esc` flushes and closes (not during IME composition). Flush on blur, `visibilitychange`, `pagehide` and unmount. If the flush failed, `Esc` keeps the sheet open and shows the save line.
- `Mod+Shift+L` toggles private for the paragraph at the caret; a small lock in the margin marks private paragraphs without shifting text. Accessible name for the textarea; the toggle is announced politely.
- Only visible message: a quiet line at the bottom when saving fails ("Not saved yet. Trying again."). It must not move the text.
- New props from outside never overwrite text while the sheet is open.

**Gate:** `cd gui/frontend && bun test src/features/ideas/sheet && bunx oxlint --deny-warnings src/features/ideas/sheet && bunx oxfmt --check src/features/ideas/sheet && bun run guard`

### Task 5: Shell

**Own:** `types/workspace.ts`, `app-screen-outlet.tsx` (+ test), `lib/{hotkey-catalog,navigation-hotkeys,nav-history,route-prefetch}.ts` (+ tests), `components/command-palette/palette-filters.ts`, `features/workspace/header-bar.tsx`, `stores/route-lattice-presets.ts`, `components/fabrik-shell.tsx`, `components/fabrik-shell-palette.tsx`, any other file with an exhaustive `Record<Screen, …>`, all under `gui/frontend/src`; plus new `features/ideas/ideas-focus.ts` and a placeholder `features/ideas/ideas-view.tsx` exporting `IdeasView` (Task 7 replaces its body).

- Screen `ideas`, label "Ideas", icon `i-mdi-lightbulb-outline`, hotkey `nav.ideas` = `g d`, in `LOOP_SCREENS`, header, palette and lattice presets. New catalog action `ideas.togglePrivate` = `Mod+Shift+L` (display and rebinding only; Task 4 handles the key).
- `ideas-focus.ts`: module-level signals `ideasWriting(): boolean`, `setIdeasWriting(v)`, `ideasMapActive(): boolean`, `setIdeasMapActive(v)`.
- While `ideasWriting()`: header, project tabs, banners, drop drawer, side panels, footer/terminal dock and mock banner are not visible or focusable, but stay mounted (terminals and chats must survive). Toasts are not shown; toasts that arrive are held and shown afterwards only if they are errors. The notification list keeps working. Leaving the screen by any route resets writing mode.
- While `ideasMapActive()`: `g …` sequences and `/` are ignored; `Mod` shortcuts and custom chords keep working.
- If lattice mode shows Ideas next to other panes, writing mode still hides everything else.

**Gate:** `cd gui/frontend && bun test src/app-screen-outlet.test.tsx src/lib src/components/command-palette src/features/workspace src/stores && bunx oxlint --deny-warnings src && bun run guard`

### Task 6: Backend runner and facade (after 1 and 2)

**Own:** `cli/canvasapi/ideas*.go`, `gui/rpc_ideas.go` and tests, `gui/app.go` (Ideas lines and runner start only), regenerated bindings if signatures change.

- Replace every stub with the store call. `SaveIdeaSheet` conflict error text starts with `fabrik: idea sheet conflict` (the frontend maps it).
- `ideas_ai.go`: `runIdeaPrompt(ctx, provider, model, prompt) (string, error)` following `GenerateTitle` in `acp_title.go`: `resolveQueueProviderAndModel`, `allowsRestrictedChat` else unavailable, `TurnPolicy "read"`, read-only access, Fabrik MCP off, native subagents blocked, session cancelled in all paths, 60 s timeout. `StartSession` needs a board ID: use the constant `ideas`. **Verify first** by reading the Claude and OpenCode adapters that an unknown board and an empty repo path work and load no project context; if a neutral working directory is needed, use an empty dir under the Fabrik data dir. Report what you found.
- `ideas_runner.go`: `NewIdeasRunner(IdeasRunnerDeps) *IdeasRunner` with `Start(ctx)`, `Stop()`, `Activity()` (called on every sheet save). Injected clock, prompt function and `onChanged func()`. After `LocalTagQuiet`: local tags. After `AIQuiet`: one batch of `EligibleForAI` ideas, ineligible ones are marked done without a call. One call at a time. Requires `AIEnabled && NoticeSeen`, an available provider and fewer runs than `DailyLimit` since local midnight. Failure: backoff 1 min, 5 min; nothing partial is applied. Re-read ideas right before building the prompt so newly private text is never sent. Pending work is picked up at start, after `ResetFailedIdeas` and `PurgeDeletedIdeas`. No busy polling: timer or wake channel.
- Start only from the desktop app next to other engine-owned work, not in the headless server or unit tests. Emit `ideas:changed` through `a.ui` only, no idea text.
- `ExportIdeasMarkdown`: file names from date and sheet ID, never overwrites foreign files (create a dated subfolder), private ideas included because the export is the user's own backup.

**Tests must include:** fake provider end to end (save → quiet → enriched list); typing resets the timers; disabled, notice not seen, limit reached, private: no call; stale answer; failure and retry; `IdeasService` is not in `remoteServiceMap`; the event goes to the UI hub only.

**Gate:** `cd cli && go vet ./canvasapi && go test ./canvasapi -run Idea && golangci-lint run ./canvasapi/... ; cd ../gui && go vet ./... && go test . -run 'Idea|Remote|CoreServices'`

### Task 7: Frontend composition (parallel to 6)

**Own:** `gui/frontend/src/features/ideas/*.{ts,tsx}` (not `map/`, `sheet/`), `lib/api/ideas.ts`, `lib/api/mock/mock-ideas.ts`, `lib/api/index.ts` (one entry), `features/settings/ideas-settings-card.tsx` and its registration in the matching settings pane.

- `lib/api/ideas.ts`: `ideasApi` over `IdeasService` with parsed boundary types and stateful mock handlers (German sample ideas), same pattern as `quick-reach.ts`. Maps the conflict error to `IdeaSaveOutcome`.
- `use-ideas-controller.ts`: load, `ideas:changed` refresh (held while writing or dragging), optimistic updates with rollback and an error toast, persists `placeNewIdeas` results once.
- `ideas-view.tsx`: empty → new sheet. Map plus a toolbar (Write button, search, tag filter, List/Map switch, Rearrange with Undo, Look back, overflow with Export). Any printable key without modifiers opens a new sheet with that character, unless focus is in an editable, a menu, dialog, popover or a button for Space/Enter. Sets `ideasMapActive`/`ideasWriting`, resets both on unmount.
- `idea-details.tsx` below or beside the map: full text, tags (add/remove), connections with reasons, question with Dismiss, Open sheet, "Think further", "Turn into task", "Add to canvas". Delete with Undo toast.
- `idea-list.tsx`: the same ideas, tags and links as an accessible list.
- `idea-review.tsx`: "Look back" shows three ideas visited longest ago: Keep (visit), Think further (open sheet), Let go (delete with Undo). No badge, no reminder.
- Think further starts a chat with the idea and its direct neighbours, without private neighbours; a private idea asks first. Turn into task / Add to canvas pick a project, use the existing create APIs, then `SetPromoted`. All on click only.
- First-open notice, once: "Fabrik can tag and connect your ideas in the background. Text goes to {provider}." with "OK" and "Turn off"; either sets `notice_seen`. If no provider is available say so and set nothing.
- Settings card: AI on/off, provider, model, daily limit, runs today, last error, unavailable reason.

**Gate:** `cd gui/frontend && bun test src/features/ideas src/features/settings src/lib/api && bun run check && bun run typecheck`

### Task 8: Final review and fixes

Whole-branch review against spec and Review focus, fixes, then all gates of `CLAUDE.md`, plus a manual look at the running mock UI.
