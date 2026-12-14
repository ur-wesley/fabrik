import { clsx, type ClassValue } from 'clsx';
import { extendTailwindMerge } from 'tailwind-merge';

/**
 * Custom @utility classes from src/index.css that tailwind-merge cannot know about.
 * Register them here so cn() resolves conflicts between them and built-in classes:
 * text styles belong to the font-size group (so `text-meta text-fg` keeps the color
 * class), role radii belong to the rounded group, transition presets belong to the
 * transition group, and motion-* recipes belong to the animate group.
 */
const twMerge = extendTailwindMerge({
  extend: {
    classGroups: {
      transition: ['transition-fast', 'transition-base'],
      animate: ['motion-pop', 'motion-fade', 'motion-panel', 'motion-collapse'],
      'font-size': [
        'text-2xs',
        'text-body',
        'text-body-strong',
        'text-composer',
        'text-meta',
        'text-label',
        'text-title',
        'text-heading',
        'text-code',
        'text-dense',
      ],
      rounded: [
        'rounded-control',
        'rounded-card',
        'rounded-floating',
        'rounded-dialog',
        'rounded-pill',
      ],
      h: ['h-control-sm', 'h-control-md', 'h-control-lg', 'h-row', 'h-pane-header'],
      'min-h': ['min-h-pane-header'],
      size: ['size-control-sm', 'size-control-md'],
    },
  },
});

export function cn(...inputs: readonly ClassValue[]): string {
  return twMerge(clsx(inputs));
}

/** Documents reactive signal reads inside SolidJS `createEffect`/`createMemo` without `void` expressions. */
export function trackSignals(..._deps: readonly unknown[]): void {}
