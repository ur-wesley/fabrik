import { type JSX, splitProps } from 'solid-js';
import { cn } from '../../lib/utils';

export type RowButtonProps = JSX.ButtonHTMLAttributes<HTMLButtonElement>;

/**
 * Unstyled full-width button for clickable list rows and cards. This is the sanctioned
 * raw-`<button>` escape hatch outside the primitives: rows need a whole-row hit target that
 * Button and IconButton's fixed control sizes do not give. Pass classes to override defaults.
 */
export function RowButton(props: RowButtonProps): JSX.Element {
  const [local, others] = splitProps(props, ['class', 'children']);
  return (
    <button
      type="button"
      class={cn(
        'flex w-full items-center text-left rounded-control transition-fast hover:bg-fg/6',
        local.class,
      )}
      {...others}
    >
      {local.children}
    </button>
  );
}
