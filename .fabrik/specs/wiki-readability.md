# Wiki readability ("deslop") plan (2026-11-27)

User request: the generated wiki output should be deslopped, with clear and concise text, laid out clearly and easy to read.

## Evidence (real page, opencode hy4-flash-free, `page-wiki.clean.md`)
- 18 prose paragraphs averaging **114 words** (max 172); 7 paragraphs exceed 120 words.
- 77 sentences averaging **26 words**; 7 exceed 40 words.
- 11 em dashes.
- Lists of commands, files, UI controls and API routes are written inline as long comma-separated prose
  instead of bullets or tables.
- Every paragraph is packed with code identifiers, so there is no plain-language summary before the detail.

## Decisions
- New writing target: **700–1,800 words**, with the gate minimum lowered from 600 to **400 words**. Keep ≥3 valid citations.
- Readability floors (constants in `cli/internal/wiki/readability.go`):
  - `maxParagraphWords = 90` (prose paragraphs only)
  - `maxSentenceWords = 35`, with at most 2 sentences above it
  - `maxAvgSentenceWords = 22`
  - `maxEmDashes = 3` per page
  - a banned-phrase list:
    "seamless", "robust", "leverage", "comprehensive", "powerful", "delve", "crucial",
    "it's worth noting", "it is worth noting", "in summary", "in conclusion", "plays a key role",
    "under the hood", "at its core", "a wide range of", "cutting-edge", "game-changer".
    Matching is case-insensitive on whole words or phrases.
- A prose paragraph is a blank-line-separated block. These blocks are not prose:
  - headings, list items, table rows, block quotes
  - fenced code and mermaid blocks
  - lines starting with `Sources:`
- Gate behaviour:
  - Readability issues trigger the existing single retry, with exact feedback such as
    "paragraph 3 has 172 words (max 90): split it or turn the list into bullets".
  - If the retry still fails only on readability, accept whichever attempt has fewer readability issues.
    Never fall back to a deterministic body for readability alone.
  - The same applies to the edit gate.
- Style contract, in the page prompt, the edit prompt and the wiki-writer template:
  - plain words and short sentences
  - one idea per paragraph, at most 3–4 sentences
  - each `##` section opens with one plain sentence saying what it covers
  - any 3+ commands, options, files, routes or controls go in a bullet list or a table, never inline prose
  - code identifiers in backticks only where they help
  - no em dashes, no filler, no marketing words, no restating the heading
  - prefer "you" for user-facing steps
  - Mermaid only when it clarifies a flow
- Layout:
  - Reader and static site: line length ≤ ~75ch for prose, relaxed line height, clear spacing between sections.
  - Tables scroll horizontally instead of squashing.
  - `Sources:` lines render as small, muted, single-line-wrapped "source" footers, not body text.

## Work packages (parallel, disjoint files)

### S1: Prompts and readability gate (Go)
Files:
- `cli/internal/wiki/readability.go` + `readability_test.go` (new)
- `validate.go` (gate integration, min words)
- `edit_gate.go`
- `cli/canvasapi/wiki.go` (page prompt only)
- `cli/canvasapi/wiki_edit_prompt.go`
- both wiki-writer templates (must stay byte-identical)
- tests

Produces `func ReadabilityIssues(md string) []string`: deterministic and ordered, with messages naming the paragraph or sentence number and its count.

Tests:
- Feed the real evidence shape (a 172-word paragraph, 3 sentences over 35 words, 4 em dashes, "seamless") and expect one issue for each.
- A clean, well-structured page gives no issues.
- Fenced code, tables, lists and `Sources:` lines are ignored.
- Retry-then-accept-better: given readability-only failures on both attempts, the gate returns the attempt with fewer issues and no fallback.
- The prompts contain the style contract lines.

### S2: Reader layout (GUI)
Files: `gui/frontend/src/features/overview/overview-wiki-reader.tsx` (article container classes) plus a small CSS or class hook. Use the existing
design tokens and RichMarkdown props; check `gui/frontend/src/components/markdown/` for how prose styling works.
Don't change RichMarkdown behaviour for other screens: scope everything to the wiki article (e.g. a `wiki-article` class).
Changes:
- prose max width ~75ch, centred in the article column
- relaxed line height
- spacing above `##`
- tables scroll horizontally
- paragraphs starting with "Sources:" rendered small and muted. Do this with a tiny DOM pass after render, or a markdown hook, scoped to the wiki article.
Tests: a page with a `Sources:` paragraph gets the muted class; the article container has the width class.

### S3: Static site layout (Go assets)
Files: `cli/internal/wiki/assets/app.css`, `cli/internal/wiki/markdown.go` (render `Sources:` paragraphs as `<p class="sources">`),
and the site and markdown tests. Changes:
- content column ≤ 75ch, line-height 1.7, section spacing
- responsive tables (overflow-x: auto wrapper)
- muted, small `.sources`
- readable code spans
Test: RenderMarkdownHTML turns a `Sources:` paragraph into `class="sources"`; a table is wrapped in a scroll container.

### Then
One review, a live probe of 2 pages with opencode (check the metrics against the floors), then full gates.
Existing pages keep their old style until regenerated. Tell the user to run "Regenerate all pages (fresh)" once.
