export interface HighlightRange {
  readonly start: number;
  readonly end: number;
  readonly match: boolean;
}

export function tokenizeQuery(query: string): readonly string[] {
  const clean = query.trim().toLowerCase();
  if (clean === '') {
    return [];
  }
  const seen = new Set<string>();
  const tokens: string[] = [];
  for (const part of clean.split(/\s+/u)) {
    if (part !== '' && !seen.has(part)) {
      seen.add(part);
      tokens.push(part);
    }
  }
  return tokens;
}

export function findHighlightRanges(text: string, query: string): readonly HighlightRange[] {
  if (text === '') {
    return [];
  }
  const clean = query.trim().toLowerCase();
  const baseTokens = tokenizeQuery(query);
  if (baseTokens.length === 0) {
    return [{ start: 0, end: text.length, match: false }];
  }
  const candidates = baseTokens.length > 1 && clean !== '' ? [clean, ...baseTokens] : baseTokens;
  const tokens = [...new Set(candidates)].toSorted((a, b) => b.length - a.length);

  const lower = text.toLowerCase();
  const spans: { start: number; end: number }[] = [];
  for (const token of tokens) {
    let idx = lower.indexOf(token);
    while (idx !== -1) {
      spans.push({ start: idx, end: idx + token.length });
      idx = lower.indexOf(token, idx + token.length);
    }
  }

  if (spans.length === 0) {
    return [{ start: 0, end: text.length, match: false }];
  }

  const sorted = spans.toSorted((a, b) => a.start - b.start || b.end - a.end);
  const merged: { start: number; end: number }[] = [];
  for (const span of sorted) {
    const prev = merged.at(-1);
    if (prev !== undefined && span.start <= prev.end) {
      prev.end = Math.max(prev.end, span.end);
    } else {
      merged.push({ start: span.start, end: span.end });
    }
  }

  const out: HighlightRange[] = [];
  let cursor = 0;
  for (const span of merged) {
    if (span.start > cursor) {
      out.push({ start: cursor, end: span.start, match: false });
    }
    out.push({ start: span.start, end: span.end, match: true });
    cursor = span.end;
  }
  if (cursor < text.length) {
    out.push({ start: cursor, end: text.length, match: false });
  }
  return out;
}
