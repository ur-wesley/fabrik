import { Tabs as TabsPrimitive } from '@kobalte/core/tabs';
import { type JSX, splitProps } from 'solid-js';
import { cn } from '../../../lib/utils';

export interface TabsContentProps {
  readonly value: string;
  readonly class?: string;
  readonly children?: JSX.Element;
  readonly 'aria-label'?: string;
  readonly 'aria-labelledby'?: string;
  readonly 'data-testid'?: string;
}

export function TabsContent(props: TabsContentProps): JSX.Element {
  const [local, others] = splitProps(props, ['class', 'children', 'value']);
  return (
    <TabsPrimitive.Content
      value={local.value}
      class={cn(
        'mt-2 motion-panel focus-visible:outline-hidden focus-visible:ring-2 focus-visible:ring-accent',
        local.class,
      )}
      {...others}
    >
      {local.children}
    </TabsPrimitive.Content>
  );
}
