import type { CompactNode, EdgeTuple, SmartGroup, SnapshotCommunity } from '../../types/graph';
import { edgeDst, edgeSrc } from './lookup-columns';
import type { LayoutEdgeInput, LayoutNodeInput } from './graph-layout.worker';

export {
  graphThemePalette,
  reduceCanvasEdge,
  reduceCanvasNode,
  resolveFocusNode,
  type GraphThemePalette,
  type ReducerOverlayState,
} from './graph-canvas-theme';

export interface LayoutSeed {
  readonly x: number;
  readonly y: number;
  readonly pr?: number;
  readonly comm?: number;
  readonly name?: string;
}

export interface RenderableNode extends LayoutNodeInput {
  readonly label: string;
  readonly color: string;
  readonly kind: string;
  readonly community: number;
  readonly supernode: boolean;
}

export interface Supernode extends LayoutNodeInput {
  readonly communityId: number;
  readonly kind: 'cluster';
  readonly label: string;
  readonly color: string;
  readonly count: number;
  readonly memberIds: readonly string[];
}

export interface WeightedLayoutEdge extends LayoutEdgeInput {
  readonly weight: number;
  readonly size: number;
}

export interface GraphBuildOutput {
  readonly nodes: readonly (RenderableNode | Supernode)[];
  readonly edges: readonly WeightedLayoutEdge[];
}

const TAU = Math.PI * 2;
const GOLDEN_ANGLE = Math.PI * (3 - Math.sqrt(5));
const OUTLIER_RATIO = 2.6;
const OUTLIER_INNER_RING = 1.45;
const OUTLIER_OUTER_RING = 2.35;

const COMMUNITY_PALETTE = [
  '#3b82f6',
  '#10b981',
  '#8b5cf6',
  '#d97706',
  '#eab308',
  '#06b6d4',
  '#ec4899',
  '#84cc16',
  '#6366f1',
  '#71717a',
] as const;

export function kindColor(kind: string): string {
  const k = kind.toLowerCase();
  if (k.includes('function') || k.includes('method') || k === 'fn') {
    return '#3b82f6';
  }
  if (k.includes('struct') || k.includes('class')) {
    return '#8b5cf6';
  }
  if (k.includes('trait') || k.includes('interface')) {
    return '#d97706';
  }
  if (k.includes('enum')) {
    return '#eab308';
  }
  if (k.includes('module') || k.includes('file')) {
    return '#10b981';
  }
  if (
    k.includes('const') ||
    k.includes('static') ||
    k.includes('variable') ||
    k.includes('field')
  ) {
    return '#ca8a04';
  }
  if (k.includes('type')) {
    return '#a855f7';
  }
  if (k.startsWith('g:')) {
    return '#71717a';
  }
  return '#71717a';
}

export function communityColor(community: number): string {
  const idx =
    ((community % COMMUNITY_PALETTE.length) + COMMUNITY_PALETTE.length) % COMMUNITY_PALETTE.length;
  return COMMUNITY_PALETTE[idx] ?? '#71717a';
}

export function shortSymbolLabel(id: string, name?: string): string {
  if (name !== undefined && name !== '') {
    return name;
  }
  const withoutKind =
    id.startsWith('sym:') || id.startsWith('file:') ? id.slice(id.indexOf(':') + 1) : id;
  const lastColon = withoutKind.lastIndexOf(':');
  if (lastColon >= 0 && lastColon < withoutKind.length - 1) {
    return withoutKind.slice(lastColon + 1);
  }
  const lastSlash = withoutKind.lastIndexOf('/');
  if (lastSlash >= 0 && lastSlash < withoutKind.length - 1) {
    return withoutKind.slice(lastSlash + 1);
  }
  return withoutKind;
}

export function nodeSize(pr: number | undefined, maxPr = 0.05): number {
  if (pr === undefined || !Number.isFinite(pr) || pr <= 0) {
    return 4.5;
  }
  const effectiveMax = Math.max(maxPr, 0.001);
  const ratio = Math.min(1, pr / effectiveMax);
  return 4.5 + Math.sqrt(ratio) * 11.5;
}

function medianOf(values: readonly number[]): number {
  if (values.length === 0) {
    return 0;
  }
  const sorted = [...values].toSorted((a, b) => a - b);
  const mid = Math.floor(sorted.length / 2);
  if (sorted.length % 2 === 1) {
    return sorted[mid] ?? 0;
  }
  const lo = sorted[mid - 1] ?? 0;
  const hi = sorted[mid] ?? 0;
  return (lo + hi) / 2;
}

/**
 * Pull extreme disconnected-component coordinate outliers into a bounded outer
 * halo around the p85 core radius so the main graph fills the viewport.
 */
export function compressOutliers<T extends { readonly x: number; readonly y: number }>(
  items: readonly T[],
): T[] {
  if (items.length < 6) {
    return [...items];
  }
  const cx = medianOf(items.map((n) => n.x));
  const cy = medianOf(items.map((n) => n.y));
  const radii = items.map((n) => Math.hypot(n.x - cx, n.y - cy));
  const sorted = [...radii].toSorted((a, b) => a - b);
  const p85 = sorted[Math.floor(sorted.length * 0.85)] ?? 0;
  if (p85 <= 1) {
    return [...items];
  }
  const threshold = p85 * OUTLIER_RATIO;
  const maxR = sorted[sorted.length - 1] ?? threshold;
  if (maxR <= threshold) {
    return [...items];
  }
  const inner = p85 * OUTLIER_INNER_RING;
  const span = p85 * (OUTLIER_OUTER_RING - OUTLIER_INNER_RING);
  const denom = Math.max(1, maxR - threshold);
  return items.map((item, idx) => {
    const r = radii[idx] ?? 0;
    if (r <= threshold || r <= 1e-6) {
      return item;
    }
    const targetR = inner + ((r - threshold) / denom) * span;
    const scale = targetR / r;
    return {
      ...item,
      x: cx + (item.x - cx) * scale,
      y: cy + (item.y - cy) * scale,
    };
  });
}

function lookupMeta(groups: readonly SmartGroup[]): Map<string, { pr: number; community: number }> {
  const meta = new Map<string, { pr: number; community: number }>();
  for (const g of groups) {
    for (const n of g.nodes) {
      if (!meta.has(n.id)) {
        meta.set(n.id, { pr: n.pr, community: n.community ?? 0 });
      }
    }
  }
  return meta;
}

function resolveMaxPr(
  nodes: readonly CompactNode[],
  meta: ReadonlyMap<string, { pr: number; community: number }>,
  seeds?: ReadonlyMap<string, LayoutSeed>,
): number {
  let maxPr = 0;
  for (const n of nodes) {
    const pr = seeds?.get(n.id)?.pr ?? meta.get(n.id)?.pr ?? 0;
    if (Number.isFinite(pr) && pr > maxPr) {
      maxPr = pr;
    }
  }
  return maxPr;
}

export function toRenderable(
  nodes: readonly CompactNode[],
  groups: readonly SmartGroup[],
  seeds?: ReadonlyMap<string, LayoutSeed>,
): RenderableNode[] {
  const meta = lookupMeta(groups);
  const maxPr = resolveMaxPr(nodes, meta, seeds);
  const raw: RenderableNode[] = nodes.map((n, i) => {
    const seed = seeds?.get(n.id);
    const m = meta.get(n.id);
    const community = seed?.comm ?? m?.community ?? 0;
    const pr = seed?.pr ?? m?.pr;
    let x: number;
    let y: number;
    if (seed !== undefined && Number.isFinite(seed.x) && Number.isFinite(seed.y)) {
      x = seed.x;
      y = seed.y;
    } else {
      const angle = (community * GOLDEN_ANGLE + i * 0.12) % TAU;
      const radius = 120 + (Math.abs(community) % 5) * 40 + (i % 7) * 6;
      x = Math.cos(angle) * radius;
      y = Math.sin(angle) * radius;
    }
    return {
      id: n.id,
      label: shortSymbolLabel(n.id, seed?.name),
      x,
      y,
      size: nodeSize(pr, maxPr),
      color: community !== 0 ? communityColor(community) : kindColor(n.kind),
      kind: n.kind,
      community,
      supernode: false,
    };
  });
  return compressOutliers(raw);
}

export function toSupernodesFromCommunities(
  communities: readonly SnapshotCommunity[],
): Supernode[] {
  const raw = communities.map((c) => ({
    id: `g:${c.id}`,
    communityId: c.id,
    kind: 'cluster' as const,
    label: `${c.label} (${c.size})`,
    x: c.x,
    y: c.y,
    size: Math.min(26, Math.max(8, Math.sqrt(Math.max(1, c.size)) * 2.2 + 7)),
    color: communityColor(c.id),
    count: c.size,
    memberIds: [] as readonly string[],
  }));
  return compressOutliers(raw);
}

export function toSupernodes(groups: readonly SmartGroup[]): Supernode[] {
  return groups.map((g, i) => {
    const angle = (i * GOLDEN_ANGLE) % TAU;
    const radius = 160 + (i % 5) * 50;
    return {
      id: `g:${i}`,
      communityId: g.community.id,
      kind: 'cluster' as const,
      label: `${g.community.label} (${g.nodes.length})`,
      x: Math.cos(angle) * radius,
      y: Math.sin(angle) * radius,
      size: Math.min(26, Math.max(8, Math.sqrt(Math.max(1, g.nodes.length)) * 2.2 + 7)),
      color: communityColor(g.community.id),
      count: g.nodes.length,
      memberIds: g.nodes.map((n) => n.id),
    };
  });
}

function superEdges(
  edges: readonly EdgeTuple[],
  memberOf: ReadonlyMap<string, number | string>,
): WeightedLayoutEdge[] {
  const counts = new Map<string, { src: string; dst: string; weight: number }>();
  for (const e of edges) {
    const a = memberOf.get(edgeSrc(e));
    const b = memberOf.get(edgeDst(e));
    if (a === undefined || b === undefined || a === b) {
      continue;
    }
    const as = `g:${a}`;
    const bs = `g:${b}`;
    const key = as < bs ? `${as}|${bs}` : `${bs}|${as}`;
    const prev = counts.get(key);
    if (prev === undefined) {
      counts.set(key, { src: as, dst: bs, weight: 1 });
    } else {
      prev.weight += 1;
    }
  }
  const out: WeightedLayoutEdge[] = [];
  for (const item of counts.values()) {
    out.push({
      src: item.src,
      dst: item.dst,
      weight: item.weight,
      size: Math.min(3.4, 0.9 + Math.log2(item.weight + 1) * 0.55),
    });
  }
  return out;
}

function commMemberMap(
  nodes: readonly CompactNode[],
  seeds?: ReadonlyMap<string, LayoutSeed>,
): Map<string, number> {
  const map = new Map<string, number>();
  // Include all seeded nodes (including file nodes) so import/contains edges
  // between communities are preserved in cluster super-edges.
  if (seeds !== undefined) {
    for (const [id, seed] of seeds.entries()) {
      if (seed.comm !== undefined) {
        map.set(id, seed.comm);
      }
    }
  }
  for (const n of nodes) {
    if (!map.has(n.id)) {
      const c = seeds?.get(n.id)?.comm;
      if (c !== undefined) {
        map.set(n.id, c);
      }
    }
  }
  return map;
}

function deduplicateEdges(
  edges: readonly EdgeTuple[],
  hasNode: (id: string) => boolean,
  defaultSize: number,
): WeightedLayoutEdge[] {
  const seen = new Set<string>();
  const out: WeightedLayoutEdge[] = [];
  for (const e of edges) {
    const src = edgeSrc(e);
    const dst = edgeDst(e);
    if (src === dst || !hasNode(src) || !hasNode(dst)) {
      continue;
    }
    const key = src < dst ? `${src}|${dst}` : `${dst}|${src}`;
    if (seen.has(key)) {
      continue;
    }
    seen.add(key);
    out.push({ src, dst, weight: 1, size: defaultSize });
  }
  return out;
}

export function buildClusterGraph(options: {
  readonly nodes: readonly CompactNode[];
  readonly edges: readonly EdgeTuple[];
  readonly groups: readonly SmartGroup[];
  readonly communities: readonly SnapshotCommunity[];
  readonly seeds?: ReadonlyMap<string, LayoutSeed>;
}): GraphBuildOutput {
  if (options.communities.length > 0) {
    const supers = toSupernodesFromCommunities(options.communities);
    const validIds = new Set(supers.map((s) => s.id));
    const memberOf = commMemberMap(options.nodes, options.seeds);
    const edges = superEdges(options.edges, memberOf).filter(
      (e) => validIds.has(e.src) && validIds.has(e.dst),
    );
    return { nodes: supers, edges };
  }
  const supers = toSupernodes(options.groups);
  const memberOf = new Map<string, number>();
  options.groups.forEach((g, i) => {
    for (const n of g.nodes) {
      if (!memberOf.has(n.id)) {
        memberOf.set(n.id, i);
      }
    }
  });
  return { nodes: supers, edges: superEdges(options.edges, memberOf) };
}

export function buildFocusedClusterGraph(options: {
  readonly communityId: number;
  readonly nodes: readonly CompactNode[];
  readonly edges: readonly EdgeTuple[];
  readonly groups: readonly SmartGroup[];
  readonly seeds?: ReadonlyMap<string, LayoutSeed>;
}): GraphBuildOutput {
  const all = toRenderable(options.nodes, options.groups, options.seeds);
  const byId = new Map<string, RenderableNode>();
  const coreIds = new Set<string>();
  for (const n of all) {
    byId.set(n.id, n);
    if (n.community === options.communityId) {
      coreIds.add(n.id);
    }
  }
  const included = new Set<string>(coreIds);
  // Pull strict 1-hop cross-cluster neighbors so callers/callees across boundaries stay visible.
  for (const e of options.edges) {
    const s = edgeSrc(e);
    const d = edgeDst(e);
    if (coreIds.has(s) && byId.has(d)) {
      included.add(d);
    } else if (coreIds.has(d) && byId.has(s)) {
      included.add(s);
    }
  }
  const focusedNodes = compressOutliers(all.filter((n) => included.has(n.id)));
  const focusedIds = new Set(focusedNodes.map((n) => n.id));
  const focusedEdges = deduplicateEdges(options.edges, (id) => focusedIds.has(id), 0.9);
  return { nodes: focusedNodes, edges: focusedEdges };
}

export function buildFullGraph(options: {
  readonly nodes: readonly CompactNode[];
  readonly edges: readonly EdgeTuple[];
  readonly groups: readonly SmartGroup[];
  readonly seeds?: ReadonlyMap<string, LayoutSeed>;
}): GraphBuildOutput {
  const flat = toRenderable(options.nodes, options.groups, options.seeds);
  const nodeIds = new Set(flat.map((n) => n.id));
  const deduped = deduplicateEdges(options.edges, (id) => nodeIds.has(id), 0.7);
  return { nodes: flat, edges: deduped };
}
