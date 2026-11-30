import { splitProps, type JSX } from 'solid-js';
import { Button } from '../../components/ui/button';
import { cn } from '../../lib/utils';

export interface FlowPanelTogglesProps {
  readonly paletteOpen: boolean;
  readonly inspectorOpen: boolean;
  readonly onTogglePalette: () => void;
  readonly onToggleInspector: () => void;
}

function itemClass(active: boolean): string {
  return cn(
    'flex h-7 cursor-pointer items-center gap-1.5 rounded-control px-2 text-meta font-medium transition-colors outline-hidden focus-visible:ring-2 focus-visible:ring-accent',
    active ? 'bg-accent-bg text-accent-fg' : 'text-muted hover:text-fg',
  );
}

export function FlowPanelToggles(props: FlowPanelTogglesProps): JSX.Element {
  const [local] = splitProps(props, [
    'paletteOpen',
    'inspectorOpen',
    'onTogglePalette',
    'onToggleInspector',
  ]);

  return (
    <div
      role="group"
      aria-label="Flow panels"
      class="flex shrink-0 items-center gap-0.5 rounded-card border border-line bg-panel/50 p-0.5"
    >
      <Button
        variant="ghost"
        size="sm"
        aria-pressed={local.paletteOpen}
        aria-label="Palette"
        onClick={() => local.onTogglePalette()}
        class={itemClass(local.paletteOpen)}
      >
        <span class="i-mdi-dock-left size-3.5 shrink-0" aria-hidden="true" />
        <span>Palette</span>
      </Button>
      <Button
        variant="ghost"
        size="sm"
        aria-pressed={local.inspectorOpen}
        aria-label="Inspector"
        onClick={() => local.onToggleInspector()}
        class={itemClass(local.inspectorOpen)}
      >
        <span class="i-mdi-dock-right size-3.5 shrink-0" aria-hidden="true" />
        <span>Inspector</span>
      </Button>
    </div>
  );
}
