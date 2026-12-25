import type { Idea, IdeaLink, IdeaPosition, IdeaSnapshot } from '../../types/ideas';
import { foldText } from './map/map-model';

const REVIEW_LIMIT = 3;

/** Trimmed, lower-case tag name with the leading `#` removed and inner spaces collapsed. */
export function normalizeTagName(raw: string): string {
  return raw.trim().replace(/^#+/, '').replace(/\s+/g, ' ').toLowerCase();
}

/** Every distinct tag name on the given ideas, sorted for a stable filter row. */
export function visibleTagNames(ideas: readonly Idea[]): readonly string[] {
  const byKey = new Map<string, string>();
  for (const idea of ideas) {
    for (const tag of idea.tags) {
      const name = tag.name.trim();
      if (name === '') {
        continue;
      }
      const key = foldText(name);
      if (!byKey.has(key)) {
        byKey.set(key, name);
      }
    }
  }
  return [...byKey.values()].toSorted((a, b) => a.localeCompare(b));
}

/** Keeps only filters that still exist on the current ideas. */
export function pruneActiveTags(
  active: readonly string[],
  available: readonly string[],
): readonly string[] {
  const names = new Set(available.map(foldText));
  return active.filter((tag) => names.has(foldText(tag)));
}

export function applyPositions(
  snapshot: IdeaSnapshot,
  positions: readonly IdeaPosition[],
): IdeaSnapshot {
  if (positions.length === 0) {
    return snapshot;
  }
  const byId = new Map(positions.map((position) => [position.id, position]));
  let changed = false;
  const ideas = snapshot.ideas.map((idea) => {
    const position = byId.get(idea.id);
    if (position === undefined) {
      return idea;
    }
    changed = true;
    return { ...idea, x: position.x, y: position.y, pinned: position.pinned };
  });
  return changed ? { ...snapshot, ideas } : snapshot;
}

export function orderedPair(aId: string, bId: string): readonly [string, string] {
  return aId < bId ? [aId, bId] : [bId, aId];
}

/** Optimistic own link: promotes an existing suggestion and keeps its relation and reason. */
export function linkIdeas(snapshot: IdeaSnapshot, aId: string, bId: string): IdeaSnapshot {
  if (aId === bId) {
    return snapshot;
  }
  const known = new Set(snapshot.ideas.map((idea) => idea.id));
  if (!known.has(aId) || !known.has(bId)) {
    return snapshot;
  }
  const [a, b] = orderedPair(aId, bId);
  const existing = snapshot.links.find((link) => link.a_id === a && link.b_id === b);
  if (existing !== undefined) {
    if (existing.state === 'own') {
      return snapshot;
    }
    return {
      ...snapshot,
      links: snapshot.links.map((link) => (link === existing ? { ...link, state: 'own' } : link)),
    };
  }
  const created: IdeaLink = { a_id: a, b_id: b, state: 'own', relation: '', reason: '' };
  return { ...snapshot, links: [...snapshot.links, created] };
}

export function unlinkIdeas(snapshot: IdeaSnapshot, aId: string, bId: string): IdeaSnapshot {
  const [a, b] = orderedPair(aId, bId);
  const links = snapshot.links.filter((link) => !(link.a_id === a && link.b_id === b));
  return links.length === snapshot.links.length ? snapshot : { ...snapshot, links };
}

/** Making an idea private clears AI data and open suggestions, as the backend does. */
export function setIdeaPrivate(
  snapshot: IdeaSnapshot,
  id: string,
  isPrivate: boolean,
): IdeaSnapshot {
  const idea = snapshot.ideas.find((item) => item.id === id);
  if (idea === undefined || idea.private === isPrivate) {
    return snapshot;
  }
  const ideas = snapshot.ideas.map((item) => {
    if (item.id !== id) {
      return item;
    }
    if (!isPrivate) {
      return { ...item, private: false, ai_status: 'pending' as const };
    }
    return {
      ...item,
      private: true,
      label: '',
      question: '',
      ai_status: 'done' as const,
      tags: item.tags.filter((tag) => tag.source === 'user'),
    };
  });
  const links = isPrivate
    ? snapshot.links.filter(
        (link) => !(link.state === 'suggested' && (link.a_id === id || link.b_id === id)),
      )
    : snapshot.links;
  return { ideas, links };
}

export function removeIdea(snapshot: IdeaSnapshot, id: string): IdeaSnapshot {
  if (!snapshot.ideas.some((idea) => idea.id === id)) {
    return snapshot;
  }
  return {
    ideas: snapshot.ideas.filter((idea) => idea.id !== id),
    links: snapshot.links.filter((link) => link.a_id !== id && link.b_id !== id),
  };
}

export function addIdeaTag(snapshot: IdeaSnapshot, id: string, rawName: string): IdeaSnapshot {
  const name = normalizeTagName(rawName);
  if (name === '') {
    return snapshot;
  }
  const idea = snapshot.ideas.find((item) => item.id === id);
  if (idea === undefined) {
    return snapshot;
  }
  const wanted = foldText(name);
  if (idea.tags.some((tag) => foldText(tag.name) === wanted)) {
    return snapshot;
  }
  const ideas = snapshot.ideas.map((item) =>
    item.id === id ? { ...item, tags: [...item.tags, { name, source: 'user' as const }] } : item,
  );
  return { ...snapshot, ideas };
}

export function removeIdeaTag(snapshot: IdeaSnapshot, id: string, rawName: string): IdeaSnapshot {
  const wanted = foldText(normalizeTagName(rawName));
  const idea = snapshot.ideas.find((item) => item.id === id);
  if (idea === undefined || !idea.tags.some((tag) => foldText(tag.name) === wanted)) {
    return snapshot;
  }
  const ideas = snapshot.ideas.map((item) =>
    item.id === id
      ? { ...item, tags: item.tags.filter((tag) => foldText(tag.name) !== wanted) }
      : item,
  );
  return { ...snapshot, ideas };
}

export function dismissIdeaQuestion(snapshot: IdeaSnapshot, id: string): IdeaSnapshot {
  const idea = snapshot.ideas.find((item) => item.id === id);
  if (idea === undefined || idea.question === '') {
    return snapshot;
  }
  const ideas = snapshot.ideas.map((item) => (item.id === id ? { ...item, question: '' } : item));
  return { ...snapshot, ideas };
}

export function visitIdea(snapshot: IdeaSnapshot, id: string, visitedAt: string): IdeaSnapshot {
  const idea = snapshot.ideas.find((item) => item.id === id);
  if (idea === undefined) {
    return snapshot;
  }
  const ideas = snapshot.ideas.map((item) =>
    item.id === id ? { ...item, visited_at: visitedAt } : item,
  );
  return { ...snapshot, ideas };
}

function visitStamp(idea: Idea): string {
  return idea.visited_at || idea.created_at || idea.updated_at;
}

/** The sheet written on last, or null when there are no ideas. */
export function lastSheetId(ideas: readonly Idea[]): string | null {
  let latest: Idea | null = null;
  for (const idea of ideas) {
    if (latest === null || Date.parse(idea.updated_at) > Date.parse(latest.updated_at)) {
      latest = idea;
    }
  }
  return latest?.sheet_id ?? null;
}

/** The ideas visited longest ago, oldest first. */
export function reviewIdeas(ideas: readonly Idea[], limit = REVIEW_LIMIT): readonly Idea[] {
  return [...ideas]
    .toSorted((a, b) => visitStamp(a).localeCompare(visitStamp(b)) || a.id.localeCompare(b.id))
    .slice(0, limit);
}
