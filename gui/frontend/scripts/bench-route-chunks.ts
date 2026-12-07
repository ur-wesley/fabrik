#!/usr/bin/env bun
/**
 * Reproducible Vite route-chunk bundle breakdown profiler.
 * Parses `dist/index.html` and static ESM imports across `dist/assets/*.js` and `*.css`
 * to compute exact raw + gzipped closure sizes for entry, root, shell, and all 11 lazy routes.
 *
 * Usage:
 *   bun scripts/bench-route-chunks.ts [--skip-build] [--out <path.json>] [--compare <before.json>]
 */

import { readdirSync, readFileSync, writeFileSync, mkdirSync } from 'node:fs';
import { dirname, join, resolve } from 'node:path';

const FRONTEND_DIR = resolve(import.meta.dir, '..');
const DIST_DIR = join(FRONTEND_DIR, 'dist');
const ASSETS_DIR = join(DIST_DIR, 'assets');

const ROUTE_VIEW_PREFIXES = [
  'overview-view',
  'next-view',
  'tasks-view',
  'chats-view',
  'graph-view',
  'flows-view',
  'tracker-view',
  'improve-view',
  'memory-view',
  'lookup-view',
  'settings-view',
] as const;

interface ChunkInfo {
  readonly file: string;
  readonly rawBytes: number;
  readonly gzipBytes: number;
  readonly staticImports: readonly string[];
}

interface ClosureSummary {
  readonly entryChunk: string | null;
  readonly chunkCount: number;
  readonly rawBytes: number;
  readonly gzipBytes: number;
  readonly incrementalChunkCount: number;
  readonly incrementalRawBytes: number;
  readonly incrementalGzipBytes: number;
  readonly ownRawBytes: number;
  readonly ownGzipBytes: number;
  readonly incrementalChunks: readonly { readonly file: string; readonly rawBytes: number }[];
}

interface BundleReport {
  readonly generatedAt: string;
  readonly totalJsChunks: number;
  readonly totalJsRawBytes: number;
  readonly totalCssRawBytes: number;
  readonly indexCssRawBytes: number;
  readonly indexCssGzipBytes: number;
  readonly stages: {
    readonly indexEntry: ClosureSummary;
    readonly guiRoot: ClosureSummary;
    readonly appShell: ClosureSummary;
  };
  readonly routes: Readonly<Record<string, ClosureSummary>>;
  readonly topChunks: readonly {
    readonly file: string;
    readonly rawBytes: number;
    readonly gzipBytes: number;
  }[];
}

function parseArgs(argv: readonly string[]) {
  let skipBuild = false;
  let outPath: string | null = null;
  let comparePath: string | null = null;
  for (let i = 0; i < argv.length; i += 1) {
    const arg = argv[i];
    if (arg === '--skip-build') {
      skipBuild = true;
    } else if (arg === '--out' && argv[i + 1]) {
      outPath = argv[i + 1] ?? null;
      i += 1;
    } else if (arg === '--compare' && argv[i + 1]) {
      comparePath = argv[i + 1] ?? null;
      i += 1;
    }
  }
  return { skipBuild, outPath, comparePath };
}

function extractStaticImports(source: string): string[] {
  const found = new Set<string>();
  // Match ESM static `import ... from "./foo.js"` and side-effect `import "./foo.js"` and `export ... from "./foo.js"`.
  const fromRe = /\b(?:import|export)\b[^"'`]*?\bfrom\s*["']\.\/([^"']+\.js)["']/gu;
  for (const m of source.matchAll(fromRe)) {
    if (m[1]) {
      found.add(m[1]);
    }
  }
  const bareRe = /(?:^|[;\n])\s*import\s*["']\.\/([^"']+\.js)["']/gu;
  for (const m of source.matchAll(bareRe)) {
    if (m[1]) {
      found.add(m[1]);
    }
  }
  return [...found];
}

function computeClosure(
  startFiles: readonly string[],
  chunks: ReadonlyMap<string, ChunkInfo>,
): Set<string> {
  const visited = new Set<string>();
  const stack = [...startFiles];
  while (stack.length > 0) {
    const cur = stack.pop();
    if (!cur || visited.has(cur)) {
      continue;
    }
    const info = chunks.get(cur);
    if (!info) {
      continue;
    }
    visited.add(cur);
    for (const dep of info.staticImports) {
      if (!visited.has(dep)) {
        stack.push(dep);
      }
    }
  }
  return visited;
}

function summarizeClosure(
  entryChunk: string | null,
  closure: ReadonlySet<string>,
  baseline: ReadonlySet<string>,
  chunks: ReadonlyMap<string, ChunkInfo>,
): ClosureSummary {
  let rawBytes = 0;
  let gzipBytes = 0;
  let incrementalRawBytes = 0;
  let incrementalGzipBytes = 0;
  const incrementalChunks: { file: string; rawBytes: number }[] = [];

  for (const file of closure) {
    const info = chunks.get(file);
    if (!info) {
      continue;
    }
    rawBytes += info.rawBytes;
    gzipBytes += info.gzipBytes;
    if (!baseline.has(file)) {
      incrementalRawBytes += info.rawBytes;
      incrementalGzipBytes += info.gzipBytes;
      incrementalChunks.push({ file, rawBytes: info.rawBytes });
    }
  }

  incrementalChunks.sort((a, b) => b.rawBytes - a.rawBytes);
  const own = entryChunk ? chunks.get(entryChunk) : undefined;
  return {
    entryChunk,
    chunkCount: closure.size,
    rawBytes,
    gzipBytes,
    incrementalChunkCount: incrementalChunks.length,
    incrementalRawBytes,
    incrementalGzipBytes,
    ownRawBytes: own?.rawBytes ?? 0,
    ownGzipBytes: own?.gzipBytes ?? 0,
    incrementalChunks: incrementalChunks.slice(0, 8),
  };
}

function findChunkByPrefix(chunks: ReadonlyMap<string, ChunkInfo>, prefix: string): string | null {
  const exactPrefix = `${prefix}-`;
  for (const file of chunks.keys()) {
    if (file.startsWith(exactPrefix) && file.endsWith('.js')) {
      return file;
    }
  }
  return null;
}

function fmtKb(bytes: number): string {
  return `${(bytes / 1024).toFixed(1)} KB`;
}

function fmtDelta(before: number, after: number): string {
  const diff = after - before;
  const pct = before > 0 ? ((diff / before) * 100).toFixed(1) : '0.0';
  const sign = diff > 0 ? '+' : '';
  return `${sign}${(diff / 1024).toFixed(1)} KB (${sign}${pct}%)`;
}

function runBuild(): void {
  console.log('[bench-route-chunks] Running production Vite build...');
  const proc = Bun.spawnSync({
    cmd: ['bun', 'run', 'build'],
    cwd: FRONTEND_DIR,
    stdout: 'inherit',
    stderr: 'inherit',
  });
  if (proc.exitCode !== 0) {
    throw new Error(`vite build failed with exit code ${proc.exitCode}`);
  }
}

function analyze(): BundleReport {
  const html = readFileSync(join(DIST_DIR, 'index.html'), 'utf8');
  const assetFiles = readdirSync(ASSETS_DIR);
  const chunks = new Map<string, ChunkInfo>();
  let totalJsRawBytes = 0;
  let totalCssRawBytes = 0;

  for (const file of assetFiles) {
    const full = join(ASSETS_DIR, file);
    if (file.endsWith('.js')) {
      const buf = readFileSync(full);
      const src = buf.toString('utf8');
      const gzip = Bun.gzipSync(buf);
      totalJsRawBytes += buf.byteLength;
      chunks.set(file, {
        file,
        rawBytes: buf.byteLength,
        gzipBytes: gzip.byteLength,
        staticImports: extractStaticImports(src),
      });
    } else if (file.endsWith('.css')) {
      const buf = readFileSync(full);
      totalCssRawBytes += buf.byteLength;
    }
  }

  const entryScriptMatch = html.match(/<script[^>]+src="\/assets\/([^"]+\.js)"/u);
  const entryScript = entryScriptMatch?.[1] ?? findChunkByPrefix(chunks, 'index');
  const entryCssMatch = html.match(/<link[^>]+rel="stylesheet"[^>]+href="\/assets\/([^"]+\.css)"/u);
  const entryCssFile = entryCssMatch?.[1] ?? null;
  const entryCssBuf = entryCssFile ? readFileSync(join(ASSETS_DIR, entryCssFile)) : Buffer.alloc(0);
  const entryCssGzip = entryCssBuf.byteLength > 0 ? Bun.gzipSync(entryCssBuf).byteLength : 0;

  const emptySet = new Set<string>();
  const indexClosure = entryScript ? computeClosure([entryScript], chunks) : new Set<string>();

  const guiRootChunk = findChunkByPrefix(chunks, 'fabrik-gui-root');
  const guiRootClosure = guiRootChunk ? computeClosure([guiRootChunk], chunks) : new Set<string>();
  const afterGuiRoot = new Set<string>([...indexClosure, ...guiRootClosure]);

  const appChunk = findChunkByPrefix(chunks, 'app');
  const appClosure = appChunk ? computeClosure([appChunk], chunks) : new Set<string>();
  const shellBaseline = new Set<string>([...afterGuiRoot, ...appClosure]);

  const routes: Record<string, ClosureSummary> = {};
  for (const prefix of ROUTE_VIEW_PREFIXES) {
    const chunk = findChunkByPrefix(chunks, prefix);
    const closure = chunk ? computeClosure([chunk], chunks) : new Set<string>();
    routes[prefix] = summarizeClosure(chunk, closure, shellBaseline, chunks);
  }

  const topChunks = [...chunks.values()]
    .sort((a, b) => b.rawBytes - a.rawBytes)
    .slice(0, 20)
    .map((c) => ({ file: c.file, rawBytes: c.rawBytes, gzipBytes: c.gzipBytes }));

  return {
    generatedAt: new Date().toISOString(),
    totalJsChunks: chunks.size,
    totalJsRawBytes,
    totalCssRawBytes,
    indexCssRawBytes: entryCssBuf.byteLength,
    indexCssGzipBytes: entryCssGzip,
    stages: {
      indexEntry: summarizeClosure(entryScript, indexClosure, emptySet, chunks),
      guiRoot: summarizeClosure(guiRootChunk, guiRootClosure, indexClosure, chunks),
      appShell: summarizeClosure(appChunk, appClosure, afterGuiRoot, chunks),
    },
    routes,
    topChunks,
  };
}

function printReport(report: BundleReport, before?: BundleReport): void {
  console.log('\n=== Vite Production Bundle & Route-Chunk Breakdown ===');
  console.log(
    `Initial CSS: ${fmtKb(report.indexCssRawBytes)} raw (${fmtKb(report.indexCssGzipBytes)} gz)` +
      (before ? ` | delta: ${fmtDelta(before.indexCssRawBytes, report.indexCssRawBytes)}` : ''),
  );
  console.log('');
  console.log(
    '| Stage / Route | Chunks (Inc) | Own Raw | Full Closure Raw (Gz) | Incremental Raw (Gz) |' +
      (before ? ' Delta (Full / Inc) |' : ''),
  );
  console.log('|---|---:|---:|---:|---:|' + (before ? '---|' : ''));

  const stageRows: readonly [string, ClosureSummary, ClosureSummary | undefined][] = [
    ['stage: index-entry', report.stages.indexEntry, before?.stages.indexEntry],
    ['stage: fabrik-gui-root', report.stages.guiRoot, before?.stages.guiRoot],
    ['stage: app-shell', report.stages.appShell, before?.stages.appShell],
  ];
  for (const [label, cur, prev] of stageRows) {
    const deltaCol = prev
      ? ` ${fmtDelta(prev.rawBytes, cur.rawBytes)} / ${fmtDelta(prev.incrementalRawBytes, cur.incrementalRawBytes)} |`
      : '';
    console.log(
      `| ${label} | ${cur.chunkCount} (${cur.incrementalChunkCount}) | ${fmtKb(cur.ownRawBytes)} | ${fmtKb(cur.rawBytes)} (${fmtKb(cur.gzipBytes)}) | ${fmtKb(cur.incrementalRawBytes)} (${fmtKb(cur.incrementalGzipBytes)}) |${deltaCol}`,
    );
  }

  for (const prefix of ROUTE_VIEW_PREFIXES) {
    const cur = report.routes[prefix];
    const prev = before?.routes[prefix];
    if (!cur) continue;
    const deltaCol = prev
      ? ` ${fmtDelta(prev.rawBytes, cur.rawBytes)} / ${fmtDelta(prev.incrementalRawBytes, cur.incrementalRawBytes)} |`
      : '';
    console.log(
      `| route: ${prefix} | ${cur.chunkCount} (${cur.incrementalChunkCount}) | ${fmtKb(cur.ownRawBytes)} | ${fmtKb(cur.rawBytes)} (${fmtKb(cur.gzipBytes)}) | ${fmtKb(cur.incrementalRawBytes)} (${fmtKb(cur.incrementalGzipBytes)}) |${deltaCol}`,
    );
  }

  console.log('\nTop 10 largest JS chunks:');
  for (const c of report.topChunks.slice(0, 10)) {
    console.log(`  - ${c.file}: ${fmtKb(c.rawBytes)} raw (${fmtKb(c.gzipBytes)} gz)`);
  }
}

const args = parseArgs(process.argv.slice(2));
if (!args.skipBuild) {
  runBuild();
}
const report = analyze();
const before = args.comparePath
  ? (JSON.parse(readFileSync(args.comparePath, 'utf8')) as BundleReport)
  : undefined;

printReport(report, before);

if (args.outPath) {
  mkdirSync(dirname(resolve(args.outPath)), { recursive: true });
  writeFileSync(args.outPath, `${JSON.stringify(report, null, 2)}\n`, 'utf8');
  console.log(`\n[bench-route-chunks] Saved report to ${args.outPath}`);
}
