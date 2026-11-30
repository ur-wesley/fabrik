import { describe, expect, it } from 'bun:test';
import {
  cameraMagnification,
  computeNodeBounds,
  findEnclosingZoomPath,
  findNodePathWithBounds,
  panCameraBy,
  ROOT_CAMERA_FRAME,
  stepCameraAlongPath,
  stepDiscreteLevelAlongPath,
  zoomCameraAroundPoint,
} from './lattice-camera';
import type { LatticeNode } from './lattice-types';

const NESTED_ROOT: LatticeNode = {
  id: 'split-outer',
  kind: 'split',
  direction: 'row',
  sizes: [40, 60],
  children: [
    { id: 'tabs-left', kind: 'tabs', tabs: ['v1'], activeTab: 'v1' },
    {
      id: 'split-right',
      kind: 'split',
      direction: 'col',
      sizes: [25, 75],
      children: [
        { id: 'tabs-top', kind: 'tabs', tabs: ['v2'], activeTab: 'v2' },
        { id: 'tabs-bottom', kind: 'tabs', tabs: ['v3'], activeTab: 'v3' },
      ],
    },
  ],
};

describe('Lattice camera & fractal bounds math', () => {
  it('computes exact normalized bounds and ancestor paths for nested row/col splits', () => {
    expect(computeNodeBounds(NESTED_ROOT, 'split-outer')).toEqual(ROOT_CAMERA_FRAME);
    expect(computeNodeBounds(NESTED_ROOT, 'tabs-left')).toEqual({ x: 0, y: 0, w: 0.4, h: 1 });
    expect(computeNodeBounds(NESTED_ROOT, 'split-right')).toEqual({ x: 0.4, y: 0, w: 0.6, h: 1 });
    expect(computeNodeBounds(NESTED_ROOT, 'tabs-top')).toEqual({ x: 0.4, y: 0, w: 0.6, h: 0.25 });
    expect(computeNodeBounds(NESTED_ROOT, 'tabs-bottom')).toEqual({
      x: 0.4,
      y: 0.25,
      w: 0.6,
      h: 0.75,
    });
    expect(computeNodeBounds(NESTED_ROOT, 'missing')).toBeNull();

    const path = findNodePathWithBounds(NESTED_ROOT, 'tabs-top');
    expect(path.map((e) => e.nodeId)).toEqual(['split-outer', 'split-right', 'tabs-top']);
  });

  it('zooms smoothly along a target pane path and steps discretely in focus mode', () => {
    const mid = stepCameraAlongPath({
      root: NESTED_ROOT,
      currentCamera: ROOT_CAMERA_FRAME,
      targetNodeId: 'tabs-top',
      deltaProgress: 1,
    });
    expect(mid.camera).toEqual({ x: 0.4, y: 0, w: 0.6, h: 1 });

    const leaf = stepCameraAlongPath({
      root: NESTED_ROOT,
      currentCamera: mid.camera,
      targetNodeId: 'tabs-top',
      deltaProgress: 1,
    });
    expect(leaf.camera).toEqual({ x: 0.4, y: 0, w: 0.6, h: 0.25 });

    const rewound = stepCameraAlongPath({
      root: NESTED_ROOT,
      currentCamera: leaf.camera,
      targetNodeId: 'tabs-top',
      deltaProgress: -2,
    });
    expect(rewound.camera).toEqual(ROOT_CAMERA_FRAME);

    const stepIn = stepDiscreteLevelAlongPath({
      root: NESTED_ROOT,
      currentCamera: ROOT_CAMERA_FRAME,
      targetNodeId: 'tabs-top',
      direction: 1,
    });
    expect(stepIn?.nodeId).toBe('split-right');

    const stepOut = stepDiscreteLevelAlongPath({
      root: NESTED_ROOT,
      currentCamera: { x: 0.4, y: 0, w: 0.6, h: 0.25 },
      targetNodeId: 'tabs-top',
      direction: -1,
    });
    expect(stepOut?.nodeId).toBe('split-right');
  });

  it('keeps the cursor anchor invariant while zooming in and snaps cleanly back to root', () => {
    const anchorX = 0.7;
    const anchorY = 0.15;
    const zoomed = zoomCameraAroundPoint({
      frame: ROOT_CAMERA_FRAME,
      factor: 0.5,
      anchorX,
      anchorY,
    });

    expect(zoomed.w).toBeCloseTo(0.5, 5);
    expect(zoomed.h).toBeCloseTo(0.5, 5);
    expect(zoomed.x + anchorX * zoomed.w).toBeCloseTo(anchorX, 5);
    expect(zoomed.y + anchorY * zoomed.h).toBeCloseTo(anchorY, 5);
    expect(cameraMagnification(zoomed)).toBe(2);

    const out = zoomCameraAroundPoint({
      frame: zoomed,
      factor: 2.2,
      anchorX,
      anchorY,
    });
    expect(out).toEqual(ROOT_CAMERA_FRAME);
  });

  it('clamps panning within [0, 1] and syncs enclosing zoom breadcrumbs', () => {
    const frame = { x: 0.45, y: 0.3, w: 0.4, h: 0.4 };
    const panned = panCameraBy({ frame, deltaNormX: 0.5, deltaNormY: -10 });
    expect(panned.x).toBeCloseTo(0.25, 5);
    expect(panned.y).toBe(0.6);

    const deepFrame = { x: 0.5, y: 0.05, w: 0.2, h: 0.15 };
    const crumbs = findEnclosingZoomPath(NESTED_ROOT, deepFrame, (id) => id);
    expect(crumbs.map((c) => c.nodeId)).toEqual(['split-right', 'tabs-top']);
  });
});
