import { createSignal, onCleanup, type Accessor } from 'solid-js';
import { prefersReducedMotion } from '../../lib/appearance';
import {
  clampCameraFrame,
  computeNodeBounds,
  findEnclosingZoomPath,
  findFreeZoomSnapTarget,
  interpolateCameraFrame,
  isRootCamera,
  panCameraBy,
  ROOT_CAMERA_FRAME,
  stepCameraAlongPath,
  stepDiscreteLevelAlongPath,
  zoomCameraAroundPoint,
} from './lattice-camera';
import { resetZoom, zoomIntoNode, zoomOutOneLevel, zoomToBreadcrumb } from './lattice-tree-ops';
import type { LatticeCameraFrame, LatticeWorkspaceState, LatticeZoomMode } from './lattice-types';

const CAMERA_ANIMATION_MS = 300;
const WHEEL_SNAP_THRESHOLD = 24;
const WHEEL_ACCUM_IDLE_MS = 180;
const FREE_SETTLE_DELAY_MS = 220;

function shouldSnapCameraInstantly(): boolean {
  if (typeof process !== 'undefined' && process.env?.NODE_ENV === 'test') {
    return true;
  }
  if (typeof navigator !== 'undefined' && /happy-?dom|jsdom/iu.test(navigator.userAgent)) {
    return true;
  }
  if (typeof window !== 'undefined' && typeof requestAnimationFrame === 'function') {
    return prefersReducedMotion();
  }
  return typeof requestAnimationFrame !== 'function';
}

export interface LatticeCameraControllerOptions {
  readonly initialCamera: LatticeCameraFrame;
  readonly state: Accessor<LatticeWorkspaceState>;
  readonly commitState: (next: LatticeWorkspaceState, skipNormalize?: boolean) => void;
  readonly resolveTitle: (viewId: string) => string;
  readonly zoomMode: Accessor<LatticeZoomMode>;
}

export interface LatticeWheelZoomInput {
  readonly targetNodeId: string | null;
  readonly deltaY: number;
  readonly anchorX: number;
  readonly anchorY: number;
}

export function createLatticeCameraController(opts: LatticeCameraControllerOptions) {
  const [camera, setCamera] = createSignal<LatticeCameraFrame>(opts.initialCamera);
  let animFrameId: number | null = null;
  let virtualTargetCamera: LatticeCameraFrame | null = null;
  let wheelAccum = 0;
  let lastWheelDir: 1 | -1 | 0 = 0;
  let lastSnapAt = 0;
  let wheelResetTimer: ReturnType<typeof setTimeout> | null = null;
  let freeSettleTimer: ReturnType<typeof setTimeout> | null = null;

  const clearWheelTimers = (): void => {
    if (wheelResetTimer !== null) {
      clearTimeout(wheelResetTimer);
      wheelResetTimer = null;
    }
    if (freeSettleTimer !== null) {
      clearTimeout(freeSettleTimer);
      freeSettleTimer = null;
    }
  };

  const cancelAnimation = (): void => {
    if (animFrameId !== null && typeof cancelAnimationFrame === 'function') {
      cancelAnimationFrame(animFrameId);
    }
    animFrameId = null;
    virtualTargetCamera = null;
  };

  onCleanup(() => {
    cancelAnimation();
    clearWheelTimers();
  });

  const animateCameraTo = (rawTarget: LatticeCameraFrame): void => {
    const target = clampCameraFrame(rawTarget);
    cancelAnimation();
    if (shouldSnapCameraInstantly()) {
      setCamera(target);
      return;
    }
    const start = camera();
    const startTime = performance.now();
    virtualTargetCamera = target;

    const step = (now: number): void => {
      const t = Math.min(1, (now - startTime) / CAMERA_ANIMATION_MS);
      const eased = 1 - Math.pow(1 - t, 4);
      setCamera(interpolateCameraFrame(start, target, eased));
      if (t < 1) {
        animFrameId = requestAnimationFrame(step);
      } else {
        animFrameId = null;
        virtualTargetCamera = null;
        setCamera(target);
      }
    };
    animFrameId = requestAnimationFrame(step);
  };

  const syncCameraForStack = (nextState: LatticeWorkspaceState): void => {
    const topId = nextState.zoomStack.at(-1);
    if (topId === undefined) {
      animateCameraTo(ROOT_CAMERA_FRAME);
      return;
    }
    animateCameraTo(computeNodeBounds(nextState.root, topId) ?? ROOT_CAMERA_FRAME);
  };

  const syncCameraToState = (next: LatticeWorkspaceState): void => {
    clearWheelTimers();
    if (next.camera !== undefined) {
      animateCameraTo(next.camera);
    } else {
      syncCameraForStack(next);
    }
  };

  const zoomInto = (nodeId: string): void => {
    clearWheelTimers();
    const next = zoomIntoNode(opts.state(), nodeId);
    opts.commitState(next, true);
    syncCameraForStack(next);
  };

  const zoomOut = (): void => {
    clearWheelTimers();
    const current = opts.state();
    if (current.zoomStack.length > 0) {
      const next = zoomOutOneLevel(current);
      opts.commitState(next, true);
      syncCameraForStack(next);
      return;
    }
    const activeCamera = virtualTargetCamera ?? camera();
    if (!isRootCamera(activeCamera)) {
      const auto = findEnclosingZoomPath(current.root, activeCamera, opts.resolveTitle);
      const parent = auto.length > 1 ? auto[auto.length - 2] : undefined;
      const parentBounds =
        parent !== undefined ? computeNodeBounds(current.root, parent.nodeId) : null;
      animateCameraTo(parentBounds ?? ROOT_CAMERA_FRAME);
    }
  };

  const zoomToDepth = (depthIndex: number): void => {
    clearWheelTimers();
    const current = opts.state();
    if (current.zoomStack.length > 0) {
      const next = zoomToBreadcrumb(current, depthIndex);
      opts.commitState(next, true);
      syncCameraForStack(next);
      return;
    }
    if (depthIndex < 0) {
      animateCameraTo(ROOT_CAMERA_FRAME);
      return;
    }
    const activeCamera = virtualTargetCamera ?? camera();
    const crumb = findEnclosingZoomPath(current.root, activeCamera, opts.resolveTitle)[depthIndex];
    const bounds = crumb !== undefined ? computeNodeBounds(current.root, crumb.nodeId) : null;
    animateCameraTo(bounds ?? ROOT_CAMERA_FRAME);
  };

  const resetZoomAction = (): void => {
    clearWheelTimers();
    const next = resetZoom(opts.state());
    opts.commitState(next, true);
    animateCameraTo(ROOT_CAMERA_FRAME);
  };

  const zoomCameraAt = (factor: number, anchorX: number, anchorY: number): void => {
    clearWheelTimers();
    cancelAnimation();
    if (opts.state().zoomStack.length > 0) {
      opts.commitState(resetZoom(opts.state()), true);
    }
    setCamera((prev) => zoomCameraAroundPoint({ frame: prev, factor, anchorX, anchorY }));
  };

  const scheduleFreeSettle = (): void => {
    if (freeSettleTimer !== null) {
      clearTimeout(freeSettleTimer);
    }
    freeSettleTimer = setTimeout(() => {
      freeSettleTimer = null;
      const snapTarget = findFreeZoomSnapTarget(opts.state().root, camera());
      if (snapTarget !== null) {
        animateCameraTo(snapTarget);
      }
    }, FREE_SETTLE_DELAY_MS);
  };

  const zoomFocusAt = (input: LatticeWheelZoomInput): void => {
    const direction: 1 | -1 = input.deltaY < 0 ? 1 : -1;
    if (lastWheelDir !== 0 && lastWheelDir !== direction) {
      wheelAccum = 0;
    }
    lastWheelDir = direction;
    wheelAccum += input.deltaY;
    if (wheelResetTimer !== null) {
      clearTimeout(wheelResetTimer);
    }
    wheelResetTimer = setTimeout(() => {
      wheelAccum = 0;
      lastWheelDir = 0;
      wheelResetTimer = null;
    }, WHEEL_ACCUM_IDLE_MS);

    if (Math.abs(wheelAccum) < WHEEL_SNAP_THRESHOLD) {
      return;
    }
    const now = Date.now();
    const cooldownMs = Math.abs(input.deltaY) >= 60 ? 55 : 105;
    if (!shouldSnapCameraInstantly() && now - lastSnapAt < cooldownMs) {
      return;
    }
    wheelAccum = 0;
    lastSnapAt = now;

    if (input.targetNodeId === null) {
      if (direction < 0) {
        zoomOut();
      }
      return;
    }
    const baseCamera = virtualTargetCamera ?? camera();
    const nextEntry = stepDiscreteLevelAlongPath({
      root: opts.state().root,
      currentCamera: baseCamera,
      targetNodeId: input.targetNodeId,
      direction,
    });
    if (nextEntry === null) {
      return;
    }
    if (isRootCamera(nextEntry.bounds)) {
      resetZoomAction();
      return;
    }
    const next = zoomIntoNode(opts.state(), nextEntry.nodeId);
    opts.commitState(next, true);
    animateCameraTo(nextEntry.bounds);
  };

  const zoomFreeAt = (input: LatticeWheelZoomInput): void => {
    cancelAnimation();
    if (opts.state().zoomStack.length > 0) {
      opts.commitState(resetZoom(opts.state()), true);
    }
    const clamped = Math.max(-180, Math.min(180, input.deltaY));
    if (input.targetNodeId !== null) {
      const targetId = input.targetNodeId;
      const deltaProgress = (-clamped / 180) * 0.42;
      setCamera(
        (prev) =>
          stepCameraAlongPath({
            root: opts.state().root,
            currentCamera: prev,
            targetNodeId: targetId,
            deltaProgress,
          }).camera,
      );
      scheduleFreeSettle();
      return;
    }
    zoomCameraAt(Math.exp(clamped * 0.0025), input.anchorX, input.anchorY);
    scheduleFreeSettle();
  };

  const zoomIntoTargetAt = (input: LatticeWheelZoomInput): void => {
    if (input.deltaY === 0) {
      return;
    }
    if (opts.zoomMode() === 'focus') {
      zoomFocusAt(input);
      return;
    }
    zoomFreeAt(input);
  };

  const panCamera = (deltaNormX: number, deltaNormY: number): void => {
    clearWheelTimers();
    cancelAnimation();
    setCamera((prev) => panCameraBy({ frame: prev, deltaNormX, deltaNormY }));
  };

  return {
    camera,
    setCamera,
    syncCameraForStack,
    syncCameraToState,
    zoomInto,
    zoomOut,
    zoomToDepth,
    resetZoom: resetZoomAction,
    zoomIntoTargetAt,
    panCamera,
  };
}
