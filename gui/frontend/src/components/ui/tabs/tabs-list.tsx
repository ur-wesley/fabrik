import { Tabs as TabsPrimitive } from '@kobalte/core/tabs';
import { type JSX, splitProps } from 'solid-js';
import { cn } from '../../../lib/utils';
import {
  TABS_LIST_CLASS,
  TABS_VARIANT_DEFAULT,
  TabsVariantContext,
  type TabsVariant,
} from './tabs-variant';

export interface TabsListProps {
  readonly class?: string;
  readonly children?: JSX.Element;
  /** `underline` (content tabs, default) or `pill` (segmented mode toggle). */
  readonly variant?: TabsVariant;
}

export function TabsList(props: TabsListProps): JSX.Element {
  const [local, others] = splitProps(props, ['class', 'children', 'variant']);
  const variant = (): TabsVariant => local.variant ?? TABS_VARIANT_DEFAULT;
  return (
    <TabsVariantContext.Provider value={variant}>
      <TabsPrimitive.List class={cn(TABS_LIST_CLASS[variant()], local.class)} {...others}>
        {local.children}
      </TabsPrimitive.List>
    </TabsVariantContext.Provider>
  );
}
