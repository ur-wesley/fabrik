import type { BadgeVariant } from '../components/ui/badge';
import type { CanvasArtifactEvent } from '../types/canvas';

/**
 * The reviewable deliverable kinds a chat turn can record. Shared by the chat artifact
 * taxonomy and the turn artifact card so both agree on icon, label, badge and path rules.
 */
export type ArtifactKind =
  | 'plan'
  | 'walkthrough'
  | 'doc'
  | 'diagram'
  | 'widget'
  | 'media'
  | 'data'
  | 'file';

const ARTIFACT_KINDS: readonly ArtifactKind[] = [
  'plan',
  'walkthrough',
  'doc',
  'diagram',
  'widget',
  'media',
  'data',
  'file',
];

export function isArtifactKind(value: string): value is ArtifactKind {
  return (ARTIFACT_KINDS as readonly string[]).includes(value);
}

export function normalizeArtifactKind(raw: string | undefined | null): ArtifactKind {
  const clean = (raw ?? '').trim().toLowerCase();
  return clean !== '' && isArtifactKind(clean) ? clean : 'file';
}

export function normalizeArtifactPath(raw: string): string {
  return raw.trim().replace(/\\/gu, '/');
}

export function artifactBaseName(raw: string): string {
  const norm = normalizeArtifactPath(raw);
  const idx = norm.lastIndexOf('/');
  const base = idx >= 0 ? norm.slice(idx + 1) : norm;
  return base.toLowerCase();
}

const PLAN_DIR_RE = /(^|\/)plans?\/.*\.md$/u;
const PLAN_NAME_RE = /.*(plan|spec|rfc|adr)[^/]*\.md$/u;
const WALKTHROUGH_RE = /.*walkthrough[^/]*\.md$/u;
const DOC_DIR_RE = /(^|\/)docs?\/.*\.md$/u;
const REPORT_NAME_RE = /.*(report|audit|review)[^/]*\.md$/u;

const ARTIFACT_DATA_DIRS: ReadonlySet<string> = new Set([
  'artifact',
  'artifacts',
  'report',
  'reports',
  'output',
  'outputs',
  'scratch',
  'export',
  'exports',
]);

const ARTIFACT_CONFIG_BASES: ReadonlySet<string> = new Set([
  'package.json',
  'package-lock.json',
  'jsconfig.json',
  'go.mod',
  'go.sum',
  'cargo.toml',
  'cargo.lock',
  'pyproject.toml',
  'setup.cfg',
  'gemfile',
  'gemfile.lock',
  'composer.json',
  'composer.lock',
  'pom.xml',
  'build.gradle',
  'build.gradle.kts',
]);

function isArtifactConfigBase(base: string): boolean {
  if (ARTIFACT_CONFIG_BASES.has(base)) {
    return true;
  }
  if (base.startsWith('tsconfig.') && base.endsWith('.json')) {
    return true;
  }
  if (base.endsWith('.lock') || base.endsWith('.lockb')) {
    return true;
  }
  return false;
}

function isArtifactDocBase(base: string): boolean {
  return (
    base === 'readme.md' ||
    base === 'design.md' ||
    base === 'changelog.md' ||
    base === 'changes.md' ||
    base === 'prd.md' ||
    base === 'idea.md' ||
    base === 'stack.md' ||
    base === 'brand.md'
  );
}

/**
 * The backend's path heuristics for live artifacts. `''` means "not a reviewable artifact".
 */
export function classifyArtifactPath(
  rawPath: string,
  meta: CanvasArtifactEvent | null,
): ArtifactKind | '' {
  const norm = normalizeArtifactPath(rawPath).toLowerCase();
  if (norm === '') {
    return '';
  }
  const slashIdx = norm.lastIndexOf('/');
  const base = slashIdx >= 0 ? norm.slice(slashIdx + 1) : norm;
  const dotIdx = base.lastIndexOf('.');
  const ext = dotIdx >= 0 ? base.slice(dotIdx) : '';
  const isMD = ext === '.md' || ext === '.mdx';

  if (
    isMD &&
    (norm.includes('.fabrik/specs/') ||
      PLAN_DIR_RE.test(norm) ||
      PLAN_NAME_RE.test(base) ||
      norm.includes('/.claude/plans/') ||
      norm.includes('/.cursor/plans/'))
  ) {
    return 'plan';
  }
  if (meta !== null && meta.request_feedback === true) {
    return 'plan';
  }

  if (isMD && WALKTHROUGH_RE.test(base)) {
    return 'walkthrough';
  }
  if (meta !== null && meta.user_facing === true && isMD && base.includes('summary')) {
    return 'walkthrough';
  }

  switch (ext) {
    case '.png':
    case '.jpg':
    case '.jpeg':
    case '.webp':
    case '.gif':
    case '.svg':
    case '.pdf':
      return 'media';
    default:
      break;
  }

  switch (ext) {
    case '.csv':
    case '.tsv':
    case '.json':
    case '.jsonl':
      if (isArtifactConfigBase(base)) {
        return '';
      }
      if (meta !== null && meta.user_facing === true) {
        return 'data';
      }
      {
        const segs = norm.split('/');
        for (let i = 0; i < segs.length - 1; i += 1) {
          const seg = segs[i] ?? '';
          if (ARTIFACT_DATA_DIRS.has(seg)) {
            return 'data';
          }
        }
      }
      return '';
    default:
      break;
  }

  if (
    isMD &&
    (norm.includes('.fabrik/docs/') ||
      norm.includes('.fabrik/wiki/') ||
      DOC_DIR_RE.test(norm) ||
      isArtifactDocBase(base) ||
      REPORT_NAME_RE.test(base))
  ) {
    return 'doc';
  }
  if (meta !== null && meta.user_facing === true && isMD) {
    return 'doc';
  }

  if (meta !== null && meta.user_facing === true) {
    if (isArtifactConfigBase(base)) {
      return '';
    }
    return 'file';
  }
  return '';
}

export function artifactKindIcon(kind: string): string {
  switch (kind.trim().toLowerCase()) {
    case 'plan':
      return 'i-mdi-file-document-edit-outline';
    case 'walkthrough':
      return 'i-mdi-map-marker-path';
    case 'doc':
      return 'i-mdi-book-open-page-variant-outline';
    case 'diagram':
      return 'i-mdi-graph-outline';
    case 'widget':
      return 'i-mdi-widgets-outline';
    case 'media':
      return 'i-mdi-image-outline';
    case 'data':
      return 'i-mdi-table';
    case 'file':
    default:
      return 'i-mdi-file-outline';
  }
}

export function artifactKindLabel(kind: string): string {
  switch (kind.trim().toLowerCase()) {
    case 'plan':
      return 'Plan';
    case 'walkthrough':
      return 'Walkthrough';
    case 'doc':
      return 'Doc';
    case 'diagram':
      return 'Diagram';
    case 'widget':
      return 'Widget';
    case 'media':
      return 'Media';
    case 'data':
      return 'Data';
    case 'file':
    default:
      return 'File';
  }
}

export function artifactKindBadgeVariant(kind: string): BadgeVariant {
  switch (kind.trim().toLowerCase()) {
    case 'plan':
      return 'info';
    case 'walkthrough':
      return 'success';
    case 'doc':
      return 'neutral';
    case 'diagram':
      return 'purple';
    case 'widget':
      return 'purple';
    case 'media':
      return 'purple';
    case 'data':
      return 'neutral';
    case 'file':
    default:
      return 'neutral';
  }
}
