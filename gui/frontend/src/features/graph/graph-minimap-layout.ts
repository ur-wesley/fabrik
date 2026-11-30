export interface MinimapLayoutNode {
  readonly x: number;
  readonly y: number;
  readonly w: number;
  readonly h: number;
}

export interface MinimapLayoutViewport {
  readonly x: number;
  readonly y: number;
  readonly width: number;
  readonly height: number;
}

export interface MinimapTransform {
  readonly minX: number;
  readonly minY: number;
  readonly scale: number;
  readonly offsetX: number;
  readonly offsetY: number;
  readonly contentW: number;
  readonly contentH: number;
}

export const MINIMAP_BOX_W = 240;
export const MINIMAP_BOX_H = 150;
export const MINIMAP_INSET = 6;

interface MinimapBounds {
  readonly minX: number;
  readonly minY: number;
  readonly maxX: number;
  readonly maxY: number;
}

function expandBounds(bounds: MinimapBounds, rect: MinimapLayoutNode): MinimapBounds {
  let nextMinX = bounds.minX;
  let nextMinY = bounds.minY;
  let nextMaxX = bounds.maxX;
  let nextMaxY = bounds.maxY;
  if (rect.x < nextMinX) nextMinX = rect.x;
  if (rect.y < nextMinY) nextMinY = rect.y;
  if (rect.x + rect.w > nextMaxX) nextMaxX = rect.x + rect.w;
  if (rect.y + rect.h > nextMaxY) nextMaxY = rect.y + rect.h;
  return { minX: nextMinX, minY: nextMinY, maxX: nextMaxX, maxY: nextMaxY };
}

export interface MinimapBoxOptions {
  readonly boxW?: number;
  readonly boxH?: number;
  readonly inset?: number;
}

export function computeMinimapTransform(
  nodes: readonly MinimapLayoutNode[],
  viewport: MinimapLayoutViewport,
  options?: MinimapBoxOptions,
): MinimapTransform {
  const boxW = options?.boxW ?? MINIMAP_BOX_W;
  const boxH = options?.boxH ?? MINIMAP_BOX_H;
  const inset = options?.inset ?? MINIMAP_INSET;
  let bounds: MinimapBounds = {
    minX: Number.POSITIVE_INFINITY,
    minY: Number.POSITIVE_INFINITY,
    maxX: Number.NEGATIVE_INFINITY,
    maxY: Number.NEGATIVE_INFINITY,
  };
  for (const node of nodes) {
    bounds = expandBounds(bounds, node);
  }
  if (nodes.length === 0) {
    bounds = {
      minX: viewport.x,
      minY: viewport.y,
      maxX: viewport.x + viewport.width,
      maxY: viewport.y + viewport.height,
    };
  } else {
    const viewInside =
      viewport.x >= bounds.minX &&
      viewport.y >= bounds.minY &&
      viewport.x + viewport.width <= bounds.maxX &&
      viewport.y + viewport.height <= bounds.maxY;
    if (!viewInside) {
      bounds = expandBounds(bounds, {
        x: viewport.x,
        y: viewport.y,
        w: viewport.width,
        h: viewport.height,
      });
    }
  }
  const contentW = boxW - inset * 2;
  const contentH = boxH - inset * 2;
  const spanX = Math.max(1, bounds.maxX - bounds.minX);
  const spanY = Math.max(1, bounds.maxY - bounds.minY);
  const scale = Math.min(contentW / spanX, contentH / spanY);
  const scaledW = spanX * scale;
  const scaledH = spanY * scale;
  const offsetX = inset + (contentW - scaledW) / 2;
  const offsetY = inset + (contentH - scaledH) / 2;
  return { minX: bounds.minX, minY: bounds.minY, scale, offsetX, offsetY, contentW, contentH };
}

export function worldToMinimap(
  x: number,
  y: number,
  transform: MinimapTransform,
): { readonly bx: number; readonly by: number } {
  return {
    bx: transform.offsetX + (x - transform.minX) * transform.scale,
    by: transform.offsetY + (y - transform.minY) * transform.scale,
  };
}

export function nodeRectInMinimap(
  node: MinimapLayoutNode,
  transform: MinimapTransform,
): { readonly x: number; readonly y: number; readonly w: number; readonly h: number } {
  const topLeft = worldToMinimap(node.x, node.y, transform);
  const factor = transform.scale;
  return {
    x: topLeft.bx,
    y: topLeft.by,
    w: node.w * factor,
    h: node.h * factor,
  };
}

export function nodeCenterInMinimap(
  node: MinimapLayoutNode,
  transform: MinimapTransform,
): { readonly cx: number; readonly cy: number } {
  const center = worldToMinimap(node.x + node.w / 2, node.y + node.h / 2, transform);
  return { cx: center.bx, cy: center.by };
}

export function minimapClickToWorld(
  clientPos: { readonly x: number; readonly y: number },
  svgRect: DOMRect,
  transform: MinimapTransform,
  boxSize: { readonly w: number; readonly h: number },
): { readonly x: number; readonly y: number } {
  const localX = ((clientPos.x - svgRect.left) / svgRect.width) * boxSize.w;
  const localY = ((clientPos.y - svgRect.top) / svgRect.height) * boxSize.h;
  return {
    x: transform.minX + (localX - transform.offsetX) / transform.scale,
    y: transform.minY + (localY - transform.offsetY) / transform.scale,
  };
}
