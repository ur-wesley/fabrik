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
  /** Optional shortcut hint shown next to the `title` tooltip, a raw combo such as `Mod+4`. */
  readonly kbd?: string;
  readonly tipPlacement?: TooltipPlacement;
  /** Classes for the tooltip wrapper span, which is the element a flex parent lays out. */
  readonly tipTriggerClass?: string;
  /** Overrides the variant inherited from the enclosing TabsList. */
  readonly variant?: TabsVariant;
  readonly 'aria-label'?: string;
  readonly 'aria-labelledby'?: string;
  readonly 'data-testid'?: string;
  /** Extra click handling for an already-selected trigger, which Kobalte never reports as a change. */
  readonly onClick?: JSX.EventHandlerUnion<HTMLButtonElement, MouseEvent>;
}

export function TabsTrigger(props: TabsTriggerProps): JSX.Element {
  const [local, others] = splitProps(props, [
    'class',
    'children',
    'value',
    'disabled',
    'title',
    'kbd',
    'tipPlacement',
    'tipTriggerClass',
    'variant',
  ]);
  const inherited = useTabsVariant();
  const variant = (): TabsVariant => local.variant ?? inherited();

  return (
    <FastTip
      label={local.title ?? ''}
      kbd={local.kbd}
      disabled={local.disabled}
      placement={local.tipPlacement}
      triggerClass={local.tipTriggerClass}
    >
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
