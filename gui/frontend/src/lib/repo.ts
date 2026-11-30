import type { RecentRepo } from '../types/workspace';

const WINDOWS_DRIVE_RE = /^[A-Za-z]:(?:$|[/\\])/u;
const WINDOWS_DRIVE_ROOT_RE = /^[A-Za-z]:\\$/u;
const WINDOWS_DRIVE_BARE_RE = /^[A-Za-z]:$/u;
const WINDOWS_UNC_RE = /^[/\\]{2}[^/\\]+/u;
const TILDE_PATH_RE = /^~(?:$|[/\\])/u;

function stripQuotedPath(raw: string): string {
  const trimmed = raw.trim();
  if (trimmed.length >= 2) {
    const first = trimmed[0];
    const last = trimmed[trimmed.length - 1];
    if ((first === '"' && last === '"') || (first === "'" && last === "'")) {
      return trimmed.slice(1, -1).trim();
    }
  }
  return trimmed;
}

function resolveSegments(parts: readonly string[]): string[] {
  const out: string[] = [];
  for (const part of parts) {
    if (part === '' || part === '.') {
      continue;
    }
    if (part === '..') {
      if (out.length > 0) {
        out.pop();
      }
      continue;
    }
    out.push(part);
  }
  return out;
}

function normalizeWindowsUnc(cleaned: string): string {
  const parts = cleaned.replace(/\//gu, '\\').slice(2).split('\\').filter(Boolean);
  if (parts.length <= 2) {
    return `\\\\${parts.join('\\')}`;
  }
  const host = parts[0] ?? '';
  const share = parts[1] ?? '';
  const rest = resolveSegments(parts.slice(2));
  return rest.length > 0 ? `\\\\${host}\\${share}\\${rest.join('\\')}` : `\\\\${host}\\${share}`;
}

function normalizeWindowsDrive(cleaned: string): string {
  const drive = `${cleaned.slice(0, 1).toUpperCase()}:`;
  const rest = cleaned.slice(2).replace(/\//gu, '\\');
  const segments = resolveSegments(rest.split('\\'));
  return segments.length > 0 ? `${drive}\\${segments.join('\\')}` : `${drive}\\`;
}

function normalizeTildePath(cleaned: string): string {
  if (cleaned === '~') {
    return '~';
  }
  const sep =
    cleaned.startsWith('~\\') || (cleaned.includes('\\') && !cleaned.includes('/')) ? '\\' : '/';
  const segments = resolveSegments(cleaned.slice(2).split(/[/\\]+/u));
  return segments.length > 0 ? `~${sep}${segments.join(sep)}` : '~';
}

// Normalize a repository or directory path cross-platform:
// trims whitespace/quotes, resolves dot segments, strips trailing separators
// (except roots like "/" or "C:\\"), and canonicalizes Windows drive/UNC slashes.
export function normalizeRepoPath(raw: string): string {
  const cleaned = stripQuotedPath(raw);
  if (cleaned === '') {
    return '';
  }
  if (WINDOWS_UNC_RE.test(cleaned)) {
    return normalizeWindowsUnc(cleaned);
  }
  if (WINDOWS_DRIVE_RE.test(cleaned)) {
    return normalizeWindowsDrive(cleaned);
  }
  if (TILDE_PATH_RE.test(cleaned)) {
    return normalizeTildePath(cleaned);
  }
  if (cleaned.startsWith('/')) {
    const segments = resolveSegments(cleaned.split('/'));
    return segments.length > 0 ? `/${segments.join('/')}` : '/';
  }
  const sep = cleaned.includes('\\') && !cleaned.includes('/') ? '\\' : '/';
  const segments = resolveSegments(cleaned.split(/[/\\]+/u));
  return segments.join(sep);
}

export function isWindowsStylePath(path: string): boolean {
  return WINDOWS_DRIVE_RE.test(path) || path.startsWith('\\\\');
}

// Cross-platform equality key matching Go's repopath.NormalizeKey semantics
// (case-insensitive for Windows drive/UNC paths, case-sensitive for POSIX).
export function repoPathKey(raw: string): string {
  const normalized = normalizeRepoPath(raw);
  if (normalized === '') {
    return '';
  }
  return isWindowsStylePath(normalized) ? normalized.toLowerCase() : normalized;
}

export function pathSeparatorFor(raw: string): string {
  const trimmed = stripQuotedPath(raw);
  if (isWindowsStylePath(trimmed) || (trimmed.includes('\\') && !trimmed.includes('/'))) {
    return '\\';
  }
  return '/';
}

export function appendPathSeparator(raw: string): string {
  const normalized = normalizeRepoPath(raw);
  if (normalized === '') {
    return '';
  }
  const sep = pathSeparatorFor(normalized);
  if (normalized.endsWith('/') || normalized.endsWith('\\')) {
    return normalized;
  }
  return `${normalized}${sep}`;
}

export function parentOf(rawPath: string): string {
  const path = normalizeRepoPath(rawPath);
  if (path === '' || path === '/' || WINDOWS_DRIVE_ROOT_RE.test(path)) {
    return '';
  }
  const idx = Math.max(path.lastIndexOf('/'), path.lastIndexOf('\\'));
  if (idx < 0) {
    return '';
  }
  if (idx === 0) {
    return path.startsWith('/') ? '/' : '';
  }
  const rawParent = path.slice(0, idx);
  if (WINDOWS_DRIVE_BARE_RE.test(rawParent)) {
    return `${rawParent}\\`;
  }
  return rawParent;
}

export function shortName(rawPath: string): string {
  const path = normalizeRepoPath(rawPath);
  if (path === '' || path === '/' || WINDOWS_DRIVE_ROOT_RE.test(path)) {
    return path;
  }
  const idx = Math.max(path.lastIndexOf('/'), path.lastIndexOf('\\'));
  const name = idx < 0 ? path : path.slice(idx + 1);
  return name === '' ? path : name;
}

export function toRecentRepo(rawPath: string): RecentRepo {
  const path = normalizeRepoPath(rawPath);
  return {
    name: shortName(path),
    parent: parentOf(path),
    path,
  };
}

export type PathDisplayStyle = 'unix' | 'native';

// Format a normalized path for display only, defaulting to Unix-style forward slashes
// (e.g. "C:\Arbeit\fabrik" -> "C:/Arbeit/fabrik") while leaving canonical OS paths intact.
export function formatDisplayPath(raw: string, style: PathDisplayStyle = 'unix'): string {
  const normalized = normalizeRepoPath(raw);
  if (normalized === '') {
    return '';
  }
  if (style === 'native') {
    return normalized;
  }
  return normalized.replaceAll('\\', '/');
}

// Disambiguate duplicate project names like the egui tab strip:
// "name" unless another tab shares it, then "name — parent".
export function tabLabel(
  paths: readonly string[],
  rawPath: string,
  displayStyle: PathDisplayStyle = 'unix',
): string {
  const path = normalizeRepoPath(rawPath);
  const name = shortName(path);
  const duplicate = paths.filter((p) => shortName(p) === name).length > 1;
  if (duplicate) {
    const parent = parentOf(path);
    return parent !== '' ? `${name} — ${formatDisplayPath(parent, displayStyle)}` : name;
  }
  return name;
}
