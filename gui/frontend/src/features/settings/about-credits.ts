import type { CLIStatus } from '../../types/workspace';
import type { SettingsSearchEntry } from './settings-search-catalog';

export const FABRIK_APP_META = {
  name: 'Fabrik',
  tagline: 'Agent workbench, issue tracker, thinking canvas, and scoped CLI/MCP orchestrator',
  license: 'MIT',
  repoLabel: 'github.com/ur-wesley/fabrik',
  repoUrl: 'https://github.com/ur-wesley/fabrik',
} as const;

export interface AboutUsageEntry {
  readonly id: string;
  readonly name: string;
  readonly authorOrOrg: string;
  readonly role: string;
  readonly usageDetail: string;
  readonly license: string;
  readonly url: string;
  readonly keywords?: readonly string[];
}

export interface AboutUsageGroup {
  readonly id: string;
  readonly title: string;
  readonly entries: readonly AboutUsageEntry[];
}

export const ABOUT_USAGE_GROUPS: readonly AboutUsageGroup[] = [
  {
    id: 'compression-ai',
    title: 'Compression & AI Tooling',
    entries: [
      {
        id: 'caveman-trim2',
        name: 'Caveman (trim2)',
        authorOrOrg: 'JuliusBrussee/caveman',
        role: 'Context compression engine & concise output mode',
        usageDetail:
          'Pure-Go trim2 line-scoring compression (2-stage GBDT ensemble + Viterbi token-knapsack DP) and Caveman concise-reply prompt directives',
        license: 'Apache-2.0 / BSD-3-Clause',
        url: 'https://github.com/JuliusBrussee/caveman',
        keywords: ['caveman', 'trim2', 'compression', 'viterbi', 'gbdt', 'model.bin', 'tokens'],
      },
      {
        id: 'rtk',
        name: 'RTK (Rust Token Killer)',
        authorOrOrg: 'rtk-ai/rtk',
        role: 'CLI proxy & command-output compression',
        usageDetail:
          'Bundled sidecar and managed ~/.fabrik/bin binary compressing noisy shell/test/git outputs for ACP agents and workflows',
        license: 'MIT',
        url: 'https://github.com/rtk-ai/rtk',
        keywords: ['rtk', 'rust token killer', 'rewrite', 'gain', 'tokens', 'cli'],
      },
      {
        id: 'mcp-go-sdk',
        name: 'Model Context Protocol Go SDK',
        authorOrOrg: 'modelcontextprotocol/go-sdk',
        role: 'Stdio MCP server runtime',
        usageDetail: 'Powers fabrik mcp tool exposure for issues, memory, code graph, and canvas',
        license: 'MIT',
        url: 'https://github.com/modelcontextprotocol/go-sdk',
        keywords: ['mcp', 'stdio', 'protocol', 'tools'],
      },
    ],
  },
  {
    id: 'runtime-desktop',
    title: 'Runtime, Storage & Desktop Shell',
    entries: [
      {
        id: 'wails-v3',
        name: 'Wails v3',
        authorOrOrg: 'wailsapp/wails',
        role: 'Desktop host & RPC bridge',
        usageDetail: 'Native window chrome, WebView2/WKWebView/WebKit host, and Go-to-TS bindings',
        license: 'MIT',
        url: 'https://github.com/wailsapp/wails',
        keywords: ['wails', 'desktop', 'webview', 'rpc', 'bindings'],
      },
      {
        id: 'modernc-sqlite',
        name: 'modernc.org/sqlite',
        authorOrOrg: 'modernc.org',
        role: 'Pure-Go SQLite storage',
        usageDetail:
          'CGO-free embedded SQLite backing issues.db, graph.db, memory.db, and canvas.db',
        license: 'BSD-3-Clause',
        url: 'https://gitlab.com/cznic/sqlite',
        keywords: ['sqlite', 'database', 'storage', 'pure-go', 'fts5'],
      },
      {
        id: 'gotreesitter',
        name: 'gotreesitter',
        authorOrOrg: 'odvcencio/gotreesitter',
        role: 'Pure-Go Tree-sitter parser',
        usageDetail: 'Multi-language AST symbol and reference extraction for fabrik graph',
        license: 'MIT',
        url: 'https://github.com/odvcencio/gotreesitter',
        keywords: ['tree-sitter', 'ast', 'parser', 'code graph'],
      },
      {
        id: 'goja',
        name: 'goja',
        authorOrOrg: 'dop251/goja',
        role: 'Embedded ECMAScript runtime',
        usageDetail: 'Pure-Go JavaScript execution engine for workflow script evaluation',
        license: 'MIT',
        url: 'https://github.com/dop251/goja',
        keywords: ['javascript', 'ecmascript', 'workflow', 'runtime'],
      },
      {
        id: 'charmbracelet',
        name: 'Charmbracelet (Bubble Tea, Huh, Lip Gloss)',
        authorOrOrg: 'charmbracelet',
        role: 'Interactive CLI & TUI',
        usageDetail: 'Terminal prompts, forms, and styled output for CLI setup and workflows',
        license: 'MIT',
        url: 'https://github.com/charmbracelet/bubbletea',
        keywords: ['tui', 'cli', 'bubbletea', 'huh', 'lipgloss'],
      },
      {
        id: 'cobra',
        name: 'Cobra',
        authorOrOrg: 'spf13/cobra',
        role: 'CLI command framework',
        usageDetail: 'Command tree, flags, and subcommands for the fabrik binary',
        license: 'Apache-2.0',
        url: 'https://github.com/spf13/cobra',
        keywords: ['cli', 'commands', 'flags'],
      },
    ],
  },
  {
    id: 'ui-typography',
    title: 'Frontend UI & Typography',
    entries: [
      {
        id: 'solidjs',
        name: 'SolidJS & TanStack Solid',
        authorOrOrg: 'solidjs / TanStack',
        role: 'Reactive UI, routing, queries & forms',
        usageDetail:
          'Fine-grained reactivity with @tanstack/solid-router, solid-query, solid-form, and solid-table',
        license: 'MIT',
        url: 'https://www.solidjs.com',
        keywords: ['solid', 'tanstack', 'router', 'query', 'table', 'form'],
      },
      {
        id: 'tailwind-kobalte',
        name: 'Tailwind CSS v4, Kobalte, cmdk-solid & solid-sonner',
        authorOrOrg: 'Tailwind Labs / Kobalte / community',
        role: 'Styling & accessible UI primitives',
        usageDetail:
          'Design tokens, accessible dialogs/menus/selects, command palette, and toast notifications',
        license: 'MIT',
        url: 'https://kobalte.dev',
        keywords: ['tailwind', 'kobalte', 'cmdk', 'sonner', 'dnd-kit', 'primitives'],
      },
      {
        id: 'ibm-plex',
        name: 'IBM Plex Sans, Condensed & Serif',
        authorOrOrg: 'IBM / @fontsource',
        role: 'Primary UI, dense table & wordmark typography',
        usageDetail: 'Self-hosted variable/static typefaces across all workbench panes',
        license: 'OFL-1.1',
        url: 'https://github.com/IBM/plex',
        keywords: ['font', 'typography', 'plex', 'fontsource'],
      },
      {
        id: 'ligaturizer-firacode',
        name: 'Fira Code & Ligaturizer',
        authorOrOrg: 'tonsky / ToxicFrog',
        role: 'Programming ligatures overlay',
        usageDetail:
          'Punctuation ligatures (->, =>, !=, <=) from Fira Code patched over IBM Plex via Ligaturizer',
        license: 'OFL-1.1 / MIT',
        url: 'https://github.com/ToxicFrog/Ligaturizer',
        keywords: ['ligatures', 'fira code', 'ligaturizer', 'fonts', 'ofl'],
      },
      {
        id: 'jetbrains-mono',
        name: 'JetBrains Mono',
        authorOrOrg: 'JetBrains / @fontsource-variable',
        role: 'Code & identifier monospace font',
        usageDetail: 'Self-hosted monospace typeface for paths, IDs, code blocks, and shortcuts',
        license: 'OFL-1.1',
        url: 'https://github.com/JetBrains/JetBrainsMono',
        keywords: ['font', 'monospace', 'jetbrains', 'code'],
      },
      {
        id: 'iconify',
        name: 'Iconify (MDI, Catppuccin & Simple Icons)',
        authorOrOrg: 'Iconify / Pictogrammers / Catppuccin',
        role: 'UI, file-type & brand iconography',
        usageDetail: 'CSS mask icons rendered via @iconify/tailwind4 with zero runtime SVG bloat',
        license: 'Apache-2.0 / MIT / CC0-1.0',
        url: 'https://iconify.design',
        keywords: ['icons', 'mdi', 'catppuccin', 'simple-icons', 'iconify'],
      },
    ],
  },
  {
    id: 'graph-viz-sandbox',
    title: 'Graph, Diffs, Markdown & Sandboxing',
    entries: [
      {
        id: 'sigma-graphology',
        name: 'Sigma.js & Graphology',
        authorOrOrg: 'jacomyal / graphology',
        role: 'Interactive WebGL graph & ForceAtlas2 layout',
        usageDetail: 'Powers Lookup code-graph exploration and Canvas node/edge visualization',
        license: 'MIT',
        url: 'https://www.sigmajs.org',
        keywords: ['sigma', 'graphology', 'forceatlas2', 'webgl', 'graph', 'canvas'],
      },
      {
        id: 'elkjs',
        name: 'ELKjs',
        authorOrOrg: 'kieler / Eclipse Layout Kernel',
        role: 'Hierarchical graph & flow layout',
        usageDetail: 'Automatic layered node routing for Flows blueprints and graphs',
        license: 'EPL-2.0',
        url: 'https://github.com/kieler/elkjs',
        keywords: ['elk', 'layout', 'flows', 'diagram'],
      },
      {
        id: 'pele-mermaid',
        name: 'Pele',
        authorOrOrg: 'pele',
        role: 'Mermaid diagram renderer',
        usageDetail: 'Renders themed Mermaid flowcharts, sequence, and state diagrams in Markdown',
        license: 'MIT',
        url: 'https://www.npmjs.com/package/pele',
        keywords: ['pele', 'mermaid', 'diagrams', 'markdown'],
      },
      {
        id: 'pierre-diffs',
        name: 'Pierre Diffs (@pierre/diffs)',
        authorOrOrg: 'pierre',
        role: 'Structured git & patch diff viewer',
        usageDetail: 'Side-by-side and unified diff rendering in Workbench and Git review views',
        license: 'MIT',
        url: 'https://www.npmjs.com/package/@pierre/diffs',
        keywords: ['pierre', 'diff', 'git', 'review', 'patch'],
      },
      {
        id: 'markdown-shiki-katex',
        name: 'Shiki, Unified (Remark/Rehype) & KaTeX',
        authorOrOrg: 'shikijs / unifiedjs / KaTeX',
        role: 'Rich Markdown, syntax highlighting & math',
        usageDetail:
          'GFM alerts, code highlighting, sanitization, and math rendering across chats/wiki',
        license: 'MIT',
        url: 'https://shiki.style',
        keywords: ['shiki', 'markdown', 'remark', 'rehype', 'katex', 'remend'],
      },
      {
        id: 'ghostty-web',
        name: 'ghostty-web',
        authorOrOrg: 'coder/ghostty-web',
        role: 'Embedded terminal emulator',
        usageDetail: 'WASM VT emulator powering the integrated multi-tab and split Terminal dock',
        license: 'MIT',
        url: 'https://github.com/coder/ghostty-web',
        keywords: ['ghostty', 'terminal', 'pty', 'vt', 'wasm'],
      },
      {
        id: 'unpdf-unkernel',
        name: 'unpdf & Unkernel',
        authorOrOrg: 'unjs / unkernel',
        role: 'PDF inspection & WASM Linux sandbox',
        usageDetail:
          'Document reading via unpdf and optional WebView2 JSPI Linux sandbox (sandbox.unkernel)',
        license: 'MIT / GPL-2.0 (on-demand cache)',
        url: 'https://www.npmjs.com/package/unkernel',
        keywords: ['unpdf', 'unkernel', 'sandbox', 'wasm', 'jspi', 'pdf'],
      },
    ],
  },
];

export function buildAboutSearchEntries(cliStatus: CLIStatus | null): SettingsSearchEntry[] {
  const appRows: SettingsSearchEntry[] = [
    {
      section: 'about',
      id: 'about:gui-version',
      group: 'Application',
      label: 'GUI version',
      hint: 'Desktop application build version',
      keywords: ['about', 'version', cliStatus?.gui_version ?? ''],
    },
    {
      section: 'about',
      id: 'about:cli-version',
      group: 'Application',
      label: 'CLI version',
      hint: 'Resolved fabrik binary version',
      keywords: ['about', 'version', cliStatus?.cli_version ?? ''],
    },
    {
      section: 'about',
      id: 'about:repository',
      group: 'Application',
      label: 'Source repository',
      hint: FABRIK_APP_META.repoUrl,
      keywords: [
        'about',
        'github',
        'source',
        'open source',
        'mit',
        'license',
        FABRIK_APP_META.repoLabel,
      ],
    },
  ];

  const usageRows: SettingsSearchEntry[] = ABOUT_USAGE_GROUPS.flatMap((group) =>
    group.entries.map((entry) => ({
      section: 'about' as const,
      id: `about:usage:${entry.id}`,
      group: group.title,
      label: entry.name,
      hint: `${entry.role} — ${entry.usageDetail}`,
      keywords: [entry.authorOrOrg, entry.license, ...(entry.keywords ?? [])],
    })),
  );

  return [...appRows, ...usageRows];
}
