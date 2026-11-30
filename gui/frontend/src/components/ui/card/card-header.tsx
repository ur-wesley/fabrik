import { type JSX, splitProps } from 'solid-js';
import { cn } from '../../../lib/utils';
import type { CardProps } from './card-props';

export function CardHeader(props: CardProps): JSX.Element {
  const [local, others] = splitProps(props, ['class', 'children']);
  return (
    <div class={cn('flex flex-col space-y-1 pb-2', local.class)} {...others}>
      {local.children}
    </div>
  );
}
