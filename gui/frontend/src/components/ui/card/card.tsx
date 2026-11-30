import { type JSX, splitProps } from 'solid-js';
import { cn } from '../../../lib/utils';
import type { CardProps } from './card-props';

export function Card(props: CardProps): JSX.Element {
  const [local, others] = splitProps(props, ['class', 'children']);

  return (
    <div class={cn('surface-card rounded-card p-1.5 text-card-fg', local.class)} {...others}>
      {local.children}
    </div>
  );
}
