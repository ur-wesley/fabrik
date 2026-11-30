import { type BuildOrchestratorOption } from '../../lib/build-orchestration';
import { cn } from '../../lib/utils';

export function triggerToneClass(tone: BuildOrchestratorOption['tone'], isOpen: boolean): string {
  if (tone === 'purple') {
    return cn(
      'border-purple/30 bg-purple-bg/60 text-purple hover:bg-purple-bg',
      isOpen && 'ring-1 ring-purple/40',
    );
  }
  if (tone === 'success') {
    return cn(
      'border-success/30 bg-success-bg/70 text-success hover:bg-success-bg',
      isOpen && 'ring-1 ring-success/40',
    );
  }
  if (tone === 'accent') {
    return cn(
      'border-accent/30 bg-accent-bg/60 text-accent-text hover:bg-accent-bg',
      isOpen && 'ring-1 ring-accent/40',
    );
  }
  return cn(
    'border-line bg-panel/70 text-fg hover:bg-panel',
    isOpen && 'border-accent/50 bg-panel',
  );
}

export function attachedTriggerToneClass(
  tone: BuildOrchestratorOption['tone'],
  isOpen: boolean,
): string {
  if (tone === 'purple') {
    return cn('bg-purple-bg/50 text-purple hover:bg-purple-bg/75', isOpen && 'bg-purple-bg');
  }
  if (tone === 'success') {
    return cn('bg-success-bg/55 text-success hover:bg-success-bg/80', isOpen && 'bg-success-bg');
  }
  if (tone === 'accent') {
    return cn('bg-accent/12 text-accent-text hover:bg-accent/18', isOpen && 'bg-accent/20');
  }
  return cn('bg-transparent text-fg hover:bg-fg/8', isOpen && 'bg-fg/10');
}

export function scopeBadgeClass(tone: BuildOrchestratorOption['tone']): string {
  if (tone === 'purple') {
    return 'border-purple/30 bg-purple-bg text-purple';
  }
  if (tone === 'success') {
    return 'border-success/30 bg-success-bg text-success';
  }
  if (tone === 'accent') {
    return 'border-accent/30 bg-accent-bg text-accent-text';
  }
  return 'border-line bg-panel text-muted';
}

export interface PopoverLayoutInput {
  readonly rect: {
    readonly left: number;
    readonly top: number;
    readonly bottom: number;
  };
  readonly viewport: {
    readonly width: number;
    readonly height: number;
  };
  readonly placement?: 'top' | 'bottom';
}

export interface PopoverLayout {
  readonly left: number;
  readonly top?: number;
  readonly bottom?: number;
  readonly maxHeight: number;
}

const POPOVER_MARGIN = 8;
const POPOVER_GAP = 6;
const POPOVER_WIDTH = 384;
const MIN_FLIP_SPACE = 240;
const MIN_SCROLL_HEIGHT = 140;

/**
 * Computes fixed coordinates and viewport-bounded `maxHeight` so the popover
 * never clips past short windows and flips side when the preferred side is cramped.
 */
export function computeOrchestratorPopoverLayout(input: PopoverLayoutInput): PopoverLayout {
  const { rect, viewport, placement } = input;
  const width = Math.min(POPOVER_WIDTH, Math.floor(viewport.width * 0.94));
  const maxLeft = Math.max(POPOVER_MARGIN, viewport.width - width - POPOVER_MARGIN);
  const left = Math.min(Math.max(POPOVER_MARGIN, rect.left), maxLeft);

  const spaceBelow = Math.max(0, viewport.height - rect.bottom - POPOVER_MARGIN - POPOVER_GAP);
  const spaceAbove = Math.max(0, rect.top - POPOVER_MARGIN - POPOVER_GAP);

  let openBelow: boolean;
  if (placement === 'bottom') {
    openBelow = spaceBelow >= MIN_FLIP_SPACE || spaceBelow >= spaceAbove;
  } else if (placement === 'top') {
    openBelow = spaceAbove < MIN_FLIP_SPACE && spaceBelow > spaceAbove;
  } else {
    openBelow = spaceBelow >= 340 || spaceBelow >= spaceAbove;
  }

  const available = openBelow ? spaceBelow : spaceAbove;
  const viewportCap = Math.max(96, Math.floor(viewport.height - POPOVER_MARGIN * 2));
  if (available < MIN_SCROLL_HEIGHT) {
    const maxHeight = Math.min(viewportCap, Math.floor(Math.max(available, viewportCap * 0.85)));
    return {
      left,
      top: Math.max(
        POPOVER_MARGIN,
        Math.min(
          openBelow ? rect.bottom + POPOVER_GAP : rect.top - POPOVER_GAP - maxHeight,
          viewport.height - POPOVER_MARGIN - maxHeight,
        ),
      ),
      maxHeight,
    };
  }

  const maxHeight = Math.min(Math.floor(viewport.height * 0.85), Math.floor(available));
  if (openBelow) {
    return {
      left,
      top: Math.max(POPOVER_MARGIN, rect.bottom + POPOVER_GAP),
      maxHeight,
    };
  }
  return {
    left,
    bottom: Math.max(POPOVER_MARGIN, viewport.height - rect.top + POPOVER_GAP),
    maxHeight,
  };
}
