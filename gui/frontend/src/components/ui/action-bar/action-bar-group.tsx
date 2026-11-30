import { splitProps, type JSX } from 'solid-js';
import { cn } from '../../../lib/utils';
import { ActionBarContext, useActionBarContext } from './action-bar-context';
import type { ActionBarGroupVariant } from './action-bar-types';

export interface ActionBarGroupProps {
  readonly variant?: ActionBarGroupVariant;
  readonly label?: string;
  readonly shrink?: boolean;
  readonly wrap?: boolean;
  readonly class?: string;
  readonly children?: JSX.Element;
}

const GROUP_CLASSES: Record<ActionBarGroupVariant, string> = {
  plain: 'inline-flex min-w-0 items-center gap-1',
  tray: 'inline-flex min-w-0 items-center gap-0.5 rounded-control bg-fg/5 p-0.5',
  attached:
    'inline-flex min-w-0 max-w-full items-center overflow-x-auto no-scrollbar rounded-control border border-line bg-panel/60 divide-x divide-line/65',
};

/**
 * Groups related controls inside an ActionBar as a plain cluster, tonal tray,
 * or joined capsule (`attached`).
 */
export function ActionBarGroup(props: ActionBarGroupProps): JSX.Element {
  const parentCtx = useActionBarContext();
  const [local] = splitProps(props, ['variant', 'label', 'shrink', 'wrap', 'class', 'children']);
  const variant = (): ActionBarGroupVariant => local.variant ?? 'plain';

  return (
    <ActionBarContext.Provider
      value={{
        density: parentCtx.density,
        compact: parentCtx.compact,
        containerWidth: parentCtx.containerWidth,
        inAttachedGroup: () => variant() === 'attached',
      }}
    >
      <div
        role={local.label !== undefined ? 'group' : undefined}
        aria-label={local.label}
        class={cn(
          GROUP_CLASSES[variant()],
          local.shrink === false && 'shrink-0',
          local.wrap === true && 'flex-wrap',
          local.class,
        )}
      >
        {local.children}
      </div>
    </ActionBarContext.Provider>
  );
}
