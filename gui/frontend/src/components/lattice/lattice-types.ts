import type { JSX } from 'solid-js';

export type LatticeSplitDirection = 'row' | 'col';

export type LatticeZoomMode = 'free' | 'focus';

export type LatticeDockEdge = 'left' | 'right' | 'top' | 'bottom';

export type LatticeDropZone = LatticeDockEdge | 'center';

export interface LatticeRect {
  readonly x: number;
  readonly y: number;
  readonly width: number;
  readonly height: number;
}

export interface LatticeCameraFrame {
  readonly x: number;
  readonly y: number;
  readonly w: number;
  readonly h: number;
}

export interface LatticeTabsNode {
  readonly id: string;
  readonly kind: 'tabs';
  readonly tabs: readonly string[];
  readonly activeTab: string | null;
  readonly pinnedTabs?: readonly string[];
}

export interface LatticeSplitNode {
  readonly id: string;
  readonly kind: 'split';
  readonly direction: LatticeSplitDirection;
  readonly sizes: readonly number[];
  readonly children: readonly LatticeNode[];
}

export type LatticeNode = LatticeTabsNode | LatticeSplitNode;

export interface LatticeFloatingWindow {
  readonly id: string;
  readonly title?: string;
  readonly rect: LatticeRect;
  readonly zIndex: number;
  readonly minimized?: boolean;
  readonly node: LatticeNode;
}

export interface LatticeWorkspaceState {
  readonly version: 1;
  readonly root: LatticeNode;
  readonly floating: readonly LatticeFloatingWindow[];
  readonly zoomStack: readonly string[];
  readonly focusedNodeId: string | null;
  readonly hiddenViewIds: readonly string[];
  readonly camera?: LatticeCameraFrame;
}

export type LatticeDropTarget =
  | {
      readonly kind: 'tab-insert';
      readonly tabsId: string;
      readonly index: number;
    }
  | {
      readonly kind: 'panel-zone';
      readonly nodeId: string;
      readonly zone: LatticeDropZone;
    }
  | {
      readonly kind: 'root-edge';
      readonly edge: LatticeDockEdge;
    }
  | {
      readonly kind: 'float-new';
      readonly rect: LatticeRect;
    };

export interface LatticeViewRenderContext {
  readonly viewId: string;
  readonly nodeId: string | null;
  readonly isActive: boolean;
  readonly isFloating: boolean;
  readonly isZoomed: boolean;
  readonly focusPanel: () => void;
  readonly zoomPanel: () => void;
}

export interface LatticeViewDefinition {
  readonly id: string;
  readonly title: string;
  readonly icon: string;
  readonly badge?: () => string | number | undefined;
  readonly closable?: boolean;
  readonly pinnable?: boolean;
  readonly render: (ctx: LatticeViewRenderContext) => JSX.Element;
}

export type LatticeDragData =
  | {
      readonly kind: 'tab';
      readonly viewId: string;
      readonly tabsId: string;
      readonly fromFloatId: string | null;
    }
  | {
      readonly kind: 'group';
      readonly nodeId: string;
      readonly fromFloatId: string | null;
      readonly label: string;
    };

export type LatticeDroppableData =
  | {
      readonly kind: 'tab-slot';
      readonly tabsId: string;
      readonly viewId: string;
      readonly index: number;
    }
  | {
      readonly kind: 'tabbar';
      readonly tabsId: string;
    }
  | {
      readonly kind: 'panel-zone';
      readonly nodeId: string;
      readonly zone: LatticeDropZone;
    }
  | {
      readonly kind: 'root-edge';
      readonly edge: LatticeDockEdge;
    };

export interface LatticeTabSortableData {
  readonly kind: 'tab';
  readonly viewId: string;
  readonly tabsId: string;
  readonly fromFloatId: string | null;
  readonly index: number;
  readonly [key: string]: unknown;
}

export interface LatticeZoomBreadcrumb {
  readonly nodeId: string;
  readonly label: string;
}
