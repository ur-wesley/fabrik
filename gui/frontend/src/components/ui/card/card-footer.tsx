import { type JSX, splitProps } from 'solid-js';
import { cn } from '../../../lib/utils';
import type { CardProps } from './card-props';

export function CardFooter(props: CardProps): JSX.Element {
  const [local, others] = splitProps(props, ['class', 'children']);
  return (
    <div class={cn('flex items-center pt-3 border-t border-card-line', local.class)} {...others}>
      {local.children}
    </div>
  );
}
