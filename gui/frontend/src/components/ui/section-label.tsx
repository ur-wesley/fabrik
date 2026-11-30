import { type JSX, splitProps } from 'solid-js';
import { Dynamic } from 'solid-js/web';
import { cn } from '../../lib/utils';

export type SectionLabelAs = 'h2' | 'h3' | 'h4' | 'h5' | 'p';

export interface SectionLabelProps extends Omit<JSX.HTMLAttributes<HTMLElement>, 'ref'> {
  readonly class?: string;
  readonly children?: JSX.Element;
  readonly as?: SectionLabelAs;
}

export function SectionLabel(props: SectionLabelProps): JSX.Element {
  const [local, others] = splitProps(props, ['class', 'children', 'as']);
  const cls = (): string => cn('m-0 text-label', local.class);
  const tag = (): SectionLabelAs => local.as ?? 'h3';
  return (
    <Dynamic component={tag()} class={cls()} {...others}>
      {local.children}
    </Dynamic>
  );
}
