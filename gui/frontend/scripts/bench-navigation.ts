#!/usr/bin/env bun
/**
 * Reproducible headless-Chromium CDP benchmark for gui/frontend route transitions.
 * Measures EVERY registered route across:
 *   1. Cold transitions (fresh browser context / empty JS module & query cache),
 *   2. Warm transitions (revisits, N iterations -> p50, p95, max),
 *   3. Rapid back-to-back A -> B -> C switches (stale-commit immunity, Long Tasks, DOM/heap bounds).
 *
 * Uses zero extra npm dependencies (Bun native WebSocket + Chrome DevTools Protocol).
 *
 * Usage:
 *   bun scripts/bench-navigation.ts [--warm-runs 7] [--out <path.json>] [--compare <before.json>]
 */

import { existsSync, mkdirSync, readFileSync, readdirSync, writeFileSync } from 'node:fs';
import { homedir } from 'node:os';
import { dirname, extname, join, resolve } from 'node:path';

const FRONTEND_DIR = resolve(import.meta.dir, '..');
const DIST_DIR = join(FRONTEND_DIR, 'dist');

interface RouteSpec {
  readonly id: string;
  readonly hash: string;
  readonly expectedScreen: string;
  readonly trigger: 'nav-click' | 'hash';
  readonly navLabel?: string;
}

const ALL_ROUTES: readonly RouteSpec[] = [
  {
    id: 'overview',
    hash: '#/overview',
    expectedScreen: 'overview',
    trigger: 'nav-click',
    navLabel: 'Overview',
  },
  { id: 'overview/wiki', hash: '#/overview/wiki', expectedScreen: 'overview', trigger: 'hash' },
  { id: 'overview/git', hash: '#/overview/git', expectedScreen: 'overview', trigger: 'hash' },
  { id: 'next', hash: '#/next', expectedScreen: 'next', trigger: 'nav-click', navLabel: 'Next' },
  {
    id: 'tasks',
    hash: '#/tasks',
    expectedScreen: 'tasks',
    trigger: 'nav-click',
    navLabel: 'Tasks',
  },
  { id: 'chats', hash: '#/chats', expectedScreen: 'chats', trigger: 'nav-click', navLabel: 'Chat' },
  {
    id: 'graph',
    hash: '#/graph',
    expectedScreen: 'graph',
    trigger: 'nav-click',
    navLabel: 'Canvas',
  },
  {
    id: 'flows',
    hash: '#/flows',
    expectedScreen: 'flows',
    trigger: 'nav-click',
    navLabel: 'Flows',
  },
  {
    id: 'tracker',
    hash: '#/tracker',
    expectedScreen: 'tracker',
    trigger: 'nav-click',
    navLabel: 'Tracker',
  },
  {
    id: 'improve',
    hash: '#/improve',
    expectedScreen: 'improve',
    trigger: 'nav-click',
    navLabel: 'Improve',
  },
  {
    id: 'memory',
    hash: '#/memory',
    expectedScreen: 'memory',
    trigger: 'nav-click',
    navLabel: 'Memory',
  },
  {
    id: 'lookup',
    hash: '#/lookup',
    expectedScreen: 'lookup',
    trigger: 'nav-click',
    navLabel: 'Lookup',
  },
  {
    id: 'settings/workspace',
    hash: '#/settings/workspace',
    expectedScreen: 'settings',
    trigger: 'nav-click',
    navLabel: 'Settings',
  },
  {
    id: 'settings/provider',
    hash: '#/settings/provider',
    expectedScreen: 'settings',
    trigger: 'hash',
  },
  {
    id: 'settings/environments',
    hash: '#/settings/environments',
    expectedScreen: 'settings',
    trigger: 'hash',
  },
  { id: 'settings/cli', hash: '#/settings/cli', expectedScreen: 'settings', trigger: 'hash' },
  { id: 'settings/usage', hash: '#/settings/usage', expectedScreen: 'settings', trigger: 'hash' },
];

const RAPID_CHAINS: readonly (readonly string[])[] = [
  ['graph', 'lookup', 'chats'],
  ['overview/git', 'settings/environments', 'tracker'],
  ['tasks', 'memory', 'flows'],
  ['next', 'improve', 'graph'],
  ['chats', 'lookup', 'overview'],
];

const MIME_BY_EXT: Readonly<Record<string, string>> = {
  '.html': 'text/html; charset=utf-8',
  '.js': 'application/javascript; charset=utf-8',
  '.mjs': 'application/javascript; charset=utf-8',
  '.css': 'text/css; charset=utf-8',
  '.json': 'application/json; charset=utf-8',
  '.svg': 'image/svg+xml',
  '.png': 'image/png',
  '.woff2': 'font/woff2',
  '.wasm': 'application/wasm',
  '.ico': 'image/x-icon',
};

interface LongTaskEntry {
  readonly startTime: number;
  readonly duration: number;
}

interface TransitionSample {
  readonly commitMs: number;
  readonly paintMs: number;
  readonly longTaskCount: number;
  readonly maxLongTaskMs: number;
  readonly longTasks: readonly LongTaskEntry[];
  readonly finalScreen: string | null;
  readonly finalHash: string;
}

interface LatencyStats {
  readonly p50: number;
  readonly p95: number;
  readonly max: number;
  readonly samples: readonly number[];
}

interface RouteBenchResult {
  readonly id: string;
  readonly cold: TransitionSample;
  readonly warm: {
    readonly commitMs: LatencyStats;
    readonly paintMs: LatencyStats;
    readonly totalLongTasks: number;
    readonly maxLongTaskMs: number;
  };
  readonly inPoolWarm?: {
    readonly commitMs: LatencyStats;
    readonly paintMs: LatencyStats;
    readonly totalLongTasks: number;
    readonly maxLongTaskMs: number;
  };
}

interface RapidChainResult {
  readonly chain: readonly string[];
  readonly totalMs: number;
  readonly expectedFinalScreen: string;
  readonly actualFinalScreen: string | null;
  readonly actualFinalHash: string;
  readonly matched: boolean;
  readonly longTaskCount: number;
  readonly maxLongTaskMs: number;
}

interface NavBenchReport {
  readonly generatedAt: string;
  readonly browserBinary: string;
  readonly warmRuns: number;
  readonly routes: readonly RouteBenchResult[];
  readonly rapidChains: readonly RapidChainResult[];
  readonly memoryAfterSweeps: {
    readonly beforeNodes: number;
    readonly afterNodes: number;
    readonly beforeHeapMB: number;
    readonly afterHeapMB: number;
    readonly beforeListeners: number;
    readonly afterListeners: number;
  };
  readonly summary: {
    readonly coldMaxPaintMs: number;
    readonly coldMaxCommitMs: number;
    readonly warmP50MaxPaintMs: number;
    readonly warmP95MaxPaintMs: number;
    readonly warmMaxPaintMs: number;
    readonly warmMaxCommitMs: number;
    readonly inPoolWarmMaxCommitMs?: number;
    readonly inPoolWarmP50MaxPaintMs?: number;
    readonly inPoolWarmP95MaxPaintMs?: number;
    readonly totalLongTasks: number;
    readonly maxLongTaskMs: number;
    readonly allRapidMatched: boolean;
  };
}

function parseArgs(argv: readonly string[]) {
  let warmRuns = 7;
  let outPath: string | null = null;
  let comparePath: string | null = null;
  for (let i = 0; i < argv.length; i += 1) {
    const arg = argv[i];
    if (arg === '--warm-runs' && argv[i + 1]) {
      warmRuns = Math.max(3, Number(argv[i + 1]) || 7);
      i += 1;
    } else if (arg === '--out' && argv[i + 1]) {
      outPath = argv[i + 1] ?? null;
      i += 1;
    } else if (arg === '--compare' && argv[i + 1]) {
      comparePath = argv[i + 1] ?? null;
      i += 1;
    }
  }
  return { warmRuns, outPath, comparePath };
}

function findBrowserBinary(): string {
  const envBin = process.env.FABRIK_BROWSER_BIN ?? '';
  if (envBin && existsSync(envBin)) {
    return envBin;
  }
  const chromiumPathEnv = process.env.CHROMIUM_PATH ?? '';
  if (chromiumPathEnv && existsSync(chromiumPathEnv)) {
    return chromiumPathEnv;
  }

  const localAppData = process.env.LOCALAPPDATA ?? '';
  const playwrightRoots = [
    process.env.PLAYWRIGHT_BROWSERS_PATH ?? '',
    '/opt/fabrik/playwright',
    join(homedir(), '.cache', 'ms-playwright'),
    join(homedir(), 'Library', 'Caches', 'ms-playwright'),
    localAppData ? join(localAppData, 'ms-playwright') : '',
  ].filter((root) => root.length > 0);
  const chromiumRelPaths = [
    join('chrome-linux', 'chrome'),
    join('chrome-linux64', 'chrome'),
    join('chrome-mac', 'Chromium.app', 'Contents', 'MacOS', 'Chromium'),
    join('chrome-mac-arm64', 'Chromium.app', 'Contents', 'MacOS', 'Chromium'),
    join('chrome-win64', 'chrome.exe'),
    join('chrome-win', 'chrome.exe'),
  ];
  for (const root of playwrightRoots) {
    let entries: string[] = [];
    try {
      entries = readdirSync(root).filter((entry) => entry.startsWith('chromium-'));
    } catch {
      continue;
    }
    entries.sort().reverse();
    for (const entry of entries) {
      for (const rel of chromiumRelPaths) {
        const bin = join(root, entry, rel);
        if (existsSync(bin)) {
          return bin;
        }
      }
    }
  }

  const candidates = [
    join(localAppData, 'ms-playwright', 'chromium-1223', 'chrome-win64', 'chrome.exe'),
    join(localAppData, 'ms-playwright', 'chromium-1161', 'chrome-win', 'chrome.exe'),
    'C:\\Program Files\\Google\\Chrome\\Application\\chrome.exe',
    'C:\\Program Files (x86)\\Microsoft\\Edge\\Application\\msedge.exe',
    'C:\\Program Files\\Microsoft\\Edge\\Application\\msedge.exe',
    '/usr/bin/chromium',
    '/usr/bin/chromium-browser',
    '/usr/bin/google-chrome',
    '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome',
  ];
  for (const bin of candidates) {
    if (bin && existsSync(bin)) {
      return bin;
    }
  }
  for (const name of ['chromium', 'chromium-browser', 'google-chrome']) {
    const found = Bun.which(name);
    if (found) {
      return found;
    }
  }
  throw new Error('No Chromium/Chrome/Edge binary found for CDP benchmark');
}

function percentile(values: readonly number[], p: number): number {
  if (values.length === 0) return 0;
  const sorted = [...values].sort((a, b) => a - b);
  const idx = Math.min(sorted.length - 1, Math.max(0, Math.ceil((p / 100) * sorted.length) - 1));
  return Number((sorted[idx] ?? 0).toFixed(2));
}

function computeStats(values: readonly number[]): LatencyStats {
  return {
    p50: percentile(values, 50),
    p95: percentile(values, 95),
    max: Number(Math.max(0, ...values).toFixed(2)),
    samples: values.map((v) => Number(v.toFixed(2))),
  };
}

class CdpClient {
  private readonly ws: WebSocket;
  private nextId = 1;
  private readonly pending = new Map<
    number,
    { resolve: (val: unknown) => void; reject: (err: Error) => void }
  >();

  private constructor(ws: WebSocket) {
    this.ws = ws;
    ws.addEventListener('message', (event) => {
      const msg = JSON.parse(String(event.data)) as {
        id?: number;
        result?: unknown;
        error?: { message?: string };
      };
      if (msg.id !== undefined) {
        const slot = this.pending.get(msg.id);
        if (slot) {
          this.pending.delete(msg.id);
          if (msg.error) {
            slot.reject(new Error(msg.error.message ?? 'CDP error'));
          } else {
            slot.resolve(msg.result);
          }
        }
      }
    });
  }

  static async connect(wsUrl: string): Promise<CdpClient> {
    const ws = new WebSocket(wsUrl);
    await new Promise<void>((resolveReady, rejectReady) => {
      ws.addEventListener('open', () => resolveReady(), { once: true });
      ws.addEventListener('error', () => rejectReady(new Error(`Failed to connect CDP ${wsUrl}`)), {
        once: true,
      });
    });
    return new CdpClient(ws);
  }

  send<T = Record<string, unknown>>(
    method: string,
    params: Record<string, unknown> = {},
    sessionId?: string,
  ): Promise<T> {
    const id = this.nextId++;
    return new Promise<T>((resolveMsg, rejectMsg) => {
      this.pending.set(id, {
        resolve: (v) => resolveMsg(v as T),
        reject: rejectMsg,
      });
      this.ws.send(
        JSON.stringify({
          id,
          method,
          params,
          ...(sessionId ? { sessionId } : {}),
        }),
      );
    });
  }

  close(): void {
    this.ws.close();
  }
}

const INJECTED_BENCH_SCRIPT = `
(() => {
  const longTasks = [];
  const errors = [];
  window.addEventListener('error', (e) => errors.push('err:' + (e.error?.stack || e.message || e.error)));
  window.addEventListener('unhandledrejection', (e) => errors.push('rej:' + (e.reason?.stack || String(e.reason))));
  if (typeof PerformanceObserver !== 'undefined') {
    try {
      const po = new PerformanceObserver((list) => {
        for (const entry of list.getEntries()) {
          if (entry.duration > 50) {
            longTasks.push({ startTime: entry.startTime, duration: entry.duration });
          }
        }
      });
      po.observe({ type: 'longtask', buffered: true });
    } catch {}
  }

  const nextMacrotask = () => new Promise((r) => {
    const ch = new MessageChannel();
    ch.port1.onmessage = () => r();
    ch.port2.postMessage(null);
  });
  const nextRaf = () => new Promise((r) => requestAnimationFrame(() => r()));

  function activeScreenPane() {
    const panes = document.querySelectorAll('[data-screen-pane]');
    for (const el of panes) {
      if (!el.classList.contains('hidden')) {
        return el;
      }
    }
    return null;
  }

  function isPaneInteractive(el) {
    if (!el || el.classList.contains('hidden')) return false;
    const text = (el.textContent || '').trim();
    if (text === 'Loading view…' || text === '') return false;
    return el.children.length > 0;
  }

  async function waitUntilPaneReady(expectedScreen, timeoutMs = 6000) {
    const deadline = performance.now() + timeoutMs;
    while (performance.now() < deadline) {
      const pane = document.querySelector('[data-screen-pane="' + expectedScreen + '"]');
      if (isPaneInteractive(pane)) {
        // Force synchronous style+layout flush so commitMs reflects real layout cost.
        pane.getBoundingClientRect();
        return pane;
      }
      await new Promise((r) => setTimeout(r, 1));
    }
    return null;
  }

  function clickNavByLabel(label) {
    const buttons = document.querySelectorAll('header button');
    for (const btn of buttons) {
      const aria = btn.getAttribute('aria-label') || '';
      const text = (btn.textContent || '').trim();
      if (aria === label || aria.startsWith(label + ' ·') || text === label || text.startsWith(label)) {
        btn.click();
        return true;
      }
    }
    return false;
  }

  window.__benchNav = {
    async waitAppBoot(timeoutMs = 10000) {
      const deadline = performance.now() + timeoutMs;
      while (performance.now() < deadline) {
        const pane = activeScreenPane();
        if (pane && isPaneInteractive(pane)) {
          await nextRaf();
          await nextRaf();
          return pane.getAttribute('data-screen-pane');
        }
        await new Promise((r) => setTimeout(r, 10));
      }
      throw new Error(
        'Timed out waiting for app boot | href=' + window.location.href +
        ' | panes=' + document.querySelectorAll('[data-screen-pane]').length +
        ' | errors=' + JSON.stringify(errors) +
        ' | text=' + (document.querySelector('#root')?.textContent || '').slice(0, 600)
      );
    },
    async measureTransition(spec) {
      // Align start right after a frame boundary so paintMs measures real commit+paint work.
      await nextRaf();
      await nextMacrotask();
      const startIndex = longTasks.length;
      const t0 = performance.now();

      if (spec.trigger === 'nav-click' && spec.navLabel) {
        const clicked = clickNavByLabel(spec.navLabel);
        if (!clicked) {
          window.location.hash = spec.hash;
        }
      } else {
        window.location.hash = spec.hash;
      }

      const pane = await waitUntilPaneReady(spec.expectedScreen);
      const commitMs = performance.now() - t0;
      await nextRaf();
      await nextMacrotask();
      const paintMs = performance.now() - t0;

      // Observe 250ms post-paint window to catch any deferred next-tick Long Task freeze!
      await new Promise((r) => setTimeout(r, 250));
      const recorded = longTasks
        .slice(startIndex)
        .filter((lt) => lt.startTime + lt.duration >= t0);
      const maxLongTaskMs = recorded.reduce((m, lt) => Math.max(m, lt.duration), 0);
      const active = activeScreenPane();

      return {
        commitMs: Number(commitMs.toFixed(2)),
        paintMs: Number(paintMs.toFixed(2)),
        longTaskCount: recorded.length,
        maxLongTaskMs: Number(maxLongTaskMs.toFixed(2)),
        longTasks: recorded.map((lt) => ({
          startTime: Number((lt.startTime - t0).toFixed(2)),
          duration: Number(lt.duration.toFixed(2)),
        })),
        finalScreen: active ? active.getAttribute('data-screen-pane') : null,
        finalHash: window.location.hash,
      };
    },
    async measureRapidChain(specs) {
      await nextRaf();
      await nextMacrotask();
      const startIndex = longTasks.length;
      const t0 = performance.now();

      for (let i = 0; i < specs.length; i += 1) {
        const spec = specs[i];
        if (spec.trigger === 'nav-click' && spec.navLabel) {
          if (!clickNavByLabel(spec.navLabel)) {
            window.location.hash = spec.hash;
          }
        } else {
          window.location.hash = spec.hash;
        }
        if (i < specs.length - 1) {
          await new Promise((r) => setTimeout(r, 10));
        }
      }

      const last = specs[specs.length - 1];
      await waitUntilPaneReady(last.expectedScreen);
      await nextRaf();
      await nextMacrotask();
      const totalMs = performance.now() - t0;

      await new Promise((r) => setTimeout(r, 300));
      const recorded = longTasks
        .slice(startIndex)
        .filter((lt) => lt.startTime + lt.duration >= t0);
      const maxLongTaskMs = recorded.reduce((m, lt) => Math.max(m, lt.duration), 0);
      const active = activeScreenPane();

      return {
        totalMs: Number(totalMs.toFixed(2)),
        actualFinalScreen: active ? active.getAttribute('data-screen-pane') : null,
        actualFinalHash: window.location.hash,
        longTaskCount: recorded.length,
        maxLongTaskMs: Number(maxLongTaskMs.toFixed(2)),
      };
    },
  };
})();
`;

async function evalJson<T>(cdp: CdpClient, sessionId: string, expression: string): Promise<T> {
  const res = await cdp.send<{
    result?: { value?: T };
    exceptionDetails?: { text?: string; exception?: { description?: string } };
  }>(
    'Runtime.evaluate',
    {
      expression,
      awaitPromise: true,
      returnByValue: true,
    },
    sessionId,
  );
  if (res.exceptionDetails) {
    throw new Error(
      res.exceptionDetails.exception?.description ??
        res.exceptionDetails.text ??
        'Runtime eval error',
    );
  }
  return res.result?.value as T;
}

async function openFreshPage(
  cdp: CdpClient,
  baseUrl: string,
  initialHash: string,
): Promise<{ browserContextId: string; targetId: string; sessionId: string }> {
  const { browserContextId } = await cdp.send<{ browserContextId: string }>(
    'Target.createBrowserContext',
    {},
  );
  const { targetId } = await cdp.send<{ targetId: string }>('Target.createTarget', {
    url: 'about:blank',
    browserContextId,
  });
  const { sessionId } = await cdp.send<{ sessionId: string }>('Target.attachToTarget', {
    targetId,
    flatten: true,
  });
  await cdp.send('Page.enable', {}, sessionId);
  await cdp.send('Runtime.enable', {}, sessionId);
  await cdp.send('Performance.enable', {}, sessionId);
  await cdp.send(
    'Emulation.setDeviceMetricsOverride',
    { width: 1440, height: 900, deviceScaleFactor: 1, mobile: false },
    sessionId,
  );
  await cdp.send(
    'Page.addScriptToEvaluateOnNewDocument',
    { source: INJECTED_BENCH_SCRIPT },
    sessionId,
  );
  await cdp.send('Page.navigate', { url: `${baseUrl}/${initialHash}` }, sessionId);
  await evalJson<string>(cdp, sessionId, 'window.__benchNav.waitAppBoot()');
  // Let initial boot settle briefly before triggering cold navigation test.
  await new Promise((r) => setTimeout(r, 250));
  return { browserContextId, targetId, sessionId };
}

async function closePage(cdp: CdpClient, browserContextId: string): Promise<void> {
  await cdp.send('Target.disposeBrowserContext', { browserContextId }).catch(() => undefined);
}

async function getPerfMetrics(
  cdp: CdpClient,
  sessionId: string,
): Promise<{ nodes: number; heapMB: number; listeners: number }> {
  const { metrics } = await cdp.send<{
    metrics: readonly { name: string; value: number }[];
  }>('Performance.getMetrics', {}, sessionId);
  const byName = new Map(metrics.map((m) => [m.name, m.value]));
  return {
    nodes: Math.round(byName.get('Nodes') ?? 0),
    heapMB: Number(((byName.get('JSHeapUsedSize') ?? 0) / (1024 * 1024)).toFixed(2)),
    listeners: Math.round(byName.get('JSEventListeners') ?? 0),
  };
}

function startStaticServer() {
  return Bun.serve({
    hostname: '127.0.0.1',
    port: 0,
    fetch(req) {
      const url = new URL(req.url);
      if (req.method !== 'GET' || url.pathname.startsWith('/wails/')) {
        return new Response('Not Found', { status: 404 });
      }
      const rel = url.pathname === '/' ? '/index.html' : url.pathname;
      const filePath = join(DIST_DIR, rel.replace(/^\/+/u, ''));
      if (!existsSync(filePath)) {
        return new Response('Not Found', { status: 404 });
      }
      const ext = extname(filePath);
      return new Response(readFileSync(filePath), {
        headers: {
          'content-type': MIME_BY_EXT[ext] ?? 'application/octet-stream',
          'cache-control': 'no-store',
        },
      });
    },
  });
}

async function launchChromium(binary: string): Promise<{
  proc: ReturnType<typeof Bun.spawn>;
  wsUrl: string;
}> {
  const headed = process.env.FABRIK_BROWSER_HEADED === '1';
  const proc = Bun.spawn({
    cmd: [
      binary,
      ...(headed ? [] : ['--headless=new']),
      '--disable-gpu',
      '--no-sandbox',
      ...(process.platform === 'linux' ? ['--disable-dev-shm-usage'] : []),
      '--disable-extensions',
      '--disable-background-networking',
      '--remote-debugging-port=0',
      'about:blank',
    ],
    stdout: 'ignore',
    stderr: 'pipe',
  });

  const reader = proc.stderr.getReader();
  const decoder = new TextDecoder();
  let buffer = '';
  const deadline = Date.now() + 10_000;
  while (Date.now() < deadline) {
    const chunk = await reader.read();
    if (chunk.done) break;
    buffer += decoder.decode(chunk.value, { stream: true });
    const match = buffer.match(/DevTools listening on (ws:\/\/[^\s]+)/u);
    if (match?.[1]) {
      return { proc, wsUrl: match[1] };
    }
  }
  proc.kill();
  throw new Error(`Chromium did not emit DevTools ws URL. stderr:\n${buffer}`);
}

function printSummary(report: NavBenchReport, before?: NavBenchReport): void {
  console.log('\n=== Headless Chromium Navigation Benchmark ===');
  console.log(`Browser: ${report.browserBinary} | Warm runs/route: ${report.warmRuns}`);
  console.log('');
  console.log(
    '| Route | Cold Commit | Cold Paint | Cold LT (>50ms) | Warm Commit p50/p95/max | Warm Paint p50/p95/max | Warm LT |',
  );
  console.log('|---|---:|---:|---:|---:|---:|---:|');
  for (const r of report.routes) {
    const prev = before?.routes.find((p) => p.id === r.id);
    const coldDelta = prev ? ` (was ${prev.cold.paintMs}ms)` : '';
    const warmDelta = prev ? ` (was ${prev.warm.paintMs.p95}ms)` : '';
    console.log(
      `| ${r.id} | ${r.cold.commitMs}ms | ${r.cold.paintMs}ms${coldDelta} | ${r.cold.longTaskCount} (max ${r.cold.maxLongTaskMs}ms) | ${r.warm.commitMs.p50}/${r.warm.commitMs.p95}/${r.warm.commitMs.max}ms | ${r.warm.paintMs.p50}/${r.warm.paintMs.p95}/${r.warm.paintMs.max}ms${warmDelta} | ${r.warm.totalLongTasks} (max ${r.warm.maxLongTaskMs}ms) |`,
    );
  }

  console.log('\nIn-Pool Warm Revisit (within MAX_WARM_HIDDEN_SCREENS=6 keep-alive pool):');
  console.log('| Route | In-Pool Commit p50/p95/max | In-Pool Paint p50/p95/max | LT (>50ms) |');
  console.log('|---|---:|---:|---:|');
  for (const r of report.routes) {
    const ip = r.inPoolWarm;
    if (!ip) continue;
    console.log(
      `| ${r.id} | ${ip.commitMs.p50}/${ip.commitMs.p95}/${ip.commitMs.max}ms | ${ip.paintMs.p50}/${ip.paintMs.p95}/${ip.paintMs.max}ms | ${ip.totalLongTasks} (max ${ip.maxLongTaskMs}ms) |`,
    );
  }

  console.log('\nRapid A -> B -> C Chains:');
  for (const c of report.rapidChains) {
    console.log(
      `  - ${c.chain.join(' -> ')}: ${c.totalMs}ms | matched=${c.matched} (got ${c.actualFinalScreen} / ${c.actualFinalHash}) | LT=${c.longTaskCount} (max ${c.maxLongTaskMs}ms)`,
    );
  }

  console.log('\nMemory / DOM Bounds (before vs after 3 full sweeps):');
  const m = report.memoryAfterSweeps;
  console.log(
    `  - DOM Nodes: ${m.beforeNodes} -> ${m.afterNodes} | JS Heap: ${m.beforeHeapMB} MB -> ${m.afterHeapMB} MB | Listeners: ${m.beforeListeners} -> ${m.afterListeners}`,
  );

  console.log('\nOverall Summary:');
  console.log(JSON.stringify(report.summary, null, 2));
}

async function main(): Promise<void> {
  const args = parseArgs(process.argv.slice(2));
  if (!existsSync(join(DIST_DIR, 'index.html'))) {
    throw new Error('dist/index.html missing — run `bun run build` first');
  }

  const browserBinary = findBrowserBinary();
  const server = startStaticServer();
  const baseUrl = `http://127.0.0.1:${server.port}`;
  const { proc, wsUrl } = await launchChromium(browserBinary);
  const cdp = await CdpClient.connect(wsUrl);

  try {
    const routeById = new Map(ALL_ROUTES.map((r) => [r.id, r]));

    // 1. Cold pass: fresh browser context per route (starting from a different screen).
    const coldResults = new Map<string, TransitionSample>();
    for (const route of ALL_ROUTES) {
      const startHash = route.expectedScreen === 'improve' ? '#/next' : '#/improve';
      const page = await openFreshPage(cdp, baseUrl, startHash);
      try {
        const sample = await evalJson<TransitionSample>(
          cdp,
          page.sessionId,
          `window.__benchNav.measureTransition(${JSON.stringify(route)})`,
        );
        coldResults.set(route.id, sample);
      } finally {
        await closePage(cdp, page.browserContextId);
      }
    }

    // 2. Warm pass + rapid chains + memory bounds on a single warm browser context.
    const warmPage = await openFreshPage(cdp, baseUrl, '#/overview');
    const warmCommits = new Map<string, number[]>();
    const warmPaints = new Map<string, number[]>();
    const warmLongTasks = new Map<string, { count: number; maxMs: number }>();
    for (const r of ALL_ROUTES) {
      warmCommits.set(r.id, []);
      warmPaints.set(r.id, []);
      warmLongTasks.set(r.id, { count: 0, maxMs: 0 });
    }

    try {
      // Prime every route once so module/query/warm state is hot.
      for (const route of ALL_ROUTES) {
        await evalJson<TransitionSample>(
          cdp,
          warmPage.sessionId,
          `window.__benchNav.measureTransition(${JSON.stringify(route)})`,
        );
      }

      const memBefore = await getPerfMetrics(cdp, warmPage.sessionId);

      // Measured warm iterations (always transition from a different route).
      for (let run = 0; run < args.warmRuns; run += 1) {
        for (const route of ALL_ROUTES) {
          const sample = await evalJson<TransitionSample>(
            cdp,
            warmPage.sessionId,
            `window.__benchNav.measureTransition(${JSON.stringify(route)})`,
          );
          warmCommits.get(route.id)?.push(sample.commitMs);
          warmPaints.get(route.id)?.push(sample.paintMs);
          const lt = warmLongTasks.get(route.id);
          if (lt) {
            lt.count += sample.longTaskCount;
            lt.maxMs = Math.max(lt.maxMs, sample.maxLongTaskMs);
          }
        }
      }

      const memAfter = await getPerfMetrics(cdp, warmPage.sessionId);

      // Rapid A -> B -> C chains
      const rapidChains: RapidChainResult[] = [];
      for (const chain of RAPID_CHAINS) {
        const specs = chain
          .map((id) => routeById.get(id))
          .filter((r): r is RouteSpec => r !== undefined);
        const last = specs[specs.length - 1];
        if (!last) continue;
        const res = await evalJson<{
          totalMs: number;
          actualFinalScreen: string | null;
          actualFinalHash: string;
          longTaskCount: number;
          maxLongTaskMs: number;
        }>(
          cdp,
          warmPage.sessionId,
          `window.__benchNav.measureRapidChain(${JSON.stringify(specs)})`,
        );
        rapidChains.push({
          chain,
          totalMs: res.totalMs,
          expectedFinalScreen: last.expectedScreen,
          actualFinalScreen: res.actualFinalScreen,
          actualFinalHash: res.actualFinalHash,
          matched: res.actualFinalScreen === last.expectedScreen,
          longTaskCount: res.longTaskCount,
          maxLongTaskMs: res.maxLongTaskMs,
        });
      }

      // 3. In-pool warm revisit pass: toggle anchor <-> target so both stay inside the
      //    MAX_WARM_HIDDEN_SCREENS=6 keep-alive pool (lookup intentionally unmounts on hide).
      const inPoolCommits = new Map<string, number[]>();
      const inPoolPaints = new Map<string, number[]>();
      const inPoolLongTasks = new Map<string, { count: number; maxMs: number }>();
      const anchorPrimary = routeById.get('improve')!;
      const anchorFallback = routeById.get('next')!;
      for (const route of ALL_ROUTES) {
        const anchor =
          route.expectedScreen === anchorPrimary.expectedScreen ? anchorFallback : anchorPrimary;
        const commits: number[] = [];
        const paints: number[] = [];
        let ltCount = 0;
        let ltMax = 0;
        // Prime route and anchor into the warm pool.
        await evalJson<TransitionSample>(
          cdp,
          warmPage.sessionId,
          `window.__benchNav.measureTransition(${JSON.stringify(route)})`,
        );
        for (let run = 0; run < args.warmRuns; run += 1) {
          await evalJson<TransitionSample>(
            cdp,
            warmPage.sessionId,
            `window.__benchNav.measureTransition(${JSON.stringify(anchor)})`,
          );
          const sample = await evalJson<TransitionSample>(
            cdp,
            warmPage.sessionId,
            `window.__benchNav.measureTransition(${JSON.stringify(route)})`,
          );
          commits.push(sample.commitMs);
          paints.push(sample.paintMs);
          ltCount += sample.longTaskCount;
          ltMax = Math.max(ltMax, sample.maxLongTaskMs);
        }
        inPoolCommits.set(route.id, commits);
        inPoolPaints.set(route.id, paints);
        inPoolLongTasks.set(route.id, { count: ltCount, maxMs: ltMax });
      }

      const routes: RouteBenchResult[] = ALL_ROUTES.map((r) => {
        const cold = coldResults.get(r.id)!;
        const lt = warmLongTasks.get(r.id) ?? { count: 0, maxMs: 0 };
        const ipLt = inPoolLongTasks.get(r.id) ?? { count: 0, maxMs: 0 };
        return {
          id: r.id,
          cold,
          warm: {
            commitMs: computeStats(warmCommits.get(r.id) ?? []),
            paintMs: computeStats(warmPaints.get(r.id) ?? []),
            totalLongTasks: lt.count,
            maxLongTaskMs: Number(lt.maxMs.toFixed(2)),
          },
          inPoolWarm: {
            commitMs: computeStats(inPoolCommits.get(r.id) ?? []),
            paintMs: computeStats(inPoolPaints.get(r.id) ?? []),
            totalLongTasks: ipLt.count,
            maxLongTaskMs: Number(ipLt.maxMs.toFixed(2)),
          },
        };
      });

      const totalLongTasks =
        routes.reduce(
          (sum, r) =>
            sum +
            r.cold.longTaskCount +
            r.warm.totalLongTasks +
            (r.inPoolWarm?.totalLongTasks ?? 0),
          0,
        ) + rapidChains.reduce((sum, c) => sum + c.longTaskCount, 0);
      const maxLongTaskMs = Math.max(
        0,
        ...routes.map((r) =>
          Math.max(r.cold.maxLongTaskMs, r.warm.maxLongTaskMs, r.inPoolWarm?.maxLongTaskMs ?? 0),
        ),
        ...rapidChains.map((c) => c.maxLongTaskMs),
      );

      const report: NavBenchReport = {
        generatedAt: new Date().toISOString(),
        browserBinary,
        warmRuns: args.warmRuns,
        routes,
        rapidChains,
        memoryAfterSweeps: {
          beforeNodes: memBefore.nodes,
          afterNodes: memAfter.nodes,
          beforeHeapMB: memBefore.heapMB,
          afterHeapMB: memAfter.heapMB,
          beforeListeners: memBefore.listeners,
          afterListeners: memAfter.listeners,
        },
        summary: {
          coldMaxPaintMs: Math.max(...routes.map((r) => r.cold.paintMs)),
          coldMaxCommitMs: Math.max(...routes.map((r) => r.cold.commitMs)),
          warmP50MaxPaintMs: Math.max(...routes.map((r) => r.warm.paintMs.p50)),
          warmP95MaxPaintMs: Math.max(...routes.map((r) => r.warm.paintMs.p95)),
          warmMaxPaintMs: Math.max(...routes.map((r) => r.warm.paintMs.max)),
          warmMaxCommitMs: Math.max(...routes.map((r) => r.warm.commitMs.max)),
          inPoolWarmMaxCommitMs: Math.max(...routes.map((r) => r.inPoolWarm?.commitMs.max ?? 0)),
          inPoolWarmP50MaxPaintMs: Math.max(...routes.map((r) => r.inPoolWarm?.paintMs.p50 ?? 0)),
          inPoolWarmP95MaxPaintMs: Math.max(...routes.map((r) => r.inPoolWarm?.paintMs.p95 ?? 0)),
          totalLongTasks,
          maxLongTaskMs: Number(maxLongTaskMs.toFixed(2)),
          allRapidMatched: rapidChains.every((c) => c.matched),
        },
      };

      const before = args.comparePath
        ? (JSON.parse(readFileSync(args.comparePath, 'utf8')) as NavBenchReport)
        : undefined;
      printSummary(report, before);

      if (args.outPath) {
        mkdirSync(dirname(resolve(args.outPath)), { recursive: true });
        writeFileSync(args.outPath, `${JSON.stringify(report, null, 2)}\n`, 'utf8');
        console.log(`\n[bench-navigation] Saved report to ${args.outPath}`);
      }
    } finally {
      await closePage(cdp, warmPage.browserContextId);
    }
  } finally {
    cdp.close();
    proc.kill();
    server.stop(true);
  }
}

await main();
