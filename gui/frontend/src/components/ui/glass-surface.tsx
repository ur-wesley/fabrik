import { type JSX, splitProps, type ValidComponent } from 'solid-js';
import { Dynamic } from 'solid-js/web';
import { cn } from '../../lib/utils';

export type GlassSurfaceVariant = 'floating' | 'dialog';
export type GlassSurfaceRadius = 'floating' | 'dialog' | 'card' | 'control' | 'pill' | 'none';

const VARIANT_CLASS: Record<GlassSurfaceVariant, string> = {
  floating: 'surface-floating',
  dialog: 'surface-dialog',
};

const RADIUS_CLASS: Record<GlassSurfaceRadius, string> = {
  floating: 'rounded-floating',
  dialog: 'rounded-dialog',
  card: 'rounded-card',
  control: 'rounded-control',
  pill: 'rounded-pill',
  none: 'rounded-none',
};

export interface GlassSurfaceClassOptions {
  readonly variant?: GlassSurfaceVariant;
  readonly radius?: GlassSurfaceRadius;
  readonly class?: string;
}

/**
 * Shared class builder for third-party portals and button wrappers that only
 * accept a class string (e.g. cmdk-solid Dialog, ActionBar, Button).
 */
export function glassSurfaceClass(options: GlassSurfaceClassOptions = {}): string {
  const variant = options.variant ?? 'floating';
  const radius = options.radius ?? (variant === 'dialog' ? 'dialog' : 'floating');
  return cn(VARIANT_CLASS[variant], RADIUS_CLASS[radius], options.class);
}

export interface GlassSurfaceProps extends Omit<JSX.HTMLAttributes<HTMLElement>, 'ref'> {
  /** Rendered element tag (named `tag` instead of `as` to compose cleanly with Kobalte `as={GlassSurface}`). */
  readonly tag?: ValidComponent;
  readonly variant?: GlassSurfaceVariant;
  readonly radius?: GlassSurfaceRadius;
  readonly ref?: ((el: HTMLElement) => void) | HTMLElement;
  readonly class?: string;
  readonly children?: JSX.Element;
}

/**
 * The single base component for all frosted-glass overlays (popups, tooltips,
 * menus, popovers, dialogs, drawers, hover cards, and floating controls).
 */
export function GlassSurface(props: GlassSurfaceProps): JSX.Element {
  const [local, others] = splitProps(props, ['tag', 'variant', 'radius', 'class', 'children']);
  const surfaceClass = (): string =>
    glassSurfaceClass({
      variant: local.variant,
      radius: local.radius,
      class: local.class,
    });

  return (
    <Dynamic component={local.tag ?? 'div'} class={surfaceClass()} {...others}>
      {local.children}
    </Dynamic>
  );
}
