/**
 * Unified-diff model for the git workbench: splits `git diff` output into files
 * and hunks and rebuilds a single-hunk patch that `git apply` accepts, so one
 * hunk can be staged, unstaged or discarded through ApplyPatch.
 */

export interface GitDiffHunk {
  /** The `@@ -a,b +c,d @@ …` line. */
  readonly header: string;
  /** Body lines (` `, `+`, `-` and `\ No newline at end of file`). */
  readonly lines: readonly string[];
  readonly additions: number;
  readonly deletions: number;
}

export interface GitDiffFile {
  /** Repo-relative path on the new side (old side for deletions). */
  readonly path: string;
  /** Header lines from `diff --git` up to (not including) the first hunk. */
  readonly header: readonly string[];
  readonly hunks: readonly GitDiffHunk[];
  readonly binary: boolean;
}

function unquoteGitPath(raw: string): string {
  const trimmed = raw.trim();
  if (trimmed.length >= 2 && trimmed.startsWith('"') && trimmed.endsWith('"')) {
    return trimmed.slice(1, -1).replace(/\\(["\\])/g, '$1');
  }
  return trimmed;
}

function stripSidePrefix(raw: string): string | null {
  const p = unquoteGitPath(raw.replace(/\t.*$/, ''));
  if (p === '/dev/null') {
    return null;
  }
  return p.replace(/^[ab]\//, '');
}

function pathFromDiffGitLine(line: string): string {
  // `diff --git a/x b/x`: with identical sides the path is the second half.
  const rest = line.slice('diff --git '.length);
  const idx = rest.indexOf(' b/');
  return idx >= 0 ? unquoteGitPath(rest.slice(idx + 3)) : unquoteGitPath(rest);
}

function resolvePath(header: readonly string[]): string {
  let oldPath: string | null = null;
  let newPath: string | null = null;
  for (const line of header) {
    if (line.startsWith('--- ')) {
      oldPath = stripSidePrefix(line.slice(4));
    } else if (line.startsWith('+++ ')) {
      newPath = stripSidePrefix(line.slice(4));
    } else if (line.startsWith('rename to ')) {
      newPath = unquoteGitPath(line.slice('rename to '.length));
    }
  }
  return newPath ?? oldPath ?? pathFromDiffGitLine(header[0] ?? '');
}

function countHunk(lines: readonly string[]): { additions: number; deletions: number } {
  let additions = 0;
  let deletions = 0;
  for (const l of lines) {
    if (l.startsWith('+')) {
      additions++;
    } else if (l.startsWith('-')) {
      deletions++;
    }
  }
  return { additions, deletions };
}

/** Parses `git diff` output into files with their hunks. */
export function parseUnifiedDiff(raw: string): GitDiffFile[] {
  const files: GitDiffFile[] = [];
  if (raw.trim() === '') {
    return files;
  }
  const lines = raw.split('\n');
  let header: string[] = [];
  let hunks: GitDiffHunk[] = [];
  let hunkHeader: string | null = null;
  let hunkLines: string[] = [];
  let inFile = false;

  const flushHunk = (): void => {
    if (hunkHeader !== null) {
      hunks.push({ header: hunkHeader, lines: hunkLines, ...countHunk(hunkLines) });
    }
    hunkHeader = null;
    hunkLines = [];
  };
  const flushFile = (): void => {
    flushHunk();
    if (inFile) {
      files.push({
        path: resolvePath(header),
        header,
        hunks,
        binary: header.some((l) => l.startsWith('Binary files ') || l === 'GIT binary patch'),
      });
    }
    header = [];
    hunks = [];
  };

  for (const line of lines) {
    if (line.startsWith('diff --git ')) {
      flushFile();
      inFile = true;
      header.push(line);
      continue;
    }
    if (!inFile) {
      continue;
    }
    if (line.startsWith('@@')) {
      flushHunk();
      hunkHeader = line;
      continue;
    }
    if (hunkHeader !== null) {
      if (line === '' || /^[ +\-\\]/.test(line)) {
        hunkLines.push(line);
      }
      continue;
    }
    header.push(line);
  }
  flushFile();

  // A trailing empty line from the final newline is not part of the hunk.
  return files.map((f) => ({
    ...f,
    hunks: f.hunks.map((h) => {
      const body = [...h.lines];
      while (body.length > 0 && body[body.length - 1] === '') {
        body.pop();
      }
      return { ...h, lines: body };
    }),
  }));
}

/** Builds a patch holding only `hunk` of `file`, ready for `git apply`. */
export function buildHunkPatch(file: GitDiffFile, hunk: GitDiffHunk): string {
  return `${[...file.header, hunk.header, ...hunk.lines].join('\n')}\n`;
}

/** Finds the diff entry for a repo-relative path. */
export function findDiffFile(files: readonly GitDiffFile[], path: string): GitDiffFile | undefined {
  return files.find((f) => f.path === path);
}
