import type { JSX } from 'solid-js';

export interface CardProps extends JSX.HTMLAttributes<HTMLDivElement> {
  readonly class?: string;
  readonly children?: JSX.Element;
}
