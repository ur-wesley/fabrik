import { Tabs as TabsPrimitive } from '@kobalte/core/tabs';
import { type JSX, splitProps } from 'solid-js';
import { cn } from '../../../lib/utils';
import { FastTip } from '../action-tooltip';
import type { TooltipPlacement } from '../tooltip';
import {
  TABS_TRIGGER_BASE_CLASS,
  TABS_TRIGGER_CLASS,
  type TabsVariant,
  useTabsVariant,
} from './tabs-variant';

export interface TabsTriggerProps {
  readonly value: string;
  readonly class?: string;
  readonly children?: JSX.Element;
  readonly disabled?: boolean;
  readonly title?: string;
  readonly tipPlacement?: TooltipPlacement;
  /** Overrides the variant inherited from the enclosing TabsList. */
  readonly variant?: TabsVariant;
}

export function TabsTrigger(props: TabsTriggerProps): JSX.Element {
  const [local, others] = splitProps(props, [
    'class',
    'children',
    'value',
    'disabled',
    'title',
    'tipPlacement',
    'variant',
  ]);
  const inherited = useTabsVariant();
  const variant = (): TabsVariant => local.variant ?? inherited();

  return (
    <FastTip label={local.title ?? ''} disabled={local.disabled} placement={local.tipPlacement}>
      <TabsPrimitive.Trigger
        value={local.value}
        disabled={local.disabled}
        class={cn(TABS_TRIGGER_BASE_CLASS, TABS_TRIGGER_CLASS[variant()], local.class)}
        {...others}
      >
        {local.children}
      </TabsPrimitive.Trigger>
    </FastTip>
  );
}
