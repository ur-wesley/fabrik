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
 * Shiki runtime core only: never individual grammars (`langs`) nor the theme
 * registry (`themes/`), so the 1.6 MB languages manifest stays out of the
 * startup `shiki-core` chunk.
 */
function isShikiCore(id: string): boolean {
  const normalized = normalizeModuleId(id);
  const isShiki =
    normalized.includes('/node_modules/shiki/dist/') ||
    normalized.includes('/node_modules/@shikijs/');
  return isShiki && !normalized.includes('/langs') && !normalized.includes('/themes/');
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
          // Each group claims only the modules it matches. Recursive dependency
          // capture would pull `shiki/langs` grammars into `shiki-core`.
          includeDependenciesRecursively: false,
          groups: [
            { name: 'pierre-diffs', test: /node_modules[\\/]@pierre[\\/]diffs[\\/]/ },
            { name: 'shiki-core', test: isShikiCore },
            { name: 'katex', test: /node_modules[\\/]katex[\\/]/ },
            { name: 'pdfjs', test: /node_modules[\\/](?:unpdf|pdfjs-dist)[\\/]/ },
            { name: 'sigma', test: /node_modules[\\/]sigma[\\/]/ },
            { name: 'graphology', test: /node_modules[\\/]graphology/ },
            // Table and form must claim their own chunks before the catch-all
            // group, otherwise the startup `tanstack-core` chunk swallows them.
            {
              name: 'tanstack-table',
              test: /node_modules[\\/]@tanstack[\\/](?:solid-table|table-core)[\\/]/,
            },
            {
              name: 'tanstack-form',
              test: /node_modules[\\/]@tanstack[\\/](?:solid-form|form-core)[\\/]/,
            },
            { name: 'tanstack-core', test: /node_modules[\\/]@tanstack[\\/]/ },
            { name: 'ui-primitives', test: /node_modules[\\/](?:@kobalte|cmdk-solid)(?:[\\/]|$)/ },
            { name: 'ghostty', test: /node_modules[\\/]ghostty-web[\\/]/ },
            { name: 'qrcode', test: /node_modules[\\/]qrcode[\\/]/ },
            { name: 'pele', test: /node_modules[\\/]pele[\\/]/ },
          ],
        },
      },
    },
  },
});
