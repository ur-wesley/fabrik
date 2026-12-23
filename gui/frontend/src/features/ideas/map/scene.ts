import type { Idea, IdeaLink, IdeaSnapshot } from '../../../types/ideas';
import { cullLinks, cullNodes, type MapNodeBox } from './culling';
import { ideaIslands, type IdeaIsland } from './islands';
import {
  filterIdeasByTags,
  firstTagName,
  ideaDegrees,
  ideaNodeDimensions,
  ideaTitle,
  isDormantIdea,
  searchIdeas,
  type MapPoint,
  type MapRect,
} from './map-model';

export interface IdeaNodeModel {
  readonly idea: Idea;
  readonly x: number;
  readonly y: number;
  readonly width: number;
  readonly height: number;
  readonly degree: number;
  readonly title: string;
  readonly tag: string;
  readonly dormant: boolean;
}

export interface IdeaLayoutInput {
  readonly snapshot: IdeaSnapshot;
  readonly positions: ReadonlyMap<string, MapPoint>;
  readonly activeTags: readonly string[];
  readonly query: string;
  readonly nowMs: number;
}

/** Everything that passes the filters, on screen or not. Independent of pan and zoom. */
export interface IdeaLayout {
  readonly nodes: ReadonlyMap<string, IdeaNodeModel>;
  readonly links: readonly IdeaLink[];
  readonly boxes: ReadonlyMap<string, MapNodeBox>;
  readonly islands: readonly IdeaIsland[];
}

/** The part of a layout the viewport needs. */
export interface VisibleScene {
  readonly nodeIds: readonly string[];
  readonly edges: readonly IdeaLink[];
}

function resolvePosition(
  idea: Idea,
  positions: ReadonlyMap<string, MapPoint>,
): MapPoint | undefined {
  const resolved = positions.get(idea.id);
  if (resolved !== undefined) {
    return resolved;
  }
  if (
    typeof idea.x === 'number' &&
    typeof idea.y === 'number' &&
    Number.isFinite(idea.x) &&
    Number.isFinite(idea.y)
  ) {
    return { x: idea.x, y: idea.y };
  }
  return undefined;
}

/** Applies filters and positions to the snapshot. */
export function buildIdeaLayout(input: IdeaLayoutInput): IdeaLayout {
  const filtered = filterIdeasByTags(
    searchIdeas(input.snapshot.ideas, input.query),
    input.activeTags,
  );
  const degrees = ideaDegrees(input.snapshot.links);
  const nodes = new Map<string, IdeaNodeModel>();
  const boxes = new Map<string, MapNodeBox>();
  const placedIdeas: Idea[] = [];
  for (const idea of filtered) {
    const position = resolvePosition(idea, input.positions);
    if (position === undefined) {
      continue;
    }
    const degree = degrees.get(idea.id) ?? 0;
    const dims = ideaNodeDimensions(degree);
    nodes.set(idea.id, {
      idea,
      x: position.x,
      y: position.y,
      width: dims.width,
      height: dims.height,
      degree,
      title: ideaTitle(idea),
      tag: firstTagName(idea),
      dormant: isDormantIdea(idea, input.nowMs),
    });
    boxes.set(idea.id, {
      id: idea.id,
      x: position.x,
      y: position.y,
      width: dims.width,
      height: dims.height,
    });
    placedIdeas.push({ ...idea, x: position.x, y: position.y });
  }
  return {
    nodes,
    links: input.snapshot.links.filter((link) => boxes.has(link.a_id) && boxes.has(link.b_id)),
    boxes,
    islands: ideaIslands(placedIdeas),
  };
}

/** Runs on every pan step, so it only filters and never rebuilds node models. */
export function visibleScene(layout: IdeaLayout, viewport: MapRect): VisibleScene {
  return {
    nodeIds: cullNodes([...layout.boxes.values()], viewport).map((box) => box.id),
    edges: cullLinks(layout.links, layout.boxes, viewport),
  };
}
