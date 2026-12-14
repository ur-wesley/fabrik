/* oxlint-disable eslint/max-lines -- Workspace mocks cover desktop, files, git, and overview fixtures in one cohesive module. */
import type {
  EditorInfo,
  GitDiffSnapshot,
  GitFilePair,
} from '../../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import type { FileStat as GitDiffFileStat } from '../../../../bindings/github.com/ur-wesley/fabrik/gui/internal/gitdiff/models';
import type { Issue, IssueDetail } from '../../../types/issue';
import type { DirectoryEntry, OpenCodeProject, QuickPlace } from '../../../types/workspace';
import {
  appendPathSeparator,
  normalizeRepoPath as normalizeRepoPathLocal,
  parentOf,
  repoPathKey,
} from '../../repo';
import { numArg, rawStrArg, strArg } from './helpers';
import {
  buildMockFilePreview,
  buildMockRepoBinaryContent,
  buildMockRepoFileContent,
} from './mock-workspace-files';
import { buildMockMCPHostStatus, buildMockRegisterFabrikMCP } from './mock-workspace-mcp';
import {
  buildMockAppUpdateStatus,
  buildMockProjectOverview,
  buildMockRepoDirListing,
  buildMockRepoTaskDiscovery,
} from './mock-workspace-overview';

const RECENT_REPOS = [
  { path: 'C:\\Arbeit\\fabrik', name: 'fabrik', parent: 'C:\\Arbeit' },
  { path: 'C:\\Arbeit\\bd-neon', name: 'bd-neon', parent: 'C:\\Arbeit' },
  { path: 'C:\\Arbeit\\calplan', name: 'calplan', parent: 'C:\\Arbeit' },
] as const;

const MOCK_DIRS: readonly DirectoryEntry[] = [
  { path: 'C:\\Arbeit', name: 'Arbeit', parent: 'C:\\', is_fabrik: false, is_git: false },
  {
    path: 'C:\\Arbeit\\fabrik',
    name: 'fabrik',
    parent: 'C:\\Arbeit',
    is_fabrik: true,
    is_git: true,
  },
  {
    path: 'C:\\Arbeit\\bd-neon',
    name: 'bd-neon',
    parent: 'C:\\Arbeit',
    is_fabrik: true,
    is_git: true,
  },
  {
    path: 'C:\\Arbeit\\calplan',
    name: 'calplan',
    parent: 'C:\\Arbeit',
    is_fabrik: true,
    is_git: true,
  },
  {
    path: 'C:\\Arbeit\\.cache',
    name: '.cache',
    parent: 'C:\\Arbeit',
    is_fabrik: false,
    is_git: false,
  },
];

const MOCK_QUICK_PLACES: readonly QuickPlace[] = [
  { id: 'home', label: 'Home', path: 'C:\\Users\\parac', icon: 'home' },
  { id: 'place-recent-0', label: 'Arbeit', path: 'C:\\Arbeit', icon: 'folder' },
];

const MOCK_OPENCODE_PROJECTS: readonly OpenCodeProject[] = [
  {
    path: 'C:\\Arbeit\\calplan',
    name: 'calplan',
    parent: 'C:\\Arbeit',
    vcs: 'git',
    updated_at: 1_760_000_000,
    is_fabrik: true,
    is_git: true,
  },
  {
    path: 'C:\\Arbeit\\calplan-notes',
    name: 'calplan-notes',
    parent: 'C:\\Arbeit',
    updated_at: 1_750_000_000,
    is_fabrik: false,
    is_git: false,
  },
];

const MEMORY_ITEMS = [
  {
    id: 'o-01',
    title: 'Adopt Wails v3 + SolidJS for GUI',
    body: 'Provides fine-grained reactivity, fast builds, and native OS webview integration.',
    kind: 'decision',
    project: 'fabrik',
  },
  {
    id: 'o-02',
    title: 'Bun + Oxc standard toolchain',
    body: 'Use bun for package management, oxlint for type-aware linting, and oxfmt for formatting.',
    kind: 'pattern',
    project: 'fabrik',
  },
] as const;

export const WORKSPACE_MOCK_HANDLERS = {
  GetRecentRepos: () => [...RECENT_REPOS],
  DiscoverRepos: () => [...RECENT_REPOS],
  SuggestDirectories: (args: readonly unknown[]) => {
    const rawInput = rawStrArg(args, 0);
    const norm = normalizeRepoPathLocal(rawInput);
    const normKey = repoPathKey(norm);
    const exact = MOCK_DIRS.find((d) => repoPathKey(d.path) === normKey) ?? null;
    const trimmed = rawInput.trim();
    const trailing = trimmed.endsWith('/') || trimmed.endsWith('\\');
    const entries = MOCK_DIRS.filter((d) =>
      trailing
        ? repoPathKey(d.parent) === normKey
        : d.path.toLowerCase().includes(norm.toLowerCase()) && repoPathKey(d.path) !== normKey,
    );
    return {
      normalized_input: norm,
      base_dir: trailing ? norm : 'C:\\Arbeit',
      exact_exists: exact !== null,
      exact_entry: exact,
      entries,
    };
  },
  SelectDirectory: () => '',
  BrowseDirectories: (args: readonly unknown[]) => {
    const requested = rawStrArg(args, 0).trim();
    const showHidden = args[1] === true;
    const current = requested === '' ? 'C:\\Arbeit' : normalizeRepoPathLocal(requested);
    const currentKey = repoPathKey(current);
    const self = MOCK_DIRS.find((dir) => repoPathKey(dir.path) === currentKey);
    const entries = MOCK_DIRS.filter(
      (dir) => repoPathKey(dir.parent) === currentKey && (showHidden || !dir.name.startsWith('.')),
    );
    return {
      current_dir: current,
      parent_dir: parentOf(current),
      home_dir: 'C:\\Users\\parac',
      quick_places: [...MOCK_QUICK_PLACES],
      entries,
      is_fabrik: self?.is_fabrik ?? false,
      is_git: self?.is_git ?? false,
    };
  },
  DiscoverOpenCodeProjects: () => [...MOCK_OPENCODE_PROJECTS],
  CloneRepo: (args: readonly unknown[]) => {
    const parent = normalizeRepoPathLocal(rawStrArg(args, 1));
    const name = rawStrArg(args, 2).trim();
    if (parent === '' || name === '') {
      return parent;
    }
    return normalizeRepoPathLocal(`${appendPathSeparator(parent)}${name}`);
  },
  DefaultProjectsDir: () => 'C:\\Arbeit',
  CreateProject: (args: readonly unknown[]) => {
    const name = rawStrArg(args, 0).trim();
    const parentRaw = rawStrArg(args, 1).trim();
    const parent = parentRaw === '' ? 'C:\\Arbeit' : normalizeRepoPathLocal(parentRaw);
    const title = rawStrArg(args, 2).trim() || name;
    const gitInit = args[3] !== false;
    const fabrikInit = args[4] !== false;
    const path = normalizeRepoPathLocal(`${appendPathSeparator(parent)}${name}`);
    return {
      path,
      title,
      project_id: `cp-${name || 'project'}`,
      board_id: `cb-${name || 'project'}`,
      git_initialized: gitInit,
      fabrik_initialized: fabrikInit,
    };
  },
  NormalizeRepoPath: (args: readonly unknown[]) => normalizeRepoPathLocal(rawStrArg(args, 0)),
  IsFabrikRepo: () => true,
  IsGitRepo: () => true,
  InitProject: () => '{"ok":true}',
  LiveStatus: (args: readonly unknown[]) => ({
    live: false,
    last_ok: new Date().toISOString(),
    repo: rawStrArg(args, 0),
  }),
  ProjectOverview: (args: readonly unknown[]) => buildMockProjectOverview(args, RECENT_REPOS),
  ListRepoDir: (args: readonly unknown[]) => buildMockRepoDirListing(args),
  DiscoverRepoTasks: (args: readonly unknown[]) => buildMockRepoTaskDiscovery(args),
  GetAppVersion: () => '2.1.0',
  CheckAppUpdate: buildMockAppUpdateStatus,
  CheckCLI: () => ({
    status: 'ok',
    gui_version: '2.1.0',
    cli_version: '2.1.0',
    resolved_path: 'mock/fabrik',
    source: 'path',
    supports_mcp: true,
    supports_snapshot: true,
    managed_install_path: '~/.fabrik/bin/fabrik',
    custom_path: '',
    attempted_paths: ['FABRIK_BIN=(unset)', 'mock/fabrik'],
    error: '',
  }),
  CheckRTK: () => ({
    installed: true,
    version: '0.48.0',
    resolved_path: '~/.fabrik/bin/rtk',
    source: 'managed',
    managed_install_path: '~/.fabrik/bin/rtk',
    enabled: true,
    auto_rewrite_workflows: true,
    ultra_compact: false,
    error: '',
  }),
  GetRTKGain: (args: readonly unknown[]) => ({
    available: true,
    total_commands: 128,
    total_input: 540000,
    total_output: 108000,
    total_saved: 432000,
    avg_savings_pct: 80.0,
    total_time_ms: 4200,
    avg_time_ms: 32,
    project_only: rawStrArg(args, 0).trim() !== '',
    error: '',
  }),
  DetectEditors: () =>
    [
      { id: 'auto', label: 'Auto', available: true },
      { id: 'cursor', label: 'Cursor', available: false },
      { id: 'vscode', label: 'VS Code', available: false },
      { id: 'zed', label: 'Zed', available: false },
      { id: 'windsurf', label: 'Windsurf', available: false },
      { id: 'system', label: 'System default', available: true },
      { id: 'custom', label: 'Custom command', available: true },
    ] satisfies EditorInfo[],
  PreviewRepoFile: (args: readonly unknown[]) => buildMockFilePreview(strArg(args, 1, 'mock.ts')),
  ReadRepoFile: (args: readonly unknown[]) => buildMockRepoFileContent(strArg(args, 1, 'mock.ts')),
  ReadRepoBinaryFile: (args: readonly unknown[]) =>
    buildMockRepoBinaryContent(strArg(args, 1, 'mock.png')),
  ExistingRepoFiles: (args: readonly unknown[]) => {
    const raw = args[1];
    return Array.isArray(raw) ? raw.filter((v): v is string => typeof v === 'string') : [];
  },
  OpenFileInEditor: () => undefined,
  RevealInExplorer: () => undefined,
  RevealRepoFileInExplorer: () => undefined,
  GitStageFile: () => undefined,
  GitUnstageFile: () => undefined,
  GitDiscardFile: () => undefined,
  GitApplyPatch: () => undefined,
  GitGetDiff: (args: readonly unknown[]) => {
    const scope = strArg(args, 1, 'working');
    const rawDiff = [
      'diff --git a/src/example.ts b/src/example.ts',
      'index 1111111..2222222 100644',
      '--- a/src/example.ts',
      '+++ b/src/example.ts',
      '@@ -1,4 +1,5 @@',
      ' export function greet(name: string): string {',
      '-  return `Hello, ${name}`;',
      '+  const clean = name.trim();',
      '+  return `Hello, ${clean}!`;',
      ' }',
    ].join('\n');
    const files: GitDiffFileStat[] = [
      {
        path: 'src/example.ts',
        status: 'M',
        staged: scope === 'staged',
        additions: 2,
        deletions: 1,
        binary: false,
      },
    ];
    return {
      scope,
      base_ref: scope === 'branch' ? 'main' : '',
      raw_diff: rawDiff,
      files,
      total_adds: 2,
      total_dels: 1,
      truncated: false,
    } satisfies GitDiffSnapshot;
  },
  GitGetFilePair: (args: readonly unknown[]) => {
    const path = strArg(args, 1, 'src/example.ts');
    return {
      path,
      old_content: 'export function greet(name: string): string {\n  return `Hello, ${name}`;\n}\n',
      new_content:
        'export function greet(name: string): string {\n  const clean = name.trim();\n  return `Hello, ${clean}!`;\n}\n',
      binary: false,
      too_large: false,
    } satisfies GitFilePair;
  },
  ListIssues: (): readonly Issue[] => [
    {
      id: 'f-01',
      title: 'Rebuild GUI in Wails3 with SolidJS',
      status: 'in_progress',
      priority: 1,
      kind: 'feature',
      description: 'Build modern SolidJS frontend with Wails v3 backend',
    },
    {
      id: 'f-02',
      title: 'Add live SSE synchronization',
      status: 'open',
      priority: 2,
      kind: 'task',
      description: 'Listen to ~/.fabrik/listen.json events',
    },
    {
      id: 'f-03',
      title: 'Integrate code graph visualizer',
      status: 'ready',
      priority: 2,
      kind: 'feature',
      description: 'Interactive canvas for graph exploration',
    },
    {
      id: 'f-04',
      title: 'Fix issue store schema migration bug',
      status: 'closed',
      priority: 0,
      kind: 'bug',
      description: 'Resolved database locked error during concurrent sync',
    },
  ],
  ReadyIssues: () => ['f-03'],
  ShowIssue: (): IssueDetail => ({
    id: 'f-01',
    title: 'Rebuild GUI in Wails3 with SolidJS',
    description: 'Build modern SolidJS frontend with Wails v3 backend next to Rust GUI',
    acceptance_criteria: 'Bun checks, oxlint, oxfmt, SolidJS UI skill compliance',
    status: 'in_progress',
    priority: 1,
    kind: 'feature',
    blocking: [],
    dependencies: [],
    dependents: [],
    dependency_count: 0,
    dependent_count: 0,
    comment_count: 1,
    comments: [
      {
        author: 'agent',
        body: 'Configured Oxc, Bun scripts, and SolidJS UI primitives.',
        created_at: new Date().toISOString(),
      },
    ],
  }),
  ListMemory: (args: readonly unknown[]) => {
    const offset = numArg(args, 2, 0);
    return {
      observations: offset === 0 ? [...MEMORY_ITEMS] : [],
      total: MEMORY_ITEMS.length,
      session_count: 1,
      kinds: [
        { kind: 'decision', count: 1 },
        { kind: 'pattern', count: 1 },
      ],
    };
  },
  GetMemContext: () => ({
    project: 'fabrik',
    total_count: 3,
    observations: [],
    decisions: [MEMORY_ITEMS[0]],
    patterns: [MEMORY_ITEMS[1]],
    recent: [],
  }),
  MemTimeline: () => ({ id: 'o-01', before: [], after: [] }),
  MemStats: () => ({ observation_count: 3, session_count: 1, projects: ['fabrik'] }),
  MemCheck: () => ({
    memory: 'ok',
    memory_path: '',
    schema_memory: 3,
    observations: 3,
    sessions: 1,
    projects: ['fabrik'],
  }),
  MemDiagnostics: () => ({
    check: {
      memory: 'ok',
      memory_path: '',
      schema_memory: 3,
      observations: 3,
      sessions: 1,
      projects: ['fabrik'],
    },
    stats: { observation_count: 3, session_count: 1, projects: ['fabrik'] },
  }),
  WikiStatus: () => ({
    exists: true,
    out_dir: 'C:\\Arbeit\\fabrik\\.fabrik\\wiki',
    site_exists: true,
    site_dir: 'C:\\Arbeit\\fabrik\\.fabrik\\wiki\\site',
    stale: false,
    stale_pages: 0,
    pages_total: 2,
    capabilities: 2,
    current_git: {
      generated_at: new Date().toISOString(),
      version: 'v0.3.0',
      git_branch: 'main',
      git_short_commit: 'abc1234',
      git_dirty: false,
      fabrik_version: '0.3.0',
      generator: 'deterministic',
    },
    generated: {
      generated_at: new Date().toISOString(),
      version: 'v0.3.0',
      git_branch: 'main',
      git_short_commit: 'abc1234',
      git_dirty: false,
      fabrik_version: '0.3.0',
      generator: 'deterministic',
    },
    pages: [
      {
        slug: 'index',
        title: 'fabrik Overview',
        kind: 'index',
        path: 'index.md',
        summary: 'Project overview and capabilities',
        order: 0,
        tokens_est: 240,
      },
      {
        slug: 'architecture',
        title: 'Architecture & Subsystems',
        kind: 'architecture',
        path: 'architecture.md',
        summary: 'Module communities and dependency map',
        order: 1,
        tokens_est: 310,
      },
    ],
  }),
  WikiList: () => ({
    schema_version: 1,
    repo_name: 'fabrik',
    repo_summary: 'Cross-platform AI workflow CLI & Desktop GUI',
    provenance: {
      generated_at: new Date().toISOString(),
      version: 'v0.3.0',
      git_branch: 'main',
      git_short_commit: 'abc1234',
      git_dirty: false,
      fabrik_version: '0.3.0',
      generator: 'deterministic',
    },
    pages: [
      {
        slug: 'index',
        title: 'fabrik Overview',
        kind: 'index',
        path: 'index.md',
        summary: 'Project overview and capabilities',
        order: 0,
        tokens_est: 240,
      },
      {
        slug: 'architecture',
        title: 'Architecture & Subsystems',
        kind: 'architecture',
        path: 'architecture.md',
        summary: 'Module communities and dependency map',
        order: 1,
        tokens_est: 310,
      },
    ],
    capabilities: [
      {
        name: 'Build Wiki',
        category: 'cli',
        description: 'Generate human & machine wiki',
        how: 'fabrik wiki build',
        source_ref: 'cli/cmd/fabrik/wiki.go:35',
      },
    ],
  }),
  WikiRead: (args: readonly unknown[]) => {
    const slug = strArg(args, 1, 'index');
    return {
      slug,
      title: slug === 'architecture' ? 'Architecture & Subsystems' : 'fabrik Overview',
      kind: slug === 'architecture' ? 'architecture' : 'index',
      path: `${slug}.md`,
      markdown: `# ${slug}\n\nMock wiki page for \`${slug}\`.`,
      body: `# ${slug}\n\n## Summary\n\nMock wiki page for \`${slug}\`.\n\n\`\`\`mermaid\nflowchart LR\n  CLI --> Graph\n\`\`\``,
      headings: [{ level: 2, title: 'Summary', anchor: 'summary' }],
      stale: false,
      provenance: {
        generated_at: new Date().toISOString(),
        version: 'v0.3.0',
        git_branch: 'main',
        git_short_commit: 'abc1234',
        git_dirty: false,
        fabrik_version: '0.3.0',
        generator: 'deterministic',
      },
    };
  },
  WikiSearch: (args: readonly unknown[]) => ({
    query: strArg(args, 1, ''),
    hits: [
      {
        slug: 'architecture',
        title: 'Architecture & Subsystems',
        heading: 'Summary',
        anchor: 'summary',
        kind: 'architecture',
        snippet: 'Cross-module dependency graph and core hubs.',
        score: 42,
        fuzzy: false,
        match_kind: 'fts',
      },
    ],
    total: 1,
    stale: false,
    provenance: {
      generated_at: new Date().toISOString(),
      version: 'v0.3.0',
      git_branch: 'main',
      git_short_commit: 'abc1234',
      git_dirty: false,
      fabrik_version: '0.3.0',
      generator: 'deterministic',
    },
  }),
  WikiBuild: () => ({
    out_dir: 'C:\\Arbeit\\fabrik\\.fabrik\\wiki',
    site_dir: 'C:\\Arbeit\\fabrik\\.fabrik\\wiki\\site',
    mode_used: 'deterministic',
    generator: 'deterministic',
    pages_total: 2,
    pages_written: 2,
    pages_skipped: 0,
    pages_failed: 0,
    pages_updated: 0,
    pages_reanchored: 0,
    pages_kept: 0,
    capabilities: 1,
    indexed_chunks: 4,
    provenance: {
      generated_at: new Date().toISOString(),
      version: 'v0.3.0',
      git_branch: 'main',
      git_short_commit: 'abc1234',
      git_dirty: false,
      fabrik_version: '0.3.0',
      generator: 'deterministic',
    },
    elapsed_ms: 120,
  }),
  WikiStartBuild: () => 'mock-wiki-run-1',
  WikiActiveBuilds: () => [],
  WikiCancelBuild: () => undefined,
  WikiAsk: (args: readonly unknown[]) => ({
    question: strArg(args, 1, ''),
    answer: 'Grounded mock answer referencing `architecture#summary`.',
    citations: [],
    mode_used: 'deterministic',
    provenance: {
      generated_at: new Date().toISOString(),
      version: 'v0.3.0',
      git_branch: 'main',
      git_short_commit: 'abc1234',
      git_dirty: false,
      fabrik_version: '0.3.0',
      generator: 'deterministic',
    },
  }),
  WikiExportSite: () => 'C:\\Arbeit\\fabrik\\.fabrik\\wiki\\site',
  GetMCPHostStatus: buildMockMCPHostStatus,
  RegisterFabrikMCP: buildMockRegisterFabrikMCP,
};
