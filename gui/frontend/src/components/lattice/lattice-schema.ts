import { z, type ZodType } from 'zod';
import type { PersistenceConfig } from '../../lib/decision-machine';
import type {
  LatticeCameraFrame,
  LatticeFloatingWindow,
  LatticeNode,
  LatticeRect,
  LatticeSplitNode,
  LatticeTabsNode,
  LatticeWorkspaceState,
} from './lattice-types';

const LatticeCameraFrameSchema: ZodType<LatticeCameraFrame> = z.object({
  x: z.number().finite().min(0).max(1),
  y: z.number().finite().min(0).max(1),
  w: z.number().finite().gt(0).max(1),
  h: z.number().finite().gt(0).max(1),
});

const LatticeRectSchema: ZodType<LatticeRect> = z.object({
  x: z.number().finite(),
  y: z.number().finite(),
  width: z.number().finite().min(120),
  height: z.number().finite().min(80),
});

const LatticeTabsNodeSchema: ZodType<LatticeTabsNode> = z.object({
  id: z.string().min(1),
  kind: z.literal('tabs'),
  tabs: z.array(z.string().min(1)),
  activeTab: z.string().min(1).nullable(),
  pinnedTabs: z.array(z.string().min(1)).optional(),
});

const LatticeNodeSchema: ZodType<LatticeNode> = z.lazy(() =>
  z.union([LatticeTabsNodeSchema, LatticeSplitNodeSchema]),
);

const LatticeSplitNodeSchema: ZodType<LatticeSplitNode> = z.lazy(() =>
  z.object({
    id: z.string().min(1),
    kind: z.literal('split'),
    direction: z.enum(['row', 'col']),
    sizes: z.array(z.number().finite().nonnegative()),
    children: z.array(LatticeNodeSchema),
  }),
);

const LatticeFloatingWindowSchema: ZodType<LatticeFloatingWindow> = z.object({
  id: z.string().min(1),
  title: z.string().optional(),
  rect: LatticeRectSchema,
  zIndex: z.number().int().nonnegative(),
  minimized: z.boolean().optional(),
  node: LatticeNodeSchema,
});

export const LatticeWorkspaceStateSchema: ZodType<LatticeWorkspaceState> = z.object({
  version: z.literal(1),
  root: LatticeNodeSchema,
  floating: z.array(LatticeFloatingWindowSchema),
  zoomStack: z.array(z.string().min(1)),
  focusedNodeId: z.string().min(1).nullable(),
  hiddenViewIds: z.array(z.string().min(1)),
  camera: LatticeCameraFrameSchema.optional(),
});

export type LatticeParseResult =
  | { readonly ok: true; readonly data: LatticeWorkspaceState }
  | { readonly ok: false; readonly error: string };

export function parseLatticeWorkspace(raw: unknown): LatticeParseResult {
  const parsed = LatticeWorkspaceStateSchema.safeParse(raw);
  if (parsed.success) {
    return { ok: true, data: parsed.data };
  }
  const first = parsed.error.issues[0];
  if (first === undefined) {
    return { ok: false, error: 'Invalid workspace schema' };
  }
  const path = first.path.length > 0 ? `${first.path.join('.')}: ` : '';
  return { ok: false, error: `${path}${first.message}` };
}

export function latticePersistenceConfig(
  storageKey: string,
): PersistenceConfig<'ready', LatticeWorkspaceState> {
  return {
    storageKey,
    version: 1,
    statusSchema: z.literal('ready'),
    contextSchema: LatticeWorkspaceStateSchema,
  };
}
