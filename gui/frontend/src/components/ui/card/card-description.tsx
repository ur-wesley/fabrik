import { type JSX, splitProps } from 'solid-js';
import { cn } from '../../../lib/utils';

export function CardDescription(props: JSX.HTMLAttributes<HTMLParagraphElement>): JSX.Element {
  const [local, others] = splitProps(props, ['class', 'children']);
  return (
    <p class={cn('text-meta', local.class)} {...others}>
      {local.children}
    </p>
  );
}
