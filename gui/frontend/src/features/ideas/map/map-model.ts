import type { Idea, IdeaLink, IdeaRelation } from '../../../types/ideas';

export type IdeaZoomLevel = 'themes' | 'ideas';

export interface MapPoint {
  readonly x: number;
  readonly y: number;
}

export interface MapRect {
  readonly x: number;
  readonly y: number;
  readonly width: number;
  readonly height: number;
}

/** Base card width of an idea node before the small link-count growth. */
export const IDEA_NODE_WIDTH = 176;
/** Fits a two-line title and one tag line. */
export const IDEA_NODE_HEIGHT = 78;
/** Graphs zoomed out to this scale or further show tag islands with counts. */
export const THEMES_ZOOM_MAX = 0.55;
/** An idea not visited for this long is drawn slightly paler. */
export const DORMANT_AFTER_MS = 60 * 24 * 60 * 60 * 1000;

const TITLE_WORDS = 6;
const MAX_SIZE_GROWTH_STEPS = 4;

const RELATION_LABEL: Record<IdeaRelation, string> = {
  '': '',
  builds_on: 'builds on',
  same_problem: 'same problem',
  contradicts: 'contradicts',
};

export function ideaTitle(idea: Idea): string {
  const label = idea.label.trim();
  if (label !== '') {
    return label;
  }
  const words = idea.body
    .trim()
    .replace(/\s+/g, ' ')
    .split(' ')
    .filter((word) => word !== '');
  if (words.length === 0) {
    return '';
  }
  const head = words.slice(0, TITLE_WORDS).join(' ');
  return words.length > TITLE_WORDS ? `${head}…` : head;
}

/** Case- and diacritic-insensitive key: umlauts fold to base letters, ß to ss. */
export function foldText(value: string): string {
  return value
    .normalize('NFD')
    .replace(/\p{M}+/gu, '')
    .toLowerCase()
    .replace(/ß/g, 'ss');
}

function tagKey(value: string): string {
  return foldText(value.trim().replace(/^#+/, '').replace(/\s+/g, ' '));
}

export function firstTagName(idea: Idea): string {
  for (const tag of idea.tags) {
    const name = tag.name.trim();
    if (name !== '') {
      return name;
    }
  }
  return '';
}

export function ideaMatchesTags(idea: Idea, activeTags: readonly string[]): boolean {
  const wanted = activeTags.map(tagKey).filter((tag) => tag !== '');
  if (wanted.length === 0) {
    return true;
  }
  const present = new Set(idea.tags.map((tag) => tagKey(tag.name)));
  return wanted.every((tag) => present.has(tag));
}

export function filterIdeasByTags(
  ideas: readonly Idea[],
  activeTags: readonly string[],
): readonly Idea[] {
  if (activeTags.length === 0) {
    return [...ideas];
  }
  return ideas.filter((idea) => ideaMatchesTags(idea, activeTags));
}

export function ideaMatchesQuery(idea: Idea, query: string): boolean {
  const terms = foldText(query)
    .split(/\s+/)
    .map((term) => term.replace(/^#+/, ''))
    .filter((term) => term !== '');
  if (terms.length === 0) {
    return true;
  }
  const haystack = foldText(`${idea.body} ${idea.tags.map((tag) => tag.name).join(' ')}`);
  return terms.every((term) => haystack.includes(term));
}

export function searchIdeas(ideas: readonly Idea[], query: string): readonly Idea[] {
  if (query.trim() === '') {
    return [...ideas];
  }
  return ideas.filter((idea) => ideaMatchesQuery(idea, query));
}

export function ideaNeighbours(ideaId: string, links: readonly IdeaLink[]): readonly string[] {
  const found: string[] = [];
  const seen = new Set<string>();
  for (const link of links) {
    let other: string | null = null;
    if (link.a_id === ideaId) {
      other = link.b_id;
    } else if (link.b_id === ideaId) {
      other = link.a_id;
    }
    if (other === null || other === ideaId || seen.has(other)) {
      continue;
    }
    seen.add(other);
    found.push(other);
  }
  return found;
}

export function ideaPairKey(aId: string, bId: string): string {
  return aId < bId ? `${aId}|${bId}` : `${bId}|${aId}`;
}

export function ideaDegrees(links: readonly IdeaLink[]): ReadonlyMap<string, number> {
  const degrees = new Map<string, number>();
  for (const link of links) {
    if (link.a_id === link.b_id) {
      continue;
    }
    degrees.set(link.a_id, (degrees.get(link.a_id) ?? 0) + 1);
    degrees.set(link.b_id, (degrees.get(link.b_id) ?? 0) + 1);
  }
  return degrees;
}

export function zoomLevel(scale: number): IdeaZoomLevel {
  return scale <= THEMES_ZOOM_MAX ? 'themes' : 'ideas';
}

export function relationLabel(relation: IdeaRelation): string {
  return RELATION_LABEL[relation];
}

export function ideaNodeDimensions(linkCount: number): {
  readonly width: number;
  readonly height: number;
} {
  const grow = Math.min(MAX_SIZE_GROWTH_STEPS, Math.max(0, linkCount));
  return {
    width: IDEA_NODE_WIDTH + grow * 8,
    height: IDEA_NODE_HEIGHT + grow * 2,
  };
}

export function isDormantIdea(idea: Idea, nowMs: number): boolean {
  const stamp = idea.visited_at || idea.updated_at || idea.created_at;
  const parsed = Date.parse(stamp);
  if (Number.isNaN(parsed)) {
    return false;
  }
  return nowMs - parsed > DORMANT_AFTER_MS;
}

const FIT_MARGIN = 48;

/** Largest scale up to 100% at which the area fits into the viewport with some air around it. */
export function fitZoom(area: MapRect, pixels: { readonly w: number; readonly h: number }): number {
  const scaleX = pixels.w / (area.width + FIT_MARGIN * 2);
  const scaleY = pixels.h / (area.height + FIT_MARGIN * 2);
  return Math.min(1, scaleX, scaleY);
}

/** Bounding box of the boxes, or null when there are none. */
export function boundsOf(boxes: readonly MapRect[]): MapRect | null {
  if (boxes.length === 0) {
    return null;
  }
  let minX = Number.POSITIVE_INFINITY;
  let minY = Number.POSITIVE_INFINITY;
  let maxX = Number.NEGATIVE_INFINITY;
  let maxY = Number.NEGATIVE_INFINITY;
  for (const box of boxes) {
    minX = Math.min(minX, box.x);
    minY = Math.min(minY, box.y);
    maxX = Math.max(maxX, box.x + box.width);
    maxY = Math.max(maxY, box.y + box.height);
  }
  return { x: minX, y: minY, width: maxX - minX, height: maxY - minY };
}
