import { Popover } from '@kobalte/core/popover';
import type { JSX } from 'solid-js';
import { FastTip } from '../../components/ui/action-tooltip';
import { Button } from '../../components/ui/button';
import { PopoverBody, PopoverContent } from '../../components/ui/popover';
import { cn } from '../../lib/utils';
import type {
  GraphBackgroundPattern,
  GraphEdgeStyle,
  GraphGridIntensity,
  GraphGridSpacing,
  GraphPrefs,
} from './graph-background';

export interface CanvasOptionsPopoverProps {
  readonly prefs: GraphPrefs;
  readonly triggerClass: string;
  readonly popoverClass: string;
  readonly onPrefsChange: (next: GraphPrefs) => void;
  readonly onToggleMinimap: () => void;
  readonly onResetView: () => void;
}

export function CanvasOptionsPopover(props: CanvasOptionsPopoverProps): JSX.Element {
  const setBackground = (background: GraphBackgroundPattern): void => {
    props.onPrefsChange({ ...props.prefs, background });
  };
  const setSpacing = (spacing: GraphGridSpacing): void => {
    props.onPrefsChange({ ...props.prefs, spacing });
  };
  const setIntensity = (intensity: GraphGridIntensity): void => {
    props.onPrefsChange({ ...props.prefs, intensity });
  };
  const setEdgeStyle = (edgeStyle: GraphEdgeStyle): void => {
    props.onPrefsChange({ ...props.prefs, edgeStyle });
  };
  const setLayoutDirection = (layoutDirection: 'RIGHT' | 'DOWN'): void => {
    props.onPrefsChange({ ...props.prefs, layoutDirection });
  };
  const toggleSnap = (): void => {
    props.onPrefsChange({ ...props.prefs, snapToGrid: !props.prefs.snapToGrid });
  };
  const toggleAutoLinks = (): void => {
    props.onPrefsChange({ ...props.prefs, showAutoLinks: !props.prefs.showAutoLinks });
  };

  return (
    <FastTip label="Canvas options">
      <Popover>
        <Popover.Trigger class={props.triggerClass} aria-label="Canvas options">
          <span class="i-mdi-grid size-4" aria-hidden="true" />
          Canvas
        </Popover.Trigger>
        <PopoverContent class={props.popoverClass}>
          <PopoverBody>
            <p class="m-0 text-body-strong text-fg">Background</p>
            <div
              class="mt-2 grid grid-cols-4 gap-1 rounded-card border border-line bg-panel/60 p-1"
              role="group"
              aria-label="Background pattern"
            >
              <Button
                variant={props.prefs.background === 'dots' ? 'secondary' : 'ghost'}
                size="sm"
                onClick={() => setBackground('dots')}
                aria-pressed={props.prefs.background === 'dots'}
              >
                Dotted
              </Button>
              <Button
                variant={props.prefs.background === 'grid' ? 'secondary' : 'ghost'}
                size="sm"
                onClick={() => setBackground('grid')}
                aria-pressed={props.prefs.background === 'grid'}
              >
                Grid
              </Button>
              <Button
                variant={props.prefs.background === 'cross' ? 'secondary' : 'ghost'}
                size="sm"
                onClick={() => setBackground('cross')}
                aria-pressed={props.prefs.background === 'cross'}
              >
                Cross
              </Button>
              <Button
                variant={props.prefs.background === 'none' ? 'secondary' : 'ghost'}
                size="sm"
                onClick={() => setBackground('none')}
                aria-pressed={props.prefs.background === 'none'}
              >
                None
              </Button>
            </div>
            <p class="m-0 mt-3 text-body-strong text-fg">Spacing</p>
            <div
              class="mt-2 grid grid-cols-3 gap-1 rounded-card border border-line bg-panel/60 p-1"
              role="group"
              aria-label="Grid spacing"
            >
              <Button
                variant={props.prefs.spacing === 16 ? 'secondary' : 'ghost'}
                size="sm"
                onClick={() => setSpacing(16)}
                aria-pressed={props.prefs.spacing === 16}
              >
                16px
              </Button>
              <Button
                variant={props.prefs.spacing === 24 ? 'secondary' : 'ghost'}
                size="sm"
                onClick={() => setSpacing(24)}
                aria-pressed={props.prefs.spacing === 24}
              >
                24px
              </Button>
              <Button
                variant={props.prefs.spacing === 36 ? 'secondary' : 'ghost'}
                size="sm"
                onClick={() => setSpacing(36)}
                aria-pressed={props.prefs.spacing === 36}
              >
                36px
              </Button>
            </div>
            <p class="m-0 mt-3 text-body-strong text-fg">Intensity</p>
            <div
              class="mt-2 grid grid-cols-3 gap-1 rounded-card border border-line bg-panel/60 p-1"
              role="group"
              aria-label="Grid intensity"
            >
              <Button
                variant={props.prefs.intensity === 'subtle' ? 'secondary' : 'ghost'}
                size="sm"
                onClick={() => setIntensity('subtle')}
                aria-pressed={props.prefs.intensity === 'subtle'}
              >
                Subtle
              </Button>
              <Button
                variant={props.prefs.intensity === 'medium' ? 'secondary' : 'ghost'}
                size="sm"
                onClick={() => setIntensity('medium')}
                aria-pressed={props.prefs.intensity === 'medium'}
              >
                Medium
              </Button>
              <Button
                variant={props.prefs.intensity === 'strong' ? 'secondary' : 'ghost'}
                size="sm"
                onClick={() => setIntensity('strong')}
                aria-pressed={props.prefs.intensity === 'strong'}
              >
                Strong
              </Button>
            </div>
            <p class="m-0 mt-3 text-body-strong text-fg">Edges</p>
            <div
              class="mt-2 grid grid-cols-2 gap-1 rounded-card border border-line bg-panel/60 p-1"
              role="group"
              aria-label="Edge style"
            >
              <Button
                variant={props.prefs.edgeStyle === 'curved' ? 'secondary' : 'ghost'}
                size="sm"
                onClick={() => setEdgeStyle('curved')}
                aria-pressed={props.prefs.edgeStyle === 'curved'}
              >
                Curved
              </Button>
              <Button
                variant={props.prefs.edgeStyle === 'straight' ? 'secondary' : 'ghost'}
                size="sm"
                onClick={() => setEdgeStyle('straight')}
                aria-pressed={props.prefs.edgeStyle === 'straight'}
              >
                Straight
              </Button>
            </div>
            <p class="m-0 mt-3 text-body-strong text-fg">Layout direction</p>
            <div
              class="mt-2 grid grid-cols-2 gap-1 rounded-card border border-line bg-panel/60 p-1"
              role="group"
              aria-label="Layout direction"
            >
              <Button
                variant={props.prefs.layoutDirection === 'RIGHT' ? 'secondary' : 'ghost'}
                size="sm"
                onClick={() => setLayoutDirection('RIGHT')}
                aria-pressed={props.prefs.layoutDirection === 'RIGHT'}
              >
                Left → Right
              </Button>
              <Button
                variant={props.prefs.layoutDirection === 'DOWN' ? 'secondary' : 'ghost'}
                size="sm"
                onClick={() => setLayoutDirection('DOWN')}
                aria-pressed={props.prefs.layoutDirection === 'DOWN'}
              >
                Top → Down
              </Button>
            </div>
            <div class="mt-3 flex flex-col gap-2 border-t border-line pt-3">
              <FastTip label="Snap to grid" triggerClass="w-full">
                <Button
                  variant="outline"
                  size="sm"
                  onClick={toggleSnap}
                  aria-pressed={props.prefs.snapToGrid}
                  class="h-8 w-full justify-between px-3"
                >
                  <span>Snap to grid</span>
                  <span
                    class={cn(
                      'size-4',
                      props.prefs.snapToGrid
                        ? 'i-mdi-checkbox-marked text-accent-text'
                        : 'i-mdi-checkbox-blank-outline',
                    )}
                    aria-hidden="true"
                  />
                </Button>
              </FastTip>
              <FastTip label="Show minimap" triggerClass="w-full">
                <Button
                  variant="outline"
                  size="sm"
                  onClick={props.onToggleMinimap}
                  aria-pressed={props.prefs.showMinimap}
                  class="h-8 w-full justify-between px-3"
                >
                  <span>Show minimap</span>
                  <span
                    class={cn(
                      'size-4',
                      props.prefs.showMinimap
                        ? 'i-mdi-checkbox-marked text-accent-text'
                        : 'i-mdi-checkbox-blank-outline',
                    )}
                    aria-hidden="true"
                  />
                </Button>
              </FastTip>
              <FastTip label="Show auto-links" triggerClass="w-full">
                <Button
                  variant="outline"
                  size="sm"
                  onClick={toggleAutoLinks}
                  aria-pressed={props.prefs.showAutoLinks}
                  class="h-8 w-full justify-between px-3"
                >
                  <span>Show auto-links</span>
                  <span
                    class={cn(
                      'size-4',
                      props.prefs.showAutoLinks
                        ? 'i-mdi-checkbox-marked text-accent-text'
                        : 'i-mdi-checkbox-blank-outline',
                    )}
                    aria-hidden="true"
                  />
                </Button>
              </FastTip>
              <FastTip label="Reset view" triggerClass="w-full">
                <Button
                  variant="outline"
                  size="sm"
                  onClick={props.onResetView}
                  class="h-8 w-full px-3"
                >
                  Reset view
                </Button>
              </FastTip>
              <p class="m-0 text-meta">Center (0,0) &amp; 100%</p>
            </div>
          </PopoverBody>
        </PopoverContent>
      </Popover>
    </FastTip>
  );
}
