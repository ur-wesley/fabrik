export type ListEditKey = 'newline' | 'indent' | 'outdent';

export type ListEdit = {
  /** Range in the ORIGINAL draft to replace (UTF-16 indices). */
  readonly start: number;
  readonly end: number;
  readonly text: string;
  /** Caret position in the RESULTING draft. */
  readonly caret: number;
};

type Line = { readonly text: string; readonly eol: string };
type Position = { readonly line: number; readonly col: number };
type Outcome = { readonly lines: Line[]; readonly caret: Position };

type ParsedLine = {
  readonly indent: string;
  readonly marker: string;
  readonly spacing: string;
  readonly task: string;
  readonly content: string;
  readonly quote: boolean;
};

type Ordinal = { readonly number: number; readonly delimiter: string };

/** The line being edited and the selection offsets inside it. */
type Target = {
  readonly index: number;
  readonly parsed: ParsedLine;
  readonly startCol: number;
  readonly endCol: number;
};

/** Renumbers same-indent ordered siblings in a block starting at `from`. */
type Renumber = {
  readonly from: number;
  readonly width: number;
  readonly delimiter: string;
  readonly first: number;
};

const LIST_ITEM_PATTERN = /^(\s*)([-*+]|\d+[.)])(\s+)(\[[ xX]\](?:\s+|$))?(.*)$/u;
const QUOTE_PATTERN = /^(\s*)(>)(\s?)(.*)$/u;
const ORDERED_MARKER_PATTERN = /^(\d+)([.)])$/u;
const FENCE_PATTERN = /^\s*```/u;
const INDENT_UNIT = '  ';
const TASK_UNCHECKED = '[ ] ';

function parseLine(text: string): ParsedLine | null {
  const item = LIST_ITEM_PATTERN.exec(text);
  if (item !== null) {
    return {
      indent: item[1] ?? '',
      marker: item[2] ?? '',
      spacing: item[3] ?? '',
      task: item[4] ?? '',
      content: item[5] ?? '',
      quote: false,
    };
  }
  const quote = QUOTE_PATTERN.exec(text);
  if (quote === null) {
    return null;
  }
  return {
    indent: quote[1] ?? '',
    marker: '>',
    spacing: quote[3] ?? '',
    task: '',
    content: quote[4] ?? '',
    quote: true,
  };
}

function render(line: ParsedLine): string {
  return line.indent + line.marker + line.spacing + line.task + line.content;
}

function prefixLength(line: ParsedLine): number {
  return line.indent.length + line.marker.length + line.spacing.length + line.task.length;
}

function ordinal(line: ParsedLine | null): Ordinal | null {
  if (line === null || line.quote) {
    return null;
  }
  const match = ORDERED_MARKER_PATTERN.exec(line.marker);
  if (match === null) {
    return null;
  }
  return { number: Number(match[1]), delimiter: match[2] ?? '.' };
}

function indentWidth(text: string): number {
  return text.length - text.trimStart().length;
}

function isBlank(text: string): boolean {
  return text.trim() === '';
}

function splitLines(draft: string): Line[] {
  const lines: Line[] = [];
  let cursor = 0;
  let lf = draft.indexOf('\n');
  while (lf !== -1) {
    const crlf = lf > cursor && draft[lf - 1] === '\r';
    lines.push({
      text: draft.slice(cursor, crlf ? lf - 1 : lf),
      eol: crlf ? '\r\n' : '\n',
    });
    cursor = lf + 1;
    lf = draft.indexOf('\n', cursor);
  }
  lines.push({ text: draft.slice(cursor), eol: '' });
  return lines;
}

function lineStarts(lines: readonly Line[]): number[] {
  const starts: number[] = [];
  let offset = 0;
  for (const line of lines) {
    starts.push(offset);
    offset += line.text.length + line.eol.length;
  }
  return starts;
}

/** Index of the line that contains `position` (a position on a line break belongs to that line). */
function lineAt(starts: readonly number[], position: number): number {
  let index = 0;
  for (let cursor = 0; cursor < starts.length; cursor += 1) {
    if ((starts[cursor] ?? 0) <= position) {
      index = cursor;
    } else {
      break;
    }
  }
  return index;
}

function offsetOf(lines: readonly Line[], position: Position): number {
  let offset = 0;
  for (let cursor = 0; cursor < position.line; cursor += 1) {
    const line = lines[cursor];
    offset += (line?.text.length ?? 0) + (line?.eol.length ?? 0);
  }
  return offset + position.col;
}

function isInsideFence(lines: readonly Line[], index: number): boolean {
  let open = false;
  for (let cursor = 0; cursor < index; cursor += 1) {
    if (FENCE_PATTERN.test(lines[cursor]?.text ?? '')) {
      open = !open;
    }
  }
  return open;
}

/** Number of the nearest same-indent ordered sibling above `index`, or 0 when there is none. */
function previousNumber(
  lines: readonly Line[],
  index: number,
  width: number,
  delimiter: string,
): number {
  for (let cursor = index - 1; cursor >= 0; cursor -= 1) {
    const text = lines[cursor]?.text ?? '';
    if (isBlank(text)) {
      return 0;
    }
    const indent = indentWidth(text);
    if (indent > width) {
      continue;
    }
    const sibling = ordinal(parseLine(text));
    return indent === width && sibling !== null && sibling.delimiter === delimiter
      ? sibling.number
      : 0;
  }
  return 0;
}

/**
 * Renumbers consecutive same-indent ordered items starting at `from`.
 * Deeper lines are skipped; a blank line, a shallower line, or any other
 * sibling kind ends the block.
 */
function renumberSiblings(lines: Line[], renumber: Renumber): void {
  const { width, delimiter } = renumber;
  let next = renumber.first;
  for (let index = renumber.from; index < lines.length; index += 1) {
    const line = lines[index];
    if (line === undefined || isBlank(line.text)) {
      return;
    }
    const indent = indentWidth(line.text);
    if (indent < width) {
      return;
    }
    if (indent > width) {
      continue;
    }
    const parsed = parseLine(line.text);
    const sibling = ordinal(parsed);
    if (parsed === null || sibling === null || sibling.delimiter !== delimiter) {
      return;
    }
    lines[index] = {
      text: render({ ...parsed, marker: `${next}${delimiter}` }),
      eol: line.eol,
    };
    next += 1;
  }
}

/** The line that follows an item when Enter continues the list. */
function continuation(parsed: ParsedLine, sibling: Ordinal | null): ParsedLine {
  if (parsed.quote) {
    return { ...parsed, spacing: ' ', task: '', content: '' };
  }
  return {
    ...parsed,
    marker: sibling === null ? parsed.marker : `${sibling.number + 1}${sibling.delimiter}`,
    task: parsed.task === '' ? '' : TASK_UNCHECKED,
    content: '',
  };
}

function exitItem(work: Line[], index: number, parsed: ParsedLine): Outcome {
  const indent = parsed.indent;
  const sibling = ordinal(parsed);
  const eol = work[index]?.eol ?? '';
  work[index] = { text: indent, eol };
  if (sibling !== null) {
    renumberSiblings(work, {
      from: index + 1,
      width: indent.length,
      delimiter: sibling.delimiter,
      first: previousNumber(work, index, indent.length, sibling.delimiter) + 1,
    });
  }
  return { lines: work, caret: { line: index, col: indent.length } };
}

function applyNewline(lines: readonly Line[], target: Target, eolStyle: string): Outcome | null {
  const { index, parsed, startCol, endCol } = target;
  if (startCol < prefixLength(parsed)) {
    return null;
  }
  const work = lines.slice();
  if (isBlank(parsed.content)) {
    return exitItem(work, index, parsed);
  }
  const line = lines[index];
  if (line === undefined) {
    return null;
  }
  const sibling = ordinal(parsed);
  const next = continuation(parsed, sibling);
  const before = line.text.slice(0, startCol);
  const after = line.text.slice(endCol).replace(/^[ \t]+/u, '');

  work[index] = { text: before, eol: eolStyle };
  work.splice(index + 1, 0, { text: render({ ...next, content: after }), eol: line.eol });
  if (sibling !== null) {
    renumberSiblings(work, {
      from: index + 2,
      width: parsed.indent.length,
      delimiter: sibling.delimiter,
      first: sibling.number + 2,
    });
  }
  return { lines: work, caret: { line: index + 1, col: prefixLength(next) } };
}

function applyIndent(lines: readonly Line[], target: Target): Outcome | null {
  const { index, parsed, startCol } = target;
  const line = lines[index];
  if (parsed.quote || line === undefined) {
    return null;
  }
  const sibling = ordinal(parsed);
  const nested: ParsedLine = {
    ...parsed,
    indent: parsed.indent + INDENT_UNIT,
    marker: sibling === null ? parsed.marker : `1${sibling.delimiter}`,
  };
  const text = render(nested);
  const oldPrefix = prefixLength(parsed);
  const newPrefix = prefixLength(nested);
  const col =
    startCol >= oldPrefix ? startCol + (newPrefix - oldPrefix) : startCol + INDENT_UNIT.length;

  const work = lines.slice();
  work[index] = { text, eol: line.eol };
  if (sibling !== null) {
    renumberSiblings(work, {
      from: index + 1,
      width: parsed.indent.length,
      delimiter: sibling.delimiter,
      first: sibling.number,
    });
  }
  return {
    lines: work,
    caret: { line: index, col: Math.min(col, text.length) },
  };
}

function applyOutdent(lines: readonly Line[], target: Target): Outcome | null {
  const { index, parsed, startCol } = target;
  const line = lines[index];
  if (parsed.quote || line === undefined || parsed.indent === '') {
    return null;
  }
  const leadingSpaces = /^ */u.exec(parsed.indent)?.[0].length ?? 0;
  const removed = parsed.indent.startsWith('\t') ? 1 : Math.min(2, leadingSpaces);
  if (removed === 0) {
    return null;
  }
  const sibling = ordinal(parsed);
  const indent = parsed.indent.slice(removed);
  const number =
    sibling === null ? 0 : previousNumber(lines, index, indent.length, sibling.delimiter) + 1;
  const outdented: ParsedLine = {
    ...parsed,
    indent,
    marker: sibling === null ? parsed.marker : `${number}${sibling.delimiter}`,
  };
  const text = render(outdented);
  const oldPrefix = prefixLength(parsed);
  const newPrefix = prefixLength(outdented);
  const col =
    startCol >= oldPrefix ? startCol + (newPrefix - oldPrefix) : Math.max(0, startCol - removed);

  const work = lines.slice();
  work[index] = { text, eol: line.eol };
  if (sibling !== null) {
    renumberSiblings(work, {
      from: index + 1,
      width: indent.length,
      delimiter: sibling.delimiter,
      first: number + 1,
    });
  }
  return {
    lines: work,
    caret: { line: index, col: Math.min(col, text.length) },
  };
}

/** Turns the rebuilt line list into a single minimal splice of the original draft. */
function toEdit(draft: string, outcome: Outcome): ListEdit {
  const next = outcome.lines.map((line) => line.text + line.eol).join('');
  const max = Math.min(draft.length, next.length);

  let prefix = 0;
  while (prefix < max && draft[prefix] === next[prefix]) {
    prefix += 1;
  }
  let suffix = 0;
  while (
    suffix < max - prefix &&
    draft[draft.length - 1 - suffix] === next[next.length - 1 - suffix]
  ) {
    suffix += 1;
  }

  return {
    start: prefix,
    end: draft.length - suffix,
    text: next.slice(prefix, next.length - suffix),
    caret: offsetOf(outcome.lines, outcome.caret),
  };
}

/**
 * Computes the edit for a list-aware key press in the composer.
 * Returns `null` when the key should fall through to the default behaviour.
 * The edit replaces a single range of the original draft so the caller can
 * apply it with `insertText` and keep native undo.
 */
export function computeListEdit(
  draft: string,
  selectionStart: number,
  selectionEnd: number,
  key: ListEditKey,
): ListEdit | null {
  const lines = splitLines(draft);
  const starts = lineStarts(lines);
  const from = Math.min(selectionStart, selectionEnd);
  const to = Math.max(selectionStart, selectionEnd);

  const index = lineAt(starts, from);
  if (lineAt(starts, to) !== index) {
    return null;
  }
  const line = lines[index];
  if (line === undefined) {
    return null;
  }
  const parsed = parseLine(line.text);
  if (parsed === null || isInsideFence(lines, index)) {
    return null;
  }

  const lineOffset = starts[index] ?? 0;
  const startCol = Math.min(from - lineOffset, line.text.length);
  const endCol = Math.min(to - lineOffset, line.text.length);
  const eolStyle = draft.includes('\r\n') ? '\r\n' : '\n';

  const target: Target = { index, parsed, startCol, endCol };
  let outcome: Outcome | null;
  if (key === 'newline') {
    outcome = applyNewline(lines, target, eolStyle);
  } else if (key === 'indent') {
    outcome = applyIndent(lines, target);
  } else {
    outcome = applyOutdent(lines, target);
  }
  return outcome === null ? null : toEdit(draft, outcome);
}
