import { defineConfig, type Plugin } from 'vite';
import solidPlugin from 'vite-plugin-solid';
import tailwindcss from '@tailwindcss/vite';

/**
 * Removes legacy .woff and .ttf font assets when a .woff2 counterpart exists
 * in the bundle (WebView2, WKWebView, and WebKitGTK 6 all support woff2),
 * saving ~1.2 MiB of embedded binary payload.
 */
function stripLegacyFontFormats(): Plugin {
  return {
    name: 'strip-legacy-font-formats',
    apply: 'build',
    generateBundle(_options, bundle) {
      const woff2Stems = new Set<string>();
      for (const fileName of Object.keys(bundle)) {
        if (fileName.endsWith('.woff2')) {
          const stem = fileName.replace(/-[A-Za-z0-9_-]{8}\.woff2$/, '');
          woff2Stems.add(stem);
        }
      }

      const removedFiles = new Set<string>();
      for (const fileName of Object.keys(bundle)) {
        const match = /^(.+)-[A-Za-z0-9_-]{8}\.(woff|ttf)$/.exec(fileName);
        if (match !== null && match[1] !== undefined && woff2Stems.has(match[1])) {
          delete bundle[fileName];
          removedFiles.add(fileName);
        }
      }

      if (removedFiles.size === 0) {
        return;
      }

      for (const item of Object.values(bundle)) {
        if (
          item.type === 'asset' &&
          item.fileName.endsWith('.css') &&
          typeof item.source === 'string'
        ) {
          item.source = item.source
            .replace(/,url\([^)]+\.(?:woff|ttf)\)format\("(?:woff|truetype)"\)/g, '')
            .replace(/url\([^)]+\.(?:woff|ttf)\)format\("(?:woff|truetype)"\),/g, '');
        }
      }
    },
  };
}

export default defineConfig({
  plugins: [tailwindcss(), solidPlugin(), stripLegacyFontFormats()],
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
    rollupOptions: {
      output: {
        manualChunks(id) {
          if (id.includes('node_modules/sigma')) {
            return 'sigma';
          }
          if (id.includes('node_modules/graphology')) {
            return 'graphology';
          }
          if (id.includes('node_modules/pele')) {
            return 'pele';
          }
          if (id.includes('node_modules/katex')) {
            return 'katex';
          }
          if (id.includes('node_modules/@pierre/diffs')) {
            return 'pierre-diffs';
          }
          return undefined;
        },
      },
    },
  },
});
