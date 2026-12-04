import type { FlowDefinition, FlowEdge, FlowNode, FlowNodePosition } from '../types/flow';
import { parseFlowDefinitionJson, slugifyTitle } from './flow-store-helpers';

export function buildStarterFlowDefinition(
  title: string,
  slug?: string,
  description = '',
): FlowDefinition {
  const cleanTitle = title.trim() || 'Untitled Flow';
  const cleanSlug =
    (slug?.trim() ? slugifyTitle(slug) : slugifyTitle(cleanTitle)) || `flow-${Date.now()}`;
  return {
    id: `flow-${cleanSlug}`,
    slug: cleanSlug,
    title: cleanTitle,
    description: description.trim(),
    nodes: [
      {
        id: 'n_trigger',
        kind: 'trigger.manual',
        title: 'Manual Start',
        description: 'Starts this flow manually from Flow Studio or Workbench Checks.',
        position: { x: 80, y: 180 },
      },
    ],
    edges: [],
  };
}

export interface NewFlowNodeInput {
  readonly kind: string;
  readonly title: string;
  readonly position?: FlowNodePosition;
  readonly extra?: {
    readonly description?: string;
    readonly skills?: readonly string[];
    readonly config?: Record<string, unknown>;
  };
}

export function buildNewFlowNode(prev: FlowDefinition, input: NewFlowNodeInput): FlowNode {
  const idx = prev.nodes.length + 1;
  const id = `n_${Date.now().toString(36)}_${idx}`;
  const pos = input.position ?? {
    x: 100 + (prev.nodes.length % 4) * 260,
    y: 100 + Math.floor(prev.nodes.length / 4) * 140,
  };
  return {
    id,
    kind: input.kind,
    title: input.title,
    ...(input.extra?.description ? { description: input.extra.description } : {}),
    position: pos,
    ...(input.extra?.skills?.length ? { skills: [...input.extra.skills] } : {}),
    ...(input.extra?.config ? { config: input.extra.config } : {}),
  };
}

export function appendFlowEdge(
  d: FlowDefinition,
  edgeInput: {
    readonly from: string;
    readonly fromPort: string;
    readonly to: string;
    readonly toPort: string;
  },
): FlowDefinition {
  const { from, fromPort, to, toPort } = edgeInput;
  const exists = d.edges.some(
    (e) => e.from === from && e.from_port === fromPort && e.to === to && e.to_port === toPort,
  );
  if (exists) {
    return d;
  }
  const edge: FlowEdge = {
    id: `e_${Date.now().toString(36)}_${d.edges.length + 1}`,
    from,
    from_port: fromPort || 'out',
    to,
    to_port: toPort || 'in',
  };
  return { ...d, edges: [...d.edges, edge] };
}

export function applyFlowAutoLayoutPositions(
  d: FlowDefinition,
  posMap: ReadonlyMap<string, FlowNodePosition>,
): FlowDefinition {
  return {
    ...d,
    nodes: d.nodes.map((n) => {
      const next = posMap.get(n.id);
      return next ? { ...n, position: next } : n;
    }),
  };
}

export function updateFlowDefinitionNode(
  d: FlowDefinition,
  id: string,
  patch: Partial<
    Pick<
      FlowNode,
      | 'title'
      | 'description'
      | 'provider'
      | 'skills'
      | 'config'
      | 'position'
      | 'if'
      | 'env'
      | 'working_directory'
      | 'timeout_sec'
      | 'continue_on_error'
    >
  >,
): FlowDefinition {
  return {
    ...d,
    nodes: d.nodes.map((n) => (n.id === id ? { ...n, ...patch } : n)),
  };
}

export function removeFlowDefinitionNode(d: FlowDefinition, id: string): FlowDefinition {
  return {
    ...d,
    nodes: d.nodes.filter((n) => n.id !== id),
    edges: d.edges.filter((e) => e.from !== id && e.to !== id),
  };
}

export function buildClonedFlowDefinition(cur: FlowDefinition): FlowDefinition {
  const baseSlug = cur.slug.replace(/-custom$/, '').replace(/-copy-\d+$/, '');
  const nextSlug = cur.slug.endsWith('-custom')
    ? `${baseSlug}-copy-${Date.now().toString(36)}`
    : `${baseSlug}-custom`;
  const nextTitle = cur.title.includes('(Custom)')
    ? `${cur.title.replace(/\s*\(Copy\)$/, '')} (Copy)`
    : `${cur.title || cur.slug} (Custom)`;
  return {
    ...cur,
    id: `flow-${nextSlug}`,
    slug: nextSlug,
    title: nextTitle,
    nodes: cur.nodes.map((n) => ({
      ...n,
      position: { ...n.position },
      ...(n.config ? { config: { ...n.config } } : {}),
      ...(n.skills ? { skills: [...n.skills] } : {}),
    })),
    edges: cur.edges.map((e) => ({ ...e })),
  };
}

export function buildImportedFlowDefinition(
  rawJson: string,
):
  | { readonly def: FlowDefinition; readonly error: null }
  | { readonly def: null; readonly error: string } {
  try {
    const parsed = parseFlowDefinitionJson(rawJson);
    if (parsed.nodes.length === 0) {
      return { def: null, error: 'Blueprint JSON must contain at least one node' };
    }
    const cleanSlug =
      slugifyTitle(parsed.slug || parsed.title) || `flow-${Date.now().toString(36)}`;
    return {
      def: {
        ...parsed,
        id: parsed.id || `flow-${cleanSlug}`,
        slug: cleanSlug,
        title: parsed.title || cleanSlug,
      },
      error: null,
    };
  } catch (err) {
    return { def: null, error: err instanceof Error ? err.message : 'Invalid blueprint JSON' };
  }
}
