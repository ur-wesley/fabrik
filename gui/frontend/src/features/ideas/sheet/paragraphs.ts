import type { IdeaParagraph } from '../../../types/ideas';

/** Blank means whitespace only: such a line separates two paragraphs. */
const BLANK_LINE = /^\s*$/u;
const PARAGRAPH_SEPARATOR = '\n\n';

export interface ParagraphSlice {
  readonly start: number;
  readonly end: number;
}

function forEachLine(
  text: string,
  visit: (line: string, start: number, end: number) => void,
): void {
  let start = 0;
  for (let i = 0; i <= text.length; i += 1) {
    const ch = text[i];
    if (i < text.length && ch !== '\n' && ch !== '\r') {
      continue;
    }
    visit(text.slice(start, i), start, i);
    if (ch === '\r' && text[i + 1] === '\n') {
      i += 1;
    }
    start = i + 1;
  }
}

/** Where each paragraph starts and ends in the raw text. */
export function paragraphSlices(text: string): readonly ParagraphSlice[] {
  const slices: ParagraphSlice[] = [];
  let start = -1;
  let end = -1;
  forEachLine(text, (line, lineStart, lineEnd) => {
    if (BLANK_LINE.test(line)) {
      if (start !== -1) {
        slices.push({ start, end });
        start = -1;
      }
      return;
    }
    if (start === -1) {
      start = lineStart;
    }
    end = lineEnd;
  });
  if (start !== -1) {
    slices.push({ start, end });
  }
  return slices;
}

/** Splits sheet text into thoughts. A blank line separates; a single newline stays inside one thought. */
export function splitParagraphs(text: string): readonly string[] {
  return paragraphSlices(text).map((slice) =>
    text.slice(slice.start, slice.end).replace(/\r\n?/gu, '\n'),
  );
}

export function joinParagraphs(bodies: readonly string[]): string {
  return bodies.join(PARAGRAPH_SEPARATOR);
}

function alignMiddle(
  replaced: readonly IdeaParagraph[],
  next: readonly string[],
  before: IdeaParagraph | undefined,
): readonly IdeaParagraph[] {
  if (next.length === 0) {
    return [];
  }
  const inherited =
    replaced.length === 0
      ? before?.private === true
      : replaced.some((paragraph) => paragraph.private);
  return next.map((body) => ({ body, private: inherited }));
}

/**
 * Carries privacy flags from the previous paragraphs to the next ones.
 * Unchanged head and tail keep their flags; replaced blocks take privacy from any replaced
 * private paragraph; a pure insertion inherits from the paragraph before it.
 */
export function alignPrivacy(
  prev: readonly IdeaParagraph[],
  next: readonly string[],
): readonly IdeaParagraph[] {
  let prefix = 0;
  while (prefix < prev.length && prefix < next.length && prev[prefix]?.body === next[prefix]) {
    prefix += 1;
  }
  const maxSuffix = Math.min(prev.length, next.length) - prefix;
  let suffix = 0;
  while (
    suffix < maxSuffix &&
    prev[prev.length - 1 - suffix]?.body === next[next.length - 1 - suffix]
  ) {
    suffix += 1;
  }
  const middle = alignMiddle(
    prev.slice(prefix, prev.length - suffix),
    next.slice(prefix, next.length - suffix),
    prev[prefix - 1],
  );
  return [...prev.slice(0, prefix), ...middle, ...prev.slice(prev.length - suffix)];
}

/** Index of the paragraph that contains the caret; a caret on the blank separator stays in the paragraph before. */
export function paragraphIndexAt(text: string, caret: number): number {
  const slices = paragraphSlices(text);
  if (slices.length === 0) {
    return 0;
  }
  const clamped = Math.max(0, Math.min(caret, text.length));
  let index = 0;
  for (let i = 0; i < slices.length; i += 1) {
    if ((slices[i]?.start ?? Infinity) <= clamped) {
      index = i;
    }
  }
  return index;
}
