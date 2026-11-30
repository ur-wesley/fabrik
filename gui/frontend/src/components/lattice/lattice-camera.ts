import { describeNodeLabel, normalizeSizes } from './lattice-tree-helpers';
import type {
  LatticeCameraFrame,
  LatticeNode,
  LatticeSplitNode,
  LatticeZoomBreadcrumb,
} from './lattice-types';

export const ROOT_CAMERA_FRAME: LatticeCameraFrame = { x: 0, y: 0, w: 1, h: 1 };
const MIN_CAMERA_SPAN = 0.04;

interface LatticeNodePathEntry {
  readonly nodeId: string;
  readonly bounds: LatticeCameraFrame;
}

function clamp(value: number, min: number, max: number): number {
  return Math.min(max, Math.max(min, value));
}

function rectContainsPoint(
  bounds: LatticeCameraFrame,
  x: number,
  y: number,
  epsilon = 0.001,
): boolean {
  return (
    x >= bounds.x - epsilon &&
    x <= bounds.x + bounds.w + epsilon &&
    y >= bounds.y - epsilon &&
    y <= bounds.y + bounds.h + epsilon
  );
}

function visitSplitChildrenBounds(
  split: LatticeSplitNode,
  bounds: LatticeCameraFrame,
  visitor: (child: LatticeNode, childBounds: LatticeCameraFrame) => boolean | void,
): boolean {
  const weights = normalizeSizes(split.sizes, split.children.length);
  let cursorX = bounds.x;
  let cursorY = bounds.y;

  for (let i = 0; i < split.children.length; i += 1) {
    const child = split.children[i];
    const weight = weights[i] ?? 0;
    if (child === undefined) {
      continue;
    }
    let childBounds: LatticeCameraFrame;
    if (split.direction === 'row') {
      const childW = (bounds.w * weight) / 100;
      childBounds = { x: cursorX, y: bounds.y, w: childW, h: bounds.h };
      cursorX += childW;
    } else {
      const childH = (bounds.h * weight) / 100;
      childBounds = { x: bounds.x, y: cursorY, w: bounds.w, h: childH };
      cursorY += childH;
    }
    if (visitor(child, childBounds) === true) {
      return true;
    }
  }
  return false;
}

export function isRootCamera(frame: LatticeCameraFrame): boolean {
  return frame.w >= 0.992 && frame.h >= 0.992 && frame.x <= 0.008 && frame.y <= 0.008;
}

export function clampCameraFrame(frame: LatticeCameraFrame): LatticeCameraFrame {
  const w = clamp(frame.w, MIN_CAMERA_SPAN, 1);
  const h = clamp(frame.h, MIN_CAMERA_SPAN, 1);
  const x = clamp(frame.x, 0, Math.max(0, 1 - w));
  const y = clamp(frame.y, 0, Math.max(0, 1 - h));
  if (w >= 0.992 && h >= 0.992) {
    return ROOT_CAMERA_FRAME;
  }
  return { x, y, w, h };
}

function walkNodePath(
  node: LatticeNode,
  targetId: string,
  bounds: LatticeCameraFrame,
  acc: LatticeNodePathEntry[],
): boolean {
  acc.push({ nodeId: node.id, bounds });
  if (node.id === targetId) {
    return true;
  }
  if (node.kind === 'tabs') {
    acc.pop();
    return false;
  }
  const hit = visitSplitChildrenBounds(node, bounds, (child, childBounds) =>
    walkNodePath(child, targetId, childBounds, acc),
  );
  if (!hit) {
    acc.pop();
  }
  return hit;
}

export function findNodePathWithBounds(
  root: LatticeNode,
  targetId: string,
): LatticeNodePathEntry[] {
  const acc: LatticeNodePathEntry[] = [];
  walkNodePath(root, targetId, ROOT_CAMERA_FRAME, acc);
  return acc;
}

export function computeNodeBounds(
  node: LatticeNode,
  targetId: string,
  bounds: LatticeCameraFrame = ROOT_CAMERA_FRAME,
): LatticeCameraFrame | null {
  const subPath: LatticeNodePathEntry[] = [];
  if (!walkNodePath(node, targetId, bounds, subPath)) {
    return null;
  }
  return subPath.at(-1)?.bounds ?? null;
}

function interpolateAxis(input: {
  readonly startPos: number;
  readonly startSpan: number;
  readonly endPos: number;
  readonly endSpan: number;
  readonly t: number;
}): { readonly pos: number; readonly span: number } {
  const u = clamp(input.t, 0, 1);
  const diffSpan = input.startSpan - input.endSpan;
  if (Math.abs(diffSpan) < 1e-5) {
    return {
      pos: input.startPos + (input.endPos - input.startPos) * u,
      span: input.startSpan,
    };
  }
  const span = input.startSpan * Math.pow(input.endSpan / input.startSpan, u);
  const ratio = clamp((input.startSpan - span) / diffSpan, 0, 1);
  return {
    pos: input.startPos + (input.endPos - input.startPos) * ratio,
    span,
  };
}

export function interpolateCameraFrame(
  a: LatticeCameraFrame,
  b: LatticeCameraFrame,
  t: number,
): LatticeCameraFrame {
  const xAxis = interpolateAxis({
    startPos: a.x,
    startSpan: a.w,
    endPos: b.x,
    endSpan: b.w,
    t,
  });
  const yAxis = interpolateAxis({
    startPos: a.y,
    startSpan: a.h,
    endPos: b.y,
    endSpan: b.h,
    t,
  });
  return clampCameraFrame({
    x: xAxis.pos,
    y: yAxis.pos,
    w: xAxis.span,
    h: yAxis.span,
  });
}

function estimatePathProgress(
  path: readonly LatticeNodePathEntry[],
  currentCamera: LatticeCameraFrame,
): number {
  if (path.length <= 1 || isRootCamera(currentCamera)) {
    return 0;
  }
  const currentLogArea = Math.log(Math.max(1e-6, currentCamera.w * currentCamera.h));
  for (let i = 0; i < path.length - 1; i += 1) {
    const a = path[i]?.bounds;
    const b = path[i + 1]?.bounds;
    if (a === undefined || b === undefined) {
      continue;
    }
    const logA = Math.log(Math.max(1e-6, a.w * a.h));
    const logB = Math.log(Math.max(1e-6, b.w * b.h));
    if (currentLogArea >= logA - 1e-4) {
      return i;
    }
    if (currentLogArea >= logB - 1e-4 && logA > logB + 1e-6) {
      return i + clamp((logA - currentLogArea) / (logA - logB), 0, 1);
    }
  }
  return path.length - 1;
}

export function stepCameraAlongPath(input: {
  readonly root: LatticeNode;
  readonly currentCamera: LatticeCameraFrame;
  readonly targetNodeId: string;
  readonly deltaProgress: number;
}): { readonly camera: LatticeCameraFrame; readonly nodeId: string | null } {
  const path = findNodePathWithBounds(input.root, input.targetNodeId);
  if (path.length <= 1) {
    return { camera: input.currentCamera, nodeId: null };
  }
  const currentPos = estimatePathProgress(path, input.currentCamera);
  const nextPos = clamp(currentPos + input.deltaProgress, 0, path.length - 1);
  if (nextPos <= 0.015) {
    return { camera: ROOT_CAMERA_FRAME, nodeId: null };
  }
  const idx = Math.min(path.length - 2, Math.floor(nextPos));
  const u = nextPos - idx;
  const from = path[idx]?.bounds ?? ROOT_CAMERA_FRAME;
  const to = path[idx + 1]?.bounds ?? from;
  const activeEntry = u >= 0.5 ? path[idx + 1] : path[idx];
  return {
    camera: interpolateCameraFrame(from, to, u),
    nodeId: activeEntry?.nodeId ?? null,
  };
}

export function stepDiscreteLevelAlongPath(input: {
  readonly root: LatticeNode;
  readonly currentCamera: LatticeCameraFrame;
  readonly targetNodeId: string;
  readonly direction: 1 | -1;
}): LatticeNodePathEntry | null {
  const path = findNodePathWithBounds(input.root, input.targetNodeId);
  if (path.length === 0) {
    return null;
  }
  if (input.direction > 0) {
    for (const entry of path) {
      if (
        entry.bounds.w < input.currentCamera.w - 0.01 ||
        entry.bounds.h < input.currentCamera.h - 0.01
      ) {
        return entry;
      }
    }
    return path.at(-1) ?? null;
  }

  for (let i = path.length - 1; i >= 0; i -= 1) {
    const entry = path[i];
    if (
      entry !== undefined &&
      (entry.bounds.w > input.currentCamera.w + 0.01 ||
        entry.bounds.h > input.currentCamera.h + 0.01)
    ) {
      return entry;
    }
  }
  return path[0] ?? null;
}

export function zoomCameraAroundPoint(input: {
  readonly frame: LatticeCameraFrame;
  readonly factor: number;
  readonly anchorX: number;
  readonly anchorY: number;
}): LatticeCameraFrame {
  const anchorX = clamp(input.anchorX, 0, 1);
  const anchorY = clamp(input.anchorY, 0, 1);
  const wx = input.frame.x + anchorX * input.frame.w;
  const wy = input.frame.y + anchorY * input.frame.h;
  const nextW = clamp(input.frame.w * input.factor, MIN_CAMERA_SPAN, 1);
  const nextH = clamp(input.frame.h * input.factor, MIN_CAMERA_SPAN, 1);
  if (nextW >= 0.992 && nextH >= 0.992) {
    return ROOT_CAMERA_FRAME;
  }
  return clampCameraFrame({
    x: wx - anchorX * nextW,
    y: wy - anchorY * nextH,
    w: nextW,
    h: nextH,
  });
}

export function panCameraBy(input: {
  readonly frame: LatticeCameraFrame;
  readonly deltaNormX: number;
  readonly deltaNormY: number;
}): LatticeCameraFrame {
  return clampCameraFrame({
    ...input.frame,
    x: input.frame.x - input.deltaNormX * input.frame.w,
    y: input.frame.y - input.deltaNormY * input.frame.h,
  });
}

function walkEnclosingPath(input: {
  readonly node: LatticeNode;
  readonly bounds: LatticeCameraFrame;
  readonly camera: LatticeCameraFrame;
  readonly resolveTitle: (viewId: string) => string;
  readonly out: LatticeZoomBreadcrumb[];
}): void {
  const { node, bounds, camera, resolveTitle, out } = input;
  const cx = camera.x + camera.w * 0.5;
  const cy = camera.y + camera.h * 0.5;
  if (!rectContainsPoint(bounds, cx, cy)) {
    return;
  }

  const smallerThanRoot = bounds.w < 0.99 || bounds.h < 0.99;
  const coversCamera = camera.w <= bounds.w + 0.02 && camera.h <= bounds.h + 0.02;
  if (smallerThanRoot && coversCamera) {
    out.push({ nodeId: node.id, label: describeNodeLabel(node, resolveTitle) });
  }
  if (node.kind === 'tabs') {
    return;
  }
  visitSplitChildrenBounds(node, bounds, (child, childBounds) => {
    walkEnclosingPath({ node: child, bounds: childBounds, camera, resolveTitle, out });
  });
}

export function findEnclosingZoomPath(
  root: LatticeNode,
  camera: LatticeCameraFrame,
  resolveTitle: (viewId: string) => string,
): LatticeZoomBreadcrumb[] {
  if (isRootCamera(camera)) {
    return [];
  }
  const out: LatticeZoomBreadcrumb[] = [];
  walkEnclosingPath({ node: root, bounds: ROOT_CAMERA_FRAME, camera, resolveTitle, out });
  return out;
}

export function cameraMagnification(frame: LatticeCameraFrame): number {
  const scale = 1 / Math.max(MIN_CAMERA_SPAN, Math.min(frame.w, frame.h));
  return Math.max(1, Math.round(scale * 10) / 10);
}

export function findFreeZoomSnapTarget(
  root: LatticeNode,
  camera: LatticeCameraFrame,
): LatticeCameraFrame | null {
  if (isRootCamera(camera)) {
    return null;
  }
  if (camera.w >= 0.9 && camera.h >= 0.9) {
    return ROOT_CAMERA_FRAME;
  }
  const cx = camera.x + camera.w * 0.5;
  const cy = camera.y + camera.h * 0.5;

  let best: LatticeCameraFrame | null = null;
  let bestScore = Number.POSITIVE_INFINITY;

  const visit = (node: LatticeNode, bounds: LatticeCameraFrame): void => {
    if (!rectContainsPoint(bounds, cx, cy, 0.01)) {
      return;
    }
    if (bounds.w < 0.99 || bounds.h < 0.99) {
      const relW = Math.abs(bounds.w - camera.w) / bounds.w;
      const relH = Math.abs(bounds.h - camera.h) / bounds.h;
      if (relW <= 0.14 && relH <= 0.14) {
        const score = relW + relH;
        if (score < bestScore) {
          bestScore = score;
          best = bounds;
        }
      }
    }
    if (node.kind === 'split') {
      visitSplitChildrenBounds(node, bounds, (child, childBounds) => {
        visit(child, childBounds);
      });
    }
  };

  visit(root, ROOT_CAMERA_FRAME);
  return best;
}
