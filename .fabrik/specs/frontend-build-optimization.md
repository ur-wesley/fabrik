# Frontend Build Performance & Bundle Optimization

## Problem

`gui/frontend` (`vite@8.4.0` / Rolldown) takes ~19.03s to build, emits `manualChunks` / `> 500 kB` chunk warnings, and produces **568 files (~49 MB)** in `gui/frontend/dist` (all embedded into the desktop binary via `//go:embed all:frontend/dist` in `gui/main.go`).

Measured root causes:
1. **`diff-highlight.worker-*.js` is 10.75 MB**: `vite` defaults `worker.format` to `'iife'`, inlining all 200+ `shiki/langs` modules into `@pierre/diffs/worker/worker.js`, even though workers throw if `resolveLanguage()` is called.
2. **`@tailwindcss/vite` (11.6s) + `vite:css` (4.3s)**: `src/index.css` uses unscoped `@import 'tailwindcss';` (scanning 1,474 files / 22,386 candidates including `bindings/`, `test/`, `*.test.*`), pulls all `jetbrains-mono` unicode subsets, global `katex.min.css`, and 4 Iconify icon sets.
3. **`plugin solid · transform` (4.8s / 2,734 calls)**: `vite-plugin-solid` lacks a Rust-side Rolldown `filter`, causing ~2,000+ unnecessary Rust↔JS hook calls on `.ts`/`.js`/`.mjs` files (note: `@kobalte/core` and `@corvu/utils` ship `.jsx` in `node_modules`, so extension filtering is required rather than excluding `node_modules`).
4. **Dead `elk.bundled.js` (1.43 MB)**: `src/lib/elk-layout.ts` checks `'Bun' in globalThis` at runtime, preventing Rolldown from tree-shaking `elkjs/lib/elk.bundled.js` alongside `elk-worker.min.js` (1.60 MB).
5. **Startup & chunking**: `vite.config.ts` uses deprecated `build.rollupOptions.output.manualChunks`; `fabrik-shell.tsx` and `rich-file-viewer.tsx` statically import heavy views (`DiffReviewPanel`, `FileViewerPanel`, `TerminalDock`, `PdfPreview`); `markdown-shiki.ts` imports all `shiki/langs`.
6. **`stripLegacyFontFormats()` miss**: `KaTeX_Size3-Regular.woff2` is <4 KB (inlined as data URI), so `.ttf` (7.4 KB) and `.woff` (4.3 KB) leak into `dist/assets`.

## Proposed Changes

1. **`gui/frontend/vite.config.ts`**:
   - Set `worker: { format: 'es' }` (both `diff-worker-pool.ts` and `graph-canvas-sigma.ts` already use `{ type: 'module' }`).
   - Add a Rust-side `filter: { id: /\.[mc]?[jt]sx(?:\?.*)?$/ }` wrapper around `solidPlugin()`'s `transform` hook.
   - Migrate `build.rollupOptions.output.manualChunks` → `build.rolldownOptions.output.codeSplitting`.
   - Fix `stripLegacyFontFormats()` to strip `.woff`/`.ttf` for `@fontsource*` and `KaTeX_*` even when `.woff2` is data-URI inlined.
2. **`gui/frontend/src/components/diff-inspector/diff-highlight.worker.ts`**:
   - Switch to `@pierre/diffs/worker/worker-portable.js` or prevent `shiki/langs` bundling in worker Rolldown options.
3. **`gui/frontend/src/lib/elk-layout.ts`**:
   - Guard `elk.bundled.js` behind `import.meta.env.MODE === 'test'`.
4. **`gui/frontend/src/index.css`**:
   - Scope Tailwind scan with `@import 'tailwindcss' source('../src');` and `@source not "../src/**/*.test.*";`.
   - Restrict `jetbrains-mono` `@font-face` subsets to `latin` + `latin-ext` (and optionally lazy-load `katex.min.css`).
5. **`gui/frontend/src/components/fabrik-shell.tsx` & `rich-file-viewer.tsx`**:
   - `lazy()`-load `DiffReviewPanel`, `FileViewerPanel`, `TerminalDock`, and `PdfPreview`.
6. **Optional tradeoff (`gui/frontend/src/components/markdown/markdown-shiki.ts`)**:
   - Decide whether to keep all ~200+ `shiki/langs` on-demand or restrict to a curated set of common languages with plain-text fallback.

## Acceptance Criteria

- `bun run check`, `bun run typecheck`, `bun test`, and `bun run build` pass in `gui/frontend`.
- `go vet ./...` passes in `gui`.
- No deprecated `manualChunks` hint from Vite 8 / Rolldown.
- Significant reductions in `dist/` size (`elk.bundled` eliminated, `diff-highlight.worker` shrunk from 10.75 MB) and build time.
