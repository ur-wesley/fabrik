import { defineConfig, type Plugin } from 'vite';
import solidPlugin from 'vite-plugin-solid';
import tailwindcss from '@tailwindcss/vite';

const JSX_MODULE_RE = /\.[mc]?[jt]sx(?:\?.*)?$/;
const LEGACY_FONT_EXT_RE = /\.(?:woff|ttf)$/i;
const KATEX_FONT_RE = /^KaTeX_/i;
// @fontsource ships `<family>-<subset>-<weight>-<style>-<hash>.<ext>` assets.
const FONTSOURCE_FONT_RE =
  /-(?:latin|latin-ext|cyrillic|cyrillic-ext|greek|greek-ext|vietnamese)-(?:\d{3}|wght)-(?:normal|italic)(?:-[A-Za-z0-9_-]{8})?\.(?:woff|ttf)$/i;

type Hook = NonNullable<Plugin['transform']>;

/**
 * Restricts Solid's Babel transform to JSX/TSX modules. Without this filter,
 * Rolldown calls the Rust -> JS `transform` hook for every module (thousands of
 * `.ts`/`.js`/`.mjs` files), even though only JSX needs the Solid transform.
 */
function withJsxTransformFilter(plugin: Plugin): Plugin {
  const transform = plugin.transform;
  if (transform === undefined) {
    return plugin;
  }
  const handler = typeof transform === 'function' ? transform : transform.handler;
  const order = typeof transform === 'function' ? undefined : transform.order;
  const filtered: Hook = {
    filter: { id: JSX_MODULE_RE },
    handler,
    ...(order === undefined ? {} : { order }),
  };
  plugin.transform = filtered;
  return plugin;
}

interface EmittedAssetLike {
  readonly fileName: string;
  readonly originalFileNames: readonly string[];
}

/**
 * Identifies legacy `.woff`/`.ttf` assets that came from @fontsource or KaTeX.
 * These always have a `.woff2` sibling, so the legacy formats are dead weight.
 */
function isBundledLegacyFont(asset: EmittedAssetLike): boolean {
  if (!LEGACY_FONT_EXT_RE.test(asset.fileName)) {
    return false;
  }
  if (
    [asset.fileName, ...asset.originalFileNames].some((name) =>
      /[\\/]@fontsource(?:-variable)?[\\/]/.test(name),
    )
  ) {
    return true;
  }
  const base = asset.fileName.slice(asset.fileName.lastIndexOf('/') + 1);
  return KATEX_FONT_RE.test(base) || FONTSOURCE_FONT_RE.test(base);
}

/**
 * Removes every `url(...)` font source entry whose asset was deleted, then
 * drops commas left dangling at the end of a declaration or block. This is
 * deliberately token-based (not `src:`-value parsing) because inlined `woff2`
 * data URIs contain semicolons and commas that must not split the value.
 */
function stripLegacyFontSources(css: string, removedBasenames: ReadonlySet<string>): string {
  const withoutLegacy = css.replace(
    /url\(\s*(?:"([^"]*)"|'([^']*)'|([^)]*?))\s*\)\s*(?:format\([^)]*\)\s*)?,?/gi,
    (
      match,
      doubleQuoted: string | undefined,
      singleQuoted: string | undefined,
      bare: string | undefined,
    ) => {
      const url = doubleQuoted ?? singleQuoted ?? bare ?? '';
      const basename = url.slice(url.lastIndexOf('/') + 1);
      return removedBasenames.has(basename) ? '' : match;
    },
  );
  return withoutLegacy.replace(/,\s*(?=[;}])/g, '');
}

/**
 * Removes legacy .woff and .ttf font assets from @fontsource* and KaTeX_*.
 * WebView2, WKWebView, and WebKitGTK 6 all support woff2, so the legacy files
 * are dead weight. They are stripped unconditionally because small `.woff2`
 * files (e.g. KaTeX_Size3-Regular.woff2 < 4 KB) get inlined as data URIs and
 * never appear as emitted assets, which used to leave orphaned `.woff`/`.ttf`.
 */
function stripLegacyFontFormats(): Plugin {
  return {
    name: 'strip-legacy-font-formats',
    apply: 'build',
    generateBundle(_options, bundle) {
      const removedBasenames = new Set<string>();
      for (const [fileName, item] of Object.entries(bundle)) {
        if (item.type === 'asset' && isBundledLegacyFont(item)) {
          removedBasenames.add(fileName.slice(fileName.lastIndexOf('/') + 1));
          delete bundle[fileName];
        }
      }

      if (removedBasenames.size === 0) {
        return;
      }

      const decoder = new TextDecoder();
      for (const item of Object.values(bundle)) {
        if (item.type !== 'asset' || !item.fileName.endsWith('.css')) {
          continue;
        }
        const source = item.source;
        if (typeof source === 'string') {
          const stripped = stripLegacyFontSources(source, removedBasenames);
          if (stripped !== source) {
            item.source = stripped;
          }
          continue;
        }
        const css = decoder.decode(source);
        const stripped = stripLegacyFontSources(css, removedBasenames);
        if (stripped !== css) {
          item.source = new TextEncoder().encode(stripped);
        }
      }
    },
  };
}

function normalizeModuleId(id: string): string {
  return id.replaceAll('\\', '/');
}

/**
 * Shiki runtime core: the `shiki`/`@shikijs` packages that both the markdown
 * pipeline and `@pierre/diffs` highlight with, plus the `oniguruma-to-es`/`regex`
 * family used by the JavaScript regex engine. Claiming the engine here keeps the
 * chunk self-contained, so no first-party chunk has to be pulled in and imported
 * back.
 *
 * Individual grammars (`langs`) and the theme registry (`themes`) are excluded on
 * purpose: they are dynamic imports, so each grammar and theme stays its own lazy
 * chunk and the `shiki/langs` registry never ends up in this chunk. `@shikijs/rehype`
 * is excluded too — it is a markdown-pipeline-only plugin, and claiming it would
 * drag `unified` and the remark/rehype family in here. `hast-util-to-html` is left
 * to automatic chunking because the markdown pipeline (`rehype-stringify`) imports
 * it statically; claiming it here would drag this chunk into the startup path.
 */
function isShikiCore(id: string): boolean {
  const normalized = normalizeModuleId(id);
  if (normalized.includes('/node_modules/@shikijs/rehype/')) {
    return false;
  }
  const isShiki =
    normalized.includes('/node_modules/shiki/dist/') ||
    normalized.includes('/node_modules/@shikijs/');
  if (isShiki) {
    return !normalized.includes('/langs') && !normalized.includes('/themes');
  }
  return (
    normalized.includes('/node_modules/oniguruma-to-es/') ||
    normalized.includes('/node_modules/oniguruma-parser/') ||
    normalized.includes('/node_modules/regex/') ||
    normalized.includes('/node_modules/regex-recursion/') ||
    normalized.includes('/node_modules/regex-utilities/')
  );
}

/**
 * `@pierre/*` plus the leaf dependencies that call into it. `lru_map` is
 * CommonJS and `diff` is ESM, and `@pierre/diffs` runs `var Cl = __toESM(m(), 1)`
 * at module scope, so they must be evaluated from the same chunk. Letting
 * automatic chunking decide put them in a first-party chunk that `@pierre/diffs`
 * also imports, which produced a circular chunk pair and the runtime
 * `TypeError: m is not a function` when the File Viewer opened.
 *
 * `hast-util-to-html` is deliberately *not* claimed here: `@shikijs/core` imports
 * it as well, so owning it would create a `shiki-core <-> pierre-diffs` cycle.
 * Automatic chunking decides where it goes, and this chunk imports it from there.
 */
function isPierreDiffVendor(id: string): boolean {
  const normalized = normalizeModuleId(id);
  if (normalized.includes('/node_modules/@pierre/diffs/')) {
    return true;
  }
  if (normalized.includes('/node_modules/@pierre/highlights/dist/')) {
    // Per-theme and per-language modules are dynamic imports; inlining them would
    // add ~80 highlight themes and grammar tables to this chunk.
    return !normalized.includes('/themes/') && !normalized.includes('/languages/');
  }
  return (
    normalized.includes('/node_modules/lru_map/') ||
    normalized.includes('/node_modules/diff/') ||
    normalized.includes('/node_modules/@pierre/theming/') ||
    normalized.includes('/node_modules/@pierre/patches/') ||
    normalized.includes('/node_modules/@pierre/theme/')
  );
}

/**
 * UI primitive runtime shared by every dialog/menu/popover: Kobalte, cmdk,
 * Corvu and the Solid primitives/positioning packages they depend on
 * (`@solid-primitives/*`, `@floating-ui/*`, `@internationalized/*`,
 * `solid-presence`, `solid-prevent-scroll`). Those dependencies are claimed here
 * so they cannot end up inside a lazily loaded first-party chunk that the
 * primitives also import.
 */
function isUiPrimitives(id: string): boolean {
  const normalized = normalizeModuleId(id);
  return (
    normalized.includes('/node_modules/@kobalte/') ||
    normalized.includes('/node_modules/cmdk-solid/') ||
    normalized.includes('/node_modules/@corvu/') ||
    normalized.includes('/node_modules/@floating-ui/') ||
    normalized.includes('/node_modules/@internationalized/') ||
    normalized.includes('/node_modules/@solid-primitives/') ||
    normalized.includes('/node_modules/solid-presence/') ||
    normalized.includes('/node_modules/solid-prevent-scroll/')
  );
}

export default defineConfig({
  plugins: [tailwindcss(), withJsxTransformFilter(solidPlugin()), stripLegacyFontFormats()],
  worker: {
    // ES workers keep dynamic imports, so Rolldown does not force
    // `codeSplitting: false` and inline every `shiki/langs` grammar into the
    // diff-highlight worker.
    format: 'es',
  },
  server: {
    host: '127.0.0.1',
    port: 9245,
    strictPort: true,
  },
  build: {
    target: 'esnext',
    outDir: 'dist',
    emptyOutDir: true,
    cssMinify: true,
    reportCompressedSize: false,
    rolldownOptions: {
      output: {
        codeSplitting: {
          // `includeDependenciesRecursively: false` means each group claims only
          // the modules its `test` matches, so every vendor chunk has to list its
          // own leaf dependencies. That is intentional: recursive capture drags
          // shared runtime (`solid-js`) and dynamic-import plumbing
          // (`\0vite/preload-helper`) into whichever vendor chunk is visited
          // first, which puts that chunk on the startup path.
          includeDependenciesRecursively: false,
          // Groups are resolved by `priority` (highest first) and a module claimed
          // by one group is unavailable to the rest, so leaf libraries come first:
          //   shiki-core (imported by pierre-diffs, markdown and the diff worker)
          //   > pierre-diffs (imports shiki-core)
          //   > graphology (imports `events`, sigma and graphology-utils import it)
          //   > sigma > the rest.
          groups: [
            { name: 'shiki-core', test: isShikiCore, priority: 100 },
            { name: 'pierre-diffs', test: isPierreDiffVendor, priority: 90 },
            {
              name: 'qrcode',
              test: /node_modules[\\/](?:qrcode|dijkstrajs|pngjs)[\\/]/,
              priority: 70,
            },
            {
              name: 'graphology',
              test: /node_modules[\\/](?:graphology[^\\/]*|events)[\\/]/,
              priority: 60,
            },
            { name: 'sigma', test: /node_modules[\\/]sigma[\\/]/, priority: 50 },
            { name: 'ui-primitives', test: isUiPrimitives, priority: 40 },
            // Table and form claim their own chunks before the catch-all
            // `tanstack-core` group, otherwise the startup `tanstack-core` chunk
            // swallows them.
            {
              name: 'tanstack-table',
              test: /node_modules[\\/]@tanstack[\\/](?:solid-table|table-core)[\\/]/,
              priority: 35,
            },
            {
              name: 'tanstack-form',
              test: /node_modules[\\/]@tanstack[\\/](?:solid-form|form-core)[\\/]/,
              priority: 34,
            },
            { name: 'tanstack-core', test: /node_modules[\\/]@tanstack[\\/]/, priority: 33 },
            { name: 'katex', test: /node_modules[\\/](?:katex|commander)[\\/]/, priority: 20 },
            { name: 'pdfjs', test: /node_modules[\\/](?:unpdf|pdfjs-dist)[\\/]/, priority: 20 },
            { name: 'ghostty', test: /node_modules[\\/]ghostty-web[\\/]/, priority: 20 },
            { name: 'pele', test: /node_modules[\\/]pele[\\/]/, priority: 20 },
          ],
        },
      },
    },
  },
});
