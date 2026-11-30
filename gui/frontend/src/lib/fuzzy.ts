import type { RecentRepo } from '../types/workspace';

// Port of gui/src/discover.rs fuzzy scoring: case-insensitive subsequence
// match with bonuses (start, boundary, camelCase, consecutive) and penalties
// (leading/gap/length). Returns null when needle is not a subsequence.
const SCORE_PER_CHAR = 100;
const BONUS_START = 50;
const BONUS_BOUNDARY = 40;
const BONUS_CAMEL = 40;
const BONUS_CONSECUTIVE = 40;
const PENALTY_LEADING_PER_CHAR = 12;
const PENALTY_GAP_PER_CHAR = 8;
const PENALTY_LEN_PER_CHAR = 1;

const MAX_FUZZY_ITEMS = 500;

function isFuzzyBoundary(value: string): boolean {
  return (
    value === '/' ||
    value === '\\' ||
    value === '_' ||
    value === '-' ||
    value === '.' ||
    value === ' '
  );
}

function isCamelTransition(prev: string, current: string): boolean {
  return prev >= 'a' && prev <= 'z' && current >= 'A' && current <= 'Z';
}

export function scoreFuzzy(needle: string, haystack: string): number | null {
  if (needle === '') {
    return 0;
  }
  const needleLower = needle.toLowerCase();
  const needleChars = needleLower.split('');
  const hayChars = haystack.split('');
  if (needleChars.length === 0) {
    return 0;
  }
  if (needleChars.length > hayChars.length) {
    return null;
  }
  let score = 0;
  let needleIdx = 0;
  let lastMatch: number | null = null;
  for (let hayIdx = 0; hayIdx < hayChars.length; hayIdx += 1) {
    const hayOrig = hayChars[hayIdx] ?? '';
    const want = needleChars[needleIdx] ?? '';
    if (hayOrig.toLowerCase() !== want) {
      continue;
    }
    score += SCORE_PER_CHAR;
    if (hayIdx === 0) {
      score += BONUS_START;
    } else {
      const prevOrig = hayChars[hayIdx - 1] ?? '';
      if (isFuzzyBoundary(prevOrig.toLowerCase())) {
        score += BONUS_BOUNDARY;
      } else if (isCamelTransition(prevOrig, hayOrig)) {
        score += BONUS_CAMEL;
      }
    }
    if (lastMatch !== null && lastMatch + 1 === hayIdx) {
      score += BONUS_CONSECUTIVE;
    }
    const gap = lastMatch === null ? hayIdx : hayIdx - (lastMatch + 1);
    const penalty = (lastMatch === null ? PENALTY_LEADING_PER_CHAR : PENALTY_GAP_PER_CHAR) * gap;
    score -= penalty;
    needleIdx += 1;
    lastMatch = hayIdx;
    if (needleIdx >= needleChars.length) {
      break;
    }
  }
  if (needleIdx !== needleChars.length) {
    return null;
  }
  score -= PENALTY_LEN_PER_CHAR * hayChars.length;
  return score;
}

// Rank items for query, scoring the project name with 2x weight plus the
// full path score. Empty query keeps original order; non-matching items are
// filtered out. Sort is stable-descending so ties keep input order.
export function suggestFuzzy(query: string, items: readonly RecentRepo[]): RecentRepo[] {
  const needle = query.trim();
  if (needle === '') {
    return [...items];
  }
  const needleLen = needle.split('').length;
  const scored: Array<{ readonly score: number; readonly item: RecentRepo }> = [];
  const capped = items.slice(0, MAX_FUZZY_ITEMS);
  for (const item of capped) {
    if (needleLen > item.name.split('').length && needleLen > item.path.split('').length) {
      continue;
    }
    const nameScore = scoreFuzzy(needle, item.name);
    const pathScore = scoreFuzzy(needle, item.path);
    if (nameScore === null && pathScore === null) {
      continue;
    }
    const combined = (nameScore ?? 0) * 2 + (pathScore ?? 0);
    scored.push({ score: combined, item });
  }
  scored.sort((a, b) => b.score - a.score);
  return scored.map((entry) => entry.item);
}
