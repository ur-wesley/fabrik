import type { Idea, IdeaLinkState, IdeaRelation, IdeaSnapshot } from '../../types/ideas';
import { relationLabel } from './map/map-model';

export interface IdeaNeighbour {
  readonly idea: Idea;
  readonly state: IdeaLinkState;
  readonly relation: IdeaRelation;
  readonly reason: string;
}

/** Direct connections of an idea with the relation and reason each link carries. */
export function ideaConnections(ideaId: string, snapshot: IdeaSnapshot): readonly IdeaNeighbour[] {
  const byId = new Map(snapshot.ideas.map((idea) => [idea.id, idea]));
  const seen = new Set<string>();
  const out: IdeaNeighbour[] = [];
  for (const link of snapshot.links) {
    let otherId: string | null = null;
    if (link.a_id === ideaId) {
      otherId = link.b_id;
    } else if (link.b_id === ideaId) {
      otherId = link.a_id;
    }
    if (otherId === null || otherId === ideaId || seen.has(otherId)) {
      continue;
    }
    const other = byId.get(otherId);
    if (other === undefined) {
      continue;
    }
    seen.add(otherId);
    out.push({ idea: other, state: link.state, relation: link.relation, reason: link.reason });
  }
  return out;
}

/** Direct neighbours of an idea for "Think further". Private neighbours never take part. */
export function thinkFurtherNeighbours(
  ideaId: string,
  snapshot: IdeaSnapshot,
): readonly IdeaNeighbour[] {
  return ideaConnections(ideaId, snapshot).filter((neighbour) => !neighbour.idea.private);
}

/** Prompt for a chat that picks up an idea and its (non-private) direct neighbours. */
export function buildThinkFurtherPrompt(idea: Idea, neighbours: readonly IdeaNeighbour[]): string {
  const lines = ['Let us think further about this idea.', '', 'Idea:', idea.body.trim()];
  if (neighbours.length > 0) {
    lines.push('', 'Connected ideas:');
    for (const neighbour of neighbours) {
      lines.push(`- ${neighbourSummary(neighbour)}`);
    }
  }
  return lines.join('\n');
}

function neighbourSummary(neighbour: IdeaNeighbour): string {
  const label = relationLabel(neighbour.relation);
  const relation = label === '' ? '' : ` (${label})`;
  const reason = neighbour.reason.trim() === '' ? '' : ` — ${neighbour.reason.trim()}`;
  return `${neighbour.idea.body.trim()}${relation}${reason}`;
}
