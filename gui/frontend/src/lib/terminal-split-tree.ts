import type {
  TerminalSplitBranchNode,
  TerminalSplitDirection,
  TerminalSplitLeafNode,
  TerminalSplitNode,
  TerminalTab,
} from '../types/terminal';

export const MIN_TERMINAL_SPLIT_RATIO = 0.1;
export const MAX_TERMINAL_SPLIT_RATIO = 0.9;

export interface TerminalSplitRect {
  readonly left: number;
  readonly top: number;
  readonly width: number;
  readonly height: number;
}

export interface TerminalSplitHandle {
  readonly splitId: string;
  readonly direction: TerminalSplitDirection;
  readonly ratio: number;
  readonly left: number;
  readonly top: number;
  readonly width: number;
  readonly height: number;
  readonly containerWidthPct: number;
  readonly containerHeightPct: number;
  readonly firstSpanCount: number;
  readonly secondSpanCount: number;
}

export interface TerminalSplitGeometry {
  readonly leafRects: ReadonlyMap<string, TerminalSplitRect>;
  readonly handles: readonly TerminalSplitHandle[];
}

interface SplitOutcome {
  readonly node: TerminalSplitNode;
  readonly found: boolean;
}

interface ToggleOutcome {
  readonly node: TerminalSplitNode;
  readonly handled: boolean;
}

interface GeometryAccumulator {
  readonly leafRects: Map<string, TerminalSplitRect>;
  readonly handles: TerminalSplitHandle[];
}

export function clampSplitRatio(ratio: number): number {
  if (!Number.isFinite(ratio)) return 0.5;
  return Math.min(MAX_TERMINAL_SPLIT_RATIO, Math.max(MIN_TERMINAL_SPLIT_RATIO, ratio));
}

export function createLeafNode(sessionId: string): TerminalSplitLeafNode {
  return { kind: 'leaf', sessionId };
}

export function buildLinearSplitTree(
  panes: readonly string[],
  direction: TerminalSplitDirection,
  idPrefix = 'split',
): TerminalSplitNode {
  if (panes.length === 0) return createLeafNode('');
  return buildLinearLevel(panes, direction, idPrefix, 0);
}

function buildLinearLevel(
  panes: readonly string[],
  direction: TerminalSplitDirection,
  idPrefix: string,
  offset: number,
): TerminalSplitNode {
  const [firstId = '', ...rest] = panes;
  if (rest.length === 0) return createLeafNode(firstId);
  const node: TerminalSplitBranchNode = {
    kind: 'split',
    id: `${idPrefix}-${offset}`,
    direction,
    ratio: 1 / panes.length,
    first: createLeafNode(firstId),
    second: buildLinearLevel(rest, direction, idPrefix, offset + 1),
  };
  return node;
}

export function collectLeafSessionIds(node: TerminalSplitNode): string[] {
  if (node.kind === 'leaf') return [node.sessionId];
  return [...collectLeafSessionIds(node.first), ...collectLeafSessionIds(node.second)];
}

export function normalizeTerminalLayout(
  layout: TerminalSplitNode | undefined,
  panes: readonly string[],
  fallbackDirection: TerminalSplitDirection,
): TerminalSplitNode {
  if (layout === undefined) return buildLinearSplitTree(panes, fallbackDirection);
  if (!sameSessionSet(collectLeafSessionIds(layout), panes)) {
    return buildLinearSplitTree(panes, fallbackDirection);
  }
  return clampLayoutRatios(layout);
}

export function resolveTerminalLayout(
  tab: Pick<TerminalTab, 'layout' | 'panes' | 'splitDirection'>,
): TerminalSplitNode {
  return normalizeTerminalLayout(tab.layout, tab.panes, tab.splitDirection);
}

// oxlint-disable-next-line eslint/max-params -- binary split target, new session, direction and split id are all required.
export function splitLeafInTree(
  root: TerminalSplitNode,
  targetSessionId: string,
  newSessionId: string,
  direction: TerminalSplitDirection,
  splitId: string,
): TerminalSplitNode {
  const replace = (node: TerminalSplitNode): SplitOutcome => {
    if (node.kind === 'leaf') {
      if (node.sessionId !== targetSessionId) return { node, found: false };
      return {
        found: true,
        node: {
          kind: 'split',
          id: splitId,
          direction,
          ratio: 0.5,
          first: node,
          second: createLeafNode(newSessionId),
        },
      };
    }
    const firstResult = replace(node.first);
    if (firstResult.found) return { node: { ...node, first: firstResult.node }, found: true };
    const secondResult = replace(node.second);
    if (secondResult.found) return { node: { ...node, second: secondResult.node }, found: true };
    return { node, found: false };
  };
  const outcome = replace(root);
  if (outcome.found) return outcome.node;
  return wrapRightmostLeaf(root, newSessionId, direction, splitId);
}

export function removeLeafFromTree(
  root: TerminalSplitNode,
  sessionId: string,
): TerminalSplitNode | null {
  if (root.kind === 'leaf') return root.sessionId === sessionId ? null : root;
  const first = removeLeafFromTree(root.first, sessionId);
  const second = removeLeafFromTree(root.second, sessionId);
  if (first === null) return root.second;
  if (second === null) return root.first;
  if (first === root.first && second === root.second) return root;
  return { ...root, first, second };
}

export function replaceLeafInTree(
  root: TerminalSplitNode,
  oldSessionId: string,
  newSessionId: string,
): TerminalSplitNode {
  if (root.kind === 'leaf') {
    return root.sessionId === oldSessionId ? createLeafNode(newSessionId) : root;
  }
  const first = replaceLeafInTree(root.first, oldSessionId, newSessionId);
  const second = replaceLeafInTree(root.second, oldSessionId, newSessionId);
  if (first === root.first && second === root.second) return root;
  return { ...root, first, second };
}

export function remapTreeLeaves(
  root: TerminalSplitNode,
  mapping: ReadonlyMap<string, string>,
): TerminalSplitNode {
  if (root.kind === 'leaf') {
    const mapped = mapping.get(root.sessionId);
    if (mapped === undefined || mapped === root.sessionId) return root;
    return createLeafNode(mapped);
  }
  const first = remapTreeLeaves(root.first, mapping);
  const second = remapTreeLeaves(root.second, mapping);
  if (first === root.first && second === root.second) return root;
  return { ...root, first, second };
}

export function updateSplitRatio(
  root: TerminalSplitNode,
  splitId: string,
  ratio: number,
): TerminalSplitNode {
  if (root.kind === 'leaf') return root;
  if (root.id === splitId) return { ...root, ratio: clampSplitRatio(ratio) };
  const first = updateSplitRatio(root.first, splitId, ratio);
  const second = updateSplitRatio(root.second, splitId, ratio);
  if (first === root.first && second === root.second) return root;
  return { ...root, first, second };
}

export function toggleFocusedSplitDirection(
  root: TerminalSplitNode,
  focusedSessionId: string,
): TerminalSplitNode {
  if (root.kind === 'leaf') return root;
  const outcome = toggleParentSplit(root, focusedSessionId);
  if (outcome.handled) return outcome.node;
  return { ...root, direction: flipDirection(root.direction) };
}

export function findParentSplitDirection(
  root: TerminalSplitNode,
  sessionId: string,
  fallback: TerminalSplitDirection,
): TerminalSplitDirection {
  const parent = findParentSplitNode(root, sessionId);
  if (parent !== null) return parent.direction;
  return root.kind === 'split' ? root.direction : fallback;
}

export function computeSplitGeometry(root: TerminalSplitNode): TerminalSplitGeometry {
  const accumulator: GeometryAccumulator = { leafRects: new Map(), handles: [] };
  assignGeometry(root, { left: 0, top: 0, width: 100, height: 100 }, accumulator);
  return { leafRects: accumulator.leafRects, handles: accumulator.handles };
}

function sameSessionSet(left: readonly string[], right: readonly string[]): boolean {
  const leftSet = sessionIdSet(left);
  const rightSet = sessionIdSet(right);
  if (leftSet.size !== rightSet.size) return false;
  for (const id of leftSet) {
    if (!rightSet.has(id)) return false;
  }
  return true;
}

function sessionIdSet(ids: readonly string[]): Set<string> {
  const set = new Set<string>();
  for (const id of ids) {
    if (id !== '') set.add(id);
  }
  return set;
}

function clampLayoutRatios(node: TerminalSplitNode): TerminalSplitNode {
  if (node.kind === 'leaf') return node;
  return {
    ...node,
    ratio: clampSplitRatio(node.ratio),
    first: clampLayoutRatios(node.first),
    second: clampLayoutRatios(node.second),
  };
}

function wrapRightmostLeaf(
  node: TerminalSplitNode,
  newSessionId: string,
  direction: TerminalSplitDirection,
  splitId: string,
): TerminalSplitNode {
  if (node.kind === 'leaf') {
    return {
      kind: 'split',
      id: splitId,
      direction,
      ratio: 0.5,
      first: node,
      second: createLeafNode(newSessionId),
    };
  }
  return { ...node, second: wrapRightmostLeaf(node.second, newSessionId, direction, splitId) };
}

function toggleParentSplit(node: TerminalSplitNode, sessionId: string): ToggleOutcome {
  if (node.kind === 'leaf') return { node, handled: false };
  if (isTargetLeaf(node.first, sessionId) || isTargetLeaf(node.second, sessionId)) {
    return { node: { ...node, direction: flipDirection(node.direction) }, handled: true };
  }
  const first = toggleParentSplit(node.first, sessionId);
  if (first.handled) return { node: { ...node, first: first.node }, handled: true };
  const second = toggleParentSplit(node.second, sessionId);
  if (second.handled) return { node: { ...node, second: second.node }, handled: true };
  return { node, handled: false };
}

function findParentSplitNode(
  node: TerminalSplitNode,
  sessionId: string,
): TerminalSplitBranchNode | null {
  if (node.kind === 'leaf') return null;
  if (isTargetLeaf(node.first, sessionId) || isTargetLeaf(node.second, sessionId)) return node;
  const first = findParentSplitNode(node.first, sessionId);
  if (first !== null) return first;
  return findParentSplitNode(node.second, sessionId);
}

function isTargetLeaf(node: TerminalSplitNode, sessionId: string): boolean {
  return node.kind === 'leaf' && node.sessionId === sessionId;
}

function flipDirection(direction: TerminalSplitDirection): TerminalSplitDirection {
  return direction === 'horizontal' ? 'vertical' : 'horizontal';
}

function countAxisSpans(node: TerminalSplitNode, axis: TerminalSplitDirection): number {
  if (node.kind === 'leaf') return 1;
  const first = countAxisSpans(node.first, axis);
  const second = countAxisSpans(node.second, axis);
  return node.direction === axis ? first + second : Math.max(first, second);
}

function assignGeometry(
  node: TerminalSplitNode,
  rect: TerminalSplitRect,
  accumulator: GeometryAccumulator,
): void {
  if (node.kind === 'leaf') {
    accumulator.leafRects.set(node.sessionId, rect);
    return;
  }
  if (node.direction === 'horizontal') {
    const firstWidth = rect.width * node.ratio;
    const secondWidth = rect.width - firstWidth;
    const splitX = rect.left + firstWidth;
    accumulator.handles.push({
      splitId: node.id,
      direction: 'horizontal',
      ratio: node.ratio,
      left: splitX,
      top: rect.top,
      width: 0,
      height: rect.height,
      containerWidthPct: rect.width,
      containerHeightPct: rect.height,
      firstSpanCount: countAxisSpans(node.first, 'horizontal'),
      secondSpanCount: countAxisSpans(node.second, 'horizontal'),
    });
    assignGeometry(
      node.first,
      { left: rect.left, top: rect.top, width: firstWidth, height: rect.height },
      accumulator,
    );
    assignGeometry(
      node.second,
      { left: splitX, top: rect.top, width: secondWidth, height: rect.height },
      accumulator,
    );
    return;
  }
  const firstHeight = rect.height * node.ratio;
  const secondHeight = rect.height - firstHeight;
  const splitY = rect.top + firstHeight;
  accumulator.handles.push({
    splitId: node.id,
    direction: 'vertical',
    ratio: node.ratio,
    left: rect.left,
    top: splitY,
    width: rect.width,
    height: 0,
    containerWidthPct: rect.width,
    containerHeightPct: rect.height,
    firstSpanCount: countAxisSpans(node.first, 'vertical'),
    secondSpanCount: countAxisSpans(node.second, 'vertical'),
  });
  assignGeometry(
    node.first,
    { left: rect.left, top: rect.top, width: rect.width, height: firstHeight },
    accumulator,
  );
  assignGeometry(
    node.second,
    { left: rect.left, top: splitY, width: rect.width, height: secondHeight },
    accumulator,
  );
}
