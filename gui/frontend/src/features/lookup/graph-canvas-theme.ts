export interface GraphThemePalette {
  readonly labelColor: string;
  readonly backdropColor: string;
  readonly backdropBorderColor: string;
  readonly edgeColor: string;
  readonly edgeActiveColor: string;
  readonly edgeDimColor: string;
  readonly nodeDimColor: string;
  readonly selectedColor: string;
  readonly highlightColor: string;
}

export interface ReducerOverlayState {
  readonly theme: GraphThemePalette;
  readonly hovered: string | null;
  readonly selected: string | null | undefined;
  readonly highlights: ReadonlySet<string> | undefined;
  readonly clusterHighlights: ReadonlySet<string>;
  readonly selectedCluster: string | null;
  readonly useClusters: boolean;
  readonly hasNode: (id: string) => boolean;
  readonly areNeighbors: (a: string, b: string) => boolean;
  readonly hasExtremity: (edge: string, node: string) => boolean;
}

export function graphThemePalette(isDark: boolean): GraphThemePalette {
  if (isDark) {
    return {
      labelColor: '#e2e8f0',
      backdropColor: '#1e293b',
      backdropBorderColor: '#475569',
      edgeColor: '#64748b',
      edgeActiveColor: '#cbd5e1',
      edgeDimColor: '#334155',
      nodeDimColor: '#334155',
      selectedColor: '#f97316',
      highlightColor: '#38bdf8',
    };
  }
  return {
    labelColor: '#0f172a',
    backdropColor: '#ffffff',
    backdropBorderColor: '#cbd5e1',
    edgeColor: '#94a3b8',
    edgeActiveColor: '#334155',
    edgeDimColor: '#cbd5e1',
    nodeDimColor: '#cbd5e1',
    selectedColor: '#ea580c',
    highlightColor: '#0284c7',
  };
}

export function resolveFocusNode(state: ReducerOverlayState): string | null {
  if (state.hovered !== null && state.hasNode(state.hovered)) {
    return state.hovered;
  }
  if (
    state.selected !== undefined &&
    state.selected !== null &&
    state.selected !== '' &&
    state.hasNode(state.selected)
  ) {
    return state.selected;
  }
  return null;
}

export function reduceCanvasNode<T extends { readonly size?: number }>(
  node: string,
  data: T,
  state: ReducerOverlayState,
): T & {
  labelColor: string;
  backdropColor: string;
  backdropBorderColor: string;
  backdropBorderWidth: number;
  color?: string;
  size?: number;
  labelVisibility?: 'auto' | 'visible' | 'hidden';
  zIndex?: number;
  opacity?: number;
  label?: string;
} {
  const baseSize = typeof data.size === 'number' ? data.size : 5;
  const focusNode = resolveFocusNode(state);
  const hasOverlay = state.highlights !== undefined && state.highlights.size > 0;
  const next: T & {
    labelColor: string;
    backdropColor: string;
    backdropBorderColor: string;
    backdropBorderWidth: number;
    color?: string;
    size?: number;
    labelVisibility?: 'auto' | 'visible' | 'hidden';
    zIndex?: number;
    opacity?: number;
    label?: string;
  } = {
    ...data,
    labelColor: state.theme.labelColor,
    backdropColor: state.theme.backdropColor,
    backdropBorderColor: state.theme.backdropBorderColor,
    backdropBorderWidth: 1,
  };

  if (node === state.selected || (state.useClusters && node === state.selectedCluster)) {
    next.color = state.theme.selectedColor;
    next.size = baseSize * 1.45;
    next.labelVisibility = 'visible';
    next.zIndex = 3;
    return next;
  }
  if (node === state.hovered) {
    next.size = baseSize * 1.3;
    next.labelVisibility = 'visible';
    next.zIndex = 3;
    return next;
  }
  if (
    state.highlights?.has(node) === true ||
    (state.useClusters && state.clusterHighlights.has(node))
  ) {
    next.color = state.theme.highlightColor;
    next.size = baseSize * 1.25;
    next.labelVisibility = 'visible';
    next.zIndex = 2;
    return next;
  }
  if (focusNode !== null && state.areNeighbors(focusNode, node)) {
    next.labelVisibility = 'visible';
    next.zIndex = 1;
    return next;
  }
  if (
    (hasOverlay && (!state.useClusters || state.clusterHighlights.size > 0)) ||
    state.hovered !== null
  ) {
    next.color = state.theme.nodeDimColor;
    next.opacity = 0.16;
    next.label = '';
    next.zIndex = 0;
  }
  return next;
}

export function reduceCanvasEdge<T extends { readonly size?: number }>(
  edge: string,
  data: T,
  state: ReducerOverlayState,
): T & { color: string; size?: number; opacity: number; zIndex?: number } {
  const focusNode = resolveFocusNode(state);
  const hasOverlay = state.highlights !== undefined && state.highlights.size > 0;
  const baseSize = typeof data.size === 'number' ? data.size : 0.8;
  if (focusNode !== null && state.hasExtremity(edge, focusNode)) {
    return {
      ...data,
      color: state.theme.edgeActiveColor,
      size: Math.max(1.4, baseSize * 1.4),
      opacity: 0.95,
      zIndex: 2,
    };
  }
  if (hasOverlay || state.hovered !== null) {
    return {
      ...data,
      color: state.theme.edgeDimColor,
      size: 0.4,
      opacity: 0.1,
    };
  }
  return {
    ...data,
    color: state.theme.edgeColor,
    opacity: 0.6,
  };
}
