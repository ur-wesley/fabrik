import { splitProps, type JSX } from 'solid-js';
import { FastTip } from '../../components/ui/action-tooltip';
import { Button } from '../../components/ui/button';
import { GlassSurface } from '../../components/ui/glass-surface';

export interface FlowCanvasControlsProps {
  readonly zoom: number;
  readonly onZoomOut: () => void;
  readonly onZoomIn: () => void;
  readonly onFit: () => void;
  readonly onAutoLayout: () => void;
}

export function FlowCanvasControls(props: FlowCanvasControlsProps): JSX.Element {
  const [local] = splitProps(props, ['zoom', 'onZoomOut', 'onZoomIn', 'onFit', 'onAutoLayout']);

  return (
    <GlassSurface
      data-flow-controls="true"
      class="absolute bottom-3 right-3 z-20 flex items-center gap-1 px-1.5 py-1"
      onPointerDown={(e) => e.stopPropagation()}
    >
      <FastTip label="Zoom out">
        <Button size="sm" variant="ghost" onClick={local.onZoomOut}>
          −
        </Button>
      </FastTip>
      <span class="min-w-11 text-center text-code tabular-nums text-muted">
        {Math.round(local.zoom * 100)}%
      </span>
      <FastTip label="Zoom in">
        <Button size="sm" variant="ghost" onClick={local.onZoomIn}>
          +
        </Button>
      </FastTip>
      <FastTip label="Fit workflow to window">
        <Button size="sm" variant="ghost" onClick={local.onFit}>
          Fit
        </Button>
      </FastTip>
      <FastTip label="Auto-layout with ELK">
        <Button size="sm" variant="ghost" onClick={local.onAutoLayout}>
          Layout
        </Button>
      </FastTip>
    </GlassSurface>
  );
}
