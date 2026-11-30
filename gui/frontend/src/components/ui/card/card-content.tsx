import { type JSX, splitProps } from 'solid-js';
import { cn } from '../../../lib/utils';
import type { CardProps } from './card-props';

export function CardContent(props: CardProps): JSX.Element {
  const [local, others] = splitProps(props, ['class', 'children']);
  return (
    <div class={cn('pt-0', local.class)} {...others}>
      {local.children}
    </div>
  );
}
