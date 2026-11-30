# Wiki: investigation report and fix plan (2026-11-27)

User report:
- Navigating wiki pages is slow and not snappy.
- Rename it away from "DeepWiki".
- Pages should be descriptive, detailed text about the code, especially user-facing features, like
  deepwiki.com/microsoft/vscode/8.2-notebook-kernels-and-extension-api.
- The "empty response" error keeps happening.

## Findings (with evidence)

### F1: The "empty response" error comes from a stale GUI backend, not the current code
- The running dev app is `gui/bin/fabrik-gui.exe`, built **13:33** and started by `wails3 dev`
  at 13:33. Every wiki fix since then lives in `cli/`; for example, `cli/canvasapi/wiki.go` was
  last modified at 15:23.
- `gui/build/config.yml` sets `dev_mode.root_path: .`, i.e. `gui/`. The dev watcher never sees
  changes in `../cli`, so the backend is never rebuilt. The GUI imports cli through `replace ../cli`.
- `.fabrik/wiki/manifest.json` (built at 13:38) shows pre-fix behaviour: duplicate "Overview" and "GUI"
  pages, "Lib" and "Types" pages, every page deterministic.
- The current code works against the real provider. `fabrik wiki ask --provider opencode --model
  opencode-go/hy4-flash-free` answered with citations in 15s. A live probe with the same model wrote
  real pages:
  - architecture: 1,843 words, 43 citations, 0 broken, 1m47s
  - wiki: 1,712 words, 50 citations, 1 false "broken" citation, 59s

### F2: Agent preamble is glued onto the H1, so the heading is lost and the preamble is kept
- Real output: `I'll read all the required source files first… Final files.# Architecture …`.
- opencode sends one text segment per assistant turn. The collector concatenates them with no
  separator, so `# Architecture` never starts a line.
- `extractPageMarkdown` then finds no H1 and keeps everything. The page starts with chatter, and
  "# Architecture" renders as plain text.
- The real `wiki ask` output also ends with a `Done: … / Next: …` footer, which comes from the repo's
  agent conventions in AGENTS.md. That footer would end up in pages too.

### F3: Outline validation drops real files and whole pages
- The model's real outline is exactly what is wanted: 39 topic pages such as "Store Landscape",
  "Patch Protocol", "ACP Providers", "Wiki Pipeline" and "Embedded Terminal". All 193 cited source
  files exist on disk.
- `knownOutlineFiles` only accepts code-graph files plus key files. Real files outside that set are
  dropped: README.md, package.json, mise.toml, .fabrik/config.yaml, and anything the graph didn't
  index. A page whose files are all dropped is removed entirely.

### F4: Pages are written for engineers, not about user-facing behaviour
- The page prompt asks for internals: "how it works, data shapes". It never asks:
  - what the feature does for the user,
  - which command, UI screen or workflow exposes it,
  - how a user uses it, step by step.
- The outline prompt doesn't ask for user-facing topics, such as "Using the Thinking Canvas" or
  "Generating a Wiki".
- The quality floor (250 words, 1 citation) is far below DeepWiki depth. DeepWiki pages run
  ~1,500–3,000 words, with "Sources:" after each section, tables and diagrams.

### F5: Navigation is slow because every page read runs a full freshness check
- `ReadPage` and `ListManifest` call `CheckStatus` every time. That runs `CollectProvenance`, which
  is 5 `git` processes, and SHA-256 hashes every page's source files.
- Measured on this repo: `fabrik wiki status` takes 0.39s; the 5 git calls take 0.77s from bash; one
  `wiki show` takes 0.57s.
- Each nav click does one full check. Opening the wiki does three: status, list and read.
- The frontend has no page cache or prefetch. Revisiting a page repeats the backend call and the full
  markdown render.

### F6: The "DeepWiki" name is in user-facing strings
- Toasts: "DeepWiki AI built…", "DeepWiki AI build failed/cancelled".
- Build panel aria-label.
- Empty state: "like DeepWiki".
- Progress text: "Designing Devin DeepWiki chapter outline…".
- `fabrik wiki --help`, the wiki-writer agent template and the wiki skill.
- The page and outline prompts. The package doc comment "DeepWiki/OpenWiki-style" even leaks into
  generated pages.

### F7: The activity line shows raw tool JSON
- It shows `read: {"path":"C:\\arbeit\\fabrik\\cli\\…"}`. It should be `Reading cli/canvasapi/acp_chat.go`.

### F8: False broken citation
- `CheckPage` counts the code span `127.0.0.1:4321` as a `path:line` citation and marks it broken.

## Decisions
- New name: **Wiki** in the UI; "Fabrik Wiki" or "code wiki" in help text and templates. Prompts
  describe the style directly and never name a brand.
- The depth target is DeepWiki-like, but each page leads with user-facing behaviour, then
  explains the implementation.
- Freshness is computed once per status call and cached. Page reads never run git.

## Plan (parallel, disjoint files, Sonnet subagents)

### W1: AI content pipeline (Go)
Files: `cli/canvasapi/wiki.go` + test, `cli/internal/wiki/validate.go`, `outline.go`, `types.go`
(comments only) + tests, `cli/cmd/fabrik/wiki.go` (help), `cli/internal/tmpl/agents/wiki-writer.md`
(+ the byte-identical `install/templates/agents/wiki-writer.md`), wiki skill copies.
1. Collector: start a new paragraph (`\n\n`) whenever a text event follows a non-text event or a new
   message. Then `extractPageMarkdown` finds the H1 at a line start. As a fallback,
   `extractPageMarkdown` also finds a glued `# <Title>` (the page title) mid-line and starts there.
2. Strip a trailing `Done:` / `Next:` footer and similar sign-off lines. Tell the writer not to emit them.
3. `knownOutlineFiles` becomes an on-disk existence check:
   - the path is repo-relative, contains no `..`, and exists as a regular file;
   - it is not a non-product path;
   - graph files are accepted without a stat.
   Pages are no longer dropped for real files.
4. New page prompt (DeepWiki depth, user-first):
   - "Relevant source files" is handled by the reader.
   - H1, then a purpose & scope paragraph with "For X, see [Y]" cross-links.
   - `## Overview`: what this does for the user and where they meet it (CLI commands with examples,
     GUI screens and controls, MCP tools, config keys).
   - `## How it works`: architecture, a mermaid diagram of real types and functions, lifecycle and
     data flow.
   - Sections for sub-features and edge cases, with a table where it helps.
   - `Sources:` after every section.
   - Target 1,200–3,000 words. No preamble, no sign-off, no brand names.
5. Outline prompt: also ask for user-facing topic pages, e.g. "Using X" or "Configuring Y", next to
   the system pages. Topics keep concept titles.
6. Gate: minimum 600 words and at least 3 valid citations, with one retry carrying feedback.
7. `CheckPage`: a citation must look like a file path, i.e. contain `/` or end in a known source
   extension. `host:port` and IPs are not citations.
8. Activity lines: tool starts render as `Reading <repo-relative path>` / `Searching "<pattern>"` /
   `<Tool> <arg>`. Parse JSON details and strip the repo root.
9. Rename the DeepWiki wording in prompts, help, templates, the skill and doc comments.

### W2: Fast reads (Go) + dev watcher
Files: `cli/internal/wiki/build.go` (ReadPage/ListManifest/status helpers + the planning progress
string), `provenance.go` + tests, `gui/build/config.yml`.
1. `ReadPage` reads the manifest, cached by path + mtime + size, plus the page file. No git, no hashing.
   It returns the cached staleness for that page when a recent status exists.
2. `CheckStatus`:
   - Run the git provenance commands concurrently.
   - Cache the whole result for 5s, keyed by repo + outDir + manifest mtime.
   - Hash source files only when their mtime or size changed since the last check (in-process cache).
3. `ListManifest` uses the cached status.
4. Rename "Designing Devin DeepWiki chapter outline…" to "Planning the wiki outline…".
5. `gui/build/config.yml`: the dev watcher must also rebuild on `../cli` Go changes. Use
   `root_path: ..` with ignores for `.git`, `node_modules`, `frontend`, `bin`, `.fabrik`,
   `.superpowers`, `dist`, `testdata` and `install`, keeping `*.go` only. Fall back to whatever wails3
   supports, and document it.
   Benchmark: a test or timing that shows `ReadPage` makes no git calls (fake runner counts calls = 0).

### W3: Snappy reader + rename (frontend)
Files: `gui/frontend/src/features/overview/overview-wiki-reader.tsx`, `overview-wiki-panels.tsx`,
`overview-wiki-build-panel.tsx`, `wiki-build-store.ts`, `overview-wiki-header-actions.tsx`,
`overview-wiki-status-chip.tsx` + tests.
1. In-memory page cache per repo (slug → content), invalidated when a build finishes or the manifest
   changes. A revisit renders instantly.
2. Prefetch a page on nav item hover/focus (debounced 120ms) and the next/prev pages after a load.
3. Keep the current page visible while the next one loads: no blank or spinner flash. Show a thin
   top progress bar only if the load takes over 150ms.
4. Opening the wiki: one list call (it already carries pages + status) plus one read, instead of
   status + list + read. Status refreshes in the background.
5. Rename all user-facing "DeepWiki" strings to "Wiki". Toasts become "Wiki built: N pages",
   "Wiki build failed: …" and "Wiki build cancelled". The empty state describes the feature without
   naming a brand.

### Then
- One Sonnet review over W1–W3, one fix wave.
- A live re-probe with opencode: 2 pages pass the gate, start with their H1, and have no preamble
  or footer.
- Full gates.
- The user restarts `wails3 dev`, which is required to load the new backend, and runs Generate.
