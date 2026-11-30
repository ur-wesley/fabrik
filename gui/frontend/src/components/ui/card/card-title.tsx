import { type JSX, splitProps } from 'solid-js';
import { cn } from '../../../lib/utils';

export function CardTitle(props: JSX.HTMLAttributes<HTMLHeadingElement>): JSX.Element {
  const [local, others] = splitProps(props, ['class', 'children']);
  return (
    <h3 class={cn('text-title leading-none text-card-fg', local.class)} {...others}>
      {local.children}
    </h3>
  );
}
