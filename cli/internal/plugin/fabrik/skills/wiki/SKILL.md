---
name: wiki
description: Auto-document any Fabrik repository for humans and machines (GitBook static site, llms.txt, manifest.json, and fuzzy FTS5+trigram search).
---

# Fabrik Auto-Wiki Protocol

Use `fabrik wiki` (or MCP `wiki_*` tools) to inspect, generate, search, and serve project documentation with live timestamp, version, and git provenance.

## Commands
1. `fabrik wiki status` — check freshness (exits `2` when missing or stale).
2. `fabrik wiki build` — incrementally build/refresh `.fabrik/wiki/` (`index.md`, `architecture.md`, `flows.md`, `operations.md`, `modules/*.md`, `llms.txt`, `llms-full.txt`, `manifest.json`, `wiki.db`, and GitBook `site/`).
3. `fabrik wiki search "<query>"` — fuzzy FTS5 + 3-gram search across wiki sections and capabilities.
4. `fabrik wiki show <slug|llms|llms-full>` — read a page or machine index.
5. `fabrik wiki ask "<question>"` — Fabrik Wiki Q&A grounded in wiki + `.fabrik/graph.db`.
6. `fabrik wiki serve --open` — launch local GitBook-style site with `Ctrl+K` fuzzy search.

## MCP Tools & Resources
- Tools: `wiki_status`, `wiki_list`, `wiki_read`, `wiki_search`, `wiki_build`, `wiki_ask`
- Resources: `fabrik://wiki/index`, `fabrik://wiki/manifest`, `fabrik://wiki/page/{slug}`
