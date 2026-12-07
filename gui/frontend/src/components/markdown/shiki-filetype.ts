/**
 * Dependency-free file type lookup for Shiki language resolution.
 *
 * `@pierre/diffs` used to provide `getFiletypeFromFileName`, but importing it
 * from the markdown pipeline pulled the whole diff bundle (372 KB) into every
 * markdown consumer. The mapping only needs plain data, so it lives here.
 *
 * Values are Shiki language ids (`shiki/langs` keys) or `'text'` when unknown.
 */

/** Filenames without a telling extension, keyed by lowercased basename. */
const FILENAME_TYPES: Readonly<Record<string, string>> = {
  // Build systems and CI
  'cmakelists.txt': 'cmake',
  dockerfile: 'dockerfile',
  gnumakefile: 'makefile',
  jenkinsfile: 'groovy',
  justfile: 'justfile',
  makefile: 'makefile',
  // Project manifests and lockfiles
  'cargo.lock': 'toml',
  'cargo.toml': 'toml',
  'composer.json': 'json',
  'composer.lock': 'json',
  'go.mod': 'go',
  'go.sum': 'go',
  'package-lock.json': 'json',
  'package.json': 'json',
  'pnpm-lock.yaml': 'yaml',
  'poetry.lock': 'toml',
  'pyproject.toml': 'toml',
  'tsconfig.json': 'json',
  // Ruby-style build files
  gemfile: 'ruby',
  podfile: 'ruby',
  rakefile: 'ruby',
  vagrantfile: 'ruby',
  // Shell startup files
  '.bash_aliases': 'bash',
  '.bash_profile': 'bash',
  '.bashrc': 'bash',
  '.profile': 'bash',
  '.zprofile': 'zsh',
  '.zshenv': 'zsh',
  '.zshrc': 'zsh',
  // Dotenv files
  '.env': 'dotenv',
  '.env.example': 'dotenv',
  '.env.local': 'dotenv',
  // Config dotfiles
  '.babelrc': 'json',
  '.editorconfig': 'ini',
  '.eslintrc': 'json',
  '.gitconfig': 'ini',
  '.npmrc': 'ini',
  '.prettierrc': 'json',
  'nginx.conf': 'nginx',
};

/** Extension to Shiki language id, keyed by lowercased extension without the dot. */
const EXTENSION_TYPES: Readonly<Record<string, string>> = {
  // JavaScript / TypeScript
  ts: 'typescript',
  mts: 'mts',
  cts: 'cts',
  tsx: 'tsx',
  js: 'javascript',
  mjs: 'javascript',
  cjs: 'javascript',
  jsx: 'jsx',
  // Systems languages
  go: 'go',
  rs: 'rust',
  c: 'c',
  h: 'c',
  cpp: 'cpp',
  cc: 'cpp',
  cxx: 'cpp',
  hpp: 'cpp',
  hh: 'cpp',
  hxx: 'cpp',
  cs: 'csharp',
  fs: 'fsharp',
  swift: 'swift',
  zig: 'zig',
  nim: 'nim',
  v: 'v',
  d: 'd',
  // JVM / .NET / scripting
  java: 'java',
  kt: 'kotlin',
  kts: 'kts',
  scala: 'scala',
  groovy: 'groovy',
  gradle: 'groovy',
  py: 'python',
  pyw: 'python',
  rb: 'ruby',
  php: 'php',
  pl: 'perl',
  pm: 'perl',
  lua: 'lua',
  dart: 'dart',
  r: 'r',
  jl: 'julia',
  ex: 'elixir',
  exs: 'elixir',
  erl: 'erlang',
  hs: 'haskell',
  ml: 'ocaml',
  ocaml: 'ocaml',
  clj: 'clojure',
  cljs: 'clojure',
  lisp: 'lisp',
  el: 'elisp',
  scm: 'scheme',
  rkt: 'racket',
  elm: 'elm',
  purs: 'purescript',
  gleam: 'gleam',
  move: 'move',
  sol: 'solidity',
  // Shells
  sh: 'bash',
  bash: 'bash',
  zsh: 'zsh',
  fish: 'fish',
  ps1: 'powershell',
  psm1: 'powershell',
  psd1: 'powershell',
  bat: 'bat',
  cmd: 'cmd',
  awk: 'awk',
  sed: 'bash',
  // Data / config
  json: 'json',
  jsonc: 'jsonc',
  json5: 'json5',
  yml: 'yaml',
  yaml: 'yaml',
  toml: 'toml',
  ini: 'ini',
  cfg: 'ini',
  conf: 'ini',
  env: 'dotenv',
  xml: 'xml',
  svg: 'xml',
  csv: 'csv',
  tsv: 'tsv',
  // Web
  html: 'html',
  htm: 'html',
  css: 'css',
  scss: 'scss',
  sass: 'sass',
  less: 'less',
  vue: 'vue',
  svelte: 'svelte',
  astro: 'astro',
  // Query / schema / infra
  sql: 'sql',
  graphql: 'graphql',
  gql: 'graphql',
  proto: 'proto',
  prisma: 'prisma',
  tf: 'hcl',
  tfvars: 'hcl',
  hcl: 'hcl',
  nix: 'nix',
  cmake: 'cmake',
  mk: 'makefile',
  makefile: 'makefile',
  dockerfile: 'dockerfile',
  // Docs / text-ish formats
  md: 'markdown',
  mdx: 'mdx',
  markdown: 'markdown',
  rst: 'rst',
  tex: 'latex',
  latex: 'latex',
  diff: 'diff',
  patch: 'diff',
  vim: 'vim',
  // Assembly and GPU
  asm: 'asm',
  s: 'asm',
  wasm: 'wasm',
  wat: 'wasm',
  wgsl: 'wgsl',
  glsl: 'glsl',
  hlsl: 'hlsl',
  // Hardware description
  sv: 'system-verilog',
  svh: 'system-verilog',
  vhd: 'vhdl',
  vhdl: 'vhdl',
};

function basename(fileName: string): string {
  const trimmed = fileName.trim();
  const slash = Math.max(trimmed.lastIndexOf('/'), trimmed.lastIndexOf('\\'));
  return slash === -1 ? trimmed : trimmed.slice(slash + 1);
}

/**
 * Resolves a file name (or path) to a Shiki language id, or `'text'` when the
 * name carries no known filename or extension.
 */
export function resolveFiletypeFromFileName(fileName: string): string {
  const name = basename(fileName).toLowerCase();
  if (name === '') {
    return 'text';
  }
  const byName = FILENAME_TYPES[name];
  if (byName !== undefined) {
    return byName;
  }
  const dot = name.lastIndexOf('.');
  if (dot === -1 || dot === name.length - 1) {
    return 'text';
  }
  return EXTENSION_TYPES[name.slice(dot + 1)] ?? 'text';
}
