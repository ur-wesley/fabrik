import { tokenizeMentions, type DraftTokenKind } from './composer-mention-tokens';

export type MdKind =
  | 'bold'
  | 'italic'
  | 'strike'
  | 'code'
  | 'codeFence'
  | 'heading'
  | 'quote'
  | 'listMarker'
  | 'link'
  | 'linkUrl'
  | 'marker';

export type DraftSpan = {
  readonly text: string;
  readonly md: ReadonlySet<MdKind>;
  readonly mention: DraftTokenKind | null;
};

type Segment = { readonly text: string; readonly md: ReadonlySet<MdKind> };
type InlineMatch = { readonly segments: readonly Segment[]; readonly length: number };
type LinePrefix = {
  readonly segments: readonly Segment[];
  readonly rest: string;
  readonly base: ReadonlySet<MdKind>;
};

const HEADING = /^#{1,6} /u;
const QUOTE = /^(\s*)(>) /u;
const LIST_MARKER = /^(\s*)([-*+]|\d+[.)])(\s+)/u;
const TASK_BOX = /^\[[ xX]\]\s+/u;
const FENCE_OPEN = /^\s*```/u;
const FENCE_CLOSE = /^\s*```\s*$/u;
const LINK = /\[([^\]\n]+)\]\(([^()\s]+)\)/uy;
const LINE_ENDING = /\r?\n$/u;
const WORD_CHAR = /[\p{L}\p{N}]/u;
const WHITESPACE = /\s/u;

function seg(text: string, kinds: Iterable<MdKind>): Segment {
  return { text, md: new Set(kinds) };
}

function withKinds(base: ReadonlySet<MdKind>, ...extra: MdKind[]): MdKind[] {
  return [...base, ...extra];
}

function isCodeKind(md: ReadonlySet<MdKind>): boolean {
  return md.has('code') || md.has('codeFence');
}

function sameKinds(a: ReadonlySet<MdKind>, b: ReadonlySet<MdKind>): boolean {
  if (a.size !== b.size) {
    return false;
  }
  for (const kind of a) {
    if (!b.has(kind)) {
      return false;
    }
  }
  return true;
}

/** Literal text that is not a markdown construct (unclosed delimiters, empty spans). */
function literal(
  text: string,
  index: number,
  length: number,
  base: ReadonlySet<MdKind>,
): InlineMatch {
  return { segments: [seg(text.slice(index, index + length), base)], length };
}

function isWordChar(char: string): boolean {
  return WORD_CHAR.test(char);
}

/** A closing delimiter must follow non-whitespace and form an exact run of its character. */
function isCloser(text: string, index: number, size: number): boolean {
  const char = text.charAt(index);
  const before = text.charAt(index - 1);
  const after = text.charAt(index + size);
  if (WHITESPACE.test(before) || before === char || after === char) {
    return false;
  }
  return !(char === '_' && isWordChar(after));
}

/** Returns the index of the closing delimiter, or -1 when the opener is not valid. */
function findCloser(text: string, index: number, size: number): number {
  const char = text.charAt(index);
  const contentStart = index + size;
  if (contentStart >= text.length || WHITESPACE.test(text.charAt(contentStart))) {
    return -1;
  }
  if (char === '_' && isWordChar(text.charAt(index - 1))) {
    return -1;
  }
  const delimiter = char.repeat(size);
  for (
    let candidate = text.indexOf(delimiter, contentStart + 1);
    candidate !== -1;
    candidate = text.indexOf(delimiter, candidate + 1)
  ) {
    if (isCloser(text, candidate, size)) {
      return candidate;
    }
  }
  return -1;
}

type Wrapper = { readonly kind: MdKind; readonly size: number };

const BOLD: Wrapper = { kind: 'bold', size: 2 };
const STRIKE: Wrapper = { kind: 'strike', size: 2 };
const ITALIC: Wrapper = { kind: 'italic', size: 1 };

function matchWrapped(
  text: string,
  index: number,
  wrapper: Wrapper,
  base: ReadonlySet<MdKind>,
): InlineMatch {
  const { kind, size } = wrapper;
  const close = findCloser(text, index, size);
  if (close === -1) {
    return literal(text, index, size, base);
  }
  const delimiter = withKinds(base, kind, 'marker');
  const inner = text.slice(index + size, close);
  return {
    segments: [
      seg(text.slice(index, index + size), delimiter),
      ...parseInline(inner, new Set(withKinds(base, kind))),
      seg(text.slice(close, close + size), delimiter),
    ],
    length: close + size - index,
  };
}

function matchDelimited(
  text: string,
  index: number,
  base: ReadonlySet<MdKind>,
): InlineMatch | null {
  const char = text.charAt(index);
  const isDouble = text.startsWith(char + char, index);
  if (char === '~') {
    return isDouble ? matchWrapped(text, index, STRIKE, base) : null;
  }
  return matchWrapped(text, index, isDouble ? BOLD : ITALIC, base);
}

/** Inline code: the content is never parsed further. */
function matchCode(text: string, index: number, base: ReadonlySet<MdKind>): InlineMatch {
  let size = 0;
  while (text.charAt(index + size) === '`') {
    size += 1;
  }
  const ticks = '`'.repeat(size);
  const closing = new RegExp(`(?<!\`)${ticks}(?!\`)`, 'gu');
  closing.lastIndex = index + size;
  const close = closing.exec(text);
  if (close === null) {
    return literal(text, index, size, base);
  }
  const delimiter = withKinds(base, 'code', 'marker');
  return {
    segments: [
      seg(ticks, delimiter),
      seg(text.slice(index + size, close.index), withKinds(base, 'code')),
      seg(ticks, delimiter),
    ],
    length: close.index + size - index,
  };
}

function matchLink(text: string, index: number, base: ReadonlySet<MdKind>): InlineMatch | null {
  LINK.lastIndex = index;
  const match = LINK.exec(text);
  if (match === null) {
    return null;
  }
  const whole = match[0];
  const label = match[1] ?? '';
  const url = match[2] ?? '';
  const bracket = withKinds(base, 'marker');
  return {
    segments: [
      seg('[', bracket),
      ...parseInline(label, new Set(withKinds(base, 'link'))),
      seg(']', bracket),
      seg(`(${url})`, withKinds(base, 'linkUrl', 'marker')),
    ],
    length: whole.length,
  };
}

function matchInlineAt(text: string, index: number, base: ReadonlySet<MdKind>): InlineMatch | null {
  switch (text.charAt(index)) {
    case '`':
      return matchCode(text, index, base);
    case '[':
      return matchLink(text, index, base);
    case '*':
    case '_':
    case '~':
      return matchDelimited(text, index, base);
    default:
      return null;
  }
}

/** Parses inline markdown within one line. Never called with a line break inside `text`. */
function parseInline(text: string, base: ReadonlySet<MdKind>): Segment[] {
  const out: Segment[] = [];
  let plain = '';
  let index = 0;
  while (index < text.length) {
    const match = matchInlineAt(text, index, base);
    if (match === null) {
      plain += text.charAt(index);
      index += 1;
      continue;
    }
    if (plain !== '') {
      out.push(seg(plain, base));
      plain = '';
    }
    out.push(...match.segments);
    index += match.length;
  }
  if (plain !== '') {
    out.push(seg(plain, base));
  }
  return out;
}

/** Splits block-level markers (heading, blockquote, list) off the start of a line. */
function splitLinePrefix(body: string): LinePrefix {
  const heading = HEADING.exec(body)?.[0] ?? null;
  if (heading !== null) {
    return {
      segments: [seg(heading, ['heading', 'marker'])],
      rest: body.slice(heading.length),
      base: new Set<MdKind>(['heading']),
    };
  }

  const base = new Set<MdKind>();
  const segments: Segment[] = [];
  let rest = body;

  const quote = QUOTE.exec(rest);
  if (quote !== null) {
    base.add('quote');
    segments.push(
      seg(quote[1] ?? '', base),
      seg(quote[2] ?? '', withKinds(base, 'marker')),
      seg(' ', base),
    );
    rest = rest.slice(quote[0].length);
  }

  const list = LIST_MARKER.exec(rest);
  if (list !== null) {
    segments.push(
      seg(list[1] ?? '', base),
      seg(list[2] ?? '', ['listMarker']),
      seg(list[3] ?? '', base),
    );
    rest = rest.slice(list[0].length);
    const task = TASK_BOX.exec(rest)?.[0] ?? null;
    if (task !== null) {
      segments.push(seg(task, ['listMarker']));
      rest = rest.slice(task.length);
    }
  }
  return { segments, rest, base };
}

function lineSegments(body: string): Segment[] {
  const prefix = splitLinePrefix(body);
  return [...prefix.segments, ...parseInline(prefix.rest, prefix.base)];
}

/** Line pass: fenced code blocks are opaque, every other line gets block and inline parsing. */
function segmentDraft(draft: string): Segment[] {
  const out: Segment[] = [];
  let inFence = false;
  for (const line of draft.split(/(?<=\n)/u)) {
    const ending = LINE_ENDING.exec(line)?.[0] ?? '';
    const body = line.slice(0, line.length - ending.length);
    if (inFence) {
      out.push(seg(line, ['codeFence']));
      inFence = !FENCE_CLOSE.test(body);
    } else if (FENCE_OPEN.test(body)) {
      out.push(seg(line, ['codeFence']));
      inFence = true;
    } else {
      out.push(...lineSegments(body), seg(ending, []));
    }
  }
  return out;
}

/** Maps every code unit of the draft to its mention kind (null when plain). */
function mentionMap(draft: string, knownPaths?: ReadonlySet<string>): (DraftTokenKind | null)[] {
  const map: (DraftTokenKind | null)[] = Array.from({ length: draft.length }, () => null);
  let offset = 0;
  for (const token of tokenizeMentions(draft, knownPaths)) {
    if (token.kind !== null) {
      map.fill(token.kind, offset, offset + token.text.length);
    }
    offset += token.text.length;
  }
  return map;
}

/** Splits a segment at mention boundaries. Code segments never carry mentions. */
function splitByMention(
  segment: Segment,
  offset: number,
  mentions: readonly (DraftTokenKind | null)[],
): DraftSpan[] {
  const isCode = isCodeKind(segment.md);
  const mentionAt = (position: number): DraftTokenKind | null =>
    isCode ? null : (mentions[position] ?? null);
  const out: DraftSpan[] = [];
  let start = 0;
  while (start < segment.text.length) {
    const mention = mentionAt(offset + start);
    let end = start + 1;
    while (end < segment.text.length && mentionAt(offset + end) === mention) {
      end += 1;
    }
    out.push({ text: segment.text.slice(start, end), md: segment.md, mention });
    start = end;
  }
  return out;
}

function mergeSpans(spans: readonly DraftSpan[]): DraftSpan[] {
  const out: DraftSpan[] = [];
  for (const span of spans) {
    const last = out[out.length - 1];
    if (last !== undefined && last.mention === span.mention && sameKinds(last.md, span.md)) {
      out[out.length - 1] = { text: last.text + span.text, md: last.md, mention: last.mention };
    } else {
      out.push(span);
    }
  }
  return out;
}

function plainMentionSpans(draft: string, knownPaths?: ReadonlySet<string>): DraftSpan[] {
  return tokenizeMentions(draft, knownPaths).map((token) => ({
    text: token.text,
    md: new Set<MdKind>(),
    mention: token.kind,
  }));
}

/**
 * Splits a composer draft into styled spans. Concatenating every span's `text`
 * always reproduces `draft` exactly, including CRLF line endings.
 * With `markdown: false` only mention information is produced.
 */
export function tokenizeDraft(
  draft: string,
  knownPaths?: ReadonlySet<string>,
  opts?: { markdown?: boolean },
): readonly DraftSpan[] {
  if (opts?.markdown === false) {
    return plainMentionSpans(draft, knownPaths);
  }
  const mentions = mentionMap(draft, knownPaths);
  const spans: DraftSpan[] = [];
  let offset = 0;
  for (const segment of segmentDraft(draft)) {
    spans.push(...splitByMention(segment, offset, mentions));
    offset += segment.text.length;
  }
  return mergeSpans(spans);
}
