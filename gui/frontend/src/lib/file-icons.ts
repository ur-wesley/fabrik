/**
 * Static Material-Icon-Theme-inspired icon registry backed by `@iconify-json/catppuccin`.
 * Every `i-catppuccin-*` token is declared statically so Tailwind v4 + `@iconify/tailwind4`
 * emits CSS rules only for icons referenced here.
 */

import {
  EXTRA_COMPOUND_EXT_ICONS,
  EXTRA_EXACT_FILE_ICONS,
  EXTRA_EXT_ICONS,
} from './file-icons-extra';

export interface ResolveFileIconOptions {
  readonly isDir?: boolean;
  readonly isOpen?: boolean;
}

export const FOLDER_DEFAULT_ICON = 'i-catppuccin-folder' as const;
export const FOLDER_DEFAULT_OPEN_ICON = 'i-catppuccin-folder-open' as const;
export const ROOT_FOLDER_OPEN_ICON = 'i-catppuccin-root-open' as const;
export const FILE_DEFAULT_ICON = 'i-catppuccin-file' as const;

export const FOLDER_CLOSED_ICONS: Readonly<Record<string, string>> = {
  src: 'i-catppuccin-folder-src',
  cmd: 'i-catppuccin-folder-command',
  cli: 'i-catppuccin-folder-command',
  internal: 'i-catppuccin-folder-lib',
  pkg: 'i-catppuccin-folder-packages',
  packages: 'i-catppuccin-folder-packages',
  lib: 'i-catppuccin-folder-lib',
  core: 'i-catppuccin-folder-core',
  api: 'i-catppuccin-folder-api',
  app: 'i-catppuccin-folder-app',
  apps: 'i-catppuccin-folder-app',
  gui: 'i-catppuccin-folder-client',
  frontend: 'i-catppuccin-folder-client',
  client: 'i-catppuccin-folder-client',
  server: 'i-catppuccin-folder-server',
  backend: 'i-catppuccin-folder-server',
  components: 'i-catppuccin-folder-components',
  features: 'i-catppuccin-folder-views',
  views: 'i-catppuccin-folder-views',
  screens: 'i-catppuccin-folder-views',
  routes: 'i-catppuccin-folder-routes',
  stores: 'i-catppuccin-folder-database',
  database: 'i-catppuccin-folder-database',
  db: 'i-catppuccin-folder-database',
  docs: 'i-catppuccin-folder-docs',
  doc: 'i-catppuccin-folder-docs',
  documentation: 'i-catppuccin-folder-docs',
  specs: 'i-catppuccin-folder-templates',
  templates: 'i-catppuccin-folder-templates',
  scripts: 'i-catppuccin-folder-scripts',
  test: 'i-catppuccin-folder-tests',
  tests: 'i-catppuccin-folder-tests',
  __tests__: 'i-catppuccin-folder-tests',
  mocks: 'i-catppuccin-folder-mocks',
  __mocks__: 'i-catppuccin-folder-mocks',
  types: 'i-catppuccin-folder-types',
  utils: 'i-catppuccin-folder-utils',
  hooks: 'i-catppuccin-folder-hooks',
  shared: 'i-catppuccin-folder-shared',
  config: 'i-catppuccin-folder-config',
  configs: 'i-catppuccin-folder-config',
  styles: 'i-catppuccin-folder-styles',
  assets: 'i-catppuccin-folder-assets',
  public: 'i-catppuccin-folder-public',
  images: 'i-catppuccin-folder-images',
  fonts: 'i-catppuccin-folder-fonts',
  dist: 'i-catppuccin-folder-dist',
  build: 'i-catppuccin-folder-dist',
  out: 'i-catppuccin-folder-dist',
  coverage: 'i-catppuccin-folder-coverage',
  node_modules: 'i-catppuccin-folder-node',
  '.git': 'i-catppuccin-folder-git',
  '.github': 'i-catppuccin-folder-github',
  '.vscode': 'i-catppuccin-folder-vscode',
  '.cursor': 'i-catppuccin-folder-cursor',
  '.fabrik': 'i-catppuccin-folder-workflows',
  flows: 'i-catppuccin-folder-workflows',
  workflows: 'i-catppuccin-folder-workflows',
};

export const FOLDER_OPEN_ICONS: Readonly<Record<string, string>> = {
  src: 'i-catppuccin-folder-src-open',
  cmd: 'i-catppuccin-folder-command-open',
  cli: 'i-catppuccin-folder-command-open',
  internal: 'i-catppuccin-folder-lib-open',
  pkg: 'i-catppuccin-folder-packages-open',
  packages: 'i-catppuccin-folder-packages-open',
  lib: 'i-catppuccin-folder-lib-open',
  core: 'i-catppuccin-folder-core-open',
  api: 'i-catppuccin-folder-api-open',
  app: 'i-catppuccin-folder-app-open',
  apps: 'i-catppuccin-folder-app-open',
  gui: 'i-catppuccin-folder-client-open',
  frontend: 'i-catppuccin-folder-client-open',
  client: 'i-catppuccin-folder-client-open',
  server: 'i-catppuccin-folder-server-open',
  backend: 'i-catppuccin-folder-server-open',
  components: 'i-catppuccin-folder-components-open',
  features: 'i-catppuccin-folder-views-open',
  views: 'i-catppuccin-folder-views-open',
  screens: 'i-catppuccin-folder-views-open',
  routes: 'i-catppuccin-folder-routes-open',
  stores: 'i-catppuccin-folder-database-open',
  database: 'i-catppuccin-folder-database-open',
  db: 'i-catppuccin-folder-database-open',
  docs: 'i-catppuccin-folder-docs-open',
  doc: 'i-catppuccin-folder-docs-open',
  documentation: 'i-catppuccin-folder-docs-open',
  specs: 'i-catppuccin-folder-templates-open',
  templates: 'i-catppuccin-folder-templates-open',
  scripts: 'i-catppuccin-folder-scripts-open',
  test: 'i-catppuccin-folder-tests-open',
  tests: 'i-catppuccin-folder-tests-open',
  __tests__: 'i-catppuccin-folder-tests-open',
  mocks: 'i-catppuccin-folder-mocks-open',
  __mocks__: 'i-catppuccin-folder-mocks-open',
  types: 'i-catppuccin-folder-types-open',
  utils: 'i-catppuccin-folder-utils-open',
  hooks: 'i-catppuccin-folder-hooks-open',
  shared: 'i-catppuccin-folder-shared-open',
  config: 'i-catppuccin-folder-config-open',
  configs: 'i-catppuccin-folder-config-open',
  styles: 'i-catppuccin-folder-styles-open',
  assets: 'i-catppuccin-folder-assets-open',
  public: 'i-catppuccin-folder-public-open',
  images: 'i-catppuccin-folder-images-open',
  fonts: 'i-catppuccin-folder-fonts-open',
  dist: 'i-catppuccin-folder-dist-open',
  build: 'i-catppuccin-folder-dist-open',
  out: 'i-catppuccin-folder-dist-open',
  coverage: 'i-catppuccin-folder-coverage-open',
  node_modules: 'i-catppuccin-folder-node-open',
  '.git': 'i-catppuccin-folder-git-open',
  '.github': 'i-catppuccin-folder-github-open',
  '.vscode': 'i-catppuccin-folder-vscode-open',
  '.cursor': 'i-catppuccin-folder-cursor-open',
  '.fabrik': 'i-catppuccin-folder-workflows-open',
  flows: 'i-catppuccin-folder-workflows-open',
  workflows: 'i-catppuccin-folder-workflows-open',
};

const CORE_EXACT_FILE_ICONS: Readonly<Record<string, string>> = {
  'go.mod': 'i-catppuccin-go-mod',
  'go.sum': 'i-catppuccin-go-mod',
  'package.json': 'i-catppuccin-package-json',
  'package-lock.json': 'i-catppuccin-npm-lock',
  'bun.lock': 'i-catppuccin-bun-lock',
  'bun.lockb': 'i-catppuccin-bun-lock',
  'bunfig.toml': 'i-catppuccin-bun',
  'pnpm-lock.yaml': 'i-catppuccin-pnpm-lock',
  'yarn.lock': 'i-catppuccin-yarn-lock',
  'cargo.toml': 'i-catppuccin-cargo',
  'cargo.lock': 'i-catppuccin-cargo-lock',
  'pyproject.toml': 'i-catppuccin-python-config',
  'poetry.lock': 'i-catppuccin-poetry-lock',
  'tsconfig.json': 'i-catppuccin-typescript-config',
  'tsconfig.app.json': 'i-catppuccin-typescript-config',
  'tsconfig.node.json': 'i-catppuccin-typescript-config',
  'jsconfig.json': 'i-catppuccin-javascript-config',
  dockerfile: 'i-catppuccin-docker',
  'docker-compose.yml': 'i-catppuccin-docker-compose',
  'docker-compose.yaml': 'i-catppuccin-docker-compose',
  'compose.yml': 'i-catppuccin-docker-compose',
  'compose.yaml': 'i-catppuccin-docker-compose',
  '.dockerignore': 'i-catppuccin-docker-ignore',
  makefile: 'i-catppuccin-makefile',
  gnumakefile: 'i-catppuccin-makefile',
  justfile: 'i-catppuccin-just',
  'taskfile.yml': 'i-catppuccin-taskfile',
  'taskfile.yaml': 'i-catppuccin-taskfile',
  readme: 'i-catppuccin-readme',
  'readme.md': 'i-catppuccin-readme',
  'readme.txt': 'i-catppuccin-readme',
  changelog: 'i-catppuccin-changelog',
  'changelog.md': 'i-catppuccin-changelog',
  contributing: 'i-catppuccin-contributing',
  'contributing.md': 'i-catppuccin-contributing',
  license: 'i-catppuccin-license',
  'license.md': 'i-catppuccin-license',
  'license.txt': 'i-catppuccin-license',
  codeowners: 'i-catppuccin-codeowners',
  'code_of_conduct.md': 'i-catppuccin-code-of-conduct',
  '.gitignore': 'i-catppuccin-git',
  '.gitattributes': 'i-catppuccin-git',
  '.gitmodules': 'i-catppuccin-git',
  '.editorconfig': 'i-catppuccin-editorconfig',
  '.env': 'i-catppuccin-env',
  '.env.local': 'i-catppuccin-env',
  '.env.example': 'i-catppuccin-env',
  '.envrc': 'i-catppuccin-envrc',
  '.prettierrc': 'i-catppuccin-prettier',
  '.oxfmtrc.json': 'i-catppuccin-prettier',
  '.eslintrc': 'i-catppuccin-eslint',
  '.eslintrc.json': 'i-catppuccin-eslint',
  '.oxlintrc.json': 'i-catppuccin-eslint',
  '.tokeignore': 'i-catppuccin-cursor-ignore',
  '.cursorignore': 'i-catppuccin-cursor-ignore',
  'vite.config.ts': 'i-catppuccin-vite',
  'vite.config.js': 'i-catppuccin-vite',
  'vite.config.mts': 'i-catppuccin-vite',
  'vitest.config.ts': 'i-catppuccin-vitest',
  'vitest.config.js': 'i-catppuccin-vitest',
  'tailwind.config.js': 'i-catppuccin-tailwind',
  'tailwind.config.ts': 'i-catppuccin-tailwind',
  'turbo.json': 'i-catppuccin-turbo',
  'biome.json': 'i-catppuccin-biome',
  'biome.jsonc': 'i-catppuccin-biome',
  'wails.json': 'i-catppuccin-json',
  'favicon.ico': 'i-catppuccin-favicon',
  'favicon.png': 'i-catppuccin-favicon',
  'favicon.svg': 'i-catppuccin-favicon',
};

export const EXACT_FILE_ICONS: Readonly<Record<string, string>> = {
  ...CORE_EXACT_FILE_ICONS,
  ...EXTRA_EXACT_FILE_ICONS,
};

const CORE_COMPOUND_EXT_ICONS: readonly (readonly [string, string])[] = [
  ['.test.tsx', 'i-catppuccin-typescript-test'],
  ['.spec.tsx', 'i-catppuccin-typescript-test'],
  ['.test.ts', 'i-catppuccin-typescript-test'],
  ['.spec.ts', 'i-catppuccin-typescript-test'],
  ['.test.jsx', 'i-catppuccin-javascript-test'],
  ['.spec.jsx', 'i-catppuccin-javascript-test'],
  ['.test.js', 'i-catppuccin-javascript-test'],
  ['.spec.js', 'i-catppuccin-javascript-test'],
  ['.d.ts', 'i-catppuccin-typescript-def'],
  ['.d.mts', 'i-catppuccin-typescript-def'],
  ['.d.cts', 'i-catppuccin-typescript-def'],
  ['.config.ts', 'i-catppuccin-typescript-config'],
  ['.config.mts', 'i-catppuccin-typescript-config'],
  ['.config.js', 'i-catppuccin-javascript-config'],
  ['.config.mjs', 'i-catppuccin-javascript-config'],
  ['.config.cjs', 'i-catppuccin-javascript-config'],
  ['.min.js', 'i-catppuccin-javascript-map'],
  ['.js.map', 'i-catppuccin-javascript-map'],
  ['.min.css', 'i-catppuccin-css-map'],
  ['.css.map', 'i-catppuccin-css-map'],
  ['.pb.go', 'i-catppuccin-go'],
];

export const COMPOUND_EXT_ICONS: readonly (readonly [string, string])[] = [
  ...CORE_COMPOUND_EXT_ICONS,
  ...EXTRA_COMPOUND_EXT_ICONS,
];

const CORE_EXT_ICONS: Readonly<Record<string, string>> = {
  '.go': 'i-catppuccin-go',
  '.tmpl': 'i-catppuccin-go-template',
  '.gotmpl': 'i-catppuccin-go-template',
  '.ts': 'i-catppuccin-typescript',
  '.mts': 'i-catppuccin-typescript',
  '.cts': 'i-catppuccin-typescript',
  '.tsx': 'i-catppuccin-typescript-react',
  '.js': 'i-catppuccin-javascript',
  '.mjs': 'i-catppuccin-javascript',
  '.cjs': 'i-catppuccin-javascript',
  '.jsx': 'i-catppuccin-javascript-react',
  '.rs': 'i-catppuccin-rust',
  '.py': 'i-catppuccin-python',
  '.pyc': 'i-catppuccin-python-compiled',
  '.rb': 'i-catppuccin-ruby',
  '.rake': 'i-catppuccin-ruby',
  '.md': 'i-catppuccin-markdown',
  '.markdown': 'i-catppuccin-markdown',
  '.mdx': 'i-catppuccin-markdown-mdx',
  '.json': 'i-catppuccin-json',
  '.jsonl': 'i-catppuccin-json',
  '.ndjson': 'i-catppuccin-json',
  '.jsonc': 'i-catppuccin-json',
  '.csv': 'i-catppuccin-csv',
  '.tsv': 'i-catppuccin-csv',
  '.yaml': 'i-catppuccin-yaml',
  '.yml': 'i-catppuccin-yaml',
  '.toml': 'i-catppuccin-toml',
  '.xml': 'i-catppuccin-xml',
  '.html': 'i-catppuccin-html',
  '.htm': 'i-catppuccin-html',
  '.css': 'i-catppuccin-css',
  '.scss': 'i-catppuccin-sass',
  '.sass': 'i-catppuccin-sass',
  '.svg': 'i-catppuccin-svg',
  '.svelte': 'i-catppuccin-svelte',
  '.vue': 'i-catppuccin-vue',
  '.sql': 'i-catppuccin-database',
  '.db': 'i-catppuccin-database',
  '.sqlite': 'i-catppuccin-database',
  '.sh': 'i-catppuccin-bash',
  '.bash': 'i-catppuccin-bash',
  '.zsh': 'i-catppuccin-bash',
  '.ps1': 'i-catppuccin-powershell',
  '.psm1': 'i-catppuccin-powershell',
  '.bat': 'i-catppuccin-batch',
  '.cmd': 'i-catppuccin-batch',
  '.c': 'i-catppuccin-c',
  '.h': 'i-catppuccin-c-header',
  '.cpp': 'i-catppuccin-cpp',
  '.cc': 'i-catppuccin-cpp',
  '.cxx': 'i-catppuccin-cpp',
  '.hpp': 'i-catppuccin-cpp-header',
  '.hh': 'i-catppuccin-cpp-header',
  '.java': 'i-catppuccin-java',
  '.kt': 'i-catppuccin-kotlin',
  '.kts': 'i-catppuccin-kotlin',
  '.swift': 'i-catppuccin-swift',
  '.php': 'i-catppuccin-php',
  '.cs': 'i-catppuccin-csharp',
  '.mmd': 'i-catppuccin-mermaid',
  '.mermaid': 'i-catppuccin-mermaid',
  '.pdf': 'i-catppuccin-pdf',
  '.txt': 'i-catppuccin-text',
  '.log': 'i-catppuccin-log',
  '.lock': 'i-catppuccin-lock',
  '.png': 'i-catppuccin-image',
  '.jpg': 'i-catppuccin-image',
  '.jpeg': 'i-catppuccin-image',
  '.gif': 'i-catppuccin-image',
  '.webp': 'i-catppuccin-image',
  '.ico': 'i-catppuccin-image',
  '.avif': 'i-catppuccin-image',
  '.bmp': 'i-catppuccin-image',
  '.zip': 'i-catppuccin-zip',
  '.tar': 'i-catppuccin-zip',
  '.gz': 'i-catppuccin-zip',
  '.wasm': 'i-catppuccin-web-assembly',
  '.exe': 'i-catppuccin-exe',
  '.bin': 'i-catppuccin-binary',
  '.conf': 'i-catppuccin-config',
  '.ini': 'i-catppuccin-config',
};

export const EXT_ICONS: Readonly<Record<string, string>> = {
  ...CORE_EXT_ICONS,
  ...EXTRA_EXT_ICONS,
};

function baseSegmentLower(nameOrPath: string): string {
  const clean = nameOrPath.trim().replaceAll('\\', '/').replace(/\/+$/u, '');
  if (clean === '') {
    return '';
  }
  const slashIdx = clean.lastIndexOf('/');
  const base = slashIdx >= 0 ? clean.slice(slashIdx + 1) : clean;
  return base.toLowerCase();
}

export function resolveFileIconClass(
  nameOrPath: string,
  options: ResolveFileIconOptions = {},
): string {
  const baseLower = baseSegmentLower(nameOrPath);
  if (options.isDir === true) {
    const map = options.isOpen === true ? FOLDER_OPEN_ICONS : FOLDER_CLOSED_ICONS;
    if (baseLower !== '' && Object.hasOwn(map, baseLower)) {
      return map[baseLower] ?? FOLDER_DEFAULT_ICON;
    }
    return options.isOpen === true ? FOLDER_DEFAULT_OPEN_ICON : FOLDER_DEFAULT_ICON;
  }

  if (baseLower === '') {
    return FILE_DEFAULT_ICON;
  }

  if (Object.hasOwn(EXACT_FILE_ICONS, baseLower)) {
    return EXACT_FILE_ICONS[baseLower] ?? FILE_DEFAULT_ICON;
  }

  for (const [suffix, icon] of COMPOUND_EXT_ICONS) {
    if (baseLower.endsWith(suffix)) {
      return icon;
    }
  }

  const dotIdx = baseLower.lastIndexOf('.');
  if (dotIdx > 0) {
    const ext = baseLower.slice(dotIdx);
    if (Object.hasOwn(EXT_ICONS, ext)) {
      return EXT_ICONS[ext] ?? FILE_DEFAULT_ICON;
    }
  }

  return FILE_DEFAULT_ICON;
}
