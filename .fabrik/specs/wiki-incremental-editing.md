# Wiki Incremental Editing Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** An AI wiki build only updates what the code changes affected. It keeps the outline, edits the affected
pages in place from source diffs, re-anchors citations without AI where possible, and never rewrites or
downgrades a good page unless the user asks for a fresh build.

**Architecture:** Each update-mode build follows four steps:
1. Reuse the previous outline (or extend it for uncovered code).
2. Classify every page into a tier: reuse, re-anchor, edit or write.
3. Compute per-file unified diffs against content-addressed source snapshots kept in `.fabrik/wiki/.sources/`.
4. Hand the AI the current page plus those diffs.

Failed edits keep the previous page.

**Tech Stack:** Go (`cli/internal/wiki`, `cli/canvasapi`), `git diff --no-index` through `exec.Runner`, SolidJS + bun:test (`gui/frontend`), Wails bindings (hand-edited).

**Spec:** This document's "Design" section, plus the user request (2026-11-27): "there should also be incremental editing for the wiki, so it does not be rewritten everytime".

## Why pages are rewritten today (evidence)
1. Every AI build re-plans the outline (`build.go` ~100). Because each new outline differs, slugs, paths
   and source sets change. The cache then misses (`prev.Path == sp.RelPath` fails), and pruning deletes the old pages.
2. The cache is all-or-nothing (`build.go` ~188). If any one of a page's ~8 source files changes, the
   whole page is regenerated from scratch.
3. Changing the model invalidates every page (`prevGen == generator`).
4. A quick/deterministic build overwrites stale AI pages with deterministic bodies.
5. Hand edits to a page are silently overwritten.

## Design
- **Modes:**
  - **Update** (default when a wiki exists): everything below.
  - `--fresh`: the current full rebuild.
  - `--replan` (new): plan a new outline, then update.
- **Outline reuse:**
  - Rebuild `[]PageSpec` from the previous manifest's page records, dropping source files that no longer exist.
  - A page whose source files are all gone is kept, marked stale with the reason `source files missing`,
    and only removed by `--replan` or `--fresh`.
  - Subsystems with ≥3 files and no file cited by any page are "uncovered". If any exist, ask the AI for
    *additional* pages only (extend mode) and merge them into the outline. Existing slugs never change.
- **Tiers per page** (AI build, non-fresh):
  - `reuse`: source hashes equal and page file unchanged.
  - `reanchor`: sources changed, but no changed hunk overlaps a range the page cites, no file was added
    or removed, and ≤30 changed lines in total across the page's files. Shift citation line numbers
    deterministically; no AI.
  - `edit`: the AI updates the current page from the diffs.
  - `write`: full synthesis. Used only for new pages, pages without a previous AI body, or `--fresh`.
- **Generator compatibility:** any previous `acp:*` generator counts as an AI page, so a model change alone
  doesn't rewrite. A `deterministic` page in an AI build goes to `write`.
- **Deterministic or quick build over AI pages:** never overwrite an AI page. Re-anchor if possible and mark it stale.
- **Hand edits:** record `body_hash` (sha256 of the written page file). If the file on disk differs, the
  user edited it: its current content is the base for `edit`, it's never `write` without `--fresh`, and an
  unchanged-source page stays `reuse`.
- **Snapshots:**
  - After a successful build, store the content of every cited source file at
    `.fabrik/wiki/.sources/<sha256>`. Snapshots are content-addressed, so identical files are stored once.
  - Then delete blobs not referenced by the new manifest.
  - The directory gets its own `.gitignore` containing `*`.
- **Edit failure:** if the edit fails the gate twice, keep the previous body with re-anchored citations.
  Page status `kept`, warning `<Title>: update failed, kept previous version (<reason>)`.
- **Edit gate:** the normal `CheckPage` acceptability, plus preservation: at least 50% of the previous page's
  non-blank lines survive verbatim, unless the changed lines exceed 200. On failure, retry once with
  feedback, then `kept`.
- **Statuses** (progress events and the GUI): `queued | writing | done | cached | updated | reanchored | kept | failed`.
- No manifest schema bump. The new `body_hash` field is optional; when it's missing, assume the page was not hand-edited.

## Global Constraints
- No commits, stashes, resets or other git mutations (user policy for this repo). Never write to git objects.
- `cli/internal/tmpl/agents/wiki-writer.md` and `install/templates/agents/wiki-writer.md` stay byte-identical.
- Bindings are hand-edited to match the Go structs; don't regenerate with wails3.
- Files are LF. Frontend: `bun test`, `bunx oxlint --deny-warnings <files>`, `bunx oxfmt <files>`, `bunx tsc --noEmit -p .`
  (never `bun run check`, which runs out of memory). Go: `go test ./internal/wiki/... ./canvasapi/...`, `go vet`, gofmt on touched files.
- User-facing name is "Wiki". No "DeepWiki" or "Devin" anywhere.

## Review Focus
1. A source file renamed or moved (`git mv`). The page must not silently vanish: it is kept, marked stale
   (`source files missing`), and an uncovered new path triggers extension. Test lives in Task 5.
2. The first update after upgrading, when there are no snapshots yet. No diff is available, so the page goes to
   `edit` in "re-read" mode (current page plus a changed-file list, no diffs). It must not go to `write`. Test lives in Task 7.
3. A huge or generated diff (a 5k-line lockfile, or a binary). Cap the diff text and mark the file
   `substantial`. Binary files are never sent. Test lives in Task 2.
4. A hand-edited page whose sources also changed. The user's text is the edit base; it's never replaced by
   a full rewrite or a deterministic body. Test lives in Task 7.
5. A build cancelled mid-way. The previous manifest and snapshots stay usable, and the next update still
   diffs against the old snapshots. Test lives in Task 7.

---

### Task 1: Source snapshot store

**Files:**
- Create: `cli/internal/wiki/sources.go`
- Create: `cli/internal/wiki/sources_test.go`
- Modify: `cli/internal/initer/stores.go:30` (add `".fabrik/wiki/.sources/"` to the gitignore list)

**Interfaces:**
- Produces:
  - `func SaveSnapshots(outDir, repoRoot string, hashes map[string]string) error`: `hashes` maps rel path to sha256. It writes `<outDir>/.sources/<sha>` only if missing (atomic), and creates `<outDir>/.sources/.gitignore` with `*\n`.
  - `func SnapshotPath(outDir, sha string) (string, bool)`: path and existence.
  - `func GCSnapshots(outDir string, keep map[string]bool) (removed int, err error)`: removes blobs not in `keep`; never touches `.gitignore`.

- [ ] **Step 1: Write failing tests:** `TestSaveSnapshotsWritesContentAddressedBlobs` (two files with identical content produce one blob; the blob bytes equal the file bytes; `.gitignore` == "*\n"), `TestSaveSnapshotsSkipsExisting` (the mtime of an existing blob is unchanged), `TestGCSnapshotsKeepsReferenced` (keep={a} removes b, keeps a and .gitignore, returns 1), and `TestSaveSnapshotsRejectsEscapingPaths` (rel `../x` is skipped with no error).
- [ ] **Step 2: Run** `cd cli && go test ./internal/wiki/ -run 'Snapshot' -count=1`. Expected: FAIL, undefined.
- [ ] **Step 3: Implement** the three functions in `sources.go`. Reuse `writeAtomic` and `safeRelPagePath`-style path checks.
- [ ] **Step 4: Run** the same command. Expected: PASS. Also run `go test ./internal/initer/...`.

### Task 2: File diffs and hunk mapping

**Files:**
- Create: `cli/internal/wiki/diff.go`, `cli/internal/wiki/diff_test.go`

**Interfaces:**
- Produces:
  - `type Hunk struct{ OldStart, OldLines, NewStart, NewLines int }`
  - `type FileChange struct{ Path string; Diff string; Hunks []Hunk; Added, Deleted, Binary, Substantial bool; ChangedLines int }`
  - `func DiffFile(ctx context.Context, runner exec.Runner, oldPath, newPath, rel string) (FileChange, error)`: runs `git diff --no-index --no-color --unified=3 -- <old> <new>`. Exit code 1 means a diff exists and is not an error. An empty `oldPath` means added; a missing `newPath` means deleted. `Binary` is set from git's "Binary files differ". `Substantial` is set when ChangedLines > 400 or the diff text exceeds 24 KB, and then `Diff` is truncated to 24 KB with a `\n… (diff truncated)` marker.
  - `func ParseHunks(diff string) []Hunk`
  - `func RemapLine(hunks []Hunk, oldLine int) (newLine int, ok bool)`: `ok=false` when `oldLine` lies inside a changed old range. Otherwise it applies the cumulative offset of the preceding hunks.

- [ ] **Step 1: Write failing tests:**
  - `TestParseHunks`, on `@@ -10,3 +10,5 @@` and `@@ -40 +42,0 @@`: `[{10,3,10,5},{40,1,42,0}]`.
  - `TestRemapLine`: with hunk `{10,3,10,5}`, line 5→5 ok, line 20→22 ok, line 11 → ok=false.
  - `TestDiffFileModifiedAddedDeleted`: uses temp files and `exec.OSRunner{}`, checking ChangedLines, Added and Deleted.
  - `TestDiffFileBinaryAndSubstantial`: a NUL-byte file gives Binary=true and Diff==""; a 1,000-line change gives Substantial=true and len(Diff) ≤ 24*1024+64.
- [ ] **Step 2: Run** `go test ./internal/wiki/ -run 'Hunk|RemapLine|DiffFile' -count=1`. Expected: FAIL.
- [ ] **Step 3: Implement.** Use the `exec.Runner` interface so tests can also use a fake. Strip the temp paths from the diff header and replace them with `a/<rel>` and `b/<rel>`.
- [ ] **Step 4: Run** the same command. Expected: PASS.

### Task 3: Citation ranges and re-anchoring

**Files:**
- Create: `cli/internal/wiki/citations.go`, `cli/internal/wiki/citations_test.go`
- Modify: `cli/internal/wiki/validate.go`. Reuse its `refPattern`, `codeRefPattern` and `lineFragmentPattern`; don't duplicate them.

**Interfaces:**
- Consumes: `Hunk` and `RemapLine` from Task 2.
- Produces:
  - `func CitedRanges(md string) map[string][][2]int`: maps each repo-relative path to its `[start,end]` ranges, from both `path:12-48` code spans and `[..](path#L12-L48)` links. Fenced code blocks are ignored.
  - `func ReanchorCitations(md string, hunks map[string][]Hunk) (out string, moved, unresolved int)`: rewrites line numbers in both citation forms. When a range's start or end can't be remapped, the citation stays unchanged and counts as `unresolved`.

- [ ] **Step 1: Write failing tests:**
  - `TestCitedRangesBothForms`: a page with `` `a/b.go:12-20` ``, `[x](a/b.go#L30-L40)`, and a fenced `c.go:1` gives `{"a/b.go": [[12,20],[30,40]]}`.
  - `TestReanchorCitationsShiftsLines`: hunk `{5,0,5,2}` on a/b.go gives `a/b.go:14-22` and `#L32-L42`, with moved=2.
  - `TestReanchorCitationsUnresolvedInsideHunk`: the citation is unchanged and unresolved=1.
- [ ] **Step 2: Run** `go test ./internal/wiki/ -run 'Cited|Reanchor' -count=1`. Expected: FAIL.
- [ ] **Step 3: Implement** with a single `refPattern.ReplaceAllStringFunc` pass, skipping fenced blocks the same way `CheckPage` does.
- [ ] **Step 4: Run** the same command. Expected: PASS.

### Task 4: Tier classification and body hash

**Files:**
- Create: `cli/internal/wiki/update.go`, `cli/internal/wiki/update_test.go`
- Modify: `cli/internal/wiki/types.go`: add `BodyHash string \`json:"body_hash,omitempty"\`` to `PageRecord`, and update the `PageStatus` comment to list the new statuses.
- Modify: `gui/frontend/bindings/github.com/ur-wesley/fabrik/cli/internal/wiki/models.ts`: add `body_hash` to `PageRecord`.

**Interfaces:**
- Consumes: `FileChange` (Task 2), `CitedRanges` (Task 3).
- Produces:
  - `type UpdateTier string` with consts `TierReuse="reuse"`, `TierReanchor="reanchor"`, `TierEdit="edit"`, `TierWrite="write"`.
  - `type PageUpdateInput struct{ Fresh, AIBuild, PrevIsAI, HasPrevBody, HandEdited, SnapshotsMissing bool; Changes []FileChange; PrevBody string }`
  - `func ClassifyPageUpdate(in PageUpdateInput) UpdateTier`
  - `const reanchorMaxChangedLines = 30`
  - `func BodyHash(body string) string`: sha256 hex.

- [ ] **Step 1: Write failing table test `TestClassifyPageUpdate`.** Each row is `{input → tier}`:
  - Fresh → write.
  - No prev body → write.
  - AIBuild with !PrevIsAI → write.
  - No changes, not hand-edited → reuse.
  - No changes, hand-edited → reuse.
  - Changes that miss the cited ranges with 12 changed lines → reanchor.
  - Same, but 31 changed lines → edit.
  - A change overlapping a cited range → edit.
  - Any Added, Deleted or Substantial change → edit.
  - SnapshotsMissing with changes → edit.
  - Hand-edited with overlapping changes → edit (never write).
  - !AIBuild && PrevIsAI with changes → reanchor (the deterministic build never overwrites an AI page).
- [ ] **Step 2: Run** `go test ./internal/wiki/ -run 'ClassifyPageUpdate|BodyHash' -count=1`. Expected: FAIL.
- [ ] **Step 3: Implement.** Overlap compares each change's hunks' old ranges (`OldStart..OldStart+max(OldLines,1)-1`) with `CitedRanges(PrevBody)[path]`.
- [ ] **Step 4: Run** the same command. Expected: PASS.

### Task 5: Outline reuse, extension, `--replan`

**Files:**
- Create: `cli/internal/wiki/outline_reuse.go`, `cli/internal/wiki/outline_reuse_test.go`
- Modify: `cli/internal/wiki/types.go`:
  - `BuildOpts.Replan bool \`json:"replan,omitempty"\``
  - `OutlinePlanRequest` gains `Existing []PageSpec` and `Uncovered []Subsystem`. A non-empty `Uncovered` means extend mode.
- Modify: `cli/canvasapi/wiki.go`: in extend mode `buildWikiOutlinePrompt` lists the existing pages (slug, title, parent) and the uncovered subsystems (id, title, ≤8 files). It asks for 1–6 NEW pages only, each with `parent_slug` set to an existing slug or "" (top level), and forbids changing or repeating existing slugs. Add a test in `cli/canvasapi/wiki_test.go`.
- Modify: `cli/cmd/fabrik/wiki.go`: add the `--replan` flag, which sets `Replan`.
- Modify: `gui/rpc_workspace.go:200`: `WikiStartBuild(repo, provider, model, mode string, fresh, replan bool)`. Hand-edit the generated WorkspaceService binding to match: find it with `grep -rn "WikiStartBuild" gui/frontend/bindings`.

**Interfaces:**
- Consumes: `ValidateOutline(plan, known func(string) bool)` from `outline.go`, and `Subsystem`/`RepoFacts.Subsystems`.
- Produces:
  - `func OutlineFromManifest(m Manifest, exists func(rel string) bool) (specs []PageSpec, missing []string)`: keeps order, parent, title, kind, summary, focus questions and RelPath. Drops non-existing source files. A page left with zero files is still returned, and its slug goes in `missing`.
  - `func UncoveredSubsystems(facts *RepoFacts, specs []PageSpec, minFiles int) []Subsystem`: a subsystem with ≥minFiles files, none of them cited.
  - `func MergeExtension(specs []PageSpec, added []PageSpec) []PageSpec`: drops added pages whose slug is already taken, and inserts the rest after their parent's last descendant (top-level ones go before `development`). Recomputes `Order`.

- [ ] **Step 1: Write failing tests:**
  - `TestOutlineFromManifestDropsMissingFilesKeepsPage`: a page whose only file was renamed is returned, appears in `missing`, and keeps its slug and path.
  - `TestUncoveredSubsystems`: with minFiles=3, a 3-file uncovered subsystem is returned and a 2-file one is not.
  - `TestMergeExtensionKeepsExistingSlugs`: a duplicate slug is dropped; a child is inserted after its parent's subtree; Order is sequential.
  - `TestBuildWikiOutlinePromptExtendMode` (canvasapi): the prompt contains the existing slugs, "NEW pages only", and the uncovered files.
- [ ] **Step 2: Run** `go test ./internal/wiki/ -run 'OutlineFromManifest|Uncovered|MergeExtension' ./canvasapi/ -run ExtendMode -count=1`. Expected: FAIL.
- [ ] **Step 3: Implement** the functions, the prompt variant, the flag and the RPC parameter. Build wiring happens in Task 7.
- [ ] **Step 4: Run** the same command plus `cd gui && go vet .`. Expected: PASS.

### Task 6: AI page edit and edit gate

**Files:**
- Modify: `cli/internal/wiki/types.go`: `PageSynthesisRequest` gains `CurrentBody string` and `Changes []FileChange`. A non-empty `CurrentBody` means edit mode.
- Modify: `cli/canvasapi/wiki.go`: `SynthesizePage` routes edit mode to a new `buildWikiEditPrompt(req wiki.PageSynthesisRequest) string`, with a test in `wiki_test.go`.
- Modify: `cli/internal/wiki/validate.go`: add `editGatedPage` and `preservedLineRatio`, with tests in `validate_test.go`.
- Modify: both wiki-writer templates: add an "Updating an existing page" rule block, identical in both files.

**Interfaces:**
- Consumes: `FileChange` (Task 2), `ExtractPageMarkdown`, `CheckPage` and `PageCheck.Acceptable()`.
- Produces:
  - `func preservedLineRatio(oldMD, newMD string) float64`: the share of old non-blank lines that appear verbatim in the new page.
  - `const editMinPreserved = 0.5`
  - `const editLargeChangeLines = 200`
  - `func editGatedPage(ctx context.Context, synth Synthesizer, req PageSynthesisRequest, root string, onRetry func(string)) (body string, reason string)`: same contract as `synthesizeGatedPage`. A non-empty reason means "keep the previous body".
- The edit prompt must contain:
  - the page title and its role;
  - the full current page in a fenced block marked "CURRENT PAGE";
  - each change as path + status (modified/added/deleted/substantial) + diff in a ```diff fence, or "no diff available, re-read this file" when snapshots are missing or the change is substantial or binary;
  - these rules: keep unchanged sections verbatim; update only statements, diagrams, tables and `Sources:` lines affected by the changes; fix line ranges for changed files; document new user-facing behaviour or exported symbols that appear in the diffs; remove references to deleted code; output the complete page only, starting with `# <Title>`, with no preamble or sign-off.

- [ ] **Step 1: Write failing tests:**
  - `TestBuildWikiEditPromptIncludesPageAndDiffs`: the prompt contains "CURRENT PAGE", the page body, a ```diff block for a modified file, "re-read this file" for a substantial one, and "keep unchanged sections verbatim".
  - `TestPreservedLineRatio`: identical → 1.0; disjoint → 0.0; half kept → 0.5.
  - `TestEditGatedPageRejectsRewrite`: the fake synth returns a valid but totally different page; after one retry it fails; the feedback mentions "keep unchanged sections".
  - `TestEditGatedPageLargeChangeSkipsPreservation`: changes total 250 lines; a rewritten valid page is accepted.
  - `TestEditGatedPageAcceptsFaithfulEdit`.
- [ ] **Step 2: Run** `go test ./internal/wiki/ -run 'Preserved|EditGated' ./canvasapi/ -run EditPrompt -count=1`. Expected: FAIL.
- [ ] **Step 3: Implement.** In `editGatedPage`, run `ExtractPageMarkdown` before checking, and use the same retry-with-`RetryFeedback` flow as `synthesizeGatedPage`.
- [ ] **Step 4: Run** the same command, plus `cmp cli/internal/tmpl/agents/wiki-writer.md install/templates/agents/wiki-writer.md`. Expected: PASS, and no cmp output.

### Task 7: Build orchestration (wire it all)

**Files:**
- Modify: `cli/internal/wiki/build.go`: the outline step (~98-125), the cache and worker (~138-280), result counts, and snapshot save/GC after the manifest write.
- Modify: `cli/internal/wiki/types.go`: `BuildProgressEvent` and `BuildResult` gain `PagesUpdated`, `PagesReanchored` and `PagesKept int` (json `pages_updated`, `pages_reanchored`, `pages_kept`).
- Modify: the bindings `models.ts` (the same three fields on both classes).
- Test: `cli/internal/wiki/incremental_test.go` (new).

**Interfaces:**
- Consumes: everything from Tasks 1–6.
- Behaviour:
  1. Outline:
     - `Fresh` or `Replan` → today's planner.
     - Otherwise, if a previous v2 manifest exists with an AI generator → `OutlineFromManifest`, plus extension when `UncoveredSubsystems(facts, specs, 3)` is non-empty. Merge with `MergeExtension`; an extension failure only adds a warning.
     - Otherwise → today's planner.
     - Pages in `missing` get `Stale` and StaleReasons `["source files missing"]`.
  2. Per page:
     - Build `[]FileChange` by diffing the snapshot for `prev.SourceHashes[path]` against the current file, for every path whose hash differs or which was added or removed.
     - `SnapshotsMissing` is true when a needed snapshot is absent.
     - Classify with `ClassifyPageUpdate` and act per tier:
       - `reuse` → status `cached`.
       - `reanchor` → `ReanchorCitations`, re-stamp, status `reanchored`. If unresolved > 0, escalate to `edit` in AI builds, or mark stale in deterministic builds.
       - `edit` → `editGatedPage`. Success gives status `updated`; failure gives re-anchored previous body + status `kept` + warning `<Title>: update failed, kept previous version (<reason>)`.
       - `write` → today's path, status `done`/`failed`.
     - Hand-edited detection: `BodyHash(current file) != prev.BodyHash && prev.BodyHash != ""`.
  3. Every written page records `BodyHash` of the exact bytes written.
  4. After the manifest is written successfully: `SaveSnapshots` for the union of all pages' current hashes, then `GCSnapshots`. A cancel or error before that point writes nothing new.
  5. Counts: `PagesWritten` counts done; the three new counters count their statuses; the done event and `BuildResult` agree.
  6. A deterministic build never changes an AI page body except by re-anchoring.

- [ ] **Step 1: Write failing tests.** Each test uses a temp git repo fixture and the fake synth from `wiki_test.go`, which counts SynthesizePage calls and records `CurrentBody`.
  - `TestUpdateBuildReusesOutline`: the second build calls PlanOutline 0 times, and the slugs are identical.
  - `TestUpdateBuildEditsOnlyAffectedPage`: changing one file cited by page A makes exactly one edit call, for A, with Changes[0].Path == that file. The other pages are `cached`.
  - `TestUpdateBuildReanchorsWithoutAI`: inserting 2 lines above every cited range makes 0 synth calls, A's citations shift by 2, and A's status is `reanchored`.
  - `TestUpdateBuildKeepsPageWhenEditFails`: the fake returns garbage; the page body equals the previous body (re-anchored), status `kept`, plus the warning.
  - `TestUpdateBuildRespectsHandEdits`: the user appends a paragraph and the source changes; the edit call's CurrentBody contains that paragraph; no write call.
  - `TestUpdateBuildWithoutSnapshotsUsesRereadEdit`: delete `.sources/`; changes have no Diff; the tier is edit, not write.
  - `TestUpdateBuildExtendsOutlineForUncoveredSubsystem`: adding a new 3-file dir triggers one extension PlanOutline call with `Uncovered` set; the new page is present; old slugs are unchanged.
  - `TestUpdateBuildKeepsPageWhenSourceRenamed`: the page is still in the manifest, stale with "source files missing".
  - `TestCancelledUpdateKeepsSnapshots`: cancel the ctx after the first page; the `.sources` blob set and `manifest.json` are unchanged.
  - `TestDeterministicBuildNeverOverwritesAIPage`.
  - `TestModelChangeDoesNotRewrite`: the second build uses a different synth Name and makes 0 write calls.
- [ ] **Step 2: Run** `go test ./internal/wiki/ -run 'UpdateBuild|CancelledUpdate|DeterministicBuildNever|ModelChange' -count=1`. Expected: FAIL.
- [ ] **Step 3: Implement** the behaviour above in `build.go`. Extract the per-page worker body into `func (b *builder) processPage(...)` in a new `build_page.go` if `build.go` would grow past ~650 lines.
- [ ] **Step 4: Run** `go test -race -count=1 ./internal/wiki/ && go test -count=1 ./internal/wiki/... ./canvasapi/... ./internal/mcpserver/...`. Expected: PASS.

### Task 8: GUI: Update action, statuses, summary

**Files:**
- Modify: `gui/frontend/src/lib/api/wiki.ts`:
  - `WikiPageStatus` adds `'updated' | 'reanchored' | 'kept'`.
  - Events gain `pages_updated?`, `pages_reanchored?`, `pages_kept?`.
  - `WikiStartBuildOptions` gains `replan?: boolean`, passed to the RPC's new param.
- Modify: `wiki-build-store.ts`: counts carry the new fields; `startAI` accepts `replan`.
- Modify: `overview-wiki-build-panel.tsx`:
  - Glyphs: updated `✎` (text-success), reanchored `⇅` (text-muted), kept `⚠` (text-muted).
  - Summary line: `Done in m:ss · N updated · N re-anchored · N new · N unchanged · N kept · N failed`, listing non-zero counts only. "new" is pages_written.
  - The status summary next to "Pages" includes the new statuses.
- Modify: `overview-wiki-header-actions.tsx`:
  - The primary button reads `Update` when the wiki exists (`Update · N stale` when the status reports stale pages), and `Generate` otherwise.
  - New menu item "Re-plan outline & update" (replan=true), placed above "Regenerate all pages (fresh)".
- Tests: `overview-wiki-build-panel.test.tsx`, a new or extended header-actions test, `wiki-build-store.test.ts`.

**Interfaces:**
- Consumes: the Task 7 event fields, and the Task 5 RPC signature `WikiStartBuild(repo, provider, model, mode, fresh, replan)`.

- [ ] **Step 1: Write failing tests:**
  - `panel shows updated/reanchored/kept glyphs` (`data-page-status` attributes and glyph text).
  - `summary lists only non-zero counts` (`Done in 0:42 · 3 updated · 1 re-anchored · 12 unchanged`).
  - `primary button reads "Update · 4 stale" when the wiki exists with 4 stale pages`.
  - `"Re-plan outline & update" calls wikiStartBuild with replan: true` (spy on `api.wikiStartBuild`).
- [ ] **Step 2: Run** `cd gui/frontend && bun test src/features/overview src/lib`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** the same command, plus `bunx oxlint --deny-warnings <touched>`, `bunx oxfmt <touched>`, `bunx tsc --noEmit -p .`. Expected: all pass or clean.

### Task 9: Docs

**Files:**
- Modify: `.fabrik/specs/code-wiki.md`: add an "Incremental updates" section covering:
  - the modes (update, `--replan`, `--fresh`)
  - outline reuse and extension
  - the tiers and their rules
  - snapshots in `.fabrik/wiki/.sources/` (self-gitignored, GC'd)
  - hand-edit protection
  - keep-on-failure
  - the new statuses and counters
- Modify: `cli/cmd/fabrik/wiki.go`: the `build` command's Long help explains the update default, `--replan` and `--fresh`.

- [ ] **Step 1:** Write the doc section and the help text. Check that `fabrik wiki build --help` shows both flags: `cd cli && go run ./cmd/fabrik wiki build --help`.
- [ ] **Step 2: Final gates:** `cd cli && go test -count=1 ./... ` (only the pre-existing `internal/deps` failure is allowed), `cd gui/frontend && bun test`.
