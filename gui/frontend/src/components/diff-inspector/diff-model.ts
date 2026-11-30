import { parsePatchFiles, type FileDiffMetadata } from '@pierre/diffs';
import type { FileStat as GitDiffFileStat } from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/gitdiff/models';

export type DiffFileStatus = 'A' | 'M' | 'D' | 'R' | '?' | 'B';

export interface DiffDocumentFile {
  readonly path: string;
  readonly oldPath?: string;
  readonly dir: string;
  readonly name: string;
  readonly status: DiffFileStatus;
  readonly additions: number;
  readonly deletions: number;
  readonly binary: boolean;
  readonly staged: boolean;
  readonly hunkCount: number;
  readonly rawPatch: string;
  readonly metadata: FileDiffMetadata;
}

export interface DiffSearchMatch {
  readonly fileIndex: number;
  readonly path: string;
  readonly hunkIndex: number;
  readonly side: 'additions' | 'deletions';
  readonly lineNumber: number;
  readonly preview: string;
}

function splitPathParts(fullPath: string): { readonly dir: string; readonly name: string } {
  const clean = fullPath.trim();
  const slash = clean.lastIndexOf('/');
  if (slash < 0) {
    return { dir: '', name: clean };
  }
  return {
    dir: clean.slice(0, slash),
    name: clean.slice(slash + 1),
  };
}

function mapChangeType(type: FileDiffMetadata['type']): DiffFileStatus {
  if (type === 'new') {
    return 'A';
  }
  if (type === 'deleted') {
    return 'D';
  }
  if (type === 'rename-pure' || type === 'rename-changed') {
    return 'R';
  }
  return 'M';
}

function splitRawPatchesByFile(rawDiff: string): readonly string[] {
  const sections: string[] = [];
  let current: string[] = [];
  for (const line of rawDiff.split('\n')) {
    if (line.startsWith('diff --git ') && current.length > 0) {
      sections.push(current.join('\n'));
      current = [line];
      continue;
    }
    current.push(line);
  }
  if (current.some((l) => l.trim() !== '')) {
    sections.push(current.join('\n'));
  }
  return sections;
}

function indexRawSectionsByPath(rawDiff: string): {
  readonly byPath: ReadonlyMap<string, string>;
  readonly list: readonly string[];
} {
  const sections = splitRawPatchesByFile(rawDiff);
  const byPath = new Map<string, string>();
  for (const section of sections) {
    const nl = section.indexOf('\n');
    const firstLine = nl >= 0 ? section.slice(0, nl) : section;
    const bIdx = firstLine.lastIndexOf(' b/');
    if (bIdx >= 0) {
      const parsedPath = firstLine.slice(bIdx + 3).trim();
      if (parsedPath !== '' && !byPath.has(parsedPath)) {
        byPath.set(parsedPath, section);
      }
    }
  }
  return { byPath, list: sections };
}

function countMetadataLines(meta: FileDiffMetadata): {
  readonly additions: number;
  readonly deletions: number;
  readonly totalLines: number;
} {
  let additions = 0;
  let deletions = 0;
  let totalLines = 0;
  for (const hunk of meta.hunks) {
    additions += hunk.additionLines;
    deletions += hunk.deletionLines;
    totalLines += Math.max(hunk.additionCount, hunk.deletionCount);
  }
  return { additions, deletions, totalLines };
}

export const DIFF_FILE_HEADER_PX = 35;
const DIFF_LINE_HEIGHT_PX = 19;
const DIFF_HUNK_SEP_PX = 32;

export function estimateFileDiffHeight(
  doc: Pick<DiffDocumentFile, 'binary' | 'hunkCount' | 'metadata'>,
  collapsed: boolean,
): number {
  if (collapsed) {
    return DIFF_FILE_HEADER_PX;
  }
  if (doc.binary || doc.hunkCount === 0) {
    return DIFF_FILE_HEADER_PX + 48;
  }
  let contentRows = 0;
  for (const hunk of doc.metadata.hunks) {
    contentRows += Math.max(hunk.additionCount, hunk.deletionCount, 1);
  }
  return (
    DIFF_FILE_HEADER_PX + contentRows * DIFF_LINE_HEIGHT_PX + doc.hunkCount * DIFF_HUNK_SEP_PX + 12
  );
}

function resolveDiffFileStatus(
  binary: boolean,
  stat: GitDiffFileStat | undefined,
  metaType: FileDiffMetadata['type'],
): DiffFileStatus {
  if (binary) return 'B';
  if (
    stat !== undefined &&
    (stat.status === 'A' ||
      stat.status === 'M' ||
      stat.status === 'D' ||
      stat.status === 'R' ||
      stat.status === '?')
  ) {
    return stat.status;
  }
  return mapChangeType(metaType);
}

export function parseDiffDocuments(
  rawDiff: string,
  stats?: readonly GitDiffFileStat[],
): readonly DiffDocumentFile[] {
  const trimmed = rawDiff.trim();
  if (trimmed === '') {
    return [];
  }
  const statByPath = new Map<string, GitDiffFileStat>();
  for (const st of stats ?? []) {
    statByPath.set(st.path, st);
  }
  const rawSections = indexRawSectionsByPath(rawDiff);
  const parsed = parsePatchFiles(rawDiff, { cacheKeyPrefix: 'fabrik-diff' });
  const docs: DiffDocumentFile[] = [];
  let sectionIdx = 0;

  for (const patch of parsed) {
    for (const meta of patch.files) {
      const path = meta.name;
      const stat = statByPath.get(path);
      const rawPatch = rawSections.byPath.get(path) ?? rawSections.list[sectionIdx] ?? '';
      sectionIdx += 1;

      const counts = countMetadataLines(meta);
      const binary =
        stat?.binary === true ||
        rawPatch.includes('Binary files ') ||
        rawPatch.includes('GIT binary patch');
      const status = resolveDiffFileStatus(binary, stat, meta.type);
      const parts = splitPathParts(path);
      docs.push({
        path,
        oldPath: stat?.old_path ?? meta.prevName,
        dir: parts.dir,
        name: parts.name,
        status,
        additions: stat !== undefined && stat.additions > 0 ? stat.additions : counts.additions,
        deletions: stat !== undefined && stat.deletions > 0 ? stat.deletions : counts.deletions,
        binary,
        staged: stat?.staged === true,
        hunkCount: meta.hunks.length,
        rawPatch,
        metadata: meta,
      });
    }
  }
  return docs;
}

export function filterDiffDocuments(
  docs: readonly DiffDocumentFile[],
  query: string,
): readonly DiffDocumentFile[] {
  const q = query.trim().toLowerCase();
  if (q === '') {
    return docs;
  }
  return docs.filter(
    (doc) =>
      doc.path.toLowerCase().includes(q) ||
      (doc.oldPath !== undefined && doc.oldPath.toLowerCase().includes(q)),
  );
}

function scanLinesForMatch(opts: {
  readonly lines: readonly string[];
  readonly startOffset: number;
  readonly count: number;
  readonly lineNumberBase: number;
  readonly side: 'additions' | 'deletions';
  readonly fileIndex: number;
  readonly path: string;
  readonly hunkIndex: number;
  readonly q: string;
  readonly matches: DiffSearchMatch[];
  readonly limit: number;
}): void {
  for (let i = 0; i < opts.count; i += 1) {
    if (opts.matches.length >= opts.limit) return;
    const text = opts.lines[opts.startOffset + i] ?? '';
    if (text.toLowerCase().includes(opts.q)) {
      opts.matches.push({
        fileIndex: opts.fileIndex,
        path: opts.path,
        hunkIndex: opts.hunkIndex,
        side: opts.side,
        lineNumber: opts.lineNumberBase + i,
        preview: text.trim(),
      });
    }
  }
}

export function findDiffSearchMatches(
  docs: readonly DiffDocumentFile[],
  query: string,
  limit = 200,
): readonly DiffSearchMatch[] {
  const q = query.trim().toLowerCase();
  if (q === '') {
    return [];
  }
  const matches: DiffSearchMatch[] = [];
  docs.forEach((doc, fileIndex) => {
    if (matches.length >= limit) {
      return;
    }
    doc.metadata.hunks.forEach((hunk, hunkIndex) => {
      if (matches.length >= limit) {
        return;
      }
      for (const seg of hunk.hunkContent) {
        if (matches.length >= limit) return;
        if (seg.type === 'context') {
          scanLinesForMatch({
            lines: doc.metadata.additionLines,
            startOffset: seg.additionLineIndex,
            count: seg.lines,
            lineNumberBase: hunk.additionStart + (seg.additionLineIndex - hunk.additionLineIndex),
            side: 'additions',
            fileIndex,
            path: doc.path,
            hunkIndex,
            q,
            matches,
            limit,
          });
          continue;
        }
        scanLinesForMatch({
          lines: doc.metadata.deletionLines,
          startOffset: seg.deletionLineIndex,
          count: seg.deletions,
          lineNumberBase: hunk.deletionStart + (seg.deletionLineIndex - hunk.deletionLineIndex),
          side: 'deletions',
          fileIndex,
          path: doc.path,
          hunkIndex,
          q,
          matches,
          limit,
        });
        scanLinesForMatch({
          lines: doc.metadata.additionLines,
          startOffset: seg.additionLineIndex,
          count: seg.additions,
          lineNumberBase: hunk.additionStart + (seg.additionLineIndex - hunk.additionLineIndex),
          side: 'additions',
          fileIndex,
          path: doc.path,
          hunkIndex,
          q,
          matches,
          limit,
        });
      }
    });
  });
  return matches;
}

export function buildSingleHunkPatch(doc: DiffDocumentFile, hunkIndex: number): string {
  const lines = doc.rawPatch.split('\n');
  const headerLines: string[] = [];
  const hunkStarts: number[] = [];

  lines.forEach((line, idx) => {
    if (line.startsWith('@@')) {
      hunkStarts.push(idx);
    } else if (hunkStarts.length === 0) {
      headerLines.push(line);
    }
  });

  const start = hunkStarts[hunkIndex];
  if (start === undefined) {
    return doc.rawPatch;
  }
  const end = hunkStarts[hunkIndex + 1] ?? lines.length;
  const body = lines.slice(start, end);
  return [...headerLines, ...body].join('\n').concat('\n');
}
