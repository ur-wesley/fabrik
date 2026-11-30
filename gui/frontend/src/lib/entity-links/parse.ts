import type { AppEntityKind, AppEntityRef } from './types';

export const HEX_SUFFIX = '[0-9a-f]{8}(?:[0-9a-f]{0,24})?';

export const PREFIX_TO_KIND: readonly { readonly prefix: string; readonly kind: AppEntityKind }[] =
  [
    { prefix: 'cbr-', kind: 'branch' },
    { prefix: 'cas-', kind: 'chat' },
    { prefix: 'cq-', kind: 'queue' },
    { prefix: 'co-', kind: 'outcome' },
    { prefix: 'cd-', kind: 'drop' },
    { prefix: 'ct-', kind: 'thought' },
    { prefix: 'cb-', kind: 'board' },
    { prefix: 'ce-', kind: 'edge' },
    { prefix: 'cp-', kind: 'project' },
    { prefix: 'f-', kind: 'issue' },
    { prefix: 'o-', kind: 'observation' },
  ];

export const PREFIX_ALTERNATION = PREFIX_TO_KIND.map((e) => e.prefix).join('|');

const URI_KIND_MAP: Record<string, AppEntityKind> = {
  issue: 'issue',
  task: 'issue',
  tasks: 'issue',
  observation: 'observation',
  memory: 'observation',
  thought: 'thought',
  node: 'thought',
  card: 'thought',
  branch: 'branch',
  chat: 'chat',
  session: 'chat',
  queue: 'queue',
  job: 'queue',
  tracker: 'queue',
  outcome: 'outcome',
  next: 'outcome',
  drop: 'drop',
  symbol: 'symbol',
  sym: 'symbol',
  board: 'board',
  project: 'project',
  file: 'file',
  edge: 'edge',
  agent: 'agent',
};

const FILE_EXT_ALTERNATION =
  'properties|markdown|svelte|gradle|astro|proto|swift|ndjson|jsonl|jsonc?|html?|ya?ml|toml|scss|bash|lock|conf|wasm|tsx?|jsx?|mjs|cjs|mdx?|mdc|cpp|hpp?|css|xml|svg|php|java|lua|sql|ps1|vue|nix|ini|cfg|txt|csv|tsv|mod|sum|zig|go|rs|py|rb|kt|cs|sh|tf|db|c|png|jpe?g|gif|webp|ico|avif|bmp|pdf';

const KNOWN_ROOT_FILES =
  /^(?:package\.json|package-lock\.json|go\.mod|go\.sum|Cargo\.toml|Cargo\.lock|README\.md|CLAUDE\.md|AGENTS\.md|DESIGN\.md|Taskfile\.yml|Taskfile\.yaml|bun\.lock|pnpm-lock\.yaml)$/iu;

const KNOWN_BASENAME_NO_EXT =
  /^(?:Dockerfile(?:\.\w+)?|Makefile|Taskfile|Procfile|Justfile|Caddyfile|LICENSE|CODEOWNERS|\.gitignore|\.env(?:\.\w+)?)$/iu;

const FILE_PATH_SEGMENT = '(?:\\.[\\w-]+|[\\w@$][\\w.-]*)';
const FILE_PATH_WITH_DIRS = `(?:${FILE_PATH_SEGMENT}/)+${FILE_PATH_SEGMENT}`;
const FILE_WITH_EXTENSION = `${FILE_PATH_SEGMENT}\\.(?:${FILE_EXT_ALTERNATION})`;
const FILE_PATH_BODY = `(?:${FILE_PATH_WITH_DIRS}\\.(?:${FILE_EXT_ALTERNATION})|${FILE_WITH_EXTENSION})`;
const FILE_DIR_TRAILING = `(?:${FILE_PATH_SEGMENT}/){2,}`;
const FILE_DIR_MULTI_SEG = `(?:${FILE_PATH_SEGMENT}/){2,}${FILE_PATH_SEGMENT}`;
const WINDOWS_ABS_PATH = '[A-Za-z]:[\\\\/](?:[\\w.@$-]+[\\\\/])*[\\w.@$-]+[\\\\/]?';

export const FILE_REF_IN_TEXT = new RegExp(
  `(?:^|[^\\w/@$])((?:${WINDOWS_ABS_PATH})|(?:@|\\./)?(?:${FILE_PATH_BODY}|(?:${FILE_PATH_SEGMENT}/)?(?:README|CLAUDE|AGENTS|DESIGN)\\.md|(?:${FILE_PATH_SEGMENT}/)?(?:Dockerfile(?:\\.\\w+)?|Makefile)|Taskfile\\.(?:yml|yaml)|package\\.json|go\\.mod|Cargo\\.toml|${FILE_DIR_TRAILING}|${FILE_DIR_MULTI_SEG}))(?::(\\d+)(?::(\\d+))?)?(?![\\w(]|\\.\\w)`,
  'giu',
);

export function kindForPrefixedId(id: string): AppEntityKind | null {
  const lower = id.trim().toLowerCase();
  if (lower.startsWith('sym:') || lower.startsWith('file:')) {
    return 'symbol';
  }
  for (const entry of PREFIX_TO_KIND) {
    if (
      lower.startsWith(entry.prefix) &&
      new RegExp(`^${entry.prefix}${HEX_SUFFIX}$`, 'iu').test(lower)
    ) {
      return entry.kind;
    }
  }
  return null;
}

export function parseEntityId(raw: string): AppEntityRef | null {
  const token = raw.trim();
  if (token === '') {
    return null;
  }
  if (/^sym:/iu.test(token)) {
    return { kind: 'symbol', id: token };
  }
  const kind = kindForPrefixedId(token);
  if (kind === null) {
    return null;
  }
  return { kind, id: token.toLowerCase() };
}

export function parseFabrikUri(href: string): AppEntityRef | null {
  const text = href.trim();
  if (text === '') {
    return null;
  }
  const match = /^fabrik:\/\/([^/?#]+)\/([^/?#]+)/iu.exec(text);
  if (match === null) {
    return null;
  }
  const segment = (match[1] ?? '').trim().toLowerCase();
  const id = decodeURIComponent(match[2] ?? '').trim();
  const kind = URI_KIND_MAP[segment];
  if (kind === undefined || id === '') {
    return null;
  }
  if (kind === 'file') {
    return { kind: 'file', id: decodeURIComponent(id) };
  }
  if (kind === 'symbol') {
    return { kind, id: id.startsWith('sym:') ? id : `sym:${id}` };
  }
  const parsed = parseEntityId(id);
  if (parsed !== null && parsed.kind === kind) {
    return parsed;
  }
  return { kind, id };
}

function normalizeRepoPathCandidate(path: string): string {
  return path.replace(/\\/gu, '/').replace(/^\.\//u, '').replace(/^@/u, '');
}

function pathLooksLikeFile(pathOnly: string): boolean {
  const normalized = normalizeRepoPathCandidate(pathOnly);
  if (normalized === '') {
    return false;
  }
  if (/\/\//u.test(normalized) || /^v\d+\.\d+/iu.test(normalized)) {
    return false;
  }
  if (/^[A-Za-z]:\/.+/u.test(normalized)) {
    return true;
  }
  const slashCount = normalized.match(/\//gu)?.length ?? 0;
  if (normalized.endsWith('/') && slashCount >= 2) {
    return true;
  }
  if (/^[a-z]+\/[a-z0-9.*+-]+$/iu.test(normalized) && !normalized.includes('.')) {
    return false;
  }
  if (slashCount >= 2 && !/\s/u.test(normalized)) {
    return true;
  }
  const base = normalized.split('/').pop() ?? normalized;
  if (KNOWN_ROOT_FILES.test(normalized) || KNOWN_ROOT_FILES.test(base)) {
    return true;
  }
  if (KNOWN_BASENAME_NO_EXT.test(base)) {
    return true;
  }
  return new RegExp(`\\.(${FILE_EXT_ALTERNATION})$`, 'iu').test(base);
}

export function normalizeFileRefId(path: string, line: number, col: number): string {
  const clean = normalizeRepoPathCandidate(path);
  if (line > 0 && col > 0) {
    return `${clean}:${line}:${col}`;
  }
  if (line > 0) {
    return `${clean}:${line}`;
  }
  return clean;
}

export function parseFileRef(raw: string): AppEntityRef | null {
  const token = raw.trim();
  if (token === '' || /^(?:https?:|fabrik:|sym:|mailto:)/iu.test(token)) {
    return null;
  }
  const loc = /:(\d+)(?::(\d+))?$/u.exec(token);
  let pathOnly = normalizeRepoPathCandidate(token);
  let line = 0;
  let col = 0;
  if (loc !== null && loc.index !== undefined) {
    pathOnly = normalizeRepoPathCandidate(token.slice(0, loc.index));
    line = Number.parseInt(loc[1] ?? '0', 10);
    if (loc[2] !== undefined) {
      col = Number.parseInt(loc[2], 10);
    }
  }
  if (!pathLooksLikeFile(pathOnly)) {
    return null;
  }
  return { kind: 'file', id: normalizeFileRefId(pathOnly, line, col) };
}

export function fileRefFocusLine(ref: AppEntityRef): number {
  const loc = /:(\d+)(?::\d+)?$/u.exec(ref.id);
  if (loc === null) {
    return 0;
  }
  return Number.parseInt(loc[1] ?? '0', 10);
}
