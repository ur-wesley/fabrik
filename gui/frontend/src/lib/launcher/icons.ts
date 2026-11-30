import { z } from 'zod';
import type { QuickReachAccent, QuickReachStackAction } from '../../types/quick-reach';
import { resolveFileIconClass } from '../file-icons';

export const QUICK_REACH_CURATED_ICONS: readonly {
  readonly icon: string;
  readonly label: string;
}[] = [
  { icon: 'i-catppuccin-exe', label: 'App / EXE' },
  { icon: 'i-mdi-rocket-launch-outline', label: 'Launch' },
  { icon: 'i-mdi-console', label: 'Terminal' },
  { icon: 'i-mdi-folder-outline', label: 'Folder' },
  { icon: 'i-mdi-file-document-outline', label: 'Document' },
  { icon: 'i-mdi-image-outline', label: 'Image' },
  { icon: 'i-mdi-web', label: 'Web' },
  { icon: 'i-mdi-layers-outline', label: 'Stack' },
  { icon: 'i-mdi-code-tags', label: 'Code' },
  { icon: 'i-mdi-database-outline', label: 'Database' },
  { icon: 'i-mdi-cog-outline', label: 'Config' },
  { icon: 'i-mdi-wrench-outline', label: 'Tool' },
  { icon: 'i-mdi-star-outline', label: 'Favorite' },
  { icon: 'i-mdi-lightning-bolt-outline', label: 'Quick' },
  { icon: 'i-mdi-book-open-outline', label: 'Docs' },
  { icon: 'i-mdi-bug-outline', label: 'Debug' },
] as const;

export const QUICK_REACH_ACCENTS: readonly {
  readonly id: QuickReachAccent;
  readonly label: string;
  readonly chipClass: string;
  readonly dotClass: string;
}[] = [
  {
    id: 'default',
    label: 'Neutral',
    chipClass: 'border-line bg-panel text-muted',
    dotClass: 'bg-muted',
  },
  {
    id: 'accent',
    label: 'Blue',
    chipClass: 'border-accent/40 bg-accent-bg text-accent-text',
    dotClass: 'bg-accent',
  },
  {
    id: 'purple',
    label: 'Purple',
    chipClass: 'border-purple/40 bg-purple-bg text-purple',
    dotClass: 'bg-purple',
  },
  {
    id: 'success',
    label: 'Green',
    chipClass: 'border-success/40 bg-success-bg text-success',
    dotClass: 'bg-success',
  },
  {
    id: 'warning',
    label: 'Amber',
    chipClass: 'border-warning/40 bg-warning-bg text-warning',
    dotClass: 'bg-warning',
  },
  {
    id: 'danger',
    label: 'Red',
    chipClass: 'border-danger/40 bg-danger-bg text-danger',
    dotClass: 'bg-danger',
  },
] as const;

const KNOWN_APP_ICONS: Readonly<Record<string, string>> = {
  code: 'i-catppuccin-vscode',
  'code-insiders': 'i-catppuccin-vscode',
  codium: 'i-catppuccin-vscode',
  vscode: 'i-catppuccin-vscode',
  cursor: 'i-catppuccin-vscode',
  bun: 'i-catppuccin-bun',
  bunx: 'i-catppuccin-bun',
  npm: 'i-catppuccin-npm',
  npx: 'i-catppuccin-npm',
  pnpm: 'i-catppuccin-pnpm',
  pnpx: 'i-catppuccin-pnpm',
  yarn: 'i-catppuccin-yarn',
  node: 'i-catppuccin-nodemon',
  nodejs: 'i-catppuccin-nodemon',
  nodemon: 'i-catppuccin-nodemon',
  vite: 'i-catppuccin-vite',
  vitest: 'i-catppuccin-vitest',
  git: 'i-catppuccin-git',
  gh: 'i-catppuccin-git',
  lazygit: 'i-catppuccin-git',
  gitui: 'i-catppuccin-git',
  docker: 'i-catppuccin-docker',
  'docker-compose': 'i-catppuccin-docker',
  podman: 'i-catppuccin-docker',
  go: 'i-catppuccin-go',
  python: 'i-catppuccin-python',
  python3: 'i-catppuccin-python',
  py: 'i-catppuccin-python',
  uv: 'i-catppuccin-python',
  pip: 'i-catppuccin-python',
  pipx: 'i-catppuccin-python',
  cargo: 'i-catppuccin-cargo',
  rustc: 'i-catppuccin-cargo',
  rustup: 'i-catppuccin-rust',
  powershell: 'i-catppuccin-powershell',
  pwsh: 'i-catppuccin-powershell',
  bash: 'i-catppuccin-bash',
  sh: 'i-catppuccin-bash',
  zsh: 'i-catppuccin-bash',
  fish: 'i-catppuccin-bash',
  wsl: 'i-catppuccin-bash',
  cmd: 'i-catppuccin-batch',
  wt: 'i-mdi-console',
  windowsterminal: 'i-mdi-console',
  alacritty: 'i-mdi-console',
  wezterm: 'i-mdi-console',
  kitty: 'i-mdi-console',
  ghostty: 'i-mdi-console',
  chrome: 'i-catppuccin-http',
  msedge: 'i-catppuccin-http',
  edge: 'i-catppuccin-http',
  firefox: 'i-catppuccin-http',
  brave: 'i-catppuccin-http',
  arc: 'i-catppuccin-http',
  vivaldi: 'i-catppuccin-http',
  opera: 'i-catppuccin-http',
  sqlite: 'i-catppuccin-database',
  sqlite3: 'i-catppuccin-database',
  psql: 'i-catppuccin-database',
  postgres: 'i-catppuccin-database',
  'redis-cli': 'i-catppuccin-database',
  mongosh: 'i-catppuccin-database',
  dbeaver: 'i-catppuccin-database',
  mysql: 'i-catppuccin-database',
  explorer: 'i-mdi-folder-open-outline',
  godot: 'i-catppuccin-godot',
  make: 'i-catppuccin-config',
  cmake: 'i-catppuccin-config',
  task: 'i-catppuccin-config',
};

const KNOWN_HOST_ICONS: readonly (readonly [string, string])[] = [
  ['github.com', 'i-catppuccin-folder-github'],
  ['gitlab.com', 'i-catppuccin-gitlab'],
  ['localhost', 'i-catppuccin-http'],
  ['127.0.0.1', 'i-catppuccin-http'],
];

const ConfigRecordSchema = z.record(z.string(), z.unknown());

export function buildIconLookupKey(kind: string, target: string, workingDir = ''): string {
  return `${kind.trim().toLowerCase()}|${target.trim()}|${workingDir.trim()}`;
}

export function extractActionTarget(action: QuickReachStackAction): {
  readonly target: string;
  readonly workingDir: string;
} {
  try {
    const parsed = ConfigRecordSchema.safeParse(JSON.parse(action.config_json));
    if (!parsed.success) {
      return { target: '', workingDir: '' };
    }
    const obj = parsed.data;
    let target = '';
    for (const k of ['target', 'command', 'binary_path', 'workspace_path', 'url']) {
      const val = obj[k];
      if (typeof val === 'string' && val.trim() !== '') {
        target = val.trim();
        break;
      }
    }
    const wd = typeof obj.working_directory === 'string' ? obj.working_directory.trim() : '';
    return { target, workingDir: wd };
  } catch {
    return { target: '', workingDir: '' };
  }
}

function extractExecutableName(rawTarget: string): { readonly stem: string; readonly ext: string } {
  let clean = rawTarget.trim();
  if (clean === '') {
    return { stem: '', ext: '' };
  }
  if (clean.startsWith('"') && clean.indexOf('"', 1) > 1) {
    clean = clean.slice(1, clean.indexOf('"', 1));
  } else {
    const lower = clean.toLowerCase();
    const hasPathSep = clean.includes('\\') || clean.includes('/');
    const hasKnownExeSuffix =
      lower.endsWith('.exe') ||
      lower.endsWith('.cmd') ||
      lower.endsWith('.bat') ||
      lower.endsWith('.ps1') ||
      lower.endsWith('.msi') ||
      lower.endsWith('.lnk') ||
      lower.endsWith('.app') ||
      lower.endsWith('.sh');
    if (!hasPathSep && !hasKnownExeSuffix) {
      clean = clean.split(/\s+/u)[0] ?? clean;
    }
  }
  const normalized = clean.replaceAll('\\', '/').replace(/\/+$/u, '');
  const base = normalized.slice(normalized.lastIndexOf('/') + 1).toLowerCase();
  const dotIdx = base.lastIndexOf('.');
  if (dotIdx > 0) {
    return { stem: base.slice(0, dotIdx), ext: base.slice(dotIdx) };
  }
  return { stem: base, ext: '' };
}

function resolveExecutableOrCommandIcon(kind: string, target: string): string {
  const { stem, ext } = extractExecutableName(target);
  if (stem !== '' && Object.hasOwn(KNOWN_APP_ICONS, stem)) {
    return KNOWN_APP_ICONS[stem] ?? 'i-catppuccin-exe';
  }
  switch (ext) {
    case '.ps1':
    case '.psm1':
      return 'i-catppuccin-powershell';
    case '.bat':
    case '.cmd':
      return 'i-catppuccin-batch';
    case '.sh':
    case '.bash':
    case '.zsh':
      return 'i-catppuccin-bash';
    case '.bin':
    case '.dll':
    case '.so':
    case '.dylib':
      return 'i-catppuccin-binary';
    case '.exe':
    case '.msi':
    case '.com':
    case '.lnk':
    case '.app':
      return 'i-catppuccin-exe';
    default:
      return kind === 'binary' ? 'i-catppuccin-exe' : 'i-mdi-console';
  }
}

function resolveUrlIcon(target: string): string {
  const lower = target.trim().toLowerCase();
  for (const [host, icon] of KNOWN_HOST_ICONS) {
    if (lower.includes(host)) {
      return icon;
    }
  }
  return 'i-catppuccin-url';
}

export function resolveQuickReachIcon(opts: {
  readonly kind: string;
  readonly target: string;
  readonly customIcon?: string;
}): string {
  const custom = (opts.customIcon ?? '').trim();
  if (custom !== '') {
    return custom;
  }
  switch (opts.kind) {
    case 'binary':
    case 'command':
    case 'cli':
    case 'tool':
      return resolveExecutableOrCommandIcon(opts.kind, opts.target);
    case 'url':
      return resolveUrlIcon(opts.target);
    case 'stack':
      return 'i-mdi-layers-outline';
    case 'delay':
      return 'i-mdi-timer-sand';
    case 'dir':
      return resolveFileIconClass(opts.target, { isDir: true });
    case 'image':
      return opts.target.trim() !== ''
        ? resolveFileIconClass(opts.target, { isDir: false })
        : 'i-mdi-image-outline';
    default:
      return opts.target.trim() !== ''
        ? resolveFileIconClass(opts.target, { isDir: false })
        : 'i-mdi-file-outline';
  }
}

const DEFAULT_ACCENT_CLASSES = {
  chipClass: 'border-line bg-panel text-muted',
  dotClass: 'bg-muted',
} as const;

export function resolveAccentClasses(accent: string): {
  readonly chipClass: string;
  readonly dotClass: string;
} {
  return QUICK_REACH_ACCENTS.find((entry) => entry.id === accent) ?? DEFAULT_ACCENT_CLASSES;
}

export function kindDisplayLabel(kind: string): string {
  switch (kind) {
    case 'binary':
      return 'Binary';
    case 'dir':
      return 'Folder';
    case 'image':
      return 'Image';
    case 'url':
      return 'URL';
    case 'command':
      return 'Command';
    case 'stack':
      return 'Stack';
    default:
      return 'File';
  }
}
